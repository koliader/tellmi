# Базовая линия рефакторинга (этап 0, 2026-12-08)

Бэкап: `~/repos/tellmi-backup-20261208` (полная копия, 168 МБ).
`tellmi-posts`: незакоммиченные правки (удаление комментариев) закоммичены как `15f8aa2 chore: remove redundant comments`.

## Go (`go build` / `go vet` / `go test ./...`)

| Модуль  | build | vet | test |
|---------|-------|-----|------|
| gateway | ok | ok | ok (тестов нет) |
| posts   | ok | ok | ok (тестов нет) |
| sdk     | ok | ok | ok (тесты только в `config`, `otel`) |
| tests   | ok | ok | ok, но e2e **пропущены**: gateway не запущен (`isAvailable`) |
| users   | ok | ok | **FAIL** |

`users` падает в трёх пакетах: `internal/app/grpc/users` (TestIntegration_*), `internal/dispatcher`,
`internal/store/db/sqlc/test`. Причина одна: тесты берут `DB_SOURCE` из `app.env`
(`127.0.0.1:5432`), а на 5432 сейчас слушает чужой контейнер `code80-db-1`, поэтому
`password authentication failed for user "root"`. Стек tellmi использует порт 5434. Код здесь ни при чём.

## Клиент (`tellmi-client`)

- `pnpm install --frozen-lockfile`: ok (раньше `node_modules` не было).
- `pnpm build`: ok, одно предупреждение (fallback-шрифт `Google Sans`).
- `pnpm lint`: **FAIL**, 4 ошибки и 10 предупреждений (`react-hooks/set-state-in-effect` x3,
  `@typescript-eslint/no-explicit-any` x1; остальное `exhaustive-deps`, `incompatible-library`).

## Стек (run-local.sh)

Сам по себе не поднимался: не было образов и общих контейнеров `rbm`/`redis`. Что сделано:
- образы собраны из текущего кода с тегами, которые ждёт скрипт:
  `docker build -f tellmi-<svc>/Dockerfile -t koliader/tellmi-<svc>:<tag> .` (контекст: корень),
  клиент: `docker build -t koliader/tellmi-client:v0.1.0 tellmi-client`;
- `rbm` = `rabbitmq:4-management-alpine` (5672, 15672), `redis` = `redis:8-alpine` (6379);
- запуск: `OBSERVABILITY=1 ./run-local.sh`. Без флага скрипт **удаляет** контейнеры
  otel-collector/prometheus/tempo/loki; до этапа 0 они работали, поэтому флаг нужен.

## Тесты на поднятом стеке

**users** на отдельной базе `tellmi_users_test` в pg16 (нельзя на базе стека: тесты делают
`DELETE FROM outbox_events`, а dispatcher стека читает ту же таблицу):

```
docker exec pg16 psql -U root -d postgres -c "create database tellmi_users_test"
docker run --rm --network tellmi-local --entrypoint sh koliader/tellmi-users:v0.1.3 -c \
  "migrate -path migration -database 'postgresql://root:secret@pg16:5432/tellmi_users_test?sslmode=disable' up"
cd tellmi-users && DB_SOURCE='postgresql://root:secret@127.0.0.1:5434/tellmi_users_test?sslmode=disable' go test -count=1 -p 1 ./...
```

С `-p 1` зелёные все 5 пакетов, 3 прогона из 3. **Без `-p 1` dispatcher падает**
(`TestDispatchContinuesBatchAfterPoisonRow`, `TestConcurrentDispatchersPublishEachEventOnce`):
пакеты идут параллельно на одной базе, и integration-тесты `grpc/users` подкладывают свои
строки в `outbox_events`. Это изоляция тестов, а не баг кода.

**e2e** (`tellmi-tests/e2e`) ходят по gRPC прямо в users:8081 и posts:8082, а их порты наружу
не опубликованы, поэтому запуск в контейнере внутри сети стека:

