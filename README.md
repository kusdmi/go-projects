# go_projects

Учебный репозиторий с сервисами на Go:

- **gateway** — HTTP-шлюз, принимает запросы от клиентов, проверяет формат данных и вызывает Ledger по gRPC.
- **ledger** — отдельный процесс, gRPC-сервер с бизнес-логикой: хранит данные в PostgreSQL, кэширует отчёты в Redis.
- **api** — общий модуль с protobuf-описанием сервиса Ledger и сгенерированным Go-кодом, его импортируют gateway и ledger.

У каждого модуля собственный `go.mod`, локально они связаны через `go.work`, а в `go.mod` сервисов есть `replace ../api`.

```
api/
  proto/ledger/v1/ledger.proto   описание gRPC-сервиса Ledger
  gen/ledger/v1/                 сгенерированный код (make proto), коммитится
gateway/
  cmd/main.go
  internal/handler/              HTTP-хендлеры и проверка входных данных
  internal/middleware/           логирование запросов, recover
  internal/httperr/              единый формат ошибок, gRPC-код -> HTTP-статус
  internal/client/               обёртка над gRPC-клиентом Ledger
  internal/config/
ledger/
  cmd/main.go                    gRPC-сервер
  migrations/                    SQL-миграции Goose, встроены в бинарник через embed
  internal/domain/               сущности и валидация
  internal/usecase/              бизнес-логика, интерфейсы репозиториев и кеша
  internal/repository/postgres/
  internal/cache/                Redis
  internal/transport/grpc/       gRPC-хендлеры, доменная ошибка -> gRPC-код
  internal/config/               настройки из переменных окружения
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

Поднимаются `postgres`, `redis`, `ledger` и `gateway`. Наружу публикуется порт gateway (`8080`, меняется через `GATEWAY_PORT`)
и postgres — только на `127.0.0.1:5433`, для интеграционных тестов и отладки. Данные postgres лежат в volume `pgdata`
и переживают перезапуск. Redis и ledger наружу не публикуются, gateway ходит в ledger по gRPC внутри сети compose
(`ledger:9090`). Остановить: `docker compose down` (или `make down`).

## 2. Запуск инфраструктуры без compose

Можно поднять только PostgreSQL и Redis через Docker, а Ledger и Gateway запускать локально, каждый в своём терминале:

```bash
docker run -d --name cashcraft-postgres \
  -e POSTGRES_PASSWORD=postgres \
  -e POSTGRES_DB=cashapp \
  -p 5433:5432 postgres:15

docker run -d --name cashcraft-redis \
  -p 6379:6379 redis:7-alpine

# терминал 1: Ledger, gRPC на localhost:9090
POSTGRES_DSN='postgres://postgres:postgres@localhost:5433/cashapp?sslmode=disable' \
LEDGER_GRPC_ADDR=localhost:9090 go run ./ledger/cmd

# терминал 2: Gateway, HTTP на :8080
LEDGER_GRPC_ADDR=localhost:9090 go run ./gateway/cmd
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

# список трат, новые сверху
curl http://localhost:8080/api/transactions

# список с фильтрами: все параметры необязательны, from и to входят в период,
# категория нормализуется так же, как при создании (Food = food)
curl 'http://localhost:8080/api/transactions?from=2025-09-01&to=2025-09-30&category=Food'
curl 'http://localhost:8080/api/transactions?category=taxi'

# сводка по категориям за период, кешируется в Redis
curl 'http://localhost:8080/api/reports/summary?from=2025-09-01&to=2025-09-30'

