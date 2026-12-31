# Architecture and decisions

## Components

```mermaid
flowchart LR
    Client[OpenAI SDK] --> HTTP[Go gateway]
    Agent[MCP client] --> Tool[Read-only MCP tool]
    Tool --> Guard[API key and rate checks]
    HTTP --> Guard
    Guard --> Privacy[PII policy]
    Privacy <--> Python[FastAPI / Presidio / MiniLM]
    Privacy --> Search[Runbook retrieval]
    Search <--> Python
    Search <--> DB[(PostgreSQL + pgvector)]
    Privacy --> Route[Router]
    Search --> Route
    Route --> Limits[Concurrency and circuit breakers]
    Limits --> Mocks[Mock A and B]
    Limits --> Ollama[Ollama]
    Limits --> Hosted[Optional OpenAI-compatible provider]
    Limits --> Usage[Request and attempt accounting]
    Usage --> DB
    HTTP --> OTEL[OpenTelemetry Collector]
    Python --> OTEL
    OTEL --> Jaeger
    Prometheus --> HTTP
    Grafana --> Prometheus
    Grafana --> Jaeger
```

MCP search ends after retrieval. The assistant and MCP tool share the index and encoder. The gateway owns routing, policy, storage, telemetry and both public protocols. Python owns the NLP models.

## A failover before the first event

```mermaid
sequenceDiagram
    participant C as Client
    participant G as Gateway
    participant P as Presidio
    participant A as Primary
    participant B as Backup
    participant DB as PostgreSQL
    C->>G: POST chat with mock-reliable alias
    G->>G: Authenticate and apply rate limit
    G->>P: Redact message batch
    P-->>G: Sanitized messages
    G->>A: Attempt 1
    A-->>G: HTTP 503
    G->>G: Update breaker, back off with jitter
    G->>B: Attempt 2
    B-->>G: First valid chunk
    G-->>C: Commit SSE response
    B-->>G: Remaining events, usage and DONE
    G-->>C: Flush events
    G->>DB: Save one request and two attempts
```

## 1. Route logical models to bounded pools

The mock pool is isolated to keep benchmarks deterministic and prevent billed failover. Real inference requires a deliberate mode change for routed aliases. Provider priority follows configuration order. Smooth weighted round robin chooses a primary for balanced traffic. A provider has an active limit and a bounded waiting queue. Excess requests try another eligible provider.

The gateway allows two attempts within a 60-second request deadline, with a 45-second timeout per attempt. The first retry waits 200–300 ms including jitter. Only transport/protocol failures, 429 and 5xx responses qualify for replay. After five transient failures without a successful completion the circuit opens for 30 seconds. One half-open probe can reopen or close it. Client cancellation, an expired request deadline and non-retryable client errors preserve the failure count and release the probe slot. A provider timeout within the request deadline counts as a failure. Generation numbers prevent stale completions from changing a newer circuit.

Local state avoids a distributed coordination service. Replicas have independent weights, budgets, limits and breaker observations. The default key allows 6,000 requests per minute per instance with an initial full token bucket. Its rate is stored on first registration.

## 2. Make the first committed event the replay boundary

SSE validation happens before response headers are sent. The gateway flushes each valid event and honors downstream cancellation. A truncated stream cannot be safely replayed. Once any event has reached a client, an upstream disconnect closes the response without a success marker. Midstream failures are recorded even though the client already saw HTTP 200.

The gateway requests final stream usage for accounting, forwarding a usage-only event to clients that requested it. Time to first token measures from the upstream attempt start to the first nonempty content delta.

## 3. Redact inside the local trust boundary

The internal Python service receives original text over the private container network. It uses English Presidio recognizers and a bundled suffix list, applies request-local typed placeholders and discards the mapping. PostgreSQL stores client key digests. The gateway receives the original keys at startup. Raw prompts, completions and authorization tokens are excluded from application telemetry. If the redactor fails, the gateway blocks inference.

The original Markdown is packaged in the gateway image. Ingestion redacts each runbook before splitting by headings. The tokenizer uses 200-token windows and a 170-token stride. MiniLM emits normalized 384-dimensional embeddings. A digest of the sanitized text and a model version label lets ingestion skip unchanged documents. Update the label in [the indexer](../internal/rag/index.go) when replacing the encoder.

Both search paths use exact cosine distance in pgvector. The [MCP tool](usage.md#search-runbooks-with-mcp) returns up to ten ranked excerpts, with three by default. The assistant searches using the last user message and takes the top three, discarding evidence below 0.35 similarity. If none remain, the assistant abstains before inference. Small-corpus exact search avoids maintaining an approximate index. Reevaluate the threshold and retrieval strategy when the corpus changes.

## 4. Store accounting and vectors in one database

Goose migrations run under a PostgreSQL advisory lock. Each accounting transaction associates an authenticated logical request with zero or more provider attempts. Provider-reported input and output counts, the rate version and costs are stored per attempt. A missing usage event remains unknown. Price per million tokens is applied separately by direction. This estimate excludes discounts, additional billing classes and local compute costs.

A bounded save context survives client cancellation. The gateway logs a failed accounting write and cannot retract already delivered text. Stronger billing guarantees would require durable delivery and reconciliation.

## 5. Keep the demo reproducible

The Python image includes the models and tests inference-user access at build time. The Go image contains statically linked commands, CA certificates, runbooks, evaluation cases and configuration. Compose publishes only loopback ports. In kind, Terraform owns the monitoring release, Helm owns application workloads and the bootstrap script creates a namespace-scoped secret. The headless metrics service lets Prometheus scrape replicas individually.
