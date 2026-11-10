# Команды

Полный справочник команд express-botx.

## Обзор

| Команда | Описание |
|---------|----------|
| `send` | Отправить сообщение и/или файл в чат |
| `api` | Отправить произвольный HTTP-запрос к BotX API |
| `enqueue` | Положить сообщение в очередь для асинхронной отправки |
| `serve` | Запустить HTTP-сервер (API + вебхуки) |
| `worker` | Читать сообщения из очереди и отправлять в BotX API |
| `bot ping` | Проверить авторизацию и доступность API |
| `bot info` | Показать информацию о боте |
| `bot token get` | Получить токен бота (из кеша или API) |
| `bot token refresh` | Принудительно обновить токен и записать в кеш |
| `bot token clear` | Удалить закешированный токен |
| `chats list` | Показать список чатов бота |
| `chats info` | Показать детальную информацию о чате: создатель, участники, админы |
| `chats create` | Создать групповой чат |
| `chats create-link` | Создать ссылку-приглашение в чат (бот — администратор) |
| `chats add-user` | Добавить участников в чат |
| `chats remove-user` | Удалить участников из чата |
| `chats add-admin` | Сделать участников админами чата |
| `user search` | Найти пользователя по email, HUID или AD-логину |
| `config bot add\|rm\|list` | Управление ботами в конфиге |
| `config chat add\|set\|import\|rm\|list` | Управление алиасами чатов |
| `config apikey add\|rm\|list` | Управление API-ключами сервера |
| `config show` | Показать путь к конфигу и сводку |
| `config edit` | Открыть конфиг в редакторе с валидацией |
| `config validate` | Проверить конфиг: синтаксис, поля, форматы, ссылки |

## Общие флаги

Доступны для большинства команд:

```
--host          хост сервера eXpress
--bot-id        ID бота (UUID)
--bot           имя бота из конфига
--secret        секрет бота (литерал, env:VAR или vault:path#key)
--token         токен бота (альтернатива --secret)
--config        путь к файлу конфигурации
--no-cache      отключить кэширование токена
--format        формат вывода: text или json (по умолчанию: text)
--all / -A      итерировать все боты из конфига (bot ping/info/token, chats list, config chat import)
-v / -vv / -vvv уровень подробности логирования
```

---

## send

Отправляет сообщение в чат через BotX API.

### Примеры

```bash
# Текст как аргумент
express-botx send "Сборка #42 прошла успешно"

# Из файла
express-botx send --body-from report.txt

# Из stdin
echo "Deploy OK" | express-botx send

# С файлом-вложением
express-botx send --file report.pdf "Отчёт за март"

# С mentions (BotX wire-формат)
express-botx send --mentions '[{"mention_id":"aaa-bbb","mention_type":"user","mention_data":{"user_huid":"xxx","name":"Иван"}}]' \
  "@{mention:aaa-bbb} Привет!"

# С inline mentions (автоматический парсинг)
express-botx send "Привет, @mention[email:user@company.ru]!"
express-botx send "Задача для @mention[email:user@company.ru;Иван%20Петров]"
express-botx send "@mention[all] Внимание!"
express-botx send "Проверь @mention[huid:f16cdc5f-6366-5552-9ecd-c36290ab3d11;Иван]"

# Inline mentions + raw mentions одновременно
express-botx send --mentions '[{"mention_id":"aaa-bbb","mention_type":"user","mention_data":{"user_huid":"xxx","name":"Иван"}}]' \
  "@{mention:aaa-bbb} и @mention[email:other@company.ru] — готово"

# Отключить парсинг inline mentions
express-botx send --no-parse "Текст с @mention[email:...] останется как есть"

# Файл из stdin
cat image.png | express-botx send --file - --file-name image.png

# Все параметры через флаги (без конфига)
express-botx send --host express.company.ru --bot-id UUID --secret KEY --chat-id UUID "Hello"
```

При успехе (один чат) утилита завершается молча (exit 0). Ошибки выводятся в stderr (exit 1).

**Несколько чатов.** `--chat-id` принимает список через запятую
(`--chat-id a,b,c`) → сообщение отправляется во все чаты (fan-out, best-effort).
В human-выводе печатается по строке на чат (`chat: sync_id` или `chat: ERROR ...`);
`--format json` отдаёт единый `MultiSendResponse`
(`{"ok":..,"results":[{chat,sync_id}],"errors":[{chat,error}]}`). Exit-код ≠0
только если упали **все** чаты (частичный отказ — exit 0).

### Флаги

```
--chat-id       UUID или алиас чата; список через запятую (a,b,c) — fan-out; опционально при наличии default
--body-from     прочитать сообщение из файла
--file          путь к файлу-вложению (или - для stdin)
--file-name     имя файла (обязательно при --file -)
--status        статус уведомления: ok или error (по умолчанию: ok)
--silent        без push-уведомления получателю
--stealth       стелс-режим (сообщение видно только боту)
--force-dnd     доставить даже при DND
--no-notify     не отправлять уведомление вообще
--metadata      произвольный JSON для notification.metadata
--mentions      JSON-массив mentions в wire-формате BotX API
--no-parse      отключить парсинг inline @mention[...] в тексте
```

