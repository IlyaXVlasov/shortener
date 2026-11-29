# URL Shortener

Сервис сокращения ссылок. Данные живут в памяти процесса, БД не нужна.
Пользователь определяется по подписанной cookie (HMAC-SHA256).

## Запуск

```bash
go run ./cmd/shortener
```

Сервер поднимется на http://localhost:8080.

## Тесты

```bash
go test ./...
```

## API

### POST /api/shorten

```bash
curl -i -X POST http://localhost:8080/api/shorten \
  -H "Content-Type: application/json" \
  -d '{"url":"https://example.com/some/long/path"}'
```

Ответ:

```json
{ "result": "http://localhost:8080/abc123" }
```

Если cookie `user_id` нет или подпись не бьётся — сервер выдаст новую cookie
в заголовке `Set-Cookie`. Если cookie есть, но id в ней отсутствует — 401.

### GET /{id}

Редирект на исходный URL (307 Temporary Redirect). Для неизвестного id — 404.

### GET /api/user/urls

Список ссылок текущего пользователя:

```json
[
  {
    "short_url": "http://localhost:8080/abc123",
    "original_url": "https://example.com/some/long/path"
  }
]
```

- нет ссылок → 204 No Content
- cookie есть, но без id → 401 Unauthorized

## Структура

```
cmd/shortener   — точка входа
internal/app    — http-хендлеры
internal/auth   — cookie + подпись
internal/storage — in-memory хранилище
```
