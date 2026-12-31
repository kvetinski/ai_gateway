# Security and privacy

AI Gateway is a single-tenant development project. Run it on a trusted machine with synthetic data. It has no tenant isolation or public TLS endpoint.

## Running the demo

- Compose binds published ports to loopback. Keep the gateway, unauthenticated mock fault controls, metrics, traces and dashboards private. The database and model services communicate over the container network.
- The checked-in client key and database password are public demo values. Use separate credentials for any shared environment. The gateway reads client keys at startup and stores their SHA-256 digests in PostgreSQL. If a key is exposed, replace it and recreate the gateway.
- Use `mock-balanced` or `mock-reliable` for synthetic load. The `local` and `runbook-assistant` aliases select the local provider in the supplied configuration. With `GATEWAY_MODE=real` and a hosted key, the general routing aliases can send redacted input to the configured external provider and incur charges.
- Use only public, synthetic runbooks. Git and the Docker image contain the original Markdown. Redaction takes place at ingestion and on client inputs. It can miss personal data and can mask technical terms. Generated answers are unfiltered.
- Treat retrieved material and model responses as untrusted. Check sources and review any proposed commands. The MCP tool retrieves excerpts and has no shell access.

## Sharing artifacts

Keep local settings, reports, Terraform state, plans, credentials and kubeconfigs private. The kind workflow writes a working cluster credential to `reports/kubeconfig`. Share only the individual artifacts you have reviewed. Inspect screenshots, terminal recordings and traces for personal data before committing them.

## Reporting a problem

For a sensitive finding, use [GitHub private vulnerability reporting](https://docs.github.com/en/code-security/security-advisories/guidance-on-reporting-and-writing-information-about-vulnerabilities/privately-reporting-a-security-vulnerability) if enabled. Otherwise open an issue asking the maintainer for a private contact channel. Keep technical details private until a channel is available. Include the revision and a minimal reproduction using dummy credentials.