Поле `--mentions` принимает JSON-массив в формате BotX API. Текст сообщения должен уже содержать
соответствующие placeholder'ы (`@{mention:...}`, `@@{mention:...}`, `##{mention:...}`).
Если JSON невалиден или не является массивом, команда завершится с ошибкой.

### Inline mentions

По умолчанию parser включён и ищет в тексте сообщения токены `@mention[...]`.
Поддерживаемый синтаксис:

- `@mention[email:<email>]` — mention по email (выполняется lookup пользователя);
- `@mention[email:<email>;<display_name>]` — с явным display name (URL-encoded);
- `@mention[huid:<uuid>]` — mention по HUID (без lookup);
- `@mention[huid:<uuid>;<display_name>]` — с явным display name;
- `@mention[all]` — broadcast mention на весь чат.

Parser заменяет найденные токены на BotX placeholder'ы (`@{mention:<id>}`) и добавляет
соответствующие записи в массив mentions. Если указаны и `--mentions`, и inline токены,
массивы объединяются: raw mentions остаются без изменений, parsed mentions дописываются в конец.

При ошибке парсинга или lookup токен остаётся в тексте как есть, сообщение всё равно отправляется.

Флаг `--no-parse` отключает парсинг: токены `@mention[...]` остаются в тексте без изменений.

---

## api

Отправляет произвольный HTTP-запрос к eXpress BotX API с автоматической аутентификацией. Поддерживает JSON-тело через `-f`/`-F`, raw body через `--input`, multipart-загрузку через `--input @file`, фильтрацию ответа через jq-выражения (`-q`).

### Примеры

```bash
# GET-запрос
express-botx api /api/v3/botx/chats/list

# GET с query-параметрами
express-botx api '/api/v3/botx/chats/info?group_chat_id=<UUID>'

# POST с JSON-телом из полей
express-botx api -X POST /api/v3/botx/chats/create -f name=test -f chat_type=group_chat

# POST с JSON-телом из файла (raw mode)
express-botx api -X POST /api/v4/botx/notifications/direct \
  --input payload.json -H 'Content-Type: application/json'

# POST raw body с кастомным Content-Type
express-botx api -X POST /api/v3/botx/smartapps/event \
  --input event.xml -H 'Content-Type: application/xml'

# Загрузить файл (multipart)
express-botx api -X POST /api/v3/botx/files/upload \
  --input @photo.jpg \
  -f group_chat_id=<UUID> -f file_name=photo.jpg -f mime_type=image/jpeg

# Скачать файл
express-botx api '/api/v3/botx/files/download?group_chat_id=<UUID>&file_id=<UUID>' > photo.jpg

# Фильтрация через jq
express-botx api /api/v3/botx/chats/list -q '.result[].name'

# Показать заголовки ответа
express-botx api -i /api/v3/botx/chats/list
```

При HTTP 2xx — exit 0. При non-2xx — тело ответа выводится в stdout, exit 1. Ошибки валидации и auth выводятся в stderr (exit 1, stdout пустой).

### Флаги

```
-X, --method     HTTP-метод (авто: POST при -f/-F/--input, иначе GET)
-f, --field      строковое поле для JSON-тела (key=value, повторяемый)
-F               типизированное поле: true/false → bool, числа → number, @file → содержимое
-H, --header     дополнительный HTTP-заголовок (key:value, повторяемый)
--input          файл с телом запроса (- для stdin, @file для multipart)
--part-name      имя multipart-part для бинарного файла (по умолчанию: content)
-q, --jq         jq-выражение для фильтрации JSON-ответа
-i, --include    показать HTTP-статус и заголовки ответа
--timeout        таймаут запроса (перезаписывает значение из конфига)
--silent         подавить вывод тела ответа
```

### Режимы тела запроса

| Режим | Флаги | Content-Type |
|-------|-------|-------------|
| JSON | `-f`/`-F` | `application/json` (авто) |
| Raw | `--input file` / `--input -` | `application/json`, если тело — валидный JSON-объект или массив; иначе не выставляется — задать через `-H` |
| Multipart | `--input @file` [+ `-f`] | `multipart/form-data` (авто) |

`-f`/`-F` и `--input` (без `@`) взаимоисключающие. `-F` запрещён в multipart-режиме.

---

## enqueue

Кладёт сообщение в очередь (RabbitMQ / Kafka) вместо прямой отправки в BotX API. Требует сборки с соответствующим build tag.

### Примеры

```bash
# Direct mode — по UUID бота и чата
express-botx enqueue --bot-id BOT-UUID --chat-id CHAT-UUID "Hello"

# Catalog mode — по алиасам из local catalog cache
express-botx enqueue --routing-mode catalog --bot alerts --chat-id deploy "Deploy OK"

# Mixed mode (default) — UUID если указаны, иначе алиасы
express-botx enqueue --chat-id deploy "Hello"

# Из файла / stdin (аналогично send)
express-botx enqueue --body-from report.txt
echo "OK" | express-botx enqueue --bot-id UUID --chat-id UUID

# С файлом-вложением
express-botx enqueue --file report.pdf --bot-id UUID --chat-id UUID "Отчёт"

# С mentions (BotX wire-формат)
express-botx enqueue --mentions '[{"mention_id":"aaa-bbb","mention_type":"user","mention_data":{"user_huid":"xxx","name":"Иван"}}]' \
  --bot-id UUID --chat-id UUID "@{mention:aaa-bbb} Привет!"

# С inline mentions
express-botx enqueue --bot-id UUID --chat-id UUID "Привет, @mention[email:user@company.ru]!"

# Отключить парсинг inline mentions
express-botx enqueue --no-parse --bot-id UUID --chat-id UUID "Текст с @mention[email:...] как есть"
```

