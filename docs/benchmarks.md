# Gateway measurements

The local test machine had an AMD Ryzen 7 5800H, 16 logical CPUs, 15 GiB RAM and Linux amd64. Compose ran on the same host as k6 and a separate kind cluster. These short runs measure one development machine.

## Proxy benchmark

`make profile` alternates text and streaming requests using the Go HTTP test recorder, two loopback HTTP fixtures for redaction and inference, API key validation and routing. It excludes PostgreSQL, real NLP processing, distributed trace export and network transport between a client and the gateway.

| Samples | Requests/s | p95 | Allocations/request |
|---:|---:|---:|---:|
| 27,607 | 4,667 | 0.279 ms | 373 |

The CPU profile attributed 29.84% of samples directly to Linux syscalls and 10.10% to futex waits. Inspect `reports/profile.txt` to compare a new run.

## Full Compose request path

Run `make benchmark` with the default mock pool. Each k6 run uses a fixed number of concurrent clients for 15 seconds, alternating streaming and ordinary completions without think time. This includes Presidio, tracing and database accounting. The providers return a constant response without GPU work.

| Clients | Completed | Requests/s | Median | p95 | Failures |
|---:|---:|---:|---:|---:|---:|
| 10 | 2,785 | 185.17 | 50.07 ms | 70.00 ms | 0 |
| 50 | 2,543 | 167.09 | 281.78 ms | 443.68 ms | 0 |
| 100 | 2,769 | 178.83 | 535.25 ms | 723.39 ms | 0 |

Throughput flattened as concurrency rose. The current AI service serializes access to its NLP engine. Compare a second AI replica against these numbers before increasing upstream concurrency. The 50 ms target applies only to the isolated proxy. Real inference depends on model, hardware, context length and output length.

Use `make demo-failover` to evaluate behavior under a temporary primary outage. The script waits for a successful k6 chat, injects a 503 and requires a two-attempt trace and primary recovery. The run fails if completion drops below 99% overall or in any of the three measured phases. Each phase must contain traffic.

`reports/outage.json` contains counts, completion rates and nearest-rank p95 chat latency. The runner and k6 use the local Docker host's clock. The first phase ends before the fault command. The second counts requests that start after the mock acknowledges the fault and finish before the runner asks it to clear the fault. The third begins after a successful primary probe and a closed circuit. Requests crossing these boundaries or running during cooldown count toward a separate transition group and the overall result. Setup requests and manual probes are excluded.

## Recorded outage

The [walkthrough](demo/walkthrough.mp4) used four paced k6 clients over 130 seconds, with a temporary 503 on mock A. It recorded 3,223 completed requests, 0 failures and 14.08 ms p95 across the entire run. This is a recovery exercise at lower load than the throughput sweep. The [Jaeger trace](demo/recorded-trace.json) shows a 270.74 ms client request including retry backoff. Direct provider calls took 0.24 ms and 0.43 ms in that trace.
