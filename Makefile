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
