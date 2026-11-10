# Tasks

## 1. Общий клиент BotX и исход операции

- [x] 1.1 Добавить контрактные тесты botx на POST create_link: четыре типа, UUID, пароль и nullable TTL; до реализации подтвердить падение из-за отсутствия API, после неё — отсутствие token/POST при неверных значениях.
- [x] 1.2 Реализовать публичные типы, общий нормализатор/валидатор и CreateChatLink, aliases/forwarder в internal/botapi; тестами проверить запрос/null, буквальное сохранение URL и отсутствие пароля в результате.
- [x] 1.3 Реализовать проверку status=ok, result object, presence/match type/TTL/access_code и абсолютного HTTP(S) URL; тестами покрыть missing/null/mismatch, пустой/повреждённый/усечённый/слишком большой ответ и unknown без повторов.
- [x] 1.4 Добавить безопасную стадийную ошибку и ErrOutcomeUnknown; таблицей тестов проверить errors.Is, auth/mutation, not_created/unknown, точные reason только при подтверждении, консервативную матрицу 400/409/422/408/5xx/redirect/2xx status:error и отсутствие raw APIError/Body в цепочке.
- [x] 1.5 Реализовать auth до POST и единственный retry после 401 по headers; fake transport тестами проверить фиксированный token/secret, отказ token endpoint 403/404/timeout до POST и после 401, повреждённое/большое тело первого 401, второй 401 без второго retry, unknown второй попытки и точные счётчики запросов.
- [x] 1.6 Закрыть утечки на V3/trace и redirect replay; маркерными тестами проверить stderr, публичные поля/строки ошибок, timeout/cancellation, отсутствие секретов token endpoint и отсутствие POST на redirect destination; выполнить go test ./botx ./internal/botapi.
- [x] 1.7 Добавить GoDoc о nullable полях, admin, стадии и unknown без идемпотентности; проверить соответствие публичным типам и примерам локальными тестами без реального приглашения.

## 2. CLI и пользовательская документация

- [x] 2.1 Добавить тесты и chats create-link в dispatcher/общую/групповую справку с общими флагами, обязательными chat-id/link-type и опциональными password/ttl; проверить help, порядок флагов, лишние аргументы, явно заданный 0/переполнение TTL и отсутствие auth/мутации при неверном входе.
- [x] 2.2 Подключить config/UUID/alias/выбор бота и общую валидацию до authenticate, text/JSON без пароля; CLI-тестами проверить связанный/явный бот, config precedence, invalid format и изоляцию HOME/config/cache.
- [x] 2.3 Подключить безопасные ошибки и refresh CLI; тестами проверить 401 token/secret, 403 admin, 404 chat, отдельные auth 403/404, таймаут/unknown, пустой stdout при ошибке, ненулевой exit и отсутствие recreate.
- [x] 2.4 Обновить README.md и docs/commands.md: минимальный/полный пример, типы, TTL, бессрочность, admin, JSON, password в shell history и ограничения lifecycle/unknown; выполнить примеры на локальном fake upstream.

## 3. Сквозная проверка

- [x] 3.1 Запустить go build ./..., go vet ./..., go test ./..., make build, make test, make lint; сохранить результаты и объяснить реально недоступные проверки, если они возникнут, без живых credentials.
- [x] 3.2 Выполнить race-проверки затронутых пакетов с конкурентными вызовами/refresh публичного клиента и локальный CLI smoke test; подтвердить число POST при lost response, контексты/таймауты и отсутствие секретов в логах.
- [x] 3.3 Сверить реализацию и пользовательские документы со всеми сценариями spec и выполнить openspec validate add-chat-invite-links --strict; подготовить итоговый CLI/Go API контракт и ограничения.

## Workflow follow-up

- После реализации и review отдельно архивировать change через OpenSpec.
- HTTP endpoint и расширяемое permissions с разрешением всех операций по умолчанию — отдельная будущая задача; create_chats можно добавить позже. В текущую реализацию они не входят.
- Релиз, деплой и живые приглашения выполняются только по отдельному запросу.

## Validation

- go build ./..., go vet ./..., go test ./... — успешно.
- make build, make test (sentry/newrelic) — успешно.
- go test -race ./botx ./internal/botapi ./internal/cmd — успешно, включая concurrent client/refresh и локальные timeout/lost-response.
- Собранный dist/express-botx проверен на локальном fake BotX: text, JSON с password/TTL, отказ для нулевого TTL до сети, 403 admin и unknown без повтора.
- make lint выполнен: остаются исходные errcheck/staticcheck в существующем коде. golangci-lint run --new-from-rev=f063648 --max-same-issues=0 --max-issues-per-linter=0 — 0 новых замечаний. Посторонние исправления не вносились.
- openspec validate add-chat-invite-links --strict и git diff --check — успешно.
- Живые аккаунты, API eXpress, релиз и деплой не использовались.

## PR review

- Ревью по правилам проекта: найденная потеря context cause при чтении 403/404 исправлена и покрыта регрессионными тестами; открытых замечаний нет.
- Ревью по spec: буквальные пароли -v/-vv/-vvv защищены от общего разбора verbosity; проверены разные позиции verbosity и разделитель --; открытых замечаний нет.
- После исправлений повторены go build ./..., go vet ./..., go test ./..., race затронутых пакетов, lint diff относительно origin/main и строгая валидация OpenSpec — успешно.
