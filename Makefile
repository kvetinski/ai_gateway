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
.PHONY: eval eval-live
eval-live:
	$(MAKE) eval EVAL_FLAGS=-generate REPORT=live
REPORT ?= eval
eval:
	@mkdir -p reports
	@rc=0; docker compose exec -T gateway /evaluate $(EVAL_FLAGS) > reports/$(REPORT).json || rc=$$?; \
	python3 evals/report.py < reports/$(REPORT).json > reports/$(REPORT).md || exit 1; cat reports/$(REPORT).md; exit $$rc
