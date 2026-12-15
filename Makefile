MODULES := ./api/... ./auth/... ./gateway/... ./ledger/...
# В api только сгенерированный код без тестов, в покрытие его не включаем.
TEST_MODULES := ./auth/... ./gateway/... ./ledger/...
BUF := go run github.com/bufbuild/buf/cmd/buf@v1.76.0

# TEST_POSTGRES_DSN для test-integration берём из .env, если он есть.
-include .env

.PHONY: build vet fmt proto test test-integration up down logs

build:
	go build $(MODULES)

vet:
	go vet $(MODULES)

fmt:
	@out=$$(gofmt -l api auth gateway ledger); if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi

# Генерирует Go-код из api/proto в api/gen. Сгенерированный код коммитится.
proto:
	cd api && $(BUF) lint && $(BUF) generate

# -short пропускает тесты с Redis в контейнерах (Testcontainers), они идут в test-integration.
test:
	go test -race -count=1 -short -coverprofile=cover.out $(TEST_MODULES)
	go tool cover -func=cover.out | tail -n 1

test-integration:
	@test -n "$(TEST_POSTGRES_DSN)" || { echo "TEST_POSTGRES_DSN is not set, see .env.example"; exit 1; }
	@echo "go test -race -count=1 -coverprofile=cover.out $(TEST_MODULES) (TEST_POSTGRES_DSN is set)"
	@TEST_POSTGRES_DSN='$(TEST_POSTGRES_DSN)' go test -race -count=1 -coverprofile=cover.out $(TEST_MODULES)
	go tool cover -func=cover.out | tail -n 1

up:
	docker compose up -d --build

down:
	docker compose down

logs:
	docker compose logs -f
