"""Measure only k6 chat requests, using the local Docker host's wall clock."""
import json
import math
import re
import time
from typing import NamedTuple


class Sample(NamedTuple):
    started: int
    ended: int
    complete: bool
    duration_ms: float


def samples(log):
    for line in log.splitlines(keepends=True):
        # A concurrent reader can see the final line before it is complete.
        if line.startswith("outage_sample ") and line.endswith("\n"):
            yield Sample(*json.loads(line.split(" ", 1)[1]))


def wait_for_traffic(process, path, timeout=120):
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        if process.poll() is not None:
            raise RuntimeError(f"k6 exited before fault injection, see {path}")
        if any(sample.complete for sample in samples(path.read_text())):
            return
        time.sleep(0.2)
    raise RuntimeError(f"No successful k6 chat before timeout, see {path}")


def summarize(rows):
    passed = sum(row.complete for row in rows)
    durations = sorted(row.duration_ms for row in rows)
    return {
        "total": len(rows),
        "passed": passed,
        "rate": passed / len(rows) if rows else None,
        "p95_ms": round(durations[math.ceil(0.95 * len(rows)) - 1], 2) if rows else None,
    }


def measure(log, times):
    rows = list(samples(log))
    total = re.search(r"checks_total\.+:\s*(\d+)", log)
    if not total or int(total.group(1)) != len(rows):
        raise RuntimeError("Missing k6 samples or incomplete k6 summary")
    phases = {"before": [], "during": [], "recovered": [], "transition": []}
    for row in rows:
        if row.ended < times["inject"]:
            phase = "before"
        elif row.started > times["active"] and row.ended < times["clear"]:
            phase = "during"
        elif row.started > times["recovered"]:
            phase = "recovered"
        else:
            # Requests spanning a state change or served while the circuit cools down.
            phase = "transition"
        phases[phase].append(row)
    return {
        "timestamps_ms": times,
        "phases": {name: summarize(group) for name, group in phases.items()},
        "overall": summarize(rows),
    }


def validate(report):
    for name in ("before", "during", "recovered"):
        metrics = report["phases"][name]
        if not metrics["total"]:
            raise RuntimeError(f"No k6 chats entirely within phase {name}")
        if metrics["rate"] < 0.99:
            raise RuntimeError(f"Fewer than 99% of k6 chats completed in phase {name}")
    if report["overall"]["rate"] < 0.99:
        raise RuntimeError("Fewer than 99% of k6 chats completed overall")
