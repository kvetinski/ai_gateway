.PHONY: bootstrap up wait-ready down test docs-check
bootstrap:
	go mod download
	docker compose version
up:
	docker compose build gateway ai
	docker compose up -d --no-build db ollama collector prometheus grafana jaeger
	docker compose up -d --no-build --force-recreate ai mock-a mock-b gateway
	$(MAKE) wait-ready
wait-ready:
	python3 tests/e2e/wait_ready.py
down:
	docker compose down
test:
	go test -race ./...
	python3 -m unittest discover -s tests/load
docs-check:
	python3 tests/docs/check.py
.PHONY: models
models:
	docker compose exec -T ollama ollama pull qwen2.5:1.5b
.PHONY: integration
integration:
	go test -count=1 ./tests/integration/...
.PHONY: load-test
load-test:
	K6_GATEWAY_KEY="$${GATEWAY_KEYS%%,*}" docker compose run --rm -T k6 run /scripts/chat.js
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
KUBEFILE := $(CURDIR)/reports/kubeconfig
KIND_IMAGE ?= kindest/node@sha256:51a1434a5397193442f0be2a297b488b6c919ce8a3931be0ce822606ea5ca245
.PHONY: kind-up images
images:
	docker compose build gateway ai
	docker pull pgvector/pgvector:pg16
kind-up:
	mkdir -p reports
	kind create cluster --name ai-gateway --image $(KIND_IMAGE) --kubeconfig $(KUBEFILE) --wait 2m
	KUBECONFIG=$(KUBEFILE) kind load docker-image --name ai-gateway pgvector/pgvector:pg16 aig-ai:dev aig-gateway:dev
.PHONY: infra-up deploy
infra-up:
	terraform -chdir=deployments/terraform init
	terraform -chdir=deployments/terraform apply -auto-approve
deploy:
	bash deployments/cluster.sh
.PHONY: benchmark profile
benchmark:
	GATEWAY_KEYS="$${GATEWAY_KEYS:-demo-key}" bash tests/load/bench.sh
profile:
	mkdir -p reports
	go test -run '^$$' -bench BenchmarkProxy -benchtime 5s -benchmem -cpuprofile reports/cpu.prof -o reports/proxy.test ./tests/integration
	go tool pprof -top -nodecount=15 reports/proxy.test reports/cpu.prof > reports/profile.txt
.PHONY: demo-failover record
demo-failover:
	python3 tests/load/failover.py
record:
	python3 tests/load/failover.py --record
.PHONY: smoke-test kind-test
smoke-test:
	python3 tests/e2e/smoke.py
kind-test:
	bash tests/e2e/kind.sh
