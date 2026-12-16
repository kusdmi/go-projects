# Finance Tracker

Автор: Kusdmi

Учебный проект для учёта личных трат: транзакции, бюджеты по категориям, отчёты, импорт и экспорт CSV.
Сервисы на Go:

- **gateway** — HTTP-шлюз, принимает запросы от клиентов, проверяет JWT и формат данных и вызывает Ledger и Auth по gRPC.
- **ledger** — отдельный процесс, gRPC-сервер с бизнес-логикой: хранит данные в PostgreSQL, кеширует отчёты и список бюджетов
  в Redis (подробно в разделе [7. Redis](#7-redis-кеширование-в-ledger)).
- **auth** — отдельный процесс, gRPC-сервер регистрации и входа: хранит пользователей в PostgreSQL, выдаёт JWT.
- **api** — общий модуль с protobuf-описанием сервисов Ledger и Auth и сгенерированным Go-кодом, его импортируют все сервисы.

```
Google Таблицы (Apps Script), curl
        │ HTTP + JWT
        ▼
     gateway ──gRPC──► auth ───► PostgreSQL (users)
        │
        └─────gRPC──► ledger ──► PostgreSQL (budgets, expenses, cache_versions)
                          └────► Redis (кеш отчётов и бюджетов)
```

Сервисы разделены по слоям чистой архитектуры: `domain` (сущности и правила) ни от чего не зависит, `usecase`
(бизнес-логика) зависит только от `domain` и своих интерфейсов репозиториев и кеша, а `repository`, `cache`
и `transport` реализуют эти интерфейсы. Всё собирается в `cmd/main.go` каждого сервиса.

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
scripts/gsheets/Code.gs          Apps Script для Google Таблиц
```

---

## Требования

- Go 1.27+
- Docker с Docker Compose v2
- Для `make test` (флаг `-race`) нужен cgo, то есть установленный `gcc`

Ставить goose не нужно: миграции встроены в бинарники и применяются при старте Ledger и Auth.

---

## 1. Запуск через Docker Compose

```bash
cp .env.example .env      # замените change-me своими значениями, JWT_SECRET: openssl rand -hex 32
docker compose up -d --build   # или make up
curl http://localhost:8080/ping
# {"status":"ok"}
```

Поднимаются `postgres`, `redis`, `auth`, `ledger` и `gateway`. Наружу публикуются порт gateway (`8080`, меняется через `GATEWAY_PORT`),
postgres — только на `127.0.0.1:5433`, для интеграционных тестов и отладки, и метрики Ledger — только на `127.0.0.1:9100`.
Данные postgres лежат в volume `pgdata` и переживают перезапуск. Redis, auth и gRPC-порт ledger наружу не публикуются,
gateway ходит в ledger и auth по gRPC внутри сети compose (`dns:///ledger:9090`, `dns:///auth:9091`).
Ledger и auth работают с одной базой, но у каждого свои миграции и своя таблица версий Goose
(`ledger_goose_db_version`, `auth_goose_db_version`). Остановить: `docker compose down` (или `make down`).

Gateway подключается к сервисам по адресам `dns:///ledger:9090` и `dns:///auth:9091` (`gateway/internal/client/conn.go`).
При обрыве соединения gRPC-клиент заново спрашивает DNS, а пауза между такими запросами сокращена до 1 секунды
(`dns.SetMinResolutionInterval`, по умолчанию в gRPC 30 секунд). Поэтому после `docker compose restart ledger` Gateway быстро находит новый адрес
контейнера: 503 отдаются около секунды, пока ledger поднимается.

Публичный адрес для Google Таблиц даёт сервис `tunnel` под отдельным профилем, см. раздел [8. Google Таблицы](#8-google-таблицы).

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
# создать или обновить бюджет категории: 201
curl -X POST http://localhost:8080/api/budgets \
  -H "Authorization: Bearer $TOKEN" \
  -d '{"category":"food","limit":5000}'
# {"category":"food","limit":5000.00}

# список бюджетов
curl -H "Authorization: Bearer $TOKEN" http://localhost:8080/api/budgets
# [{"category":"food","limit":5000.00}]

# добавить трату: 201
curl -X POST http://localhost:8080/api/transactions \
  -H "Authorization: Bearer $TOKEN" \
  -d '{"amount":450,"category":"food","description":"lunch","date":"2025-09-10"}'
# {"id":1,"amount":450.00,"category":"food","description":"lunch","date":"2025-09-10","created_at":"..."}

# неверные данные: 400
curl -i -X POST http://localhost:8080/api/transactions \
  -H "Authorization: Bearer $TOKEN" \
  -d '{"amount":-5,"category":"food","date":"2025-09-10"}'
# HTTP/1.1 400 Bad Request
# {"error":{"code":"validation_error","message":"amount must be positive"}}

# трата сверх бюджета: 409, в базу не попадает
curl -i -X POST http://localhost:8080/api/transactions \
  -H "Authorization: Bearer $TOKEN" \
  -d '{"amount":4600,"category":"food","date":"2025-09-11"}'
# HTTP/1.1 409 Conflict
# {"error":{"code":"conflict","message":"budget exceeded for category \"food\": limit=5000.00, would be=5050.00"}}

# список трат, новые сверху
curl -H "Authorization: Bearer $TOKEN" http://localhost:8080/api/transactions

# список с фильтрами: все параметры необязательны, from и to входят в период,
# категория нормализуется так же, как при создании (Food = food)
curl -H "Authorization: Bearer $TOKEN" 'http://localhost:8080/api/transactions?from=2025-09-01&to=2025-09-30&category=Food'
curl -H "Authorization: Bearer $TOKEN" 'http://localhost:8080/api/transactions?category=taxi'

# сводка по категориям за период, кешируется в Redis
curl -H "Authorization: Bearer $TOKEN" 'http://localhost:8080/api/reports/summary?from=2025-09-01&to=2025-09-30'
# {"from":"2025-09-01","to":"2025-09-30","months":1,"categories":[{"category":"food","spent":450.00,"limit":5000.00,"percent":9.00}],"total":450.00}

# выгрузка трат за период в CSV
curl -H "Authorization: Bearer $TOKEN" -o export.csv \
  'http://localhost:8080/api/transactions/export.csv?from=2025-09-01&to=2025-09-30'

# импорт трат из CSV (multipart, поле file); пример файла и ответа — в разделе «Импорт CSV»
curl -H "Authorization: Bearer $TOKEN" -F file=@transactions.csv http://localhost:8080/api/transactions/import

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
- Весь импорт — одна транзакция БД. Каждая строка проверяется так же, как `POST /api/transactions`, бюджет — для каждой
  строки (строки бюджетов блокируются `SELECT ... FOR UPDATE` до конца импорта). Уже принятые строки файла учитываются
  в тратах месяца: в примере строка 2 (600) проходит, а строка 4 (ещё 500) превышает лимит 1000 и попадает в `errors`.
  Строка за октябрь проходит, потому что это другой месяц.
- Невалидные строки и строки сверх бюджета пропускаются и попадают в `errors`, транзакцию они не обрывают,
  остальные строки сохраняются при её коммите.
- Ответ 400 `validation_error`, если файл не подходит целиком: нет поля `file`, файл пустой, неверный заголовок,
  сломанный CSV (незакрытая кавычка), больше 1000 строк или файл больше 1 МиБ. Тогда ничего не сохраняется.
- Если сохранение упало не из-за данных (например, БД стала недоступна посреди импорта), транзакция откатывается
  целиком: не сохраняется ни одна строка, ответ 500. Файл можно отправить заново, дублей не будет.
- Версия данных пользователя для кеша (раздел [7](#7-redis-кеширование-в-ledger)) растёт один раз в конце транзакции
  импорта, если сохранена хотя бы одна строка.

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
| `METRICS_ADDR` | `:9100` | адрес HTTP-сервера метрик Ledger (`/metrics`), в compose опубликован на `127.0.0.1:9100` |
| `HTTP_ADDR` | `:8080` | адрес HTTP-сервера Gateway |
| `LEDGER_GRPC_ADDR` | `:9090` в Ledger, `localhost:9090` в Gateway | адрес, который слушает Ledger и к которому подключается Gateway; в Gateway — в формате gRPC, в compose `dns:///ledger:9090` (без схемы тоже используется DNS) |
| `LEDGER_TIMEOUT` | `5s` | сколько Gateway ждёт ответа Ledger; если соединения так и нет — 503, если Ledger на связи, но не ответил — 504 |
| `AUTH_GRPC_ADDR` | `:9091` в Auth, `localhost:9091` в Gateway | адрес, который слушает Auth и к которому подключается Gateway; в compose `dns:///auth:9091` |
| `AUTH_TIMEOUT` | `5s` | то же, что `LEDGER_TIMEOUT`, для вызовов Auth |
| `LOG_LEVEL` | `info` | уровень логов (`debug`, `info`, `warn`, `error`) |
| `TEST_POSTGRES_DSN` | — | база для интеграционных тестов |

Для compose дополнительно используются `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB`, `POSTGRES_TEST_DB` и `GATEWAY_PORT`,
все они есть в `.env.example`.

## 5. Тесты

```bash
make fmt vet            # gofmt и go vet всех модулей
make test               # unit-тесты всех модулей с -race и -short, общий cover.out
make test-integration   # то же без -short: + тесты на postgres из compose и на Redis в контейнерах
```

Что покрыто:

- домен Ledger и Auth — table-driven тесты валидации, парсинга сумм, категорий, CSV, расчёта отчёта и процентов
  (`ledger/internal/domain`, `auth/internal/domain`);
- usecase — проверка бюджета, импорт, кеш hit/miss и инвалидация, с ручными фейками репозиториев и кеша
  (`ledger/internal/usecase`, `auth/internal/usecase`);
- кеш Ledger на настоящем Redis через Testcontainers: hit, miss, TTL, изоляция пользователей, смена версии,
  недоступный, зависший и появившийся после старта Redis (`ledger/internal/cache`,
  `ledger/internal/usecase/cache_redis_test.go`);
- HTTP-хендлеры Gateway через `httptest` с фейковыми клиентами Ledger и Auth: коды 201/400/401/409/500 и формат ошибки
  (`gateway/internal/handler`), JWT-middleware (`gateway/internal/middleware`), mapping gRPC-кодов в HTTP
  (`gateway/internal/httperr`);
- gRPC-серверы Ledger и Auth (`internal/transport/grpc`);
- интеграционные тесты репозиториев на PostgreSQL, включая параллельные траты в одну категорию, гонку записи
  с чтением закешированного отчёта и импорт одной транзакцией (лимит со строками того же файла, одно увеличение
  версии, откат всего импорта при ошибке БД) (`ledger/internal/repository/postgres`, `auth/internal/repository/postgres`).

Тесты с Redis сами запускают контейнер `redis:7-alpine` через Testcontainers и удаляют его после себя, им нужен
доступ к Docker. Они идут в `make test-integration`; `make test` запускает тесты с `-short` и их пропускает.
Без Docker они пропускаются с сообщением `Docker is not running`.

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
| отчёт `GET /api/reports/summary` (`GetReportSummary`) | `report:summary:{user_id}:v{version}:{from}:{to}`, например `report:summary:1:v3:2025-09-01:2025-09-30` | `REPORT_CACHE_TTL`, по умолчанию `30s` | JSON отчёта |
| список бюджетов `GET /api/budgets` (`ListBudgets`) | `budgets:all:{user_id}:v{version}`, например `budgets:all:1:v3` | `BUDGETS_CACHE_TTL`, по умолчанию `30s` | JSON списка бюджетов |

Даты в ключе — в формате `YYYY-MM-DD`. Значения хранятся JSON-строкой, суммы в них в копейках, как внутри Ledger.

В задании ключи `report:summary:<from>:<to>` и `budgets:all`. К ним добавлены две части:

- **`user_id`.** В проекте есть регистрация, и у каждого пользователя свои траты и бюджеты. Без `user_id` второй
  пользователь получил бы из кеша отчёт первого за тот же период. `user_id` Gateway берёт из JWT и передаёт в Ledger
  в gRPC-запросе.
- **`v{version}` — версия данных пользователя.** Это счётчик в PostgreSQL (таблица `cache_versions`, миграция
  `00004`). Он увеличивается в той же транзакции БД, что и любая запись пользователя: новая трата, импорт CSV
  (один раз на весь файл, в конце его транзакции), создание или изменение бюджета (`INSERT ... ON CONFLICT (user_id) DO UPDATE SET version = cache_versions.version + 1`).
  Как это заменяет удаление ключей — ниже.

Почему счётчик в БД, а не `INCR` в Redis. `INCR` выполнялся бы после коммита записи отдельной командой и мог бы
не выполниться (Redis недоступен, сервис упал между коммитом и `INCR`), тогда кеш остался бы старым. А если ключ
версии вытеснят или Redis потеряет данные, версия начнётся с нуля и совпадёт с версией старых ключей, которые
ещё живут по TTL.

### Как работает

Чтение (отчёт и список бюджетов устроены одинаково):

1. Из PostgreSQL читается версия данных пользователя (один запрос по первичному ключу). Если прочитать её
   не удалось, кеш пропускается и сразу выполняется шаг 3.
2. `GET` ключа с этой версией. Если значение есть, оно разбирается из JSON и возвращается, отчёт не считается —
   **cache hit**.
3. Если ключа нет — **cache miss**. Версия, траты (`SUM(amount) ... GROUP BY category` за период) и бюджеты читаются
   одной транзакцией `REPEATABLE READ READ ONLY`, то есть одним снимком БД, версия — первым запросом. Результат
   записывается в Redis командой `SET` с TTL под версией этого снимка (**cache set**) и возвращается. Запись в кеш
   не зависит от отмены клиентского запроса (`context.WithoutCancel` с таймаутом 1 секунда): отчёт уже посчитан,
   и его стоит сохранить, даже если клиент ушёл.

Инвалидация. Ключи не удаляются: после записи у пользователя новая версия, и старые ключи больше никто не читает.
Они сами истекают по TTL. В задании для `SetBudget` предложен `DEL budgets:all` или просто короткий TTL. Версия
в ключе делает то же самое, но без гонок:

- Версия растёт в одной транзакции с записью, поэтому не бывает момента, когда данные уже изменились, а кеш ещё нет.
  Если упадёт Redis, сбросить кеш тоже ничего не помешает.
- Отчёт, посчитанный параллельно с записью, попадает в кеш под версией своего снимка, то есть под старой. Устаревший
  отчёт не может оказаться под новым ключом. С `DEL` такое было бы возможно: запрос посчитал отчёт до записи, другой
  запрос сделал `DEL`, первый записал старый отчёт, и он жил бы ещё 30 секунд.
- Не нужен `SCAN` по шаблону `report:summary:{user_id}:*`. Он проходит по всему пространству ключей, а Redis
  однопоточный.

Несколько экземпляров Ledger и Redis Cluster. Версия хранится в общей БД, а не в памяти процесса, поэтому
неважно, какой экземпляр принял запись, а какой — чтение: все видят одну и ту же версию после коммита.
Экземпляр, который посчитал отчёт по старому снимку, положит его под старую версию, даже если записывает
позже всех. Ledger использует только одноключевые команды (`GET`, `SET` с TTL), без `SCAN`, `KEYS`, `DEL`
по шаблону, `MULTI` и Lua, поэтому ключи могут лежать в разных слотах Redis Cluster. Единственное состояние
в памяти экземпляра — пауза после ошибки Redis (см. ниже); у каждого она своя и на корректность не влияет.

Версия общая для трат и бюджетов, поэтому новая трата сбрасывает и закешированный список бюджетов. Это лишний
промах, но не ошибка. Транзакция, отклонённая из-за превышения бюджета (409), версию не меняет, и кеш остаётся.

### Метрики и логи

Ledger отдаёт метрики Prometheus на `METRICS_ADDR` (по умолчанию `:9100`, путь `/metrics`). В compose порт
опубликован только на `127.0.0.1:9100`.

У всех счётчиков есть метка `cache`: `report` или `budgets`.

| Метрика | Что считает |
|---|---|
| `ledger_cache_hits_total{cache}` | значение найдено в Redis |
| `ledger_cache_misses_total{cache}` | значения нет, посчитано из БД и записано в Redis |
| `ledger_cache_errors_total{cache,op}` | `op="get"` и `op="set"` — ошибки Redis при чтении и записи, `op="version"` — не удалось прочитать версию данных из БД |
| `ledger_cache_skipped_total{cache}` | Redis пропущен, потому что недавно была ошибка (см. ниже) |

Что считать ошибкой инвалидации. Раньше инвалидация была отдельной операцией с Redis (`SCAN` и `DEL`) после
записи, и она могла не выполниться, а запись при этом уже сохранена. Теперь инвалидация — это увеличение версии
в той же транзакции БД, что и запись. Если оно не удалось, откатывается и сама запись, клиент получает ошибку,
и устаревших данных в кеше не остаётся, поэтому отдельно считать здесь нечего. Единственное место, где версия
может подвести, — её чтение перед обращением к кешу. Если оно упало, кеш пропускается, ответ считается из БД
и всё равно кладётся в кеш под версией снимка, а ошибка идёт в `ledger_cache_errors_total{op="version"}`.

Строки `cache hit`, `cache miss`, `cache set` (с `ttl`), а во время паузы после ошибки `cache skipped` и
`cache set skipped` пишутся в лог с уровнем `DEBUG`. На каждом запросе это шум, поэтому они видны только при
`LOG_LEVEL=debug`. Ошибки Redis пишутся с уровнем `WARN`.

### Если Redis недоступен

- Ошибка Redis не ломает запрос: он отрабатывает через БД.
- После ошибки кеш на 5 секунд перестаёт обращаться к Redis: чтение считается промахом (`ledger_cache_skipped_total`),
  запись пропускается. Иначе при зависшем Redis каждый запрос ждал бы таймаута (500 мс). В лог пишется
  одно предупреждение `redis unavailable, cache is bypassed`, а когда Redis снова отвечает — `redis available again`.
- Если Redis недоступен уже при старте, Ledger всё равно стартует (`redis unavailable at start, ...`) и начинает
  пользоваться кешем, как только Redis появится. Перезапуск не нужен.

### Где код

- `ledger/internal/cache/redis.go` — подключение (`Connect` с проверкой `PING`), `Get` и `Set` с логами hit/miss/set,
  пауза после ошибок.
- `ledger/internal/cache/metrics.go` — счётчики Prometheus.
- `ledger/internal/usecase/cache.go` — интерфейс `Cache`, через который usecase работает с кешем, и общие функции
  чтения и записи JSON.
- `ledger/internal/usecase/report.go`, `budget.go` — кеш отчёта и списка бюджетов, ключи с версией.
- `ledger/internal/repository/postgres/version.go` — увеличение версии в транзакции записи,
  `snapshot.go` — чтение версии и данных одним снимком.
- `ledger/migrations/00004_create_cache_versions.sql` — таблица версий.
- `ledger/cmd/main.go` — подключение при старте и сервер метрик, `ledger/internal/config/config.go` — переменные окружения.

Тесты:

- `ledger/internal/usecase/*_test.go` с ручными фейками: hit не считает отчёт заново, miss идёт в БД и пишет в кеш
  с нужным TTL, кеш раздельный для пользователей, после `SetBudget` и новой траты читается новая версия, отклонённая
  трата кеш не сбрасывает. Отдельные тесты: отчёт по старому снимку пишется под старой версией; при ошибке чтения
  версии ответ берётся из БД и ошибка считается; отчёт кладётся в кеш, даже если клиент отменил запрос.
- `ledger/internal/cache/redis_container_test.go` и `ledger/internal/usecase/cache_redis_test.go` — на настоящем
  Redis через Testcontainers: hit, miss, TTL (ключ истекает), изоляция пользователей и смена версии, счётчики
  метрик, зависший Redis (`CLIENT PAUSE`: ошибка за время таймаута, а не зависание) и восстановление после него,
  Redis появился после старта, остановленный Redis — отчёт возвращается из БД.
- `ledger/internal/cache/redis_test.go` — Redis недоступен на старте (закрытый порт).
- `ledger/internal/repository/postgres/snapshot_test.go` — версия растёт в транзакции записи и не растёт, если
  трата отклонена по лимиту (409).
- `ledger/internal/repository/postgres/cache_race_test.go` — гонка: траты добавляются, пока параллельные запросы
  читают и кешируют отчёт; отчёт, запрошенный после завершения записи, всегда её содержит.

Запуск: `make test-integration` (нужны Docker и postgres из compose, см. раздел 5).

### Переменные окружения

| Переменная | По умолчанию | Назначение |
|---|---|---|
| `REDIS_ADDR` | `localhost:6379` | адрес Redis (в compose задан `redis:6379`) |
| `REDIS_DB` | `0` | номер базы Redis |
| `REDIS_PASSWORD` | пусто | пароль Redis |
| `REPORT_CACHE_TTL` | `30s` | TTL отчёта |
| `BUDGETS_CACHE_TTL` | `30s` | TTL списка бюджетов |
| `METRICS_ADDR` | `:9100` | адрес HTTP-сервера метрик Ledger |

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

Всё ниже выполняется на compose. Чтобы видеть hit и miss в логах, Ledger запускается с `LOG_LEVEL=debug`:

```bash
LOG_LEVEL=debug docker compose up -d --build
```

Шаги с hit нужно делать в пределах 30 секунд после miss, иначе ключ истечёт по TTL и снова будет miss.

В отдельном терминале смотрим логи Ledger:

```bash
docker compose logs -f --no-log-prefix ledger | grep -E '"(cache|redis)'
```

При старте Ledger в его логе есть строка о подключении:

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

Ниже в ключах `1` — этот id, у вас он может быть другим. У нового пользователя версия данных `0`.

**2. Два одинаковых запроса отчёта: miss, затем hit.**

Счётчики до запросов (числа считаются с запуска Ledger и общие для всех пользователей, у вас могут быть другими):

```bash
curl -s localhost:9100/metrics | grep -E '^ledger_cache_(hits|misses)_total\{cache="report"'
# ledger_cache_hits_total{cache="report"} 0
# ledger_cache_misses_total{cache="report"} 0
```

```bash
curl -H "Authorization: Bearer $TOKEN" 'http://localhost:8080/api/reports/summary?from=2025-09-01&to=2025-09-30'
curl -H "Authorization: Bearer $TOKEN" 'http://localhost:8080/api/reports/summary?from=2025-09-01&to=2025-09-30'
```

Ответы одинаковые, в логе Ledger:

```
{"time":"...","level":"DEBUG","msg":"cache miss","key":"report:summary:1:v0:2025-09-01:2025-09-30"}
{"time":"...","level":"DEBUG","msg":"cache set","key":"report:summary:1:v0:2025-09-01:2025-09-30","ttl":"30s"}
{"time":"...","level":"DEBUG","msg":"cache hit","key":"report:summary:1:v0:2025-09-01:2025-09-30"}
```

Счётчики после: первый запрос дал промах, второй — попадание.

```bash
curl -s localhost:9100/metrics | grep -E '^ledger_cache_(hits|misses)_total\{cache="report"'
# ledger_cache_hits_total{cache="report"} 1
# ledger_cache_misses_total{cache="report"} 1
```

**3. Ключи и TTL в Redis.**

```bash
docker compose exec redis redis-cli KEYS '*'
# 1) "report:summary:1:v0:2025-09-01:2025-09-30"

docker compose exec redis redis-cli TTL report:summary:1:v0:2025-09-01:2025-09-30
# (integer) 24        — сколько секунд осталось из 30, через 30 секунд ключ пропадёт (TTL вернёт -2)

docker compose exec redis redis-cli GET report:summary:1:v0:2025-09-01:2025-09-30
# "{\"From\":\"2025-09-01\",\"To\":\"2025-09-30\",\"Months\":1,\"Categories\":[],\"Total\":0}"
```

`KEYS` здесь только для демонстрации, сам Ledger ключи не ищет.

**4. Изменение бюджета: новая версия, следующий запрос снова miss.**

```bash
curl -H "Authorization: Bearer $TOKEN" http://localhost:8080/api/budgets
curl -X POST http://localhost:8080/api/budgets \
  -H "Authorization: Bearer $TOKEN" \
  -d '{"category":"food","limit":1000}'
# {"category":"food","limit":1000.00}
curl -H "Authorization: Bearer $TOKEN" http://localhost:8080/api/budgets
# [{"category":"food","limit":1000.00}]
curl -H "Authorization: Bearer $TOKEN" http://localhost:8080/api/budgets
```

```
{"time":"...","level":"DEBUG","msg":"cache miss","key":"budgets:all:1:v0"}
{"time":"...","level":"DEBUG","msg":"cache set","key":"budgets:all:1:v0","ttl":"30s"}
{"time":"...","level":"DEBUG","msg":"cache miss","key":"budgets:all:1:v1"}
{"time":"...","level":"DEBUG","msg":"cache set","key":"budgets:all:1:v1","ttl":"30s"}
{"time":"...","level":"DEBUG","msg":"cache hit","key":"budgets:all:1:v1"}
```

После `POST /api/budgets` версия стала `1`, список читается из БД уже с новым бюджетом. Ключ `budgets:all:1:v0`
остаётся в Redis, но его больше никто не читает, и он истекает по TTL.

**5. Новая трата: отчёт пересчитывается.**

```bash
curl -X POST http://localhost:8080/api/transactions \
  -H "Authorization: Bearer $TOKEN" \
  -d '{"amount":250.50,"category":"food","date":"2025-09-10"}'
curl -H "Authorization: Bearer $TOKEN" 'http://localhost:8080/api/reports/summary?from=2025-09-01&to=2025-09-30'
# {"from":"2025-09-01","to":"2025-09-30","months":1,"categories":[{"category":"food","spent":250.50,"limit":1000.00,"percent":25.05}],"total":250.50}
```

```
{"time":"...","level":"DEBUG","msg":"cache miss","key":"report:summary:1:v2:2025-09-01:2025-09-30"}
{"time":"...","level":"DEBUG","msg":"cache set","key":"report:summary:1:v2:2025-09-01:2025-09-30","ttl":"30s"}
```

**6. Работа без Redis.** Останавливаем Redis при работающем Ledger, запросы продолжают работать через БД:

```bash
docker compose stop redis
curl -H "Authorization: Bearer $TOKEN" http://localhost:8080/api/budgets
# [{"category":"food","limit":1000.00}]
```

В логе Ledger два предупреждения: от пакета `cache` (Redis недоступен, следующие 5 секунд он не трогается)
и от usecase (чтение из кеша не удалось, данные берутся из БД). Запись в кеш после расчёта уже пропускается:

```
{"time":"...","level":"WARN","msg":"redis unavailable, cache is bypassed","cache":"budgets","cooldown":"5s","err":"dial tcp: lookup redis ..."}
{"time":"...","level":"WARN","msg":"cache get failed","key":"budgets:all:1:v2","err":"redis get budgets:all:1:v2: dial tcp: lookup redis ..."}
{"time":"...","level":"DEBUG","msg":"cache set skipped","key":"budgets:all:1:v2"}
```

Возвращаем Redis. Перезапускать Ledger не нужно: через несколько секунд кеш снова работает.

```bash
docker compose start redis
sleep 6
curl -H "Authorization: Bearer $TOKEN" http://localhost:8080/api/budgets
```

```
{"time":"...","level":"INFO","msg":"redis available again","cache":"budgets"}
{"time":"...","level":"DEBUG","msg":"cache miss","key":"budgets:all:1:v2"}
{"time":"...","level":"DEBUG","msg":"cache set","key":"budgets:all:1:v2","ttl":"30s"}
```

В метриках появятся `ledger_cache_errors_total{cache="budgets",op="get"} 1` и
`ledger_cache_skipped_total{cache="budgets"}`, если запросы приходили во время паузы.

## 8. Google Таблицы

Таблица — интерфейс приложения: транзакции и бюджеты вносятся на листы и отправляются в API, отчёт загружается
обратно в таблицу. Код — один файл [`scripts/gsheets/Code.gs`](scripts/gsheets/Code.gs), его вставляют в редактор
Apps Script таблицы.

### Листы

| Лист | Что на нём |
|---|---|
| «Настройки» | `B1` — API URL (адрес туннеля), `B2` — email |
| «Транзакции» | колонки `date`, `amount`, `category`, `description`, `status`, данные со второй строки |
| «Бюджеты» | колонки `category`, `limit`, `status` |
| «Отчёт» | `B1` — from, `B2` — to; с четвёртой строки скрипт выводит таблицу категорий и итог |

Листы с заголовками создаются сами при открытии таблицы, если их ещё нет.

Меню «Finance Tracker»:

- **Войти** — спрашивает пароль в диалоге и получает JWT через `POST /api/auth/login`. Токен хранится
  в `PropertiesService` (UserProperties: виден только текущему пользователю Google). Пароль нигде не сохраняется.
- **Отправить новые транзакции** — отправляет в `POST /api/transactions` строки с пустым `status`. В `status`
  пишется `OK/<id>` или текст ошибки, например `Превышен бюджет (409): budget exceeded for category "food": ...`.
  Отправленные строки (`OK/...`) повторно не уходят, чтобы не было дублей.
- **Отправить бюджеты** — то же для `POST /api/budgets`, при успехе в `status` пишется `OK`.
  Чтобы отправить строку ещё раз (например, после исправления), очистите её `status`.
- **Загрузить отчёт** — берёт период из `B1:B2` листа «Отчёт», вызывает `GET /api/reports/summary` и выводит
  категории с потраченной суммой, лимитом за период и процентом использования, последней строкой — итог.
- **Включить авто-отправку** / **Выключить авто-отправку** — ставит или снимает устанавливаемый триггер `onEdit`
  (`ScriptApp.newTrigger`). Пока он включён, строка на листах «Транзакции» и «Бюджеты» уходит, как только заполнены
  обязательные колонки (`date`, `amount`, `category` или `category`, `limit`). Транзакция с ошибкой отправляется снова
  после исправления, транзакция с `OK/...` — никогда. Бюджет после правки лимита отправляется снова: на сервере это upsert.

Если токена нет или он истёк (Gateway ответил 401), скрипт удаляет токен и пишет «Войдите заново: Finance Tracker → Войти».

### Подключение по шагам

1. **Запустить проект с туннелем.** Apps Script выполняется на серверах Google, поэтому `localhost` ему недоступен.
   Публичный адрес даёт сервис `tunnel` (Cloudflare quick tunnel, аккаунт не нужен). Он под профилем `tunnel`
   и без профиля не запускается:

   ```bash
   docker compose --profile tunnel up -d --build
   docker compose logs tunnel | grep -o 'https://[a-z0-9-]*\.trycloudflare\.com'
   # https://random-words-here.trycloudflare.com
   curl https://random-words-here.trycloudflare.com/ping
   # {"status":"ok"}
   ```

   Адрес появляется в логах через несколько секунд после старта и меняется при каждом перезапуске контейнера `tunnel`,
   после перезапуска его нужно заново вписать в лист «Настройки». Остановить только туннель: `docker compose stop tunnel`.

   Cloudflare quick tunnel может не подняться, если из сети сервера закрыты QUIC и TCP-порт 7844: тогда в логах
   `tunnel` есть ошибки подключения, а URL не отвечает. Туннель можно поднять по SSH, без контейнера и установки
   программ, на gateway, опубликованный на `localhost:8080`:

   - Pinggy: `ssh -p 443 -R0:localhost:8080 a.pinggy.io`, URL вида `https://<...>.free.pinggy.link` печатается
     в терминале. На бесплатном тарифе туннель живёт 60 минут, после переподключения адрес новый. Браузерам и
     Apps Script Pinggy сначала показывает HTML-страницу с предупреждением; скрипт отправляет заголовок
     `X-Pinggy-No-Screen: true`, и запросы проходят к Gateway. Проверка через curl:
     `curl -H 'X-Pinggy-No-Screen: true' https://<...>.free.pinggy.link/ping`.
   - localhost.run: `ssh -R 80:localhost:8080 nokey@localhost.run`, URL печатается в терминале.

   Работает и ngrok: `ngrok http 8080`.

2. **Зарегистрировать пользователя** (один раз), через туннель или локально:

   ```bash
   curl -i -X POST http://localhost:8080/api/auth/register \
     -H 'Content-Type: application/json' \
     -d '{"email":"user@example.com","password":"secret123"}'
   ```

3. **Создать таблицу** на [sheets.google.com](https://sheets.google.com): «Пустая таблица».

4. **Открыть редактор скриптов**: «Расширения» → «Apps Script».

5. **Вставить код**: в файле `Code.gs` удалить заготовку `function myFunction() {...}`, вставить всё содержимое
   `scripts/gsheets/Code.gs` и сохранить (Ctrl+S).

6. **Первый запуск и разрешения**: в списке функций над кодом выбрать `onOpen` и нажать «Выполнить». Google попросит
   доступ: «Проверить разрешения» → выбрать аккаунт → «Дополнительные настройки» → «Перейти на страницу проекта
   (небезопасно)» → «Разрешить». Предупреждение появляется потому, что скрипт не проверен Google; он запрашивает доступ
   к этой таблице, к внешним запросам (`UrlFetchApp`) и к управлению триггерами (для авто-отправки). После запуска
   в таблице появятся листы «Настройки», «Транзакции», «Бюджеты», «Отчёт».

   При запуске из редактора выполнение может закончиться ошибкой `Exception: Cannot call SpreadsheetApp.getUi() from
   this context`. Это ожидаемо: меню можно добавить только в открытой таблице, а не из редактора. Листы к этому моменту
   уже созданы, разрешения выданы. Обновите вкладку таблицы: `onOpen` сработает сам, и появится меню «Finance Tracker».

7. **Настроить адрес**: на листе «Настройки» в `B1` вписать только базовый адрес туннеля, без пути и без `/api`:
   `https://random-words-here.trycloudflare.com` (или адрес Pinggy, localhost.run). Скрипт сам добавляет пути
   `/api/...`; лишний `/` в конце убирается. В `B2` — email из шага 2. Если адрес неверный и вместо Gateway отвечает
   кто-то другой, скрипт покажет `Ответ не JSON (HTTP <код>) ...` и начало полученной страницы.

8. **Войти**: «Finance Tracker» → «Войти», ввести пароль. Внизу появится «Вход выполнен». Токен живёт `JWT_TTL`
   (по умолчанию 24 часа), потом нужно войти снова.

### Примеры работы

Бюджеты — лист «Бюджеты», затем «Finance Tracker» → «Отправить бюджеты»:

| category | limit | status |
|---|---|---|
| food | 1000 | OK |
| taxi | 500 | OK |

Транзакции — лист «Транзакции», затем «Finance Tracker» → «Отправить новые транзакции»:

| date | amount | category | description | status |
|---|---|---|---|---|
| 2025-09-10 | 300 | food | обед | OK/12 |
| 2025-09-11 | 800 | food | продукты | Превышен бюджет (409): budget exceeded for category "food": limit=1000.00, would be=1100.00 |
| 2025-09-12 | 12.345 | taxi | | Ошибка 400: invalid amount "12.345": expected a number with at most 2 decimal places |
| 2025-09-12 | 250 | taxi | до работы | OK/13 |

Строка с превышением бюджета в базу не попала. Можно уменьшить сумму, очистить `status` и отправить снова.

Отчёт — лист «Отчёт», в `B1` `2025-09-01`, в `B2` `2025-09-30`, затем «Finance Tracker» → «Загрузить отчёт»:

| Категория | Потрачено | Лимит | Использовано, % |
|---|---|---|---|
| food | 300.00 | 1000.00 | 30.00 |
| taxi | 250.00 | 500.00 | 50.00 |
| Итого | 550.00 | | |

Авто-отправка: «Finance Tracker» → «Включить авто-отправку», затем заполнить новую строку на листе «Транзакции» —
после ввода последней обязательной ячейки в `status` через пару секунд появится `OK/<id>`. Проверить, что триггер
есть, можно в редакторе Apps Script на вкладке «Триггеры» (значок будильника): функция `autoSend`, событие
«При изменении».