При успехе выводит `request_id` по строке на чат (text) или единый
`{"ok":..,"results":[{chat,request_id,queued:true}],"errors":[{chat,error}]}`
(json). Exit-код ≠0 возвращается только если **ни один** чат не поставлен в
очередь (аналогично 502 all-fail у сервера).

**Несколько чатов.** `--chat-id` принимает список через запятую → в очередь
кладётся **N отдельных сообщений** (по одному на чат, expand на стороне
producer), выводится N `request_id`. Так каждый чат ретраится/подтверждается
независимо, без дублей; worker при этом не меняется («один чат = одно
сообщение»). Валидация/резолвинг маршрута — «всё или ничего»: если хоть один
чат в списке не проходит (не UUID в direct-режиме, неизвестный alias), команда
завершается ошибкой **до** публикации чего-либо, поэтому повтор не создаёт
дублей на уже успешных чатах. Сама публикация — best-effort: сбой брокера на
одном чате не отменяет остальные, а попадает в `errors[]`.

### Флаги

```
--routing-mode   direct | catalog | mixed (по умолчанию: mixed)
--bot-id         UUID бота (direct routing)
--bot            алиас бота из catalog (catalog/mixed)
--chat-id        UUID или алиас чата; список через запятую (a,b,c) — N сообщений в очередь
--body-from      прочитать сообщение из файла
--file           путь к файлу-вложению (или - для stdin)
--file-name      имя файла (обязательно при --file -)
--status         статус уведомления: ok или error (по умолчанию: ok)
--silent         без push-уведомления
--stealth        стелс-режим
--force-dnd      доставить при DND
--no-notify      без уведомления
--metadata       JSON для notification.metadata
--mentions       JSON-массив mentions в wire-формате BotX API
--no-parse       отключить парсинг inline @mention[...] в тексте
```

Поле `--mentions` принимает JSON-массив в формате BotX API. Текст сообщения должен уже содержать
соответствующие placeholder'ы (`@{mention:...}`, `@@{mention:...}`, `##{mention:...}`).
Если JSON невалиден или не является массивом, команда завершится с ошибкой.

Inline mentions (`@mention[...]`) поддерживаются аналогично команде `send`. Парсинг включён
по умолчанию, отключается через `--no-parse`. В очередь публикуются уже нормализованные
`message` и merged `mentions`.

### Режимы маршрутизации (routing modes)

| Режим | Описание |
|-------|----------|
| `direct` | Producer получает `--bot-id` и `--chat-id` (UUID) и публикует без проверки. Не нужен catalog. |
| `catalog` | Алиасы (`--bot`, `--chat-id` по имени) резолвятся через локальный snapshot каталога. |
| `mixed` | Если указаны UUID — работает как `direct`. Если алиасы — через catalog. Рекомендуемый default. |

---

## serve

Запускает HTTP-сервер с эндпоинтами для отправки сообщений и приёма вебхуков.

### Примеры

```bash
express-botx serve --config config.yaml
express-botx serve --config config.yaml --listen :9090
express-botx serve --config config.yaml --api-key env:MY_API_KEY
```

### Эндпоинты

| Метод | Путь | Описание |
|-------|------|----------|
| `GET` | `/healthz` | Проверка здоровья |
| `POST` | `{basePath}/send` | Отправка сообщения (JSON / multipart) |
| `POST` | `{basePath}/alertmanager` | Приём вебхуков от Alertmanager |
| `POST` | `{basePath}/grafana` | Приём вебхуков от Grafana |
| `POST` | `{basePath}/gitlab` | Приём вебхуков GitLab — любые события, фильтры + шаблоны (авторизация: `X-Gitlab-Token`) |

Все `POST`-эндпоинты требуют авторизации: `Authorization: Bearer <key>` или `X-API-Key: <key>`. Исключение — `/gitlab`, который авторизуется по заголовку `X-Gitlab-Token` и включается только при наличии секции `server.gitlab`.

### serve --enqueue (асинхронный режим)

Переводит HTTP `/send` в асинхронный режим: вместо прямой отправки публикует задание в очередь и возвращает `202 Accepted`.

```bash
express-botx serve --enqueue --config config.yaml
```

Ответ в async-режиме — единый `MultiSendResponse` c кодом `202` (по одному
`results`-элементу на чат; `chat_id` через запятую раскрывается в N сообщений в
очереди):

```json
{"ok": true,
 "results": [{"chat": "deploy", "request_id": "0d6d7f87-0a2f-4c5b-b0d4-4d0b705a77e2", "queued": true}]}
```

HTTP payload расширяется полями `routing_mode` и `bot_id` для direct routing:

