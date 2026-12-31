# AI Gateway

A Go gateway for OpenAI-compatible text chat, with local inference, per-provider failure isolation, input redaction and searchable operations runbooks. Run the entire demo locally with Docker Compose or deploy the gateway and retrieval stack to kind.

**[Watch the three-minute demo](docs/demo/walkthrough.mp4)** · [Benchmark results](docs/benchmarks.md) · [Quality report](docs/demo/evaluation.md) · [Architecture decisions](docs/architecture.md)

The primary mock returned HTTP 503 for 21.6 seconds. **All 537 k6 chats that ran entirely during the fault completed**, including streaming responses. The [two-attempt trace](docs/demo/recorded-trace.json) shows the fallback. The [phase report](docs/demo/outage.json) covers all 3,243 chats in the run.

In the top-left panel, the green line (`mock-a 200`) shows successful primary traffic. The orange line (`mock-b 200`) shows the backup taking over until the circuit closes and primary traffic resumes.

![Grafana timeline of a mock outage, fallback traffic and recovery](docs/demo/providers.png)

## Run it locally

Install Docker with Compose v2, Make and Python 3. Go 1.26 is needed for host-side testing. The first build downloads CPU PyTorch, the English spaCy model and a pinned MiniLM encoder. Local generation needs a separate Qwen download. No hosted model key is required.

```sh
make up
make ingest
make smoke-test
make demo-failover
```

On the first run allow time for the models, migrations and readiness checks. Ports are bound to loopback. Use the default local key only for this demo.

```sh
curl -N http://localhost:8080/v1/chat/completions \
  -H 'Authorization: Bearer demo-key' \
  -H 'Content-Type: application/json' \
  -d '{"model":"balanced","messages":[{"role":"user","content":"Hello"}],"stream":true}'
```

The default `balanced` and `reliable` aliases use deterministic mocks. To try real inference, run `make models`, install the OpenAI Python client in your environment, then run the following example.

```python
from openai import OpenAI

client = OpenAI(base_url="http://localhost:8080/v1", api_key="demo-key", max_retries=0)
reply = client.chat.completions.create(
    model="runbook-assistant",
    messages=[{"role": "user", "content": "How do I diagnose PostgreSQL connection exhaustion?"}],
    temperature=0,
)
print(reply.choices[0].message.content)
```

| Alias | Default behavior |
|---|---|
| `balanced` | Smooth weighted round robin, 70% mock A and 30% mock B |
| `reliable` | Prefer A and fail over to B |
| `mock-balanced` and `mock-reliable` | Same routing policies restricted to mocks. Unavailable in real mode |
| `local` | Ollama only |
| `runbook-assistant` | Search sanitized runbooks and send the question and evidence to local inference |

### Real providers and credentials

Set `GATEWAY_MODE=real` to remove the synthetic pool. With no hosted key, both routed aliases use Ollama. With `OPENAI_API_KEY` set, `balanced` distributes requests across Ollama and the hosted provider, and `reliable` prefers Ollama. This can transmit redacted text to the external endpoint and incur charges. The two local aliases stay local.

The load, smoke and outage tests check for the mock aliases before sending chat requests. Each synthetic request uses a mock-only alias, so changing the running gateway to real mode stops the test traffic from reaching real providers. Change `GATEWAY_KEYS` to a comma-separated set of client tokens to replace the demo key. Compose reads these settings from the environment or an ignored `.env`. Also export custom keys in the shell running host-side tests. Recreate the gateway after changing settings.

Edit [the provider configuration](configs/gateway.yaml) to set endpoint URLs, physical model names, per-provider limits, priorities, weights and pricing. Rebuild after editing. The sample USD rates illustrate the calculation. Replace them and update the price version before interpreting estimates. Local compute and synthetic responses are reported separately.

## API

| Interface | Behavior |
|---|---|
| `POST /v1/chat/completions` | Text-only system, user and assistant messages, temperature, max_tokens, stream and stream_options.include_usage |
| `GET /v1/models` | Logical aliases available in this configuration |
| `GET /v1/usage` | Per-key totals, provider attempts, incomplete responses, tokens and estimated hosted spend |
| `/mcp` | Authenticated Streamable HTTP MCP server with one read-only tool |
| `/healthz`, `/readyz`, `/metrics` | Process health, database readiness and Prometheus exposition |

