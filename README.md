# express-botx

![Test](https://github.com/lavr/express-botx/actions/workflows/test.yml/badge.svg)
[![Go Report Card](https://goreportcard.com/badge/github.com/lavr/express-botx)](https://goreportcard.com/report/github.com/lavr/express-botx)
[![Release](https://img.shields.io/github/v/release/lavr/express-botx)](https://github.com/lavr/express-botx/releases/latest)
![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)

CLI и HTTP-сервер для отправки сообщений в корпоративный мессенджер [eXpress](https://express.ms) через BotX API.

Принимает вебхуки от Alertmanager, Grafana и GitLab, поддерживает асинхронную отправку через RabbitMQ/Kafka, работает как утилита командной строки или HTTP-сервис.


## Возможности

- **Отправка сообщений** из CLI, скриптов, пайплайнов CI/CD
- **API-запросы** — произвольные вызовы eXpress BotX API из командной строки с автоаутентификацией
- **HTTP-сервер** с API для отправки и приёма вебхуков
- **Alertmanager, Grafana и GitLab** — готовые эндпоинты для мониторинга; универсальный приёмник любых событий GitLab с фильтрами, шаблонами и изоляцией команд по своим токенам ([examples/gitlab/](examples/gitlab/))
- **Асинхронная очередь** — RabbitMQ или Kafka для надёжной доставки
- **Секреты** — поддержка переменных окружения и HashiCorp Vault
- **Kubernetes-ready** — Docker, Helm chart, бинарник
- **Метрики Prometheus** — доставки, вызовы BotX, HTTP-ответы; включаются опцией ([docs/deployment.md](docs/deployment.md#метрики-prometheus))
- **Go-библиотека** — клиент BotX API для своих сервисов ([раздел ниже](#go-библиотека))


## Quick Start

### Установка бинарной сборки

```bash
curl -sL "https://github.com/lavr/express-botx/releases/latest/download/express-botx-$(uname -s | tr '[:upper:]' '[:lower:]')-$(uname -m | sed 's/x86_64/amd64/' | sed 's/aarch64/arm64/').tar.gz" | tar xz
sudo mv express-botx /usr/local/bin/
```

Проект также можно установить из homebrew, собрать из исходников, запустить в готовом контейнере.

Подробнее: [docs/install.md](docs/install.md)

### Создание конфига

В конфиге можно сохранить параметры бота и параметры чатов.

Добавить параметры бота в конфиг:
 
```bash
express-botx config bot add \
  --name mybot \
  --host express.company.ru \
  --bot-id 054af49e-5e18-4dca-ad73-4f96b6de63fa \
  --secret my-bot-secret
```

Добавить параметры чата в конфиг:
 
```bash
express-botx config chat add \
  --chat-id aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa \
  --alias alerts
```

Теперь можно отправить сообщение:

```bash
express-botx send "Привет из express-botx!"
```

Подробнее: [docs/commands.md](docs/commands.md)


### HTTP-сервер (serve)

Если нужно запустить как веб-сервис:

```bash
# Создать токен для доступа к веб-сервису
NEWAPIKEY=$(openssl rand -hex 32)
express-botx config apikey add --name mykey1 --key "$NEWAPIKEY"

# Запустить в режиме serve
express-botx serve

# Отправить сообщение через веб-сервис
curl -X POST http://localhost:8080/api/v1/send \
    -H "Authorization: Bearer <api-key>" \
    -H "Content-Type: application/json" \
    -d '{"message": "Test from express-botx web api"}'
```

TLS включается, когда после объединения YAML, переменных окружения и CLI заданы
оба пути. HTTPS заменяет HTTP на том же `--listen` и действует как для обычного
`serve`, так и для `serve --enqueue`:

```bash
express-botx serve \
  --listen :8443 \
  --tls-cert /etc/express-botx/tls/tls.crt \
  --tls-key /etc/express-botx/tls/tls.key

curl --cacert ca.crt https://localhost:8443/healthz
```

Сертификат перечитывается без перезапуска. При ошибке ротации сервер продолжает
отдавать последнюю корректную пару.


Эндпоинты (все POST требуют `Authorization: Bearer <key>`):

| Метод | Путь | Описание |
|-------|------|----------|
| `GET` | `/healthz` | Проверка здоровья |
| `POST` | `/api/v1/send` | Отправка сообщения |
| `POST` | `/api/v1/alertmanager` | Вебхук Alertmanager |
| `POST` | `/api/v1/grafana` | Вебхук Grafana |
| `POST` | `/api/v1/incidentrelay` | Вебхук IncidentRelay (плоский payload, ключ можно передать в `?api_key=`) |
| `POST` | `/api/v1/mattermost/api/v4/posts` | Приёмник постов Mattermost Bot API: мост для систем мониторинга с интеграцией в Mattermost |
| `PUT` | `/api/v1/mattermost/api/v4/posts/{post_id}` | Обновление ранее отправленного сообщения на месте (BotX `edit_event`) |
| `POST` | `/api/v1/gitlab` | Универсальный вебхук GitLab — любые события, фильтры + шаблоны (auth: `X-Gitlab-Token`) |

Сервер автоматически добавляет заголовок `X-Request-ID` к каждому ответу (если клиент не передал свой, генерируется уникальный). Все HTTP-запросы логируются в stderr (метод, путь, статус, время выполнения).

> **Мульти-чат.** `chat_id` можно указать через запятую (`chat_id=a,b,c` в теле или
> query `/send`, `?chat_id=a,b,c` в вебхуках) — сообщение рассылается во все чаты (fan-out).
> Ответ всех эндпоинтов — единый `MultiSendResponse` с пер-чатовыми `results`/`errors`.
> **⚠️ Это ломающее изменение формата ответа** (раньше `{"ok":true,"sync_id":"..."}`);
> подробности — [docs/integrations.md](docs/integrations.md#мульти-чат-и-единый-ответ-multisendresponse).

Подробнее: [docs/integrations.md](docs/integrations.md)


### Очереди (enqueue / worker)

Для асинхронной доставки express-botx поддерживает работу через RabbitMQ или Kafka. HTTP-сервер кладёт сообщения в очередь, worker забирает и отправляет в BotX API.

```bash
# Producer: HTTP → очередь
express-botx serve --enqueue

# Consumer: очередь → BotX API
express-botx worker
```

Подробнее: [docs/async-queues.md](docs/async-queues.md)

### Администрирование чатов

Бот с правом создавать чаты может вести их состав из CLI. Держите его в
отдельном конфиге, который не монтируется в `serve`:

```bash
CHAT_ID=$(express-botx chats create --config admin.yaml --bot father --name alerts-demo \
  --members user@example.com,jdoe --ad-domain example.com --add-bot alerts-bot)
express-botx chats add-user    --config admin.yaml --bot father --chat-id "$CHAT_ID" user@example.com
express-botx chats remove-user --config admin.yaml --bot father --chat-id "$CHAT_ID" user@example.com
express-botx chats add-admin   --config admin.yaml --bot father --chat-id "$CHAT_ID" user@example.com
express-botx chats info        --config admin.yaml --bot father --chat-id "$CHAT_ID" --format json
```

Подробнее: [docs/commands.md](docs/commands.md#администрирование-чатов)

### Ссылки-приглашения

Бот должен быть администратором чата. Команда печатает созданный URL:

```bash
# UUID или алиас; бессрочно, без пароля
express-botx chats create-link --chat-id alerts --link-type trusts

# Необязательные пароль и срок в секундах
express-botx chats create-link --bot father --chat-id alerts \
  --link-type corporate --password '1234' --ttl 3600 --format json
```

Типы: `public`, `corporate`, `trusts`, `server`. Без `--ttl` ссылка бессрочная;
пароль не попадает в JSON и логи, но может быть виден в shell history/аргументах
процесса. При `outcome_unknown` ссылка могла быть создана — не повторяйте запрос
автоматически. Каждый новый запуск может создать новую ссылку.

Подробнее: [параметры и ошибки](docs/commands.md#chats-create-link).

### Управление конфигурацией

```bash
express-botx config bot add --name prod --host express.company.ru --bot-id UUID --secret SECRET
express-botx config chat add --chat-id UUID --alias deploy --bot prod
express-botx config apikey add --name app1
express-botx config show
express-botx config edit
express-botx config validate
```

Полный список команд: [docs/commands.md](docs/commands.md)

### API-запросы

Отправить произвольный запрос к BotX API:

```bash
# Список чатов
express-botx api /api/v3/botx/chats/list

# POST с JSON-телом
express-botx api -X POST /api/v3/botx/chats/create -f name=test -f chat_type=group_chat

# Фильтрация ответа
express-botx api /api/v3/botx/chats/list -q '.result[].name'
```

Больше примеров: [examples/scripts/api-command.sh](examples/scripts/api-command.sh) | Подробнее: [docs/commands.md](docs/commands.md#api)

## Конфигурация

Приложение может работать без конфига - параметры бота и чата можно задать из командной строки.
Для удобной работы можно прописать в конфиг параметры бота/ботов и чатов, например:

```yaml
bots:
  prod:
    host: express.company.ru
    id: 054af49e-5e18-4dca-ad73-4f96b6de63fa
    token: eyJhbGci...

chats:
  alerts:
    id: aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa
    bot: prod
    default: true
```

Полный референс конфигурации: [docs/configuration.md](docs/configuration.md)

## Интеграции

В режиме веб-сервера есть методы для интеграции с alertmanager, grafana,
incidentrelay и gitlab.
IncidentRelay шлёт плоский payload без `alerts[]`, поэтому у него свой приёмник;
готовый текст нотификации берётся из поля `text`. Так как его webhook-канал не
умеет выставлять заголовки, ключ можно передать параметром `?api_key=` —
это разрешается отдельному ключу через `allow_query_auth: true`, см.
[описание интеграции](docs/integrations.md#incidentrelay).
GitLab-эндпоинт принимает любые события; каждый `server.gitlab.senders[]`
владеет своим `X-Gitlab-Token`, скоупом чатов, фильтрами, шаблонами и
маршрутами. `?chat_id=` обходит routes внутри скоупа (400 на пустой, 403
на выход за scope, alias/UUID эквивалентны) — см.
[описание GitLab-интеграции](docs/integrations.md#gitlab-универсальный-приёмник-событий) и
[примеры](examples/gitlab/).

Пример конфига alertmanager:

```yaml
# alertmanager.yml
receivers:
  - name: express
    webhook_configs:
      - url: http://express-botx:8080/api/v1/alertmanager
        send_resolved: true
        http_config:
          bearer_token: "<api-key>"
```

Подробнее: [docs/integrations.md](docs/integrations.md)

## Go-библиотека

Клиент BotX API доступен как пакет [`github.com/lavr/express-botx/botx`](botx/): чаты, состав
и админы чатов, поиск пользователей, отправка и редактирование сообщений. Его используют
CLI и сервер, так что это тот же код, что работает в `express-botx`.

```go
c, err := botx.New("express.example.com", botID, secret)
if err != nil {
	return err
}
chatID, err := c.CreateChat(ctx, &botx.CreateChatRequest{
	Name:     "alerts-demo",
	ChatType: botx.ChatTypeGroup,
	Members:  []string{userHUID},
})
if errors.Is(err, botx.ErrNoPermission) {
	// бот не админ чата
}
```

- токен клиент получает сам и при `401` обновляет один раз, повторяя запрос; параллельные
  вызовы делят одно получение токена, и каждый ждёт его не дольше своего `context`;
- все методы принимают `context.Context`, `Client` безопасен для параллельного использования;
- ошибки ответа — `*botx.APIError` с HTTP-статусом и `reason` BotX, сравниваются через
  `errors.Is` с `ErrUnauthorized`, `ErrNotFound`, `ErrNoPermission`, `ErrAdminsNotChanged`,
  `ErrInvalidResponse`. Ответ 2xx с `status` не `ok`, не-JSON телом или без обязательных
  полей — тоже ошибка (`ErrInvalidResponse`), в том числе у `Send`;
- в ошибках получения токена подпись и секрет маскируются;
- по умолчанию библиотека не выводит диагностических логов, публичной настройки логирования пока нет.

Нужен Go 1.25.5 или новее (директива `go` в `go.mod`). Подключение:

```bash
go get github.com/lavr/express-botx@v0.45.0
```

Релизы с `0.44.0` помечаются тегами `vX.Y.Z`, и Go видит их как версии модуля. Более
ранние теги (`0.43.0` и старше) записаны без `v` и пакета `botx` не содержат. Пример целиком —
[`botx/example_test.go`](botx/example_test.go), справка — `go doc github.com/lavr/express-botx/botx`.

**Совместимость.** Модуль пока в мажорной версии 0: API пакета `botx` может меняться
в минорных релизах, каждое такое изменение описывается в [CHANGELOG.md](CHANGELOG.md)
как ломающее. Пакеты под `internal/` публичным API не являются.

## Разработка

| Команда             | Описание                                 |
|---------------------|------------------------------------------|
| `make build`        | Собрать бинарник в dist/                 |
| `make test`         | Запустить тесты с покрытием              |
| `make lint`         | Запустить golangci-lint                  |
| `make fmt`          | Отформатировать код (goimports)          |
| `make race`         | Тесты с race-детектором (таймаут 60с)    |
| `make docker-build` | Собрать Docker-образ                     |
| `make version`      | Показать текущую версию                  |
| `make run`          | Запустить сервер локально                |

Для пользователей Zed: в `.zed/tasks.json` настроены задачи для основных Makefile-целей.

## Деплой

Приложение собирается в образ `lavr/express-botx`.

Его можно запустить:



```bash
# HTTP-сервер
docker run -d -p 8080:8080 -v ./config.yaml:/config.yaml \
  lavr/express-botx serve --config /config.yaml
```

Хелм-чарт для установки в kubernetes:

```bash
helm install express-botx oci://ghcr.io/lavr/charts/express-botx -f values.yaml
```

Подробнее: [docs/deployment.md](docs/deployment.md)


## Документация

| Документ | Описание |
|----------|----------|
| [docs/install.md](docs/install.md) | Варианты установки |
| [docs/commands.md](docs/commands.md) | Все команды и флаги |
| [docs/configuration.md](docs/configuration.md) | Полный референс конфигурации |
| [docs/integrations.md](docs/integrations.md) | Alertmanager, Grafana, GitLab, Zabbix, диагностика доставки |
| [docs/deployment.md](docs/deployment.md) | Docker, Helm, systemd, docker-compose |
| [docs/async-queues.md](docs/async-queues.md) | RabbitMQ, Kafka, архитектура очередей |
| [CHANGELOG.md](CHANGELOG.md) | История изменений (в т.ч. ломающие) |
| [docs/quickstart.md](docs/quickstart.md) | Базовые сценарии настройки |
| [docs/gitverse.md](docs/gitverse.md) | Зеркало на GitVerse: синхронизация, CI, релизы |

Зеркало репозитория: [gitverse.ru/lavr/express-botx](https://gitverse.ru/lavr/express-botx)

## Лицензия

MIT