```json
{"routing_mode": "direct", "bot_id": "bot-uuid", "chat_id": "chat-uuid", "message": "deploy ok"}
```

### Поля HTTP payload

Эндпоинт `/send` принимает `application/json` и `multipart/form-data`. Основные поля:

| Поле | Тип | Описание |
|------|-----|----------|
| `chat_id` | string | UUID или алиас чата, через запятую — несколько. Можно передать в query `?chat_id=` (см. ниже); без него — чат по умолчанию |
| `message` | string | Текст сообщения |
| `file` | object | Вложение: `{"name": "...", "data": "base64..."}` |
| `status` | string | `ok` или `error` (по умолчанию: `ok`) |
| `metadata` | JSON | Произвольный JSON для `notification.metadata` |
| `mentions` | JSON array | Массив mentions в wire-формате BotX API |
| `opts` | object | Опции доставки: `silent`, `stealth`, `force_dnd`, `no_notify` |

`text` принимается как синоним `message` и используется, только когда `message` пустое.

### `chat_id` в query

Если отправитель не может положить `chat_id` в тело, его можно передать в URL:
`POST /api/v1/send?chat_id=<uuid|алиас>`. Порядок выбора чата: `chat_id` из тела →
`chat_id` из query → чат по умолчанию.

- Если `chat_id` задан и в теле, и в query, оба должны называть одни и те же чаты
  (сравнение буквальное, порядок не важен; алиас и UUID одного чата считаются
  разными значениями). Иначе `400`.
- Пустой `?chat_id=` (или `?chat_id=,,`) — `400`, а не откат на чат по умолчанию,
  как у вебхуков `/grafana` и `/alertmanager`.
- Список через запятую (`?chat_id=a,b`) работает так же, как в теле: fan-out.
  Повторённый параметр (`?chat_id=a&chat_id=b`) не объединяется: берётся первый,
  как у вебхуков.
- Скоуп ключа применяется так же, как к чату из тела: чат вне `chats` ключа даёт `403`.

```bash
curl -X POST 'http://localhost:8080/api/v1/send?chat_id=deploy' \
    -H "Authorization: Bearer <api-key>" \
    -H "Content-Type: application/json" \
    -d '{"text": "Deploy completed"}'

curl -X POST 'http://localhost:8080/api/v1/send?chat_id=deploy' \
    -H "Authorization: Bearer <api-key>" \
    -F text="See attached report" \
    -F file=@report.txt
```

Пример с mentions через HTTP API:

```bash
curl -X POST http://localhost:8080/api/v1/send \
    -H "Authorization: Bearer <api-key>" \
    -H "Content-Type: application/json" \
    -d '{
      "chat_id": "CHAT-UUID",
      "message": "@{mention:aaa-bbb} Deploy completed",
      "mentions": [{"mention_id":"aaa-bbb","mention_type":"user","mention_data":{"user_huid":"xxx","name":"Иван"}}]
    }'
```

Поле `mentions` принимает JSON-массив в формате BotX API. Текст сообщения должен уже содержать
соответствующие placeholder'ы (`@{mention:...}`, `@@{mention:...}`, `##{mention:...}`).
При multipart-запросе `mentions` передаётся как строковое JSON-поле формы.

### Inline mentions в HTTP API

По умолчанию parser включён для HTTP-запросов. Токены `@mention[...]` в поле `message`
автоматически парсятся и нормализуются в BotX wire-format. Синтаксис аналогичен CLI (см. `send`).

Пример с inline mention:

```bash
curl -X POST http://localhost:8080/api/v1/send \
    -H "Authorization: Bearer <api-key>" \
    -H "Content-Type: application/json" \
    -d '{
      "chat_id": "CHAT-UUID",
      "message": "Привет, @mention[email:user@company.ru]!"
    }'
```

Отключение парсинга через query parameter `?no_parse=true`:

```bash
curl -X POST 'http://localhost:8080/api/v1/send?no_parse=true' \
    -H "Authorization: Bearer <api-key>" \
    -H "Content-Type: application/json" \
    -d '{
      "chat_id": "CHAT-UUID",
      "message": "Текст с @mention[email:...] останется как есть"
    }'
```

При ошибке парсинга или lookup сообщение всё равно отправляется (HTTP 200), токен остаётся в тексте.

---

## worker

Читает сообщения из очереди, отправляет в BotX API, публикует результаты в reply queue.

### Примеры

```bash
# Запуск worker'а
express-botx worker --config config.yaml

# С health check HTTP-сервером
express-botx worker --config config.yaml --health-listen :8081

# Без публикации каталога
express-botx worker --config config.yaml --no-catalog-publish
```

По умолчанию worker публикует routing catalog в отдельную queue/topic, чтобы producer'ы могли резолвить алиасы.

### Флаги

```
--health-listen       адрес для health check сервера (например, :8081)
--no-catalog-publish  отключить публикацию каталога
```

### Health check

При `--health-listen` worker поднимает HTTP-сервер:

| Метод | Путь | Описание |
|-------|------|----------|
| `GET` | `/healthz` | 200 если consumer подключён к брокеру, 503 иначе |
| `GET` | `/readyz` | 200 когда worker готов принимать сообщения, 503 при startup/shutdown |