API and MCP calls require a Bearer token. Send JSON chat bodies up to 1 MiB. Unknown fields are rejected. An interrupted stream ends without `[DONE]`. Applications should treat that result as incomplete. Disable automatic client retries when measuring gateway attempt limits.

### Runbook search

Place trusted Markdown files with public lowercase slugs in [examples/runbooks](examples/runbooks). Rebuild the image after editing and run `make ingest`. Ingestion skips unchanged sanitized content and replaces changed chunks transactionally. Removing a file does not delete its previous database row.

To try MCP without a client library, use the stateless tool endpoint.

```sh
curl -sS http://localhost:8080/mcp \
  -H 'Authorization: Bearer demo-key' \
  -H 'Accept: application/json, text/event-stream' \
  -H 'Content-Type: application/json' \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"search_runbooks","arguments":{"query":"Why is my pod in CrashLoopBackOff?","limit":3}}}'
```

The tool returns source IDs, headings, excerpts and cosine similarity scores. The assistant uses the last user question. It returns candidate IDs in `X-Runbook-Sources` and requests inline citations from Qwen. Check the original sources before acting on a generated answer.

## Reproduce the results

| Command | What it verifies |
|---|---|
| `make bootstrap` | Go dependencies and Compose installation |
| `make test` · `make integration` | Race tests, HTTP fixtures, retry boundaries, privacy, MCP and streaming |
| `make smoke-test` | Running gateway, mock responses, usage and vector retrieval |
| `make eval` · `make eval-live` | 40 deterministic cases, then real Qwen answers with separate baselines |
| `make load-test` · `make benchmark` | Quick k6 run or a sweep over 10, 50 and 100 clients |
| `make profile` | Isolated Go proxy latency, allocations and CPU profile |
| `make demo-failover` | Inject 503s, inspect the trace and check k6 completion before, during and after the fault in `reports/outage.json` |
| `make record` | Capture a narrated terminal walkthrough including MCP and Qwen |
| `make down` | Stop Compose services and retain model and database volumes |

For the SDK checks, run `python3 tests/e2e/smoke.py --sdk --local` with `openai==1.109.1` installed. After changing the corpus, rerun the evaluations. Reports and profiles go under the ignored `reports/` directory.

The [kind deployment guide](deployments/README.md) covers Terraform and Helm. Run `make kind-test` to exercise both sides of a gateway rolling restart. GitHub Actions runs Go tests and the deterministic evaluation on pushes and pull requests.

## Inspect a failure

Open [Grafana](http://localhost:3000), [Prometheus](http://localhost:9090) and [Jaeger](http://localhost:16686). In Jaeger search the `gateway` service for a trace with two `provider.attempt` spans. The [recorded trace](docs/demo/trace.png) and [terminal recording](docs/demo/walkthrough.cast) are available offline. Play the latter with `asciinema play docs/demo/walkthrough.cast` or open the [MP4](docs/demo/walkthrough.mp4).

| Dashboard | Investigate |
|---|---|
| [Gateway overview](docs/demo/overview.png) | Throughput, active calls, success ratio and latency |
| [Provider health](docs/demo/providers.png) | Failed attempts, retries, provider changes and circuit state |
| [AI processing](docs/demo/ai.png) | Redaction counts, retrieval, embedding and first-token timing |
| [Token economics](docs/demo/cost.png) | Usage, attempts, missing counts and estimated hosted charges |

Mock controls accept `POST /fault` on localhost ports 18081 and 18082 with JSON fields `status`, `delay_ms` and `interrupt`. Send `{}` to clear a fault after an interrupted demo. Allow the 30-second cooldown to finish before rerunning.

## Boundaries

This is a trusted, single-tenant development environment. Keep demo credentials, monitoring UIs, mock controls and internal services private. Rate limits and circuit state are per process. Presidio can miss PII and can redact technical names. Input filtering does not cover generated output. The live evaluation found imperfect citations and prompt-injection resistance. Use synthetic data for the demo and review the [evaluation methodology](evals/README.md) before using it to assess other models.

## License

The original code and documentation are available under the [MIT license](LICENSE). See [third-party components](THIRD_PARTY.md) for model licenses and demo credits.
