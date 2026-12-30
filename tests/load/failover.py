"""Replay the outage against the two local Compose mocks. Optionally record an asciicast."""
import argparse
import json
import os
import pathlib
import subprocess
import textwrap
import time
import urllib.request
from contextlib import contextmanager

import outage

parser = argparse.ArgumentParser()
parser.add_argument("--record", action="store_true", help="include a narrated terminal tour")
args = parser.parse_args()
key = os.getenv("GATEWAY_KEYS", "demo-key").split(",")[0]
root = pathlib.Path("reports")
root.mkdir(exist_ok=True)
start = time.monotonic()
record = (root / "walkthrough.cast").open("w") if args.record else None
if record:
    print(json.dumps({"version": 2, "width": 100, "height": 28,
                      "title": "AI Gateway | Live failover and recovery"}), file=record)


def show(line, title=False):
    message = textwrap.fill(str(line), 96, subsequent_indent="  ")
    if title:
        message = "\033[2J\033[H\033[1;36m" + message + "\033[0m\n" if record else "\n" + message
    print(message, flush=True)
    if record:
        event = [round(time.monotonic() - start, 3), "o", message.replace("\n", "\r\n") + "\r\n"]
        print(json.dumps(event), file=record, flush=True)


def pause(seconds):
    if record:
        time.sleep(seconds)


def request(path, body=None, port=8080):
    headers = {"Content-Type": "application/json", "Accept": "application/json, text/event-stream"}
    if port == 8080:
        headers["Authorization"] = "Bearer " + key
    req = urllib.request.Request(f"http://127.0.0.1:{port}{path}",
                                 None if body is None else json.dumps(body).encode(), headers)
    with urllib.request.urlopen(req, timeout=65) as res:
        raw = res.read().decode()
        return json.loads(raw) if raw and "json" in res.headers.get_content_type() else raw


def chat(model="mock-reliable", text="Contact team@example.org"):
    data = request("/v1/chat/completions", {"model": model, "temperature": 0, "max_tokens": 120,
                                          "messages": [{"role": "user", "content": text}]})
    show(f"{model}  ->  HTTP 200  ->  {data['model']}")
    if model == "runbook-assistant":
        show(data["choices"][0]["message"]["content"])
    return data["model"]


def circuit():
    for line in request("/metrics").splitlines():
        if line.startswith('gateway_circuit_open{provider="mock-a"}'):
            show(line)
            return int(float(line.split()[-1]))
    raise RuntimeError("Missing circuit metric")


def trace(start_us):
    # Only export the timing and status fields needed for the demonstration.
    traces = request("/api/traces?service=gateway&lookback=5m&limit=300&minDuration=190ms", port=16686)
    for t in traces["data"]:
        spans = sorted(t["spans"], key=lambda s: s["startTime"])
        if not spans or spans[0]["startTime"] < start_us:
            continue
        rows = []
        for span in spans:
            tags = {p["key"]: p["value"] for p in span["tags"]}
            rows.append([span["operationName"], tags.get("provider"), tags.get("status"),
                         round(span["duration"] / 1000, 2)])
        if [r[2] for r in rows if r[0] == "provider.attempt"] != [503, 200]:
            continue
        show("Jaeger trace " + t["traceID"])
        for name, upstream, status, ms in rows:
            show(f"{name:30} {upstream or '':10} {status or '':4} {ms:8} ms")
        (root / "failover.json").write_text(json.dumps({"trace": t["traceID"], "spans": rows}, indent=2))
        return
    raise RuntimeError("No matching trace in Jaeger")


def verify(ok, message):
    if not ok:
        raise RuntimeError(message)


def now_ms():
    return time.time_ns() // 1_000_000


@contextmanager
def traffic(path):
    duration = "130s" if record else "52s"
    command = [
        "docker", "compose", "run", "--rm", "-T", "--no-deps", "k6", "--log-format=raw",
        "run", "--quiet", "-e", "VUS=4", "-e", "DURATION=" + duration, "-e", "PAUSE=0.15",
        "-e", "MODEL=mock-reliable", "-e", "OUTAGE_SAMPLES=1", "/scripts/chat.js",
    ]
    with path.open("w") as log:
        process = subprocess.Popen(command, env={**os.environ, "K6_GATEWAY_KEY": key},
                                   stdout=log, stderr=subprocess.STDOUT)
        try:
            outage.wait_for_traffic(process, path)
            yield process
        finally:
            if process.poll() is None:
                process.terminate()
                process.wait(timeout=15)