---

## bot

### bot ping

Проверяет авторизацию и доступность API:

```bash
express-botx bot ping
express-botx bot ping --bot prod

# Проверить все боты из конфига
express-botx bot ping --all
express-botx bot ping -A --format json
```

При `--all` / `-A` итерирует все боты из конфига и выводит статус каждого. Текстовый формат: `botname: OK 123ms` или `botname: FAIL reason`. JSON: массив объектов с полями `name`, `status`, `elapsed_ms`, `error`. Exit code ненулевой, если хотя бы один бот недоступен. Флаг `--all` несовместим с `--bot`, `--host`, `--bot-id`, `--secret`, `--token`.

### bot info

Показывает информацию о боте:

```bash
express-botx bot info
express-botx bot info --bot prod --format json

# Информация по всем ботам
express-botx bot info --all
express-botx bot info -A --format json
```

При `--all` / `-A` выводит таблицу (text) или массив (json) с информацией по каждому боту из конфига. Флаг `--all` несовместим с `--bot`, `--host`, `--bot-id`, `--secret`, `--token`.

### bot token get

Получает токен бота. По умолчанию возвращает закешированный токен, если он есть; иначе запрашивает новый через API и кеширует.

```bash
# Из кеша или API
express-botx bot token get --bot prod

# Всегда запросить свежий (bypass кеша), но обновить кеш
express-botx bot token get --bot prod --fresh

# Использование в скриптах
TOKEN=$(express-botx bot token get --bot prod)

# Статический токен — возвращает как есть
express-botx bot token get --bot token-bot

# Токены всех ботов
express-botx bot token get --all
express-botx bot token get -A --format json
```

Флаг `--fresh` заставляет обойти кеш и запросить токен из API, при этом новый токен сохраняется в кеш. При `--all` / `-A` выводит токены всех ботов. Флаг `--all` несовместим с `--bot`, `--host`, `--bot-id`, `--secret`, `--token`.

### bot token refresh

Принудительно обновляет токен: всегда запрашивает новый через API и записывает в кеш. Не работает для ботов со статическим токеном.

```bash
express-botx bot token refresh --bot prod
express-botx bot token refresh --all
express-botx bot token refresh -A --format json
```

### bot token clear

Удаляет закешированный токен. Для ботов со статическим токеном или при отключённом кеше — no-op.

```bash
express-botx bot token clear --bot prod
express-botx bot token clear --all
```

---

## chats

### chats list

```bash
express-botx chats list
express-botx chats list --bot prod --format json

# Чаты всех ботов
express-botx chats list --all
express-botx chats list -A --format json
```

При `--all` / `-A` собирает чаты со всех ботов из конфига. В текстовом формате группирует по боту, в JSON добавляет поле `bot_name` к каждой записи. Чаты от успешных ботов выводятся даже если другие боты упали. Флаг `--all` несовместим с `--bot`, `--host`, `--bot-id`, `--secret`, `--token`.

### chats info

```bash
express-botx chats info --chat-id UUID
express-botx chats info --chat-id alerts
express-botx chats info --chat-id alerts --format json
```

Данные берутся из `GET /api/v3/botx/chats/info`, поэтому бот должен состоять в чате.
Выводит `creator` (HUID создателя), `inserted_at` и участников с `user_huid`,
`user_kind` (`cts_user`, `botx`, …) и `admin`. В тексте HUID ботов из конфига
подписаны их именами. JSON — поле `result` ответа BotX, разобранное в фиксированную схему:

```json
{
  "group_chat_id": "aaaaaaaa-…",
  "name": "alerts-demo",
  "description": "…",
  "chat_type": "group_chat",
  "creator": "bbbbbbbb-…",
  "inserted_at": "2026-10-12T10:39:44.975219Z",
  "updated_at": "2026-10-12T10:39:44.975219Z",
  "shared_history": false,
  "members": [
    {"user_huid": "dddddddd-…", "user_kind": "cts_user", "admin": false, "server_id": "…"},
    {"user_huid": "bbbbbbbb-…", "user_kind": "botx", "admin": true, "server_id": "…"}
  ]
}
```

Контракт JSON: `group_chat_id`, `name`, `chat_type`, `shared_history` и
`members` есть всегда; `members` — всегда массив, `[]` означает подтверждённо
пустой состав. У каждого участника есть `user_huid`, `user_kind` и `admin`:
ответ BotX, где у участника нет хотя бы одного из них (или есть `null`),
отвергается целиком, а не дополняется значениями по умолчанию. Ключ `creator`
в ответе BotX обязателен (значение может быть `null`). `description` и `creator` могут быть `null`, `inserted_at`,
`updated_at` и `server_id` у участника отсутствуют, если их не прислал BotX.
Прочие поля ответа BotX отбрасываются. Если BotX вернул `status` не `ok`,
ответ без `result` или `members`, или ответ про другой чат, команда завершается
ошибкой и в stdout ничего не печатает.

Чат создан ботом, если `creator` равен `id` этого бота в конфиге.

До этой версии `chats info --format json` отдавал `members` списком HUID
(данные из `chats/list`); теперь это объекты.

### chats create-link

