MODULES := ./gateway/... ./ledger/...

# TEST_POSTGRES_DSN для test-integration берём из .env, если он есть.
-include .env

.PHONY: build vet fmt test test-integration up down logs

build:
	go build $(MODULES)

vet:
	go vet $(MODULES)

fmt:
	@out=$$(gofmt -l gateway ledger); if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi

test:
	go test -race -count=1 -coverprofile=cover.out $(MODULES)
	go tool cover -func=cover.out | tail -n 1

test-integration:
	@test -n "$(TEST_POSTGRES_DSN)" || { echo "TEST_POSTGRES_DSN is not set, see .env.example"; exit 1; }
	@echo "go test -race -count=1 -coverprofile=cover.out $(MODULES) (TEST_POSTGRES_DSN is set)"
	@TEST_POSTGRES_DSN='$(TEST_POSTGRES_DSN)' go test -race -count=1 -coverprofile=cover.out $(MODULES)
	go tool cover -func=cover.out | tail -n 1

up:
	docker compose up -d --build

down:
	docker compose down

logs:
	docker compose logs -f
