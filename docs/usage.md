# API and configuration

Use the [Compose quick start](../README.md#run-it-locally) before running the examples. The host API is at `http://127.0.0.1:8080`. From another service on the Compose network, use `http://gateway:8080`. Ollama is internal to that network.

## HTTP endpoints

Send `Authorization: Bearer demo-key` on the API and MCP routes when using the default demo settings.

| Route | Purpose |
|---|---|
| `GET /v1/models` | List the aliases available in the current configuration. This does not probe the providers or confirm that Ollama has downloaded the model |
| `POST /v1/chat/completions` | Generate a text completion in JSON or stream it as server-sent events |
| `GET /v1/usage` | Read totals for the current key, including per-provider attempts, incomplete responses, unknown token counts and estimated hosted cost |
| `POST /mcp` | Call the stateless Streamable HTTP MCP server |
| `GET /healthz` | Check the gateway process |
| `GET /readyz` | Check the gateway and database connection |
| `GET /metrics` | Read Prometheus metrics |

The last three endpoints require no key. Keep them on a trusted network.

```sh
curl -fsS http://127.0.0.1:8080/v1/models -H 'Authorization: Bearer demo-key'
curl -fsS http://127.0.0.1:8080/v1/usage -H 'Authorization: Bearer demo-key'
```

### Chat contract

Use a JSON body up to 1 MiB. Include `model` and a nonempty `messages` array. Each message has a `system`, `user` or `assistant` role and nonempty text content. Optional fields are `temperature` (0 to 2), `max_tokens` (positive integer), `stream` and, for streaming requests, `stream_options.include_usage`. The gateway rejects unsupported fields, including chat function definitions. The MCP interface is separate.

A stream is complete only after `data: [DONE]`. A provider error can trigger a retry before the first valid event. Once streaming begins the gateway ends a broken stream without replaying it. Clients measuring gateway retries should disable their own automatic retries.

| Status | Common cause |
|---|---|
| 400 | Invalid JSON, unsupported field or invalid message |
| 401 | Missing or unrecognized Bearer key |
| 404 | Unavailable model alias |
| 429 | Client rate limit reached |
| 502 | Failed upstream request or invalid provider response |
| 503 | Redaction, search, accounting or all eligible providers unavailable |
| 504 | Request deadline reached |

### Python SDK

Install the [tested SDK version](testing.md#python-sdk) and run `make models` for the local route. The SDK connects to the gateway on loopback.

```python
from openai import OpenAI

client = OpenAI(
    base_url="http://127.0.0.1:8080/v1",
    api_key="demo-key",
    max_retries=0,
)
response = client.chat.completions.create(
    model="local",
    messages=[{
        "role": "user",
        "content": (
            "Classify the following log into one of: database, network, storage. "
            "Answer with a single label. Log: ERROR: no space left on device while writing file."
        ),
    }],
    temperature=0,
    max_tokens=16,
)
print(response.choices[0].message.content)
```

Expect the label `Storage` for this example. Validate output before using it in automation. In a separate local test, Qwen confused [Kubernetes readiness and liveness probes](https://kubernetes.io/docs/concepts/workloads/pods/probes/). Check technical answers against the source documentation.

## Search runbooks with MCP

The read-only `search_runbooks` tool uses the same redaction, encoder and PostgreSQL search as the assistant. After `make ingest`, call it without downloading Qwen.

```sh
curl -fsS http://127.0.0.1:8080/mcp \
  -H 'Authorization: Bearer demo-key' \
  -H 'Accept: application/json, text/event-stream' \
  -H 'Content-Type: application/json' \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"search_runbooks","arguments":{"query":"Why is my pod in CrashLoopBackOff?","limit":3}}}'
```

Inspect `result.structuredContent.hits`. Expect the [crash-loop runbook](../examples/runbooks/crash-loop.md) among the results. Each hit contains an ID, heading, excerpt and cosine similarity. Queries must be nonblank and at most 4,096 bytes. The default limit is three, with a maximum of ten. The tool returns ranked excerpts even for weak matches. The assistant applies its own similarity cutoff.

### Change the corpus

1. Add public, synthetic Markdown under [examples/runbooks](../examples/runbooks). Use a filename stem matching `^[a-z][a-z0-9-]{0,63}$`. The stem becomes the document ID.
2. Run `make up` to rebuild and replace the gateway container, then `make ingest`. The original files are copied into the image before redaction.
3. Run `make eval`. Review retrieval results and update cases when changing the corpus.

Ingestion skips unchanged sanitized documents. It replaces the chunks of a changed document in one transaction. Removing or renaming a file leaves its previous database row in place. See the [architecture notes](architecture.md) for chunking, thresholds and storage.

## Provider configuration

No environment file is needed for the demo. For custom Compose settings, copy [.env.example](../.env.example) to `.env` and keep it private. Run `make up` after changing environment values, [provider settings](../configs/gateway.yaml) or evaluation data.

| Setting | Default | Purpose |
|---|---|---|
| `GATEWAY_MODE` | `demo` | Route `balanced` and `reliable` to mocks. Set `real` to remove all mocks |
| `GATEWAY_KEYS` | `demo-key` | Comma-separated client keys. Host-side scripts use the first key |
| `OPENAI_API_KEY` | Empty | Enable the hosted provider when a key is present |

Compose reads `.env`. Export the same `GATEWAY_KEYS` in the shell running host-side tests if you changed the key. Replace the example Bearer header accordingly.

To use Qwen for ordinary requests, run `make models` and choose `local`. This works in demo mode. To exercise real routing, first download the model, then set `GATEWAY_MODE=real` and recreate the gateway with `make up`. In the supplied configuration, Ollama is the only real provider without a hosted key. With a hosted key, `balanced` shares requests between Ollama and the hosted provider. `reliable` prefers Ollama and may fall back to hosted inference. Both can transmit redacted prompts externally and incur charges.

The sample USD rates are illustrative. Set the price per million input and output tokens and update the rate version before interpreting cost estimates. Missing provider usage remains unknown. See [security and privacy](../SECURITY.md) before changing credentials or endpoints.