Создаёт приглашение через `POST /api/v3/botx/chats/create_link`. **Бот должен быть
администратором выбранного чата**; команда не выдаёт ему права автоматически.

```bash
# Бессрочная ссылка без пароля; stdout содержит только URL
express-botx chats create-link --chat-id alerts --link-type trusts

# Срок в секундах и необязательный пароль
express-botx chats create-link --config admin.yaml --bot father \
  --chat-id UUID --link-type corporate --ttl 3600 --password '1234'

# Машинный результат
express-botx chats create-link --chat-id alerts --link-type trusts --format json
```

| Флаг | Значение |
| --- | --- |
| `--chat-id` | Обязательный UUID или алиас чата из конфигурации |
| `--link-type` | Обязательное значение `public`, `corporate`, `trusts` или `server` |
| `--password` | Пароль ссылки; отсутствие или пустая строка означает без пароля |
| `--ttl` | Положительное целое число секунд; отсутствие означает бессрочную ссылку |

Для ссылки своего и доверенных корпоративных серверов используется `trusts`.
Все четыре типа передаются в BotX без переименования. Выбор бота, связанные с
чатом боты, конфигурация и общие флаги работают как у других команд `chats`.
Нулевой, отрицательный, дробный или слишком большой для int64 TTL — ошибка до
запроса авторизации. Непустой пароль передаётся буквально, включая пробелы.
Учтите, что значение `--password` может быть видно в истории shell и аргументах
процесса; диагностические логи и JSON результата его не содержат.

Пример JSON для бессрочной ссылки:

```json
{
  "chat_id": "aaaaaaaa-1111-4111-8111-000000000001",
  "url": "https://links.example.test/join/chat/example",
  "link_type": "trusts",
  "link_ttl": null
}
```

URL возвращается буквально из ответа BotX; домен в примере иллюстративный.
Перед успехом клиент проверяет `status: ok`, URL и совпадение типа, TTL и пароля
в ответе с запросом. Пароль из ответа не выводится. Текстовый формат удобен для
`LINK=$(express-botx chats create-link …)`; при ошибке stdout пуст, exit code ненулевой.

| Ответ/ситуация | Поведение |
| --- | --- |
| `403 no_permission_for_operation` | Ошибка с пояснением, что бот должен быть администратором |
| `404 chat_not_found` от create_link | Ошибка: чат не найден |
| Ошибка token endpoint, включая 403/404 | Ошибка авторизации, а не ошибка чата |
| Явный 401 от create_link | Один refresh и повтор при наличии секрета; фиксированный токен не обновляется |
| 403/404 без достоверного reason | Общий отказ, без предположения о конкретной причине |
| Таймаут/обрыв после отправки, 408/5xx/redirect, неподтверждённый 400/409/422, недостоверный 2xx | `outcome_unknown`: ссылка могла быть создана; автоматического повтора нет |

При `outcome_unknown` **не повторяйте создание автоматически**: проверьте ссылки
в приложении и решите вручную. Потеря вывода или прерывание процесса после
отправки также не доказывают, что ссылки нет. Каждый намеренный новый запуск
может создать ещё одну ссылку; get-or-create и идемпотентности нет.

Публичный Go-клиент возвращает безопасный `*botx.ChatLinkError` со стадией
`auth`/`mutation` и исходом `not_created`/`unknown`; неизвестный исход распознаётся
через `errors.Is(err, botx.ErrOutcomeUnknown)`. Ошибка не сохраняет сырой ответ BotX.

Метод BotX не возвращает ID приглашения. Публичный контракт списка, чтения или
отзыва ссылок ботом не подтверждён; администратор может отозвать ссылку вручную
в приложении, в разделе «Ссылки доступа». Команда доступна только в CLI,
нового HTTP endpoint express-botx для неё нет.

