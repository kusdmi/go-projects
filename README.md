# go_projects

Учебный репозиторий с двумя сервисами на Go:

- **gateway** — HTTP-шлюз, принимает запросы от клиентов.
- **ledger** — бизнес-логика: хранит данные в PostgreSQL, кэширует отчёты в Redis.

У каждого сервиса собственный Go-модуль (`go.mod`). Связь между ними настроена через `go.work` и локальный `replace` в `gateway/go.mod`.
Пока Ledger подключается к Gateway как библиотека (пакет `example.com/finance/ledger`), внутри он разбит на слои:

```
ledger/
  migrations/               SQL-миграции Goose, встроены в бинарник через embed
  internal/domain/          сущности и валидация
  internal/usecase/         бизнес-логика, интерфейсы репозиториев и кеша
  internal/repository/postgres/
  internal/cache/           Redis
  internal/config/          настройки из переменных окружения
```

---

## Требования

- Go 1.27+
- Docker с Docker Compose v2
- Для `make test` (флаг `-race`) нужен cgo, то есть установленный `gcc`

Утилита Goose отдельно больше не нужна: миграции применяются автоматически при старте сервиса.

---

## 1. Запуск через Docker Compose

```bash
cp .env.example .env      # замените change-me своими значениями
docker compose up -d --build   # или make up
curl http://localhost:8080/ping
# {"status":"ok"}
```

Поднимаются `postgres`, `redis` и `gateway`. Наружу публикуется порт gateway (`8080`, меняется через `GATEWAY_PORT`)
и postgres — только на `127.0.0.1:5433`, для интеграционных тестов и отладки. Данные postgres лежат в volume `pgdata`
и переживают перезапуск. Остановить: `docker compose down` (или `make down`).

## 2. Запуск инфраструктуры без compose

Можно поднять только PostgreSQL и Redis через Docker и запускать Gateway локально (`go run ./gateway/cmd`):

```bash
docker run -d --name cashcraft-postgres \
  -e POSTGRES_PASSWORD=postgres \
  -e POSTGRES_DB=cashapp \
  -p 5433:5432 postgres:15

docker run -d --name cashcraft-redis \
  -p 6379:6379 redis:7-alpine

POSTGRES_DSN='postgres://postgres:postgres@localhost:5433/cashapp?sslmode=disable' go run ./gateway/cmd
```

Порт `5433` совпадает с портом postgres из compose, поэтому одновременно их не запускайте.

## 3. Примеры запросов

Суммы передаются числом с не более чем двумя знаками после точки (`1250.50`), внутри хранятся в копейках.
Категория приводится к нижнему регистру без пробелов по краям (`" Food "` и `"food"` — одна категория).
Дата — `YYYY-MM-DD`. Авторизации пока нет, все запросы выполняются от пользователя с `user_id = 1`.

```bash
# создать или обновить бюджет категории
curl -X POST http://localhost:8080/api/budgets \
  -d '{"category":"food","limit":5000}'

# список бюджетов
curl http://localhost:8080/api/budgets

# добавить трату (409, если превышен бюджет категории)
curl -X POST http://localhost:8080/api/transactions \
  -d '{"amount":450,"category":"food","description":"lunch","date":"2025-09-10"}'

# список трат
curl http://localhost:8080/api/transactions

# сводка по категориям за период, кешируется в Redis
curl 'http://localhost:8080/api/reports/summary?from=2025-09-01&to=2025-09-30'
```

## 4. Переменные окружения

| Переменная | По умолчанию | Назначение |
|---|---|---|
| `POSTGRES_DSN` | — (обязательна) | подключение к PostgreSQL |
| `REDIS_ADDR` | `localhost:6379` | адрес Redis |
| `REDIS_DB` | `0` | номер базы Redis |
| `REDIS_PASSWORD` | пусто | пароль Redis |
| `REPORT_CACHE_TTL` | `30s` | TTL кеша отчёта |
| `HTTP_ADDR` | `:8080` | адрес HTTP-сервера Gateway |
| `LOG_LEVEL` | `info` | уровень логов (`debug`, `info`, `warn`, `error`) |
| `TEST_POSTGRES_DSN` | — | база для интеграционных тестов |

Для compose дополнительно используются `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB`, `POSTGRES_TEST_DB` и `GATEWAY_PORT`,
все они есть в `.env.example`.

## 5. Тесты

```bash
make test               # unit-тесты всех модулей с -race, общий cover.out
make test-integration   # то же + тесты репозиториев на postgres из compose
```

Интеграционные тесты берут базу только из `TEST_POSTGRES_DSN` и пропускаются, если переменная не задана.
Они очищают таблицы, поэтому работают с отдельной базой `cashapp_test` в том же postgres из compose
(`localhost:5433`). Её создаёт скрипт `scripts/postgres/create-test-db.sh` при первом запуске postgres
(на пустом volume; если volume уже был, пересоздайте его: `docker compose down -v`).
Имя базы обязано заканчиваться на `_test`, иначе тесты завершатся ошибкой, не трогая данные.
`make test-integration` читает `TEST_POSTGRES_DSN` из `.env`.

Покрытие по функциям: `go tool cover -func=cover.out`, в браузере: `go tool cover -html=cover.out`.
