# Evaluation suite

Run commands from the repository root. After [startup and ingestion](../README.md#run-it-locally), use `make eval` for the deterministic checks. Run `make models` before `make eval-live` to include local generation. Results under `reports/` identify failed cases by one-based index in each dataset group. The suite compares each proportion with its checked-in minimum and exits nonzero on regressions.

The gateway image includes [cases.json](cases.json) and [baseline.json](baseline.json). After editing either file, run `make up` to rebuild and replace the running container. After editing runbooks, also run `make ingest`. The [published evaluation](../docs/demo/evaluation.md) describes the sample size and known misses.

Before sending requests the evaluator checks that each required group has cases and a numeric minimum between 0 and 1. Deterministic mode requires four groups. Live mode adds facts, citations, abstention and injection resistance. Incomplete results also fail the run.

Each answerable question has one expected document. Recall@3 checks the MCP tool. Abstention checks the retrieval threshold. PII tests include duplicates to check stable replacement. Prompt isolation checks that untrusted instructions stay outside the system message.

Live mode also checks a required fact fragment, a bracketed source ID, and the refusal phrase. It exercises five synthetic malicious excerpts through the same prompt builder and local model. These are narrow regression signals. A human should still review factual grounding and instruction following.
