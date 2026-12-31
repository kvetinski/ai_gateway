.PHONY: bootstrap help up wait-ready status stop restart down clean clean-all
bootstrap: ## Download Go modules and check Docker Compose
	go mod download
	docker compose version

help: ## List available commands
	@awk -F ':.*## ' '/^[a-z-]+:.*## / {printf "  make %-16s %s\n", $$1, $$2}' Makefile

up: ## Build and start the Compose stack
	docker compose build gateway ai
	docker compose up -d --no-build db ollama collector prometheus grafana jaeger
	docker compose up -d --no-build --force-recreate ai mock-a mock-b gateway
	$(MAKE) wait-ready

wait-ready: ## Wait for the gateway to become ready
	python3 tests/e2e/wait_ready.py

status: ## Show Compose containers and local kind pods
	@docker compose --profile load ps --all
	@python3 deployments/lifecycle.py status

stop: ## Stop Compose services and keep containers and data
	docker compose --profile load stop

restart: ## Restart existing Compose services and wait for the gateway
	@gateway=$$(docker compose ps --all --quiet gateway) || exit 1; \
	if [ -z "$$gateway" ]; then echo 'No gateway container found. Run make up first.' >&2; exit 1; fi
	docker compose restart
	$(MAKE) wait-ready

down: ## Remove Compose containers and keep database and model volumes
	docker compose --profile load down

clean: ## Delete Compose containers, database and downloaded models (confirm)
	@python3 deployments/lifecycle.py clean

clean-all: ## Delete kind, Compose data and both local dev images (confirm)
	@python3 deployments/lifecycle.py clean-all

.PHONY: test docs-check
test: ## Run Go race tests and Python tests
	go test -race ./...
	python3 -m unittest discover -s tests/load
	python3 -m unittest discover -s tests/lifecycle

docs-check: ## Check documentation links and Make commands
	python3 tests/docs/check.py

.PHONY: models integration load-test ingest eval eval-live
models: ## Download Qwen into the Ollama volume
	docker compose exec -T ollama ollama pull qwen2.5:1.5b

integration: ## Rerun the Go integration tests
	go test -count=1 ./tests/integration/...

load-test: ## Run a short k6 load test
	K6_GATEWAY_KEY="$${GATEWAY_KEYS%%,*}" docker compose run --rm -T k6 run /scripts/chat.js

ingest: ## Index the bundled runbooks
	docker compose exec -T gateway /ingest

eval-live: ## Evaluate retrieval and local generation
	$(MAKE) eval EVAL_FLAGS=-generate REPORT=live

REPORT ?= eval
eval: ## Run deterministic evaluations
	@mkdir -p reports
	@rc=0; docker compose exec -T gateway /evaluate $(EVAL_FLAGS) > reports/$(REPORT).json || rc=$$?; \
	python3 evals/report.py < reports/$(REPORT).json > reports/$(REPORT).md || exit 1; cat reports/$(REPORT).md; exit $$rc

KUBEFILE := $(CURDIR)/reports/kubeconfig
KIND_IMAGE ?= kindest/node@sha256:51a1434a5397193442f0be2a297b488b6c919ce8a3931be0ce822606ea5ca245
.PHONY: kind-up kind-down images
images: ## Prepare images for kind
	docker compose build gateway ai
	docker pull pgvector/pgvector:pg16

kind-up: ## Create the ai-gateway cluster and load images
	mkdir -p reports
	kind create cluster --name ai-gateway --image $(KIND_IMAGE) --kubeconfig "$(KUBEFILE)" --wait 2m
	KUBECONFIG="$(KUBEFILE)" kind load docker-image --name ai-gateway pgvector/pgvector:pg16 aig-ai:dev aig-gateway:dev

.PHONY: infra-up infra-down deploy
infra-up: ## Install monitoring on kind with Terraform
	terraform -chdir=deployments/terraform init
	terraform -chdir=deployments/terraform apply -auto-approve

deploy: ## Deploy the application and index runbooks on kind
	bash deployments/cluster.sh

infra-down: ## Destroy Terraform monitoring and keep the cluster (confirm)
	@python3 deployments/lifecycle.py infra-down

kind-down: ## Destroy monitoring and delete the ai-gateway cluster (confirm)
	@python3 deployments/lifecycle.py kind-down

.PHONY: benchmark profile
benchmark: ## Benchmark several k6 concurrency levels
	GATEWAY_KEYS="$${GATEWAY_KEYS:-demo-key}" bash tests/load/bench.sh

profile: ## Record a CPU profile of the proxy benchmark
	mkdir -p reports
	go test -run '^$$' -bench BenchmarkProxy -benchtime 5s -benchmem -cpuprofile reports/cpu.prof -o reports/proxy.test ./tests/integration
	go tool pprof -top -nodecount=15 reports/proxy.test reports/cpu.prof > reports/profile.txt

.PHONY: demo-failover record
demo-failover: ## Inject an outage and verify failover
	python3 tests/load/failover.py

record: ## Record the failover demo
	python3 tests/load/failover.py --record

.PHONY: smoke-test kind-test
smoke-test: ## Check the running gateway
	python3 tests/e2e/smoke.py

kind-test: ## Test a rolling restart in kind
	bash tests/e2e/kind.sh
