# Third-party components

The [MIT license](LICENSE) covers the original code and documentation in this repository. Dependencies, pretrained models, container images and third-party interfaces shown in the demo retain their respective licenses. This repository contains sample data, configuration and recordings. Model weights are downloaded separately.

## Models

| Component | Used for | Downloaded by | Upstream license |
|---|---|---|---|
| [spaCy en_core_web_sm](https://huggingface.co/spacy/en_core_web_sm) | English entity recognition | AI service build | MIT |
| [all-MiniLM-L6-v2](https://huggingface.co/sentence-transformers/all-MiniLM-L6-v2) | 384-dimensional embeddings | AI service build | Apache-2.0 |
| [Qwen2.5 1.5B](https://ollama.com/library/qwen2.5:1.5b) | Optional local generation | `make models` | Apache-2.0 |

The [AI Dockerfile](services/ai-processing/Dockerfile) pins the embedding model revision. The [Python requirements](services/ai-processing/requirements.txt) specify the spaCy wheel. The [provider configuration](configs/gateway.yaml) selects the Ollama model.

## Software and demo material

- [Go modules](go.mod) and [Python dependencies](services/ai-processing/requirements.txt) list the application libraries.
- [Compose](compose.yaml), the [application chart](deployments/helm/gateway) and the [monitoring chart](deployments/helm/monitoring) describe the runtime services. [Terraform](deployments/terraform/main.tf) manages the monitoring release.
- The monitoring screenshots show [Grafana](https://github.com/grafana/grafana) and [Jaeger](https://github.com/jaegertracing/jaeger) displaying local demo traffic. The walkthrough includes output from [k6](https://github.com/grafana/k6) and Qwen.

This list describes the source project. If distributing built images or binaries, check the licenses and notices of the components included in those artifacts.
