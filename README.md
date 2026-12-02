# gateway-be

HTTP-вход для фронта. Проверяет JWT из cookie, кладёт `user_id` в gRPC metadata и проксирует запрос в сервисы по gRPC (через [grpc-gateway](https://github.com/grpc-ecosystem/grpc-gateway)). Ручек в Go не пишем — маршруты описаны в proto.

**Proto-контракты живут только здесь.** Сервисы (users-be и др.) не держат свои копии proto, а импортируют сгенерированный код из `github.com/Game-WW/gateway-be/gen/...`.

## Структура

```
proto/                        — наши контракты (единственный источник правды)
  users/                      — всё, что обслуживает users-be (одна папка = один бэкенд = один gRPC-сервис)
    users.proto               — service UsersService: все rpc с маршрутами + шапка Swagger
    auth.proto                — сообщения для /auth/*
    user.proto                — сообщения для /users/profile/{id}
    identity.proto            — сообщения для /identities (способы входа)
third_party/                  — чужие proto, нужны только для компиляции, не трогаем
  google/api/                 — аннотации google.api.http
  protoc-gen-openapiv2/       — аннотации для Swagger
gen/                          — сгенерированный Go-код (коммитим — его импортируют сервисы)
docs/openapi/api.swagger.json — сгенерированный Swagger (коммитим — встраивается в бинарник)
docs/docs.go                  — отдаёт Swagger UI на /docs
```

`gen/` и `docs/openapi/` руками не редактируем — `buf generate` перезаписывает их целиком.

## Установка инструментов (один раз)

```powershell
go install github.com/bufbuild/buf/cmd/buf@latest
go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest
go install github.com/grpc-ecosystem/grpc-gateway/v2/protoc-gen-grpc-gateway@v2.32.0
go install github.com/grpc-ecosystem/grpc-gateway/v2/protoc-gen-openapiv2@v2.32.0
```

Бинарники ставятся в `%USERPROFILE%\go\bin` — эта папка должна быть в `PATH`.

## Генерация

Из корня `gateway-be`:

```powershell
buf generate
```

Одна команда создаёт всё:

| Плагин | Что генерирует |
|---|---|
| `protoc-gen-go` | `gen/**/*.pb.go` — сообщения |
| `protoc-gen-go-grpc` | `gen/**/*_grpc.pb.go` — gRPC-клиент и интерфейс сервера |
| `protoc-gen-grpc-gateway` | `gen/**/*.pb.gw.go` — HTTP→gRPC прокси |
| `protoc-gen-openapiv2` | `docs/openapi/api.swagger.json` — Swagger по всем proto сразу |

Настройки — в `buf.gen.yaml`. Неочевидное там:

- `inputs: directory: proto` — генерим только наши proto, без `third_party`.
- `strategy: all` у openapiv2 — иначе buf вызывает плагин отдельно на каждую папку, и `allow_merge` теряет половину спеки.
- `json_names_for_fields=false` — поля в Swagger в `snake_case`, как реально отдаёт gateway (`UseProtoNames` в `internal/proxy/mux.go`).
- `openapi_naming_strategy=simple` — типы в Swagger называются `User`, `Status`, а не `usersUser`, `rpcStatus`: фронт генерирует из них TS-типы.
- `disable_default_errors=true` — без общего ответа `default`, ошибки перечисляем у каждой ручки явно.

После генерации: `go build ./...` — компилятор покажет, если что-то сломалось.

## Как добавить ручку

1. В `service` нужного бэкенда (`proto/<бэкенд>/<бэкенд>.proto`) добавить rpc с HTTP-маршрутом и описанием для Swagger. Сообщения — в файл по теме рядом (тот же `package`):

   ```proto
   rpc GetStats(GetStatsRequest) returns (GetStatsResponse) {
     option (google.api.http) = {get: "/api/v1/users/stats"};
     option (grpc.gateway.protoc_gen_openapiv2.options.openapiv2_operation) = {
       tags: "users"
       summary: "Статистика игрока"
       responses: {
         key: "401"
         value: {
           description: "Нет cookie access_token"
           schema: {json_schema: {ref: ".google.rpc.Status"}}
           examples: {
             key: "application/json"
             value: "{\"code\": 16, \"message\": \"unauthenticated\", \"details\": []}"
           }
         }
       }
     };
   }
   ```

   - Путь всегда с `/api/v1/...`.
   - Всё, кроме `/api/v1/auth/*`, автоматически закрыто `middleware.Auth` — `user_id` придёт в сервис в metadata `x-user-id`.
   - Тело запроса для POST/PUT: `body: "*"` в `google.api.http`.
   - Отдать фронту не обёртку, а одно поле ответа: `response_body: "<поле>"` (как у `/users/profile/{id}`).
   - Перечислить **все** ошибки ручки (обычно 401/404 и 500) — общего `default` нет (`disable_default_errors=true` в `buf.gen.yaml`).
   - У каждой ошибки — `schema` с `ref: ".google.rpc.Status"` (так реально выглядит тело: `{code, message, details}`; без неё Swagger покажет `string`) и `examples` с реальными `code`/`message`, которые возвращает сервис.
   - `tags` — группа в Swagger UI.
   - Поля, которые есть в ответе всегда, помечать `[(google.api.field_behavior) = REQUIRED]` — иначе в Swagger (и в сгенерированных типах фронта) все поля необязательные. Может отсутствовать — `optional`.
   - Комментарий вплотную над `message`/полем/rpc попадает в Swagger как описание — пишем его для фронта. Служебные комментарии отделяем пустой строкой. Сами группы объявлены в `openapiv2_swagger` в `users.proto`.

2. `buf generate`.
3. Реализовать метод в сервисе (см. ниже). В gateway Go-код не меняется.

Новый **бэкенд** (не ручка) — это ещё: новая папка `proto/<бэкенд>/` со своим `package` и одним `service`, адрес в `internal/config`, `client.NewConn` в `cmd/gateway/main.go` и `Register<Бэкенд>ServiceHandler` в `internal/proxy/mux.go`.

## Как сервис получает контракт

Сервис импортирует сгенерированный код как Go-зависимость:

```go
import userspb "github.com/Game-WW/gateway-be/gen/users"
```

**После изменения proto:**

1. В gateway-be: `buf generate` → commit → push.
2. В сервисе: `go get github.com/Game-WW/gateway-be@<commit>` → компилятор покажет, что не реализовано.

## Контракт metadata

Через metadata, а не через тело, ходят данные, которые на HTTP-стороне живут в cookie и заголовках. Gateway пропускает **только** перечисленные ключи (`incomingHeaders` в `internal/proxy/mux.go`), остальное режется — подделать `x-user-id` снаружи нельзя.

| Направление | Ключ | Откуда / куда |
|---|---|---|
| запрос | `x-user-id` | из JWT в cookie `access_token` (ставит `middleware.Auth`) |
| запрос | `authorization` | заголовок `Authorization` (id_token провайдера на `/auth/login/{provider}` и `POST /identities/{provider}`) |
| запрос | `x-refresh-token` | cookie `refresh_token` |
| запрос | `x-user-agent` | заголовок `User-Agent` |
| запрос | `x-forwarded-for` | IP клиента (ставит grpc-gateway) |
| ответ | `x-access-token` | → cookie `access_token`, `Max-Age` из `exp` токена |
| ответ | `x-refresh-token` | → cookie `refresh_token`, 30 дней |
| ответ | `x-logout` | → очистить обе cookie |

Metadata ответа наружу не отдаётся — токены уходят только в `HttpOnly` cookie.

## Swagger

Запустить gateway и открыть **http://localhost:8080/docs**.

- Спека: `GET /docs/api.swagger.json`.
- Логин: **Authorize** → `Bearer <google id_token>` → `POST /auth/login/{provider}` с `provider = google` → **Execute**. Браузер сохранит cookie, дальше остальные ручки работают как есть.
- Если уже залогинен на фронте — cookie для `localhost` общие для всех портов, `/users/profile/{id}` вернёт профиль по UUID в пути.
- Привязать способ входа: уже залогинен (cookie есть) → **Authorize** → `Bearer <id_token привязываемого провайдера>` → `POST /identities/{provider}`.

Общая шапка Swagger (название, группы, схема авторизации) — опция `openapiv2_swagger` в `proto/users/users.proto`. Описания ручек — `openapiv2_operation` рядом с каждой rpc.

## Почему `third_party`, а не `deps` в buf.yaml

Обычно googleapis и аннотации openapiv2 тянутся из `buf.build` через `deps:`, но он отвечает нам `403 Forbidden`. Поэтому файлы скачаны с GitHub:

- `third_party/google/api/{annotations,http,field_behavior}.proto` — из [googleapis](https://github.com/googleapis/googleapis/tree/master/google/api)
- `third_party/protoc-gen-openapiv2/options/{annotations,openapiv2}.proto` — из [grpc-gateway v2.32.0](https://github.com/grpc-ecosystem/grpc-gateway/tree/v2.32.0/protoc-gen-openapiv2/options)

При обновлении grpc-gateway — обновить и эти два файла с того же тега.

## Запуск

```powershell
cp .env.example .env
go run ./cmd/gateway
```

| Переменная | По умолчанию | |
|---|---|---|
| `PORT` | `8080` | |
| `JWT_SECRET` | — | ≥ 32 символов, совпадает с users-be |
| `USERS_GRPC_ADDR` | `127.0.0.1:50051` | именно `127.0.0.1`: на Windows `localhost` резолвится >5 с на первом gRPC-соединении |
| `GAMES_GRPC_ADDR` | `127.0.0.1:8082` | Для адресов за пределами loopback gateway использует TLS |
| `ALLOWED_ORIGINS` | — | адрес фронта, например `http://localhost:8081` |
| `COOKIE_SECURE` | `true` | Флаг `Secure` у cookie: только по HTTPS. Для локальной разработки по `http://` явно укажите `false`; в production оставьте `true` и обеспечьте HTTPS для gateway. `HttpOnly` всегда включён. |