def inject_fault(process):
    time.sleep(22 if record else 5)
    show("A synthetic email exercises the same redaction path as a real prompt.")
    pause(6)
    verify(process.poll() is None, "k6 exited during warmup")
    show("03    Fault injection    /    Primary returns HTTP 503", True)
    times = {"inject": now_ms()}
    try:
        request("/fault", {"status": 503}, 18081)
        times["active"] = now_ms()
        show("A transient error can trigger one retry before the first response event.")
        for _ in range(6):
            verify(chat() == "mock-secondary", "Fallback failed")
        verify(circuit() == 1, "Expected open circuit")
        show("The primary is now cooling down. The gateway skips it while traffic continues.")
        time.sleep(9)
        show("04    Inside one successful request    /    OpenTelemetry", True)
        trace(times["inject"] * 1000)
        pause(12)
    finally:
        times["clear"] = now_ms()
        request("/fault", {}, 18081)
    return times


show("01    AI Gateway    /    Two local model providers", True)
show("One client uses a stable model alias. Two deterministic mocks make the outage repeatable.")
show("GET /v1/models")
models = [item["id"] for item in request("/v1/models")["data"]]
show(", ".join(models))
verify("mock-reliable" in models, "Mock alias unavailable. Start the gateway in demo mode.")
pause(12)
show("POST /v1/chat/completions    model = mock-reliable")
verify(chat() == "mock-primary", "Expected a healthy primary")
verify(circuit() == 0, "Primary is cooling down. Wait 30 seconds before repeating.")
pause(10)
show("02    Live traffic    /    k6", True)
show("Four clients alternate JSON and streaming responses. Watch provider health in Grafana.")
log_path = root / "outage-k6.txt"
with traffic(log_path) as k6:
    show("Confirmed successful k6 traffic before starting the outage.")
    times = inject_fault(k6)
    show("05    Recovery    /    Provider healthy again", True)
    show("The first eligible request after cooldown probes the primary. Other clients continue on fallback.")
    for _ in range(36):
        time.sleep(1)
        if chat() == "mock-primary":
            break
    else:
        raise RuntimeError("Recovery timeout")
    verify(circuit() == 0, "Probe failed")
    times["recovered"] = now_ms()
    show("Traffic has returned to the primary without restarting the gateway.")
    pause(13)
    show("06    Request accounting    /    GET /v1/usage", True)
    summary = request("/v1/usage")
    show(f"Total logical requests for this key    {summary['requests']}")
    for p in summary["providers"]:
        show(f"{p['provider']}    attempts {p['attempts']}    unknown token counts {p['unknown_usage']}")
    show("A failed attempt without a usage event remains unknown. Mock calls carry no hosted estimate.")
    pause(15)
    if record:
        show("07    Read-only runbook search    /    MCP", True)
        q = "How do I investigate PostgreSQL connection exhaustion?"
        show(q)
        res = request("/mcp", {"method": "tools/call", "jsonrpc": "2.0", "id": 1,
                              "params": {"name": "search_runbooks", "arguments": {"query": q, "limit": 3}}})
        hits = res["result"]["structuredContent"]["hits"]
        for hit in hits:
            show(f"{hit['id']}     similarity {hit['score']:.3f}")
        show(hits[0]["excerpt"])
        pause(17)
        show("08    Grounded answer    /    Local Qwen", True)
        show("The assistant uses the same sanitized pgvector index as the MCP tool.")
        chat("runbook-assistant", q)
        pause(16)
    exit_code = k6.wait(timeout=160)

report = outage.measure(log_path.read_text(), times)
(root / "outage.json").write_text(json.dumps(report, indent=2) + "\n")
show("09    Results    /    k6 chat completions", True)
show("Phase                        Completed       Success     p95")
for name, stats in {**report["phases"], "overall": report["overall"]}.items():
    if stats["total"]:
        count = f"{stats['passed']} / {stats['total']}"
        show(f"{name:<25}{count:>13}       {stats['rate']:>7.2%}     {stats['p95_ms']:.2f} ms")
show("Transition includes the circuit cooldown and calls spanning phase boundaries.")
outage.validate(report)
verify(exit_code == 0, "k6 failed, see reports/outage-k6.txt")
show("Validated failover, circuit opening, a two-attempt trace and automatic recovery.")
if record:
    time.sleep(max(5, 184 - (time.monotonic() - start)))
    show("End of demonstration")
    record.close()
