.PHONY: bootstrap up down test
bootstrap:
	go mod download
	docker compose version
up:
	docker compose up -d --build
down:
	docker compose down
test:
	go test -race ./...
.PHONY: models
models:
	docker compose exec -T ollama ollama pull qwen2.5:1.5b
.PHONY: integration
integration:
	go test -count=1 ./tests/integration/...
.PHONY: load-test
load-test:
	docker compose run --rm -T k6 run /scripts/chat.js
.PHONY: ingest
ingest:
	docker compose exec -T gateway /ingest