Источники: [BotX API](https://docs.express.ms/chatbots/developer-guide/api/botx-api/chats-api/#создание-ссылки),
[справка по приглашениям](https://express.ms/faq/chats/working-with-chats/).

### Администрирование чатов

Команды для бота с правом создавать чаты и менять их состав. Сверки состояния
нет: после поиска участников (и, у `create`, существующего чата) команда делает
одну мутацию в BotX API.

Секрет такого бота лучше держать в отдельном конфиге, который не монтируется в
`serve`: HTTP-эндпоинтов у этих команд нет, но `serve` загружает всех ботов
своего конфига.

```bash
# Создать чат; печатает chat_id
CHAT_ID=$(express-botx chats create --config admin.yaml --bot father \
  --name alerts-demo --description "Тестовые уведомления" \
  --members user@example.com,jdoe --ad-domain example.com \
  --add-bot alerts-bot)

express-botx chats add-user    --config admin.yaml --bot father --chat-id "$CHAT_ID" user@example.com 'EXAMPLE\jdoe'
express-botx chats remove-user --config admin.yaml --bot father --chat-id "$CHAT_ID" dddddddd-4444-4444-8444-000000000004
express-botx chats add-admin   --config admin.yaml --bot father --chat-id "$CHAT_ID" user@example.com

# Или сохранить алиас и дальше обращаться по нему
express-botx config chat set --config admin.yaml alerts-demo "$CHAT_ID" --bot father
```

Участник задаётся одним из способов:

| Значение | Как ищется |
|----------|-----------|
| UUID | используется как HUID без запроса |
| содержит `@` | `GET /api/v3/botx/users/by_email` |
| `DOMAIN\login` | `GET /api/v3/botx/users/by_login` |
| `login` | `by_login` с доменом из `--ad-domain` |

Участники перечисляются через запятую или отдельными аргументами, дубли HUID
схлопываются. Если хотя бы один участник не найден, команда завершается ошибкой
со списком ненайденных и ничего не меняет в BotX.

`chats create`:

- `--name` — обязательно; `--description` — описание;
- `--members` — участники, повторяемый флаг;
- `--add-bot <имя>` — добавить участником бота из конфига (его HUID = `id`), повторяемый;
- `--shared-history` — новые участники видят историю (по умолчанию нет);
- `--allow-duplicate` — создать новый чат, даже если такой уже есть (см. ниже).

Последовательный повторный запуск не плодит дубли. Перед созданием команда ищет в `chats/list`
бота групповой чат с точно таким же именем (пробелы по краям `--name`
отбрасываются) и через `chats/info` проверяет, что его `creator` — этот бот.
Чужие чаты с тем же именем, куда бота просто добавили, не учитываются.

- Нашёлся один — печатается его `chat_id`, в JSON `"created": false` и
  `"members": []`, на stderr — пояснение. Ничего не меняется: `--members`,
  `--description` и `--shared-history` к существующему чату не применяются,
  состав ведётся через `add-user`/`remove-user`.
- Нашёлся, но бот в нём больше не админ (например, сам себя удалил) —
  ошибка: управлять таким чатом бот не может, вернуть его должен админ чата.
- Нашлось несколько — ошибка со списком их id.
- Ответ `chats/list` или `chats/info` неполный или с ошибкой — команда
  завершается ошибкой и чат не создаёт.
- Не нашлось — создаётся новый чат, `"created": true`.

`--allow-duplicate` пропускает поиск и всегда создаёт новый чат. Имя в eXpress
не уникально и может быть переименовано вручную, поэтому надёжнее сохранять
`chat_id` после первого создания, а поиск по имени считать страховкой.
Блокировки нет: два параллельных запуска с одним именем могут оба не найти чат
и оба его создать.

Создатель и единственный админ нового чата — бот, от имени которого выполнена
команда; участники из `--members` админами не становятся, для этого есть
`chats add-admin`. `--chat-id` у остальных команд обязателен и принимает UUID
или алиас из конфига.

Повторный `add-user` для уже состоящего в чате участника BotX принимает как
успех, а повторный `add-admin` для уже админа отвергает с `400 admins_not_changed`.
Сверяющему коду стоит сравнивать флаг `admin` из `chats info` и вызывать
`add-admin` только для недостающих админов. Метода снять права админа или
удалить чат в BotX API не нашлось.

Бот может убрать из чата и другого бота, и сам себя (`remove-user` со своим
HUID). Убрав себя, бот теряет управление: дальнейшие `add-user` и прочие
изменения отвергаются с `403 no_permission_for_operation`, вернуть бота может
только админ чата. Чат при этом остаётся у бота в `chats list` и доступен в
`chats info` (в `members` бота уже нет), `creator` не меняется. Поэтому перед
тем как бот уберёт себя, в чате должен остаться человек-админ.

С `--format json` команды печатают `{"chat_id": "…", "members": [{"ref": "user@example.com", "user_huid": "…"}]}`;
у `chats create` есть ещё поле `"created"`.

Эти команды есть только в CLI, у HTTP-сервера аналогов нет.

---

## user search

Поиск пользователя по email, HUID или AD-логину:

```bash
express-botx user search --email user@company.ru
express-botx user search --huid UUID
express-botx user search --ad-login jdoe
```

---

## config

### config bot add

По умолчанию обменивает secret на token через API и сохраняет **только token** (secure by default):

```bash
# Secret → token (secret не сохраняется)
express-botx config bot add --name prod --host h --bot-id ID --secret SECRET

# Сохранить secret как есть
express-botx config bot add --name prod --host h --bot-id ID --secret SECRET --save-secret

# Готовый token
express-botx config bot add --name prod --host h --bot-id ID --token TOKEN
```

### config bot rm / list

```bash
express-botx config bot list
express-botx config bot rm prod
```

### config chat add

Находит чат по имени через API и добавляет как алиас в конфиг:

```bash
# Поиск чата по имени
express-botx config chat add --name "Deploy Alerts"

# С указанием алиаса
express-botx config chat add --name "Deploy Alerts" --alias deploy

# По UUID (без обращения к API)
express-botx config chat add --chat-id UUID --alias deploy

# С привязкой к боту
express-botx config chat add --name "Deploy Alerts" --alias deploy --bot deploy-bot

# С пометкой как чат по умолчанию
express-botx config chat add --chat-id UUID --alias general --default
```

При `--name` выполняется поиск по подстроке (case-insensitive). Если найдено несколько чатов — выводится список для уточнения. Если `--alias` не указан — генерируется из имени чата (`"Deploy Alerts"` → `deploy-alerts`, `"Веб-админы"` → `veb-adminy`).

### config chat set

```bash
express-botx config chat set general UUID --default
express-botx config chat set general UUID --no-default
```

### config chat import

Импортирует все чаты бота в конфиг. По умолчанию — только `group_chat`.

```bash
# Базовый импорт
express-botx config chat import

# Dry run
express-botx config chat import --dry-run

# Только конференции
express-botx config chat import --only-type voex_call

# С префиксом и привязкой к боту
express-botx config chat import --bot deploy-bot --prefix team-

# Импорт чатов от всех ботов
express-botx config chat import --all
express-botx config chat import -A --dry-run --format json
```

При `--all` / `-A` импортирует чаты от каждого бота из конфига. Алиасы включают имя бота для предотвращения коллизий (например, `botname-chatname`). Импортированные чаты привязываются к боту-источнику через поле `bot`. Флаги `--dry-run`, `--only-type`, `--prefix`, `--skip-existing`, `--overwrite` применяются ко всем ботам. Флаг `--all` несовместим с `--bot`, `--host`, `--bot-id`, `--secret`, `--token`.

Флаги:

```
--all, -A        импортировать чаты от всех ботов из конфига
--dry-run        показать что будет импортировано, без изменений
--only-type      group_chat | voex_call
--prefix         префикс для алиасов
--skip-existing  пропускать конфликты алиасов
--overwrite      перезаписывать конфликтующие алиасы
```

Поведение по умолчанию безопасное: при конфликте алиасов — ошибка.

### config chat rm / list

```bash
express-botx config chat list
express-botx config chat rm deploy
```

### config apikey add

```bash
# Сгенерировать случайный ключ
express-botx config apikey add --name monitoring

# Добавить конкретное значение
express-botx config apikey add --name monitoring --key "my-secret-key"

# Ссылка на переменную окружения
express-botx config apikey add --name grafana --key "env:GRAFANA_API_KEY"

# Ссылка на Vault
express-botx config apikey add --name ci --key "vault:secret/data/express#ci_api_key"
```

### config apikey rm / list

```bash
express-botx config apikey list   # значения скрыты
express-botx config apikey rm monitoring
```

### config show

```bash
express-botx config show
```

Показывает путь к конфигу и сводку (боты, чаты, ключи).

### config edit

Открывает файл конфигурации в текстовом редакторе. После сохранения валидирует YAML и применяет изменения. Работает по аналогии с `kubectl edit`.

```bash
# Открыть конфиг в $EDITOR (или vi по умолчанию)
express-botx config edit

# Указать конкретный файл конфига
express-botx config edit --config /path/to/config.yaml
```

Поведение:
- Редактор определяется из переменной окружения `$EDITOR`, при отсутствии — `vi`
- Если файл не изменён — выводит "Edit cancelled, no changes made"
- После сохранения валидирует YAML-структуру и настройки ботов/чатов
- При ошибке валидации предлагает: `[r]etry editing / [d]iscard changes? (r/d)`
  - `r` — вернуться в редактор для исправления
  - `d` — отменить все изменения
- При успешной валидации записывает изменения и выводит "Config updated: <path>"

Флаги:

```
--config    путь к файлу конфигурации
```

### config validate

Проверяет файл конфигурации без подключения к серверам: YAML-синтаксис, известные поля, обязательные поля, форматы значений, перекрёстные ссылки.

```bash
# Проверить конфиг
express-botx config validate

# Указать конкретный файл
express-botx config validate --config /path/to/config.yaml

# Вывод в JSON
express-botx config validate --format json
```

Поведение:
- Выводит список проблем: `[ERROR] path: message` или `[WARN] path: message`
- В конце — строка итогов: "N errors, M warnings"
- При наличии ошибок — exit 1, при наличии только предупреждений — exit 0
- Не резолвит секреты и не проверяет доступность серверов

Проверки:
- Неизвестные ключи в YAML (предупреждения)
- Обязательные поля: `host` и `id` для ботов, `secret` или `token` (но не оба); для `server.gitlab` — непустой `senders`, у каждого sender'а — `secret` и хотя бы один из `chats`/`routes`; байт-идентичные токены не дублируются, а разные ссылки на одно значение проверяются на старте `serve`
- Форматы: UUID для `id` и `chat_id`, длительности (`timeout`, `retry_backoff`), допустимые enum-значения (`cache.type`, `queue.driver`, `routing_mode`)
- Перекрёстные ссылки: `bot` в чате ссылается на существующего бота, не более одного чата по умолчанию, `default_chat_id` в alertmanager/grafana и чаты в `server.gitlab.senders[].chats`/`routes[].chats` ссылаются на существующие алиасы
- GitLab per-sender (оффлайн-зеркало проверок старта `serve`): алиас без `id`, две цели, резолвящиеся в один UUID, `route[].chats` вне скоупа сендера, конфликт bot binding между route-алиасом и целью скоупа — ошибки; raw UUID или алиас без `bot` в multi-bot — предупреждения (реальный режим зависит от `--bot`/кредов на старте)

Флаги:

```
--config    путь к файлу конфигурации
--format    формат вывода: text или json (по умолчанию: text)
```