```
docker run --rm --network tellmi-local -v "$PWD":/src -v "$(go env GOMODCACHE)":/go/pkg/mod \
  -w /src/tellmi-tests -e USERS_SERVICE_ADDRESS=tellmi-users:8081 -e POSTS_SERVICE_ADDRESS=tellmi-posts:8082 \
  -e 'DB_SOURCE=postgresql://root:secret@pg16:5432/tellmi_users?sslmode=disable' -e RBM_URL=amqp://guest:guest@rbm:5672/ \
  golang:1.26.5-alpine3.24 go test -count=1 -v ./e2e/
```

Результат: PASS, 5/5 (AdminGetUserById, RegisterLoginAndListUsers, AdminCreatePostFlow,
RegisterLoginCreatePostsFlow, UpdateUser).

## Нагрузка (loadtest/loadtest.js)

Скрипт жёстко бьёт в `http://tellmi.local` (ingress k8s). Прогнана копия, где отличается только
`BASE = http://localhost:8080` (gateway из run-local.sh). Сценарий тот же: 30s→20 VU, 60s→50 VU, 30s→0.
Телеметрия включена.

| Метрика | Значение |
|---|---|
| запросов | 73 493 (612 rps) |
| итераций | 30 946 (258/s) |
| checks | 100% (73 493 / 73 493) |
| http_req_duration avg / med | 42.5 ms / 31.1 ms |
| p(90) / p(95) | 77.2 ms / 100.3 ms |
| max | 8.9 s (единичный выброс) |
| http_req_failed | 11.1% (8 163), порог `<5%` **красный** |

`http_req_failed` красный из-за самого сценария, сервисы тут ни при чём: `GET /users/<uuid>` без токена
отдаёт 401, проверка сценария его допускает (`<500`), но k6 считает любой не-2xx ошибкой.
Все прочие ответы 200. Для сравнения после этапов 3–4 смотреть на rps, p95 и checks.

## golangci-lint (этап 1, `make lint-go`, v2.15.0, `.golangci.yml`)

Настроено на этапе 1, исправления на этапе 7. Находок до исправлений: 203
(pkg 66, posts 51, users 57, gateway 20, tests 9). По линтерам: revive 170, errcheck 19,
staticcheck 6, gofmt 5, ineffassign 2, govet 1, прочие 4.

Пути в командах выше даны для старой раскладки (`tellmi-users/`, `tellmi-tests/`); в монорепозитории
это `services/users/` и `tests/`.

## Этап 3 (структура сервисов), нагрузка

Тот же сценарий и та же копия скрипта (`BASE = http://localhost:8080`), стек из `make run`, телеметрия
включена. Для честного сравнения код этапа 2 пересобран и прогнан в тех же условиях, с хвостовыми
перцентилями (`--summary-trend-stats avg,med,p(95),p(99),p(99.9),max`).

| Прогон | rps | med | p95 | p99 | p99.9 | max |
|---|---|---|---|---|---|---|
| этап 2, №1 | 638 | 19.9 ms | 69.3 ms | 113 ms | 1.17 s | 42.5 s |
| этап 2, №2 | 609 | 19.0 ms | 67.6 ms | 105 ms | 1.11 s | 43.6 s |
| этап 3, №1 (холодный стек) | 605 | 18.5 ms | 69.0 ms | — | — | 46.4 s |
| этап 3, №2 | 607 | 19.6 ms | 65.9 ms | 103 ms | 1.14 s | 60 s |
| этап 3, №3 | 649 | 18.9 ms | 64.2 ms | 101 ms | 1.76 s | 42.7 s |

Разница между этапами в пределах разброса прогонов; checks 100% (в одном прогоне этапа 3 один запрос
упёрся в 60-секундный таймаут). `http_req_failed` ≈ 10–11% по той же причине, что и в базовой линии
(401 на `GET /users/<uuid>` без токена).

