"""Smoke test a running mock-backed stack, optionally using the official SDK."""
import json
import os
import sys
import urllib.error
import urllib.request

base = os.getenv("GATEWAY_URL", "http://127.0.0.1:8080")
key = os.getenv("GATEWAY_KEYS", "demo-key").split(",")[0]


def call(path, body=None, token=key):
    headers = {"Content-Type": "application/json", "Authorization": "Bearer " + token,
               "Accept": "application/json, text/event-stream"}
    request = urllib.request.Request(base + path, json.dumps(body).encode() if body else None, headers)
    with urllib.request.urlopen(request, timeout=65) as res:
        assert res.status == 200
        data = res.read()
        return json.loads(data) if data and "json" in res.headers.get_content_type() else data.decode()


for path in ["/healthz", "/readyz"]:
    call(path)
try:
    call("/v1/models", token="invalid")
except urllib.error.HTTPError as error:
    assert error.code == 401
else:
    raise RuntimeError("Invalid API key accepted")

models = {m["id"] for m in call("/v1/models")["data"]}
if not {"mock-balanced", "mock-reliable"} <= models:
    raise RuntimeError("Smoke tests require a gateway in demo mode")
body = {"model": "mock-balanced", "messages": [{"role": "user", "content": "Email alice@example.org"}]}
assert call("/v1/chat/completions", body)["usage"]["total_tokens"] == 12
body.update(stream=True, stream_options={"include_usage": True})
stream = call("/v1/chat/completions", body)
assert stream.count("[DONE]") == 1 and '"total_tokens":12' in stream
assert any(row["kind"] == "mock" and (row["input_tokens"] or 0) >= 10
           for row in call("/v1/usage")["providers"])
result = call("/mcp", {"jsonrpc": "2.0", "id": 1, "method": "tools/call",
                       "params": {"name": "search_runbooks", "arguments": {
                           "query": "PostgreSQL connection exhaustion", "limit": 3}}})
hits = result["result"]["structuredContent"]["hits"]
assert "pg-pool" in {h["id"] for h in hits}
print("Passed probes, authentication, mock JSON and SSE, accounting and MCP retrieval.")

if "--sdk" in sys.argv:
    from openai import OpenAI

    client = OpenAI(base_url=base + "/v1", api_key=key, max_retries=0)
    assert client.models.list().data
    chat = client.chat.completions.create
    chunks = list(chat(**body))
    assert chunks[-1].usage.total_tokens == 12
    assert chat(model=body["model"], messages=body["messages"]).choices[0].message.content == "Mock response"
    if "--local" in sys.argv:
        for streaming in [True, False]:
            response = chat(model="local", stream=streaming, max_tokens=20,
                            messages=[{"role": "user", "content": "Say hello."}])
            text = ("".join(c.choices[0].delta.content or "" for c in response if c.choices)
                    if streaming else response.choices[0].message.content)
            assert text.strip()
        print("Passed local inference through Ollama.")
    print("Passed official OpenAI SDK checks.")
