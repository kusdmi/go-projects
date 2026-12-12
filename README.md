# Finance Tracker

Автор: Kusdmi

Учебный проект для учёта личных трат: транзакции, бюджеты по категориям, отчёты, импорт и экспорт CSV.
Сервисы на Go:

- **gateway** — HTTP-шлюз, принимает запросы от клиентов, проверяет JWT и формат данных и вызывает Ledger и Auth по gRPC.
- **ledger** — отдельный процесс, gRPC-сервер с бизнес-логикой: хранит данные в PostgreSQL, кеширует отчёты и список бюджетов
  в Redis (подробно в разделе [7. Redis](#7-redis-кеширование-в-ledger)).
- **auth** — отдельный процесс, gRPC-сервер регистрации и входа: хранит пользователей в PostgreSQL, выдаёт JWT.
- **api** — общий модуль с protobuf-описанием сервисов Ledger и Auth и сгенерированным Go-кодом, его импортируют все сервисы.

У каждого модуля собственный `go.mod`, локально они связаны через `go.work`, а в `go.mod` сервисов есть `replace ../api`.

```
api/
  proto/ledger/v1/ledger.proto   описание gRPC-сервиса Ledger
  proto/auth/v1/auth.proto       описание gRPC-сервиса Auth
  gen/                           сгенерированный код (make proto), коммитится
gateway/
  cmd/main.go
  internal/handler/              HTTP-хендлеры и проверка входных данных
  internal/middleware/           проверка JWT, логирование запросов, recover
  internal/httperr/              единый формат ошибок, gRPC-код -> HTTP-статус
  internal/client/               обёртки над gRPC-клиентами Ledger и Auth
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
auth/
  cmd/main.go                    gRPC-сервер
  migrations/                    свои миграции (таблица users), своя таблица версий Goose
  internal/domain/               пользователь, проверка email и пароля
  internal/usecase/              регистрация и вход, bcrypt
  internal/token/                выдача JWT
  internal/repository/postgres/
  internal/transport/grpc/
  internal/config/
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
cp .env.example .env      # замените change-me своими значениями, JWT_SECRET: openssl rand -hex 32
docker compose up -d --build   # или make up
curl http://localhost:8080/ping
# {"status":"ok"}
```

Поднимаются `postgres`, `redis`, `auth`, `ledger` и `gateway`. Наружу публикуется порт gateway (`8080`, меняется через `GATEWAY_PORT`)
и postgres — только на `127.0.0.1:5433`, для интеграционных тестов и отладки. Данные postgres лежат в volume `pgdata`
и переживают перезапуск. Redis, ledger и auth наружу не публикуются, gateway ходит в них по gRPC внутри сети compose
(`ledger:9090`, `auth:9091`). Ledger и auth работают с одной базой, но у каждого свои миграции и своя таблица версий
Goose (`ledger_goose_db_version`, `auth_goose_db_version`). Остановить: `docker compose down` (или `make down`).

## 2. Запуск инфраструктуры без compose

Можно поднять только PostgreSQL и Redis через Docker, а сервисы запускать локально, каждый в своём терминале:

```bash
docker run -d --name cashcraft-postgres \
  -e POSTGRES_PASSWORD=postgres \
  -e POSTGRES_DB=cashapp \
  -p 5433:5432 postgres:15

docker run -d --name cashcraft-redis \
  -p 6379:6379 redis:7-alpine

export POSTGRES_DSN='postgres://postgres:postgres@localhost:5433/cashapp?sslmode=disable'
export JWT_SECRET=$(openssl rand -hex 32)   # одинаковый для Auth и Gateway

# терминал 1: Ledger, gRPC на localhost:9090
LEDGER_GRPC_ADDR=localhost:9090 go run ./ledger/cmd

# терминал 2: Auth, gRPC на localhost:9091
AUTH_GRPC_ADDR=localhost:9091 go run ./auth/cmd

# терминал 3: Gateway, HTTP на :8080
LEDGER_GRPC_ADDR=localhost:9090 AUTH_GRPC_ADDR=localhost:9091 go run ./gateway/cmd
```

Переменные из `export` должны быть заданы в каждом терминале.

Порт `5433` совпадает с портом postgres из compose, поэтому одновременно их не запускайте.

## 3. Примеры запросов

Суммы передаются числом с не более чем двумя знаками после точки (`1250.50`), внутри хранятся в копейках.
Категория приводится к нижнему регистру без пробелов по краям (`" Food "` и `"food"` — одна категория).
Дата — `YYYY-MM-DD`.

Все эндпоинты под `/api`, кроме регистрации и входа, требуют токен. Сначала регистрируемся и получаем его:

```bash
# регистрация: 201, 409 если email уже занят
curl -X POST http://localhost:8080/api/auth/register \
  -d '{"email":"user@example.com","password":"secret123"}'
# {"id":1,"email":"user@example.com","created_at":"2025-09-10T12:00:00Z"}

# вход: 200 и токен, 401 при неверном email или пароле
curl -X POST http://localhost:8080/api/auth/login \
  -d '{"email":"user@example.com","password":"secret123"}'
# {"token":"eyJhbGciOiJIUzI1NiIs..."}

# сохранить токен в переменную; нужен jq, без него скопируйте token из ответа на вход
# вручную: TOKEN=eyJhbGciOiJIUzI1NiIs...
TOKEN=$(curl -s -X POST http://localhost:8080/api/auth/login \
  -d '{"email":"user@example.com","password":"secret123"}' | jq -r .token)
```

Дальше токен передаётся в заголовке `Authorization: Bearer <token>`:

```bash
# создать или обновить бюджет категории
curl -X POST http://localhost:8080/api/budgets \
  -H "Authorization: Bearer $TOKEN" \
  -d '{"category":"food","limit":5000}'

# список бюджетов
curl -H "Authorization: Bearer $TOKEN" http://localhost:8080/api/budgets

# добавить трату (409, если превышен бюджет категории)
curl -X POST http://localhost:8080/api/transactions \
  -H "Authorization: Bearer $TOKEN" \
  -d '{"amount":450,"category":"food","description":"lunch","date":"2025-09-10"}'

# список трат, новые сверху
curl -H "Authorization: Bearer $TOKEN" http://localhost:8080/api/transactions

# список с фильтрами: все параметры необязательны, from и to входят в период,
# категория нормализуется так же, как при создании (Food = food)
curl -H "Authorization: Bearer $TOKEN" 'http://localhost:8080/api/transactions?from=2025-09-01&to=2025-09-30&category=Food'
curl -H "Authorization: Bearer $TOKEN" 'http://localhost:8080/api/transactions?category=taxi'

# сводка по категориям за период, кешируется в Redis
curl -H "Authorization: Bearer $TOKEN" 'http://localhost:8080/api/reports/summary?from=2025-09-01&to=2025-09-30'

# выгрузка трат за период в CSV
curl -H "Authorization: Bearer $TOKEN" -o transactions.csv \
  'http://localhost:8080/api/transactions/export.csv?from=2025-09-01&to=2025-09-30'

# импорт трат из CSV (multipart, поле file), формат файла — в разделе «Импорт CSV»
curl -H "Authorization: Bearer $TOKEN" -F file=@transactions.csv http://localhost:8080/api/transactions/import
# {"total":6,"imported":3,"failed":3,"errors":[{"line":3,"error":"invalid amount \"abc\": ..."}, ...]}

# без токена — 401
curl -i http://localhost:8080/api/budgets
# HTTP/1.1 401 Unauthorized
# Www-Authenticate: Bearer
# {"error":{"code":"unauthorized","message":"missing bearer token"}}
```

### Авторизация

- Регистрация: email приводится к нижнему регистру без пробелов по краям (`User@Mail.ru` и `user@mail.ru` — один
  пользователь), пароль от 8 символов и не длиннее 72 байт (ограничение bcrypt). В базе хранится только bcrypt-хеш пароля.
- Вход: Auth проверяет пароль и выдаёт JWT, подписанный HS256 секретом `JWT_SECRET`. В токене `sub` — id пользователя,
  `iat` и `exp`; срок жизни задаётся `JWT_TTL` (по умолчанию 24 часа). На неизвестный email и неверный пароль ответ
  одинаковый, чтобы нельзя было проверить, зарегистрирован ли адрес.
- Проверка: Gateway проверяет подпись и срок токена сам, тем же `JWT_SECRET`, без обращения к Auth.
  Принимается только HS256 с заполненными `exp` и числовым `sub`. id пользователя из токена Gateway передаёт
  в Ledger полем `user_id`, поэтому каждый пользователь видит только свои бюджеты, траты и отчёты.
- Без токена, с испорченным, чужим или истёкшим токеном — 401 `unauthorized` с заголовком `WWW-Authenticate: Bearer`.
  Без токена работают только `GET /ping`, `POST /api/auth/register` и `POST /api/auth/login`.

`JWT_SECRET` обязателен и должен быть не короче 32 байт, иначе Auth и Gateway не запустятся.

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

### Импорт CSV

`POST /api/transactions/import` принимает файл в multipart-поле `file` в том же формате, что отдаёт экспорт:
колонки `date,amount,category,description`, заголовок обязателен. Регистр и пробелы в заголовке не важны,
BOM в начале файла (его добавляют Excel и Google Таблицы) пропускается. `description` можно оставить пустым,
значение с запятой берётся в кавычки.

Пример файла `transactions.csv` (при бюджете `food` 1000.00 на месяц):

```
date,amount,category,description
2025-09-01,600,food,shop
2025-09-02,abc,food,
2025-09-03,500,Food,shop
2025-09-04,300,taxi,"taxi, home"
10.09.2025,100,food,
2025-10-01,500,food,next month
```

```bash
curl -H "Authorization: Bearer $TOKEN" -F file=@transactions.csv http://localhost:8080/api/transactions/import
```

Ответ 200 с отчётом:

```json
{
  "total": 6,
  "imported": 3,
  "failed": 3,
  "errors": [
    {"line": 3, "error": "invalid amount \"abc\": expected a number with at most 2 decimal places"},
    {"line": 4, "error": "budget exceeded for category \"food\": limit=1000.00, would be=1100.00"},
    {"line": 6, "error": "transaction date must be in YYYY-MM-DD format"}
  ]
}
```

- `total` — строк с данными (без заголовка), `line` — номер строки в файле, заголовок — строка 1.
- Каждая строка проверяется так же, как `POST /api/transactions`, и сохраняется отдельно с проверкой бюджета.
  Уже сохранённые строки файла учитываются в тратах месяца: в примере строка 2 (600) проходит, а строка 4 (ещё 500)
  превышает лимит 1000 и попадает в `errors`. Строка за октябрь проходит, потому что это другой месяц.
- Невалидные строки и строки сверх бюджета не прерывают импорт, остальные сохраняются.
- Ответ 400 `validation_error`, если файл не подходит целиком: нет поля `file`, файл пустой, неверный заголовок,
  сломанный CSV (незакрытая кавычка), больше 1000 строк или файл больше 1 МиБ. Тогда ничего не сохраняется.
- Если сохранение упало не из-за данных (например, недоступна БД), ответ 500, а строки до упавшей уже сохранены.
- После импорта, если сохранена хотя бы одна строка, кеш отчётов пользователя в Redis сбрасывается один раз.

Gateway проверяет только размер и наличие файла и передаёт его в Ledger как есть, разбор и проверка строк — в Ledger
(`ledger/internal/domain/csv.go`, `ledger/internal/usecase/import.go`).

### Формат ошибок

Любой ответ с кодом не 2xx имеет одинаковый вид:

```json
{"error": {"code": "validation_error", "message": "amount must be positive"}}
```

Gateway сам проверяет токен (401) и формат запроса (JSON, сумма, дата) и отвечает 400. Остальные ошибки приходят
от Ledger или Auth gRPC-кодом и переводятся в HTTP-статус:

| gRPC-код | HTTP | `code` | Когда |
|---|---|---|---|
| `InvalidArgument` | 400 | `validation_error` | данные не прошли проверку в Ledger или Auth |
| `Unauthenticated` | 401 | `unauthorized` | неверный email или пароль при входе |
| `NotFound` | 404 | `not_found` | пока не используется |
| `AlreadyExists` | 409 | `already_exists` | email уже зарегистрирован |
| `FailedPrecondition` | 409 | `conflict` | транзакция превышает бюджет категории |
| `Unavailable` | 503 | `unavailable` | Ledger или Auth не запущен или недоступен |
| `DeadlineExceeded` | 504 | `timeout` | Ledger или Auth не ответил вовремя |
| остальные | 500 | `internal_error` | |

Для 5xx клиент получает общее сообщение, а подробности (текст ошибки, адрес сервиса) пишутся только в лог Gateway.

Неизвестный путь — 404 `not_found`, неподходящий метод на существующем пути (например `DELETE /api/budgets`) —
405 `method_not_allowed` с заголовком `Allow`, в котором перечислены разрешённые методы.

## 4. Переменные окружения

| Переменная | По умолчанию | Назначение |
|---|---|---|
| `POSTGRES_DSN` | — (обязательна) | подключение Ledger и Auth к PostgreSQL |
| `JWT_SECRET` | — (обязательна, от 32 байт) | секрет HS256: Auth подписывает токены, Gateway проверяет |
| `JWT_TTL` | `24h` | срок жизни токена |
| `REDIS_ADDR` | `localhost:6379` | адрес Redis |
| `REDIS_DB` | `0` | номер базы Redis |
| `REDIS_PASSWORD` | пусто | пароль Redis |
| `REPORT_CACHE_TTL` | `30s` | TTL кеша отчёта |
| `BUDGETS_CACHE_TTL` | `30s` | TTL кеша списка бюджетов |
| `HTTP_ADDR` | `:8080` | адрес HTTP-сервера Gateway |
| `LEDGER_GRPC_ADDR` | `:9090` в Ledger, `localhost:9090` в Gateway | адрес, который слушает Ledger и к которому подключается Gateway |
| `LEDGER_TIMEOUT` | `5s` | сколько Gateway ждёт ответа Ledger; если соединения так и нет — 503, если Ledger на связи, но не ответил — 504 |
| `AUTH_GRPC_ADDR` | `:9091` в Auth, `localhost:9091` в Gateway | адрес, который слушает Auth и к которому подключается Gateway |
| `AUTH_TIMEOUT` | `5s` | то же, что `LEDGER_TIMEOUT`, для вызовов Auth |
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

Описания сервисов лежат в `api/proto/ledger/v1/ledger.proto` и `api/proto/auth/v1/auth.proto`.
После изменения proto-файла код генерируется заново:

```bash
make proto
```

`buf` и плагины `protoc-gen-go`, `protoc-gen-go-grpc` запускаются через `go run` с зафиксированными версиями,
ставить их в систему не нужно. Сгенерированный код в `api/gen` коммитится вместе с proto-файлом.

## 7. Redis: кеширование в Ledger

Кеш есть только в Ledger. Gateway и клиенты о нём не знают: ответ с кешем и без него одинаковый.
Клиент — официальный `github.com/redis/go-redis/v9`.

### Ключи и TTL

| Что кешируется | Ключ | TTL | Значение |
|---|---|---|---|
| отчёт `GET /api/reports/summary` (`GetReportSummary`) | `report:summary:{user_id}:{from}:{to}`, например `report:summary:1:2025-09-01:2025-09-30` | `REPORT_CACHE_TTL`, по умолчанию `30s` | JSON отчёта |
| список бюджетов `GET /api/budgets` (`ListBudgets`) | `budgets:all:{user_id}`, например `budgets:all:1` | `BUDGETS_CACHE_TTL`, по умолчанию `30s` | JSON списка бюджетов |

Даты в ключе — в формате `YYYY-MM-DD`. Значения хранятся JSON-строкой, суммы в них в копейках, как внутри Ledger.

**Почему в ключах есть `user_id`.** В задании ключи `report:summary:<from>:<to>` и `budgets:all`. В этом проекте есть
регистрация, и у каждого пользователя свои траты и бюджеты. Без `user_id` второй пользователь получил бы из кеша
отчёт первого за тот же период. Поэтому к ключу из задания добавлен `user_id`. Его берёт из JWT Gateway и передаёт
в Ledger в gRPC-запросе.

### Как работает

Чтение (отчёт и список бюджетов устроены одинаково):

1. `GET` ключа. Если значение есть, оно разбирается из JSON и возвращается, в БД запрос не идёт — **cache hit**.
2. Если ключа нет — **cache miss**: данные берутся из PostgreSQL (для отчёта — `SUM(amount) ... GROUP BY category`
   за период плюс бюджеты пользователя), записываются в Redis командой `SET` с TTL (**cache set**) и возвращаются.

Инвалидация:

- `POST /api/budgets` (создание или изменение бюджета) — `DEL budgets:all:{user_id}`. Это требование задания:
  после изменения бюджета следующий `GET /api/budgets` снова идёт в БД.
- Кроме того, при изменении бюджета, при успешном создании транзакции и после импорта CSV (если сохранена хотя бы
  одна строка) удаляются все отчёты этого пользователя.
  Их ищем через `SCAN` по шаблону `report:summary:{user_id}:*` (а не `KEYS`, чтобы не блокировать Redis) и удаляем `DEL`.
  Удаляются отчёты за все периоды, потому что новая трата или новый лимит могут попасть в любой из них. В задании этого
  нет, но без этого отчёт до 30 секунд показывал бы старые суммы.
- Транзакция, отклонённая из-за превышения бюджета (409), ничего не меняет и кеш не трогает.

Каждый шаг пишется в лог Ledger (JSON, `log/slog`): `cache hit`, `cache miss`, `cache set` (с `ttl`), `cache invalidated`
(по строке на каждый удалённый ключ).

Ошибки Redis при чтении, записи и удалении только логируются с уровнем `WARN`, запрос всё равно отрабатывает
через БД. Если Redis недоступен уже при старте Ledger, сервис пишет `redis unavailable, working without cache`
и работает без кеша до перезапуска.

### Где код

- `ledger/internal/cache/redis.go` — подключение (`Connect` с проверкой `PING`) и операции `Get`, `Set`, `Delete`,
  `DeleteMatch` (`SCAN` + `DEL`).
- `ledger/internal/usecase/cache.go` — интерфейсы `ReportCache` и `BudgetCache`, через которые usecase работает с кешем,
  и общие функции чтения и записи с логами hit/miss/set.
- `ledger/internal/usecase/report.go` — кеш отчёта и инвалидация отчётов пользователя.
- `ledger/internal/usecase/budget.go` — кеш списка бюджетов и его удаление после `SetBudget`.
- `ledger/internal/usecase/transaction.go` и `import.go` — инвалидация отчётов после новой транзакции и импорта.
- `ledger/cmd/main.go` — подключение при старте и запуск без Redis, `ledger/internal/config/config.go` — переменные окружения.
- Тесты: `report_test.go`, `budget_test.go`, `transaction_test.go` в `ledger/internal/usecase` с ручным фейком кеша
  (`fakes_test.go`): hit не ходит в БД, miss идёт в БД и пишет в кеш с нужным TTL, кеш раздельный для пользователей,
  `SetBudget` и новая транзакция удаляют нужные ключи, ошибка Redis не ломает запрос.

### Переменные окружения

| Переменная | По умолчанию | Назначение |
|---|---|---|
| `REDIS_ADDR` | `localhost:6379` | адрес Redis (в compose задан `redis:6379`) |
| `REDIS_DB` | `0` | номер базы Redis |
| `REDIS_PASSWORD` | пусто | пароль Redis |
| `REPORT_CACHE_TTL` | `30s` | TTL отчёта |
| `BUDGETS_CACHE_TTL` | `30s` | TTL списка бюджетов |

TTL задаётся в формате Go (`10s`, `1m`) и должен быть больше нуля, иначе Ledger не стартует.

### Запуск Redis

Через compose Redis поднимается вместе со всеми сервисами (`docker compose up -d --build`, см. раздел 1). Наружу он
не публикуется, `redis-cli` запускается внутри контейнера: `docker compose exec redis redis-cli`.

Отдельно, для локального запуска Ledger через `go run` (раздел 2):

```bash
docker run -p 6379:6379 --name cashcraft-redis -d redis:7-alpine
docker exec -it cashcraft-redis redis-cli PING
# PONG
```

Ledger по умолчанию подключается к `localhost:6379`, база `0`, без пароля.

### Демонстрация

Всё ниже выполняется на compose (`docker compose up -d --build`). Шаги с hit нужно делать в пределах 30 секунд
после miss, иначе ключ истечёт по TTL и снова будет miss.

В отдельном терминале смотрим логи Ledger:

```bash
docker compose logs -f --no-log-prefix ledger | grep '"cache'
```

При старте Ledger в его логе (`docker compose logs ledger`) есть строка о подключении:

```
{"time":"...","level":"INFO","msg":"redis connected","addr":"redis:6379","db":0}
```

**1. Получаем токен.** id пользователя из ответа на регистрацию входит в ключи кеша.

```bash
curl -X POST http://localhost:8080/api/auth/register \
  -d '{"email":"redis-demo@example.com","password":"secret123"}'
# {"id":1,"email":"redis-demo@example.com","created_at":"..."}

# нужен jq, без него скопируйте token из ответа на вход вручную: TOKEN=eyJhbGciOiJIUzI1NiIs...
TOKEN=$(curl -s -X POST http://localhost:8080/api/auth/login \
  -d '{"email":"redis-demo@example.com","password":"secret123"}' | jq -r .token)
```

Ниже в ключах `1` — этот id, у вас он может быть другим.

**2. Два одинаковых запроса отчёта: miss, затем hit.**

```bash
curl -H "Authorization: Bearer $TOKEN" 'http://localhost:8080/api/reports/summary?from=2025-09-01&to=2025-09-30'
curl -H "Authorization: Bearer $TOKEN" 'http://localhost:8080/api/reports/summary?from=2025-09-01&to=2025-09-30'
```

Ответы одинаковые, в логе Ledger:

```
{"time":"...","level":"INFO","msg":"cache miss","key":"report:summary:1:2025-09-01:2025-09-30"}
{"time":"...","level":"INFO","msg":"cache set","key":"report:summary:1:2025-09-01:2025-09-30","ttl":"30s"}
{"time":"...","level":"INFO","msg":"cache hit","key":"report:summary:1:2025-09-01:2025-09-30"}
```

**3. Ключи и TTL в Redis.**

```bash
docker compose exec redis redis-cli KEYS '*'
# 1) "report:summary:1:2025-09-01:2025-09-30"

docker compose exec redis redis-cli TTL report:summary:1:2025-09-01:2025-09-30
# (integer) 24        — сколько секунд осталось из 30, через 30 секунд ключ пропадёт (TTL вернёт -2)

docker compose exec redis redis-cli GET report:summary:1:2025-09-01:2025-09-30
# "{\"From\":\"2025-09-01\",\"To\":\"2025-09-30\",\"Months\":1,\"Categories\":[],\"Total\":0}"
```

`KEYS` здесь только для демонстрации, сам Ledger ищет ключи через `SCAN`.

**4. Список бюджетов: miss, затем hit.**

```bash
curl -H "Authorization: Bearer $TOKEN" http://localhost:8080/api/budgets
curl -H "Authorization: Bearer $TOKEN" http://localhost:8080/api/budgets
docker compose exec redis redis-cli TTL budgets:all:1
# (integer) 28
```

```
{"time":"...","level":"INFO","msg":"cache miss","key":"budgets:all:1"}
{"time":"...","level":"INFO","msg":"cache set","key":"budgets:all:1","ttl":"30s"}
{"time":"...","level":"INFO","msg":"cache hit","key":"budgets:all:1"}
```

**5. Изменение бюджета сбрасывает кеш.**

```bash
curl -X POST http://localhost:8080/api/budgets \
  -H "Authorization: Bearer $TOKEN" \
  -d '{"category":"food","limit":1000}'
# {"category":"food","limit":1000.00}
```

```
{"time":"...","level":"INFO","msg":"cache invalidated","key":"budgets:all:1"}
{"time":"...","level":"INFO","msg":"cache invalidated","key":"report:summary:1:2025-09-01:2025-09-30"}
```

Строка про отчёт появится, только если его ключ ещё не истёк. Следующий запрос списка снова идёт в БД и уже
содержит новый бюджет:

```bash
curl -H "Authorization: Bearer $TOKEN" http://localhost:8080/api/budgets
# [{"category":"food","limit":1000.00}]
```

```
{"time":"...","level":"INFO","msg":"cache miss","key":"budgets:all:1"}
{"time":"...","level":"INFO","msg":"cache set","key":"budgets:all:1","ttl":"30s"}
```

**6. Новая трата сбрасывает отчёты пользователя.**

```bash
curl -H "Authorization: Bearer $TOKEN" 'http://localhost:8080/api/reports/summary?from=2025-09-01&to=2025-09-30'
curl -X POST http://localhost:8080/api/transactions \
  -H "Authorization: Bearer $TOKEN" \
  -d '{"amount":250.50,"category":"food","date":"2025-09-10"}'
curl -H "Authorization: Bearer $TOKEN" 'http://localhost:8080/api/reports/summary?from=2025-09-01&to=2025-09-30'
# {"from":"2025-09-01","to":"2025-09-30","months":1,"categories":[{"category":"food","spent":250.50,"limit":1000.00,"percent":25.05}],"total":250.50}
```

```
{"time":"...","level":"INFO","msg":"cache miss","key":"report:summary:1:2025-09-01:2025-09-30"}
{"time":"...","level":"INFO","msg":"cache set","key":"report:summary:1:2025-09-01:2025-09-30","ttl":"30s"}
{"time":"...","level":"INFO","msg":"cache invalidated","key":"report:summary:1:2025-09-01:2025-09-30"}
{"time":"...","level":"INFO","msg":"cache miss","key":"report:summary:1:2025-09-01:2025-09-30"}
{"time":"...","level":"INFO","msg":"cache set","key":"report:summary:1:2025-09-01:2025-09-30","ttl":"30s"}
```

**7. Работа без Redis.** Останавливаем Redis при работающем Ledger, запросы продолжают работать через БД:

```bash
docker compose stop redis
curl -H "Authorization: Bearer $TOKEN" http://localhost:8080/api/budgets
# [{"category":"food","limit":1000.00}]
```

В логе Ledger вместо hit/miss предупреждения:

```
{"time":"...","level":"WARN","msg":"cache get failed","key":"budgets:all:1","err":"redis get budgets:all:1: dial tcp: lookup redis ..."}
{"time":"...","level":"WARN","msg":"cache set failed","key":"budgets:all:1","err":"redis set budgets:all:1: dial tcp: lookup redis ..."}
```

Если перезапустить Ledger без Redis, он всё равно стартует и работает без кеша:

```bash
docker compose restart ledger
docker compose logs --no-log-prefix ledger | grep -E 'redis unavailable|ledger started' | tail -n 2
# {"time":"...","level":"WARN","msg":"redis unavailable, working without cache","addr":"redis:6379","err":"ping redis: ..."}
# {"time":"...","level":"INFO","msg":"ledger started","addr":":9090"}
```

Возвращаем Redis и перезапускаем Ledger, чтобы он снова подключился к кешу:

```bash
docker compose start redis
docker compose restart ledger
docker compose logs --no-log-prefix ledger | grep 'redis connected' | tail -n 1
# {"time":"...","level":"INFO","msg":"redis connected","addr":"redis:6379","db":0}
```

Если Redis пропал и вернулся, пока Ledger работал, перезапуск не нужен: кеш снова начнёт работать сам.
