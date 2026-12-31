# High API latency

Compare gateway p95 with upstream duration. Open a slow trace and inspect redaction, embedding and provider attempt spans. Check gaps between spans for queueing or retry backoff. Reduce the bottleneck and confirm p95 falls under the same load.