Хвост есть и на этапе 2, это не регресс: около 0,1% запросов дольше секунды, единичные — десятки секунд.
По логам gateway медленные только чтения через posts (`GET /categories`, `GET /posts`). Вероятная причина —
`pkg/clients` открывает новое gRPC-соединение с `WithBlock` на каждый вызов; разбирать на этапе 4 вместе с
клиентами. Цифры базовой линии этапа 0 (p95 100 мс, max 8.9 s) снимались без p99/p99.9 и на другом объёме
данных, поэтому сравнивать хвост стоит с прогонами этапа 2 выше.

## Этап 4 (sdk и RabbitMQ), нагрузка

Тот же сценарий и условия, что для этапа 3. Главное изменение для нагрузки: `pkg/clients` больше не
открывает gRPC-соединение на каждый вызов, а держит одно на клиента.

| Прогон | rps | med | p95 | p99 | p99.9 | max |
|---|---|---|---|---|---|---|
| этап 3 (лучший из трёх) | 649 | 18.9 ms | 64.2 ms | 101 ms | 1.76 s | 42.7 s |
| этап 4, №1 | 1602 | 11.9 ms | 44.2 ms | 77.2 ms | 130 ms | 387 ms |
| этап 4, №2 | 1555 | 12.6 ms | 44.6 ms | 78.1 ms | 124 ms | 212 ms |

checks 100%. Пропускная способность выросла примерно в 2,5 раза, хвост в секунды и десятки секунд
исчез: он действительно шёл от установки соединения на каждый запрос.

## Этап 5 (данные), нагрузка

Тот же сценарий. Кэш ленты теперь работает и при числе постов меньше 300 (локально около 60).

| Прогон | rps | med | p95 | p99 | p99.9 | max |
|---|---|---|---|---|---|---|
| этап 4 (лучший) | 1602 | 11.9 ms | 44.2 ms | 77.2 ms | 130 ms | 387 ms |
| этап 5 | 1976 | 10.3 ms | 32.9 ms | 66.9 ms | 117 ms | 206 ms |

checks 100%.

## Этап 8 (итог)

Всё на ветке `refactor/08-final`, стек пересобран из неё (`make build`, `make run`).

| Проверка | Этап 0 | Итог |
|---|---|---|
| `go build` / `go vet` | ok | ok |
| golangci-lint | не настроен (203 находки при включении) | 0 (doc-комментарии исключены в `.golangci.yml`) |
| Go-тесты | users FAIL (чужая база на 5432), gateway и posts без тестов | всё ok с `-race`; добавлены тесты gateway и posts |
| e2e | 5/5 | 7/7 |
| web lint | 4 ошибки, 10 предупреждений | 0 |
| web build / tsc | ok | ok |
| Playwright smoke | нет | 5/5 |
| CI | вложенный workflow, GitHub его не запускал | `.github/workflows/ci.yml` (ещё не запускался) |

Users-тесты: `make test-db`, затем `DB_SOURCE=postgresql://root:secret@127.0.0.1:5434/tellmi_users_test?sslmode=disable make test`.

| Прогон | rps | med | p95 | p99 | p99.9 | max |
|---|---|---|---|---|---|---|
| этап 2 (до правок клиентов) | 638 | 19.9 ms | 69.3 ms | 113 ms | 1.17 s | 42.5 s |
| этап 8 | 1919 | 10.4 ms | 34.0 ms | 68.8 ms | 115 ms | 339 ms |

checks 100%. `http_req_failed` здесь ≈ 10% по той же причине, что и в базовой линии.

Потом порог починен в самом сценарии: `GET /users/<uuid>` без токена помечен
`http.expectedStatuses(200, 401, 404)`, а 5xx и таймауты по-прежнему считаются ошибкой.
Прогон с `-e BASE_URL=http://localhost:8080`: 1869 rps, p95 34.1 ms, `http_req_failed` 0%, все пороги
зелёные. Проба с остановленным posts: `http_req_failed` 89%, порог красный, как и должен.
