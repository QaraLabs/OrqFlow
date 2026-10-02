# OrqFlow на своём компьютере: запуск и сценарии

Эта инструкция запускает локальный PostgreSQL, runtime, встроенные примеры,
Go-воркеры и веб-консоль. Команды проверены по текущим `Taskfile.yml`,
`tools/verification/browser.sh` и примерам репозитория. Отдельная проверка
установки на каждой версии macOS и WSL не проводилась.

## Подготовьте среду

Нужны Git, Nix с поддержкой flakes, Docker Engine или Docker Desktop с командой
`docker compose`, а также свободные порты `17400` и `5173`. Порт `5432` нужен
для Compose только при запуске его локального PostgreSQL.
Go, Node.js, pnpm, PostgreSQL client и остальные инструменты даёт dev shell.
Установку Nix см. в [официальной инструкции](https://nixos.org/download/); если
flakes не включены, добавьте `experimental-features = nix-command flakes` в
`~/.config/nix/nix.conf` (см. [справочник Nix](https://nixos.org/manual/nix/stable/command-ref/conf-file.html)).

- На Linux и macOS установите Nix способом для своей системы. Docker Compose v2
  уже входит в Docker Desktop для macOS; на Linux установите Compose plugin из
  [официальной инструкции Docker](https://docs.docker.com/compose/install/).
- На Windows установите [WSL2](https://learn.microsoft.com/windows/wsl/install)
  с Ubuntu (в PowerShell администратора: `wsl --install -d Ubuntu`) и Docker
  Desktop, затем включите интеграцию Docker с этим
  дистрибутивом по [инструкции Docker](https://docs.docker.com/desktop/features/wsl/).
  Установите Nix внутри WSL. Храните клон внутри Linux-файловой системы WSL,
  например `~/Projects/OrqFlow`, а команды запускайте из терминала WSL. Нативная
  сборка Windows в этом руководстве не поддерживается.

Если проекта ещё нет на компьютере, клонируйте репозиторий. В WSL выполняйте
это из домашней Linux-директории, не из `/mnt/c`:

```sh
mkdir -p ~/Projects
cd ~/Projects
git clone https://github.com/QaraLabs/OrqFlow.git
cd OrqFlow
```

Если проект уже клонирован, перейдите в его каталог. Затем откройте shell и
подготовьте зависимости:

```sh
cd ~/Projects/OrqFlow
nix develop
if [ ! -f .env ]; then cp .env.example .env; fi
task setup
task generate
```

`nix develop` откроет shell с нужными версиями инструментов. Если запускаете
команды по одной, используйте `nix develop -c task setup` и аналогично для
остальных команд. `task generate` создаёт SQL и примеры из исходных контрактов;
после него проверьте `git status`, чтобы убедиться, что генерация завершилась
без ошибок.

## PostgreSQL: Compose или уже установленный сервер

В `.env.example` задан локальный URL
`postgres://postgres:postgres@localhost:5432/orqflow?sslmode=disable`. При
запуске runtime он использует PostgreSQL из Compose, если сервер недоступен.
Инициализация схемы выполняется автоматически.

Можно использовать отдельный локальный PostgreSQL вместо Compose: заранее
создайте в нём пустую базу, затем укажите её URL в `.env`:

```dotenv
ORQFLOW_DATABASE_URL=postgres://USER:PASSWORD@127.0.0.1:5432/orqflow?sslmode=disable
```

Подставьте свои имя пользователя, пароль и имя базы. Runtime применит миграцию
при первом подключении и не будет запускать Compose для этого URL. Для
приёмочных браузерных тестов используйте отдельную одноразовую базу, а не
рабочую или содержащую нужные данные.

## Запустите примеры

В shell `nix develop` выполните:

```sh
task example
```

Команда собирает runtime и два примера воркеров, ждёт готовности API, развёртывает
`GreetingFlow`, `ApprovalFlow`, `ReportFlow` и импортированный `OrderFulfillment`,
запускает воркеры и оставляет Vite в переднем плане. Откройте:

- [Консоль операторов](http://127.0.0.1:5173/)
- [Очередь заданий](http://127.0.0.1:5173/jobs)
- [Моделер](http://127.0.0.1:5173/modeler)
- [API explorer](http://127.0.0.1:5173/swagger)

API доступен на `http://127.0.0.1:17400`. Остановите пример сочетанием
`Ctrl+C` в терминале. Команда запускает всё в одном runtime; процессы и Compose
не следует останавливать вручную, пока пример работает.

## Проиграйте примеры вручную

### Быстрый успешный запрос

`GreetingFlow` меняет переменные и завершается без внешнего воркера:

```sh
curl -sS -X POST http://127.0.0.1:17400/api/v1/workflows/GreetingFlow/requests \
  -H 'Content-Type: application/json' \
  -d '{"name":"Ada"}'
```

Ответ содержит `requestId`. Откройте его в консоли, чтобы посмотреть
зафиксированный snapshot, текущий статус, контекст и события. Workflow ID
чувствителен к регистру.

### Импортированный заказ: успех и бизнес-отказ

Создайте заказ:

```sh
curl -sS -X POST http://127.0.0.1:17400/api/v1/workflows/OrderFulfillment/requests \
  -H 'Content-Type: application/json' \
  -d '{"orderId":"order-42","amount":125}'
```

Сохраните `requestId` из ответа. В консоли найдите ожидающий узел **Dispatch
approval** и отправьте для него сообщение. Его topic — `dispatch-approved`.
Можно опубликовать сообщение HTTP API, заменив идентификатор запроса на свой:

```sh
curl -sS -X POST http://127.0.0.1:17400/api/v1/messages/dispatch-approved \
  -H 'Content-Type: application/json' \
  -d '{"workflowId":"OrderFulfillment","messageId":"order-REQUEST_ID-approval","requestId":"REQUEST_ID","payload":{}}'
```

Два параллельных задания выполняют резервирование и оплату; после подтверждения
заказа запускается отправка. Воркеры примера автоматически обрабатывают их.
Ответ публикации — квитанция `202`; в консоли проверьте завершённое состояние и
итоговые переменные.

Для бизнес-отказа создайте второй запрос:

```json
{"orderId":"order-43","amount":125,"paymentMode":"decline"}
```

Платёжный воркер возвращает `PAYMENT_DECLINED`. Прерывающее граничное событие
закрывает работу subprocess и направляет запрос на уведомление об отмене. Это
моделируемый бизнес-результат, а не технический инцидент. Нулевой `amount`
проверяет маршрут отклонения по умолчанию. Поле `simulateIncident: true`
намеренно заставляет проверочный воркер завершаться технической ошибкой.

### ApprovalFlow: ожидание решения

Отправьте запрос с `application_id` и `rejected: false`:

```sh
curl -sS -X POST http://127.0.0.1:17400/api/v1/workflows/ApprovalFlow/requests \
  -H 'Content-Type: application/json' \
  -d '{"application_id":"application-42","rejected":false}'
```

Он ожидает сообщение на topic `decide-application-receiver`; отправьте его из
страницы запроса или через `/api/v1/messages/decide-application-receiver`, указав
`workflowId`, уникальный `messageId`, `requestId` и `payload`, например
`{"approved":true}`. Чтобы проверить отрицательную ветку, начните запрос с
`rejected: true`; решение об отказе принимается по уже сохранённой переменной.
Workflow также содержит таймер P10D, так что для короткого локального показа
удобнее использовать сообщение, а не ждать таймер.

## Человеческая задача, раннее сообщение и миграция в консоли

Оставьте `task example` запущенным. Во втором терминале из корня репозитория
активируйте первую версию ручного сценария:

```sh
nix develop -c bin/orqflow deploy examples/operations/review-v1.orq.json --local
```

В консоли выберите `OperationsReview` и нажмите **Start Request** с таким
входом:

```json
{"application":"demo","amount":125}
```

Запрос остановится на человеческой задаче **Review application**. Не
завершайте её сразу: сначала проверьте обновление workflow и безопасный перенос
живого запроса.

В том же втором терминале разверните вторую версию с тем же workflow ID:

```sh
nix develop -c bin/orqflow deploy examples/operations/review-v2.orq.json --local
```

Обе версии можно проверить до развёртывания:

```sh
nix develop -c bin/orqc check examples/operations/review-v1.orq.json
nix develop -c bin/orqc check examples/operations/review-v2.orq.json
```

В консоли откройте `OperationsReview` и **Compare versions**. Для этих файлов
ожидается только presentation change: заголовок конечного узла изменился,
исполняемые переходы остались прежними. Откройте запрос, нажмите **Preview
migration**, проверьте результат, затем **Apply verified migration**. Пока
исполняемая задача не менялась, применение сохраняет ожидающую ручную работу и
переносит запрос на новый snapshot.

Теперь продемонстрируйте раннее сообщение, пока запрос всё ещё ждёт исполнителя.
UI отправляет сообщения только активному receive, поэтому для показа inbox
опубликуйте сообщение через API до завершения ручной задачи. Возьмите `requestId`
из карточки запроса и подставьте его вместо `REQUEST_ID`:

```sh
curl -sS -X POST http://127.0.0.1:17400/api/v1/messages/confirmed \
  -H 'Content-Type: application/json' \
  -d '{"workflowId":"OperationsReview","messageId":"review-REQUEST_ID-confirmation","requestId":"REQUEST_ID","ttlSeconds":3600,"payload":{"confirmedBy":"reviewer"}}'
```

Ответ `202` со статусом `pending` означает, что сообщение сохранено до начала
ожидания. Теперь откройте **Human tasks**, выберите **Review application** и
нажмите **Open task**. Укажите `reviewer` в поле **Assignee**, нажмите **Assign**,
заполните **Completion data**:

```json
{"approved":true,"comment":"Reviewed in the operator console"}
```

Завершите задачу кнопкой **Complete task**. Receive узел заберёт ранее
опубликованное сообщение, и запрос завершится. В деталях запроса проверьте
итоговый контекст: `approved: true` и `confirmedBy: reviewer`.

## Исправление технического инцидента заказа

Снова откройте консоль и запустите `OrderFulfillment` с входом:

```json
{"orderId":"order-incident-1","amount":125,"simulateIncident":true}
```

Примерный воркер намеренно возвращает техническую ошибку на **Validate order**.
После исчерпания повторов запрос появится в **Incidents**. Для этого ручного
сценария исправьте переменную до повторного запуска. Возьмите `requestId` из
карточки запроса и прочитайте актуальную `revision` через API:

```sh
curl -sS http://127.0.0.1:17400/api/v1/requests/REQUEST_ID
```

В терминале замените `REQUEST_ID` и `REVISION` фактическими значениями:

```sh
curl -sS -X PATCH http://127.0.0.1:17400/api/v1/requests/REQUEST_ID/variables \
  -H 'Content-Type: application/json' \
  -d '{"expectedRevision":REVISION,"set":{"simulateIncident":false}}'
```

PATCH использует optimistic revision: при изменении запроса между чтением и
обновлением сервер отклонит устаревший номер, и нужно повторить с новой
revision. Закройте и снова откройте детали запроса или обновите консоль, чтобы
она загрузила новую revision; затем нажмите **Restart**. Воркер перечитает
исправленную переменную, завершит проверку, резервирование и оплату; затем
запрос будет ждать `dispatch-approved`. Отправьте подтверждение способом из
раздела про заказ выше.

Эта ручная последовательность показывает восстановление бизнес-запроса.
Проверка stale lease token, который нельзя безопасно получить из пользовательской
консоли, включена в автоматический сценарий ниже и должна завершаться ответом
`409` для устаревшей аренды.

## Автоматические браузерные проверки

Чтобы повторить те же сценарии из чистой отдельной базы, подготовьте пустую
одноразовую базу `orqflow_browser`, затем из корня репозитория выполните:

```sh
task setup
task generate
task build
ORQFLOW_DATABASE_URL='postgres://USER:PASSWORD@127.0.0.1:5432/orqflow_browser?sslmode=disable' \
  nix develop -c bash tools/verification/browser.sh
```

Замените реквизиты URL на свои. Порт `17410` должен быть свободен, а база
PostgreSQL — доступна. Скрипт запускает отдельный runtime, воркер и Playwright Chromium,
после чего прогоняет сценарии в браузере. На macOS первый запуск загружает
Chromium в игнорируемый каталог `bin/playwright`; потребуется интернет и место на
диске. Linux использует Chromium из Nix shell. Набор использует отдельную базу
и может оставить в ней тестовые workflow; удаляйте после проверки только эту
одноразовую базу.

Исходные сценарии находятся в
[`apps/web/e2e/operations.pw.ts`](../apps/web/e2e/operations.pw.ts),
[`recovery.pw.ts`](../apps/web/e2e/recovery.pw.ts) и
[`modeler.pw.ts`](../apps/web/e2e/modeler.pw.ts). Полные команды проверки и
ограничения находятся в [testing](testing.md).

## Откройте граф в моделере

Перейдите на `/modeler`, выберите **New workflow** или **Open workflow** и
загрузите поддерживаемый `.orq.json` либо BPMN XML. Добавьте или перетащите блоки,
соедините их, задайте свойства и нажмите **Validate**. Развёртывание станет
доступно после успешной проверки текущей редакции. **Export JSON** сохраняет
граф на диск; исходный deployed snapshot при этом не меняется. Неподдерживаемые
исполняемые конструкции BPMN отображаются как ошибки импорта, неполный граф
нельзя развернуть. Подробности ограничений — в [руководстве по миграции с
Camunda](bpmn.md), поведение редактора — в [руководстве моделера](modeler.md).

Для сборки production-артефактов используйте `task build`. Для тестов и линтеров
есть `task check`; полный локальный цикл описан в [testing](testing.md).