# выгрузка трат за период в CSV
curl -o transactions.csv 'http://localhost:8080/api/transactions/export.csv?from=2025-09-01&to=2025-09-30'
```

### Бюджет

Бюджет — месячный лимит на категорию. При добавлении траты Ledger считает траты по этой категории
за календарный месяц даты траты (для `2025-09-10` — с 1 по 30 сентября). Если вместе с новой тратой сумма
больше лимита, ответ 409 `conflict`, трата не сохраняется. Ровно до лимита — можно. Если бюджета на категорию нет,
трата сохраняется без проверки.

Проверка и запись идут в одной транзакции БД: строка бюджета блокируется `SELECT ... FOR UPDATE`,
поэтому два одновременных запроса не могут вместе превысить лимит — второй дождётся первого и увидит его трату.
Это проверяет тест `TestAddConcurrentRequestsRespectLimit` (нужен `TEST_POSTGRES_DSN`).

### Отчёт

`from` и `to` обязательны, `from` не может быть позже `to`, обе даты входят в период. В отчёт попадают категории
с тратами за период и категории с бюджетом, даже если трат не было. Для категорий с бюджетом есть `limit`
и `percent` — процент использования лимита, округлённый до сотых.

Бюджет месячный, поэтому `limit` в отчёте — это месячный лимит, умноженный на число календарных месяцев,
которые затрагивает период (`months`). Месяц считается целиком, даже если период захватывает его частично:
`2025-01-20..2025-02-10` — два месяца, лимит 1000.00 превращается в 2000.00, и `percent` считается от 2000.00.

```json
{
  "from": "2025-09-01",
  "to": "2025-09-30",
  "months": 1,
  "categories": [
    {"category": "cinema", "spent": 0.00, "limit": 2000.00, "percent": 0.00},
    {"category": "food", "spent": 450.50, "limit": 1000.00, "percent": 45.05},
    {"category": "taxi", "spent": 300.00}
  ],
  "total": 750.50
}
```

### Экспорт CSV

`GET /api/transactions/export.csv?from=&to=` (обе даты обязательны) отдаёт файл `text/csv`
с заголовком `date,amount,category,description`, траты идут по возрастанию даты:

```
date,amount,category,description
2025-09-10,450.50,food,lunch
2025-09-12,300.00,taxi,
```

Файл формирует Ledger и передаёт его Gateway одним gRPC-ответом.

### Формат ошибок

Любой ответ с кодом не 2xx имеет одинаковый вид:

```json
{"error": {"code": "validation_error", "message": "amount must be positive"}}
```

Gateway сам проверяет формат запроса (JSON, сумма, дата) и отвечает 400. Остальные ошибки приходят от Ledger
gRPC-кодом и переводятся в HTTP-статус:

| gRPC-код | HTTP | `code` | Когда |
|---|---|---|---|
| `InvalidArgument` | 400 | `validation_error` | данные не прошли проверку в Ledger |
| `Unauthenticated` | 401 | `unauthorized` | пока не используется, появится вместе с JWT |
| `NotFound` | 404 | `not_found` | пока не используется |
| `AlreadyExists` | 409 | `already_exists` | пока не используется |
| `FailedPrecondition` | 409 | `conflict` | транзакция превышает бюджет категории |
| `Unavailable` | 503 | `unavailable` | Ledger не запущен или недоступен |
| `DeadlineExceeded` | 504 | `timeout` | Ledger не ответил вовремя |
| остальные | 500 | `internal_error` | |

Для 5xx клиент получает общее сообщение, а подробности (текст ошибки, адрес сервиса) пишутся только в лог Gateway.

Неизвестный путь — 404 `not_found`, неподходящий метод на существующем пути (например `DELETE /api/budgets`) —
405 `method_not_allowed` с заголовком `Allow`, в котором перечислены разрешённые методы.

## 4. Переменные окружения

| Переменная | По умолчанию | Назначение |
|---|---|---|
| `POSTGRES_DSN` | — (обязательна) | подключение Ledger к PostgreSQL |
| `REDIS_ADDR` | `localhost:6379` | адрес Redis |
| `REDIS_DB` | `0` | номер базы Redis |
| `REDIS_PASSWORD` | пусто | пароль Redis |
| `REPORT_CACHE_TTL` | `30s` | TTL кеша отчёта |
| `HTTP_ADDR` | `:8080` | адрес HTTP-сервера Gateway |
| `LEDGER_GRPC_ADDR` | `:9090` в Ledger, `localhost:9090` в Gateway | адрес, который слушает Ledger и к которому подключается Gateway |
| `LEDGER_TIMEOUT` | `5s` | сколько Gateway ждёт ответа Ledger; если соединения так и нет — 503, если Ledger на связи, но не ответил — 504 |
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
Сгенерированный код из `api/gen` в покрытие не входит.

## 6. gRPC и protobuf

Описание сервиса лежит в `api/proto/ledger/v1/ledger.proto`. После изменения proto-файла код генерируется заново:

```bash
make proto
```

`buf` и плагины `protoc-gen-go`, `protoc-gen-go-grpc` запускаются через `go run` с зафиксированными версиями,
ставить их в систему не нужно. Сгенерированный код в `api/gen` коммитится вместе с proto-файлом.
