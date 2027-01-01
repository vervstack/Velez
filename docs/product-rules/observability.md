# Observability: Grafana/Loki/VictoriaMetrics/Tempo AAS, плагин Grafana, Alloy и ссылки на сервисе

Статус: **подтверждено пользователем** (решения зафиксированы в трёх раундах
2027-01-01). План реализации: `docs/plans/grafana_observability_as_a_service.md`.
Общий контракт AAS: `as-a-service.md` (вырезы §2.4 и §2.6 согласованы явно ниже).

## 1. Главная идея и границы

- Observability в Velez складывается из двух связанных поверхностей:
  1. **AAS-бэкенды** — Grafana, Loki, VictoriaMetrics и Tempo разворачиваются как
     полноценные AAS-сервисы через стандартный путь Velez (`builtin .verv`
     descriptor → `MergeEnvironment` → `BoxResolver` → `CreateNewDeploy`).
     Отдельного параллельного провижинера контейнеров нет. Их данные и конфиги
     переживают перезапуск Velez (stateless hard rule из AGENTS.md).
  2. **Плагин Grafana в Velez** — общевелезова интеграция (`VervPluginType_grafana`,
     новое значение enum = 9, старые номера не трогаем). Доступна **и в single-node,
     и в cluster режиме**.
- **Alloy — единственный коллектор, который Velez деплоит и конфигурирует.**
  Promtail (EOL с 2026-03-02) Velez не деплоит и его конфигом не управляет.
  Существующие внешние Promtail/Alloy/Grafana пользователя Velez **не трогает**:
  внешние инструменты только **линкуются по URL** на стороне Velez/Grafana, а их
  сбор логов Velez не перенастраивает («onboard its own - on the grafana side and
  we don't touch that»).

## 2. Поверхности AAS и согласованные вырезы

### 2.1 Полноценные AAS (4 движка)

- `grafana` (список `/grafana`), `loki` (`/loki`), `victoriametrics`
  (`/victoria-metrics`), `tempo` (`/tempo`).
- Каждый имеет страницу списка на общем `InstanceListPage` (правила `ui-pages.md`:
  центральная кнопка первого элемента с ракетой / правый верхний `Create <name>`,
  скелетон, `ProvisioningRow`, `isInstanceProvisioning`, имя — ссылка на
  `/service/:key`, только краткая идентификация и `Created`, без портов/кредов в
  списке).
- Мастер создания — экран в общем `CreateServiceDialog` (с `BoxSelector`,
  `PortExposure`, `TaskProgressScreen`). Карточки продуктов в `PRODUCT_CARDS`
  используют те же иконки, что и Hero (`serviceHeroIcons.tsx`,
  `SERVICE_LABEL_HERO_ICONS`, сторожевой `serviceHeroIcons.test.ts` обязан пройти).
- На `/service/:key` для каждого: секция Connection с browser-доступным
  внешним endpoint (опубликованный порт/внешний URL) и внутренним сетевым
  endpoint, учётные данные маскированы по умолчанию (Reveal/Copy), единственный
  RPC выдачи секрета `Get...Credentials`, Drop через `ConfirmDialog` и durable
  cleanup job (сайдкары → `Remove(DropRunningInstances)` → тома/сети → секреты
  `secrets.Store` → конфиги/address book).
- Выбор контейнеров — строго по точной метке `VERV_SERVICE` + ненулевой
  marker-метке движка (`velez.grafana`, `velez.loki`, `velez.victoriametrics`,
  `velez.tempo`), никогда по подстроке имени Docker.

### 2.2 Варианты стека в мастере Grafana

- При создании Grafana пользователь может выбрать опции стека рядом с ней:
  **Loki** (логи), **VictoriaMetrics** (метрики), **Tempo** (трейсы) и
  **Alloy collector** (сборщик). Каждый выбранный бэкенд разворачивается как
  отдельный AAS-сервис с собственным именем/томом (не внутри контейнера Grafana).
- При подключении выбранных бэкендов Velez автоматически провизионирует в Grafana
  **datasources** через Grafana file provisioning (Loki, VictoriaMetrics
  datasource с типом prometheus и URL `/api/v1` совместимым с VM, Tempo) и
  **стартовые дашборды** (§5).

### 2.3 Явно согласованные вырезы из `as-a-service.md`

- **§2.6 Onboarding чужих существующих контейнеров — вырезан для всех четырёх
  observability AAS в первой версии.** Внешняя Grafana подключается линковкой
  внешнего URL в настройках плагина; внешние Promtail/Alloy не конфигурируются.
- **§2.4 Typed sub-resource CRUD UI — вырезан** для всех четырёх движков.
  Datasources провизионирует Velez, дашборды пользователь редактирует/импортирует
  в самой Grafana (либо переопределяет URL-шаблоны в плагине).
- `postgres_exporter` для существующих Postgres AAS: добавляется как sidecar к
  Postgres AAS (опция, включена по умолчанию, когда при создании/линковке
  observability-стека выбран сбор метрик Postgres), публикует порт `9187` с
  меткой metrics-порта и подхватывается тем же механизмом сбора метрик, что и
  обычные сервисы (§4.2).

## 3. Плагин Grafana: диалог, линковка и шаблоны ссылок

- **Точка входа**: плагин `grafana` показывается в `PluginMatrix` на Control Plane
  (и в single-node списке плагинов — см. требование stateless ниже); клик открывает
  `PluginManageDialog` с собственной формой (маппинг `pluginForms` в
  `PluginManageDialog.tsx`), а не `SimplePluginForm` и не `UnknownPlugin`.
- Диалог `EnablePlugin` для Grafana предлагает два сценария (модель **Unified**):
  1. **Deploy Grafana stack** — запускает те же самые AAS create jobs, что и мастер
     создания Grafana со стеком (плагин не создаёт свои контейнеры отдельным кодом);
  2. **Link existing / external Grafana** — выбор развёрнутой в Velez Grafana
     (пикер из существующих инстансов Grafana) или ввод внешнего URL (с кнопкой
     проверки связи **Ping** — общее правило `ui-pages.md` для внешних URL/кредов).
- В настройках плагина можно указать, какой URL Grafana открывается **в браузере**
  пользователя (published host URL / внешний URL / домен через WebServer), а не
  внутренний Docker DNS (`http://grafana_...:3000` из браузера пользователя может
  быть недоступен). Внутренний адрес отображается отдельно в Connection.
- На конкретном сервисе при линковке observability-инструмента также даётся выбор:
  **выбрать Grafana, развёрнутую в Velez**, или **добавить внешний инструмент по
  URL** (переопределяет привязку по умолчанию из плагина для этого сервиса).

### 3.1 URL-шаблоны и приоритет

- Каждое правило — **простая URL-строка с плейсхолдерами**:
  - относительный путь, начинающийся с `/` (например
    `/d/velez-service-overview?var-service={{service}}` или `/explore?...`),
    разрешается относительно выбранной Grafana base URL;
  - или абсолютный `http(s)://...` URL (для особых случаев/другого Grafana host).
  - Плейсхолдер `{{service}}` — точное имя сервиса (`VERV_SERVICE`), подставляется
    с URL-encoding в query-значение/сегмент пути без поломки остальных параметров
    ссылки. Дополнительные поддерживаемые плейсхолдеры: `{{service_type}}`,
    `{{container}}`.
- Набор настраиваемых правил:
  - **Metrics default** — шаблон по умолчанию для всех сервисов;
  - **Metrics per service type** — переопределения по типу сервиса. В UI выбор
    типа через понятный dropdown (например `Postgres`), сохраняется ключ
    derived-лейбла сервиса из `internal/domain/service_labels.go`
    (`service-pgaas` для Postgres, `service-s3` и т.д.);
  - **Logs** — один общий шаблон для всех сервисов; допускается **не дашборд**, а
    drilldown (Grafana Logs Drilldown `/a/grafana-lokiexplore-app/...` или
    `/explore?...` с запросом Loki `{service="<...>"}`). Переопределения Logs по
    типу опциональны тем же механизмом;
  - **Traces** — шаблон по умолчанию на Tempo datasource (TraceQL / Explore с
    `service.name` = `{{service}}`) и опциональные переопределения по типу.
- Приоритет разрешения шаблона: переопределение по типу сервиса → дефолтный шаблон
  сигнала. Базовый URL Grafana: привязка конкретного сервиса → привязка плагина по
  умолчанию. Если ссылка не сформирована (нет привязки или пустой шаблон) —
  плитка остаётся заблокированной с объясняющим тултипом, а не ведёт на битый URL.
- Открытие ссылок — в новой вкладке (`target="_blank" rel="noopener noreferrer"`).
  Переход на подсервис/внешний инструмент — по правилам `ui-pages.md` (если ссылка
  ведёт внутрь Velez UI — внутренний роутинг; для Grafana внешняя вкладка).

### 3.2 Stateless хранение настроек плагина (оба режима)

- В **cluster** режиме конфигурация плагина хранится в Postgres (отдельная
  satellite/настройки таблица с миграцией или JSONB-поле конфига плагина; секреты —
  только через `secrets.Store`).
- В **single-node** режиме `local_storage.Plugins()` сегодня вычисляет статус
  только по захардкоженным именам контейнеров (`docker_impl.go`), а `UpsertPlugin`
  — no-op. Это надо расширить без нарушения старого поведения:
  - наличие/статус плагина Grafana выводится из Docker-контейнеров по метке
    (например `velez.plugin=grafana` на Velez-управляемых компонентах стека/плагина)
    плюс сохранённому конфигу при линковке внешней Grafana;
  - конфиг плагина (привязки, шаблоны, allow/deny, политика новых контейнеров)
    сохраняется через storage/`secrets.Store` backend на примонтированном
    `local_state_path` томе (для не-секретной конфигурации — через storage
    интерфейс с атомарной записью `0600` в разрешённой области stateless-правила;
    если добавляется новый ключ в `local_state` settings — только по утверждённому
    механизму `SettingsStorage`/storage, никогда не сырой JSON из фича-кода и не
    карта в памяти). Перезапуск Velez ничего видимого не теряет.
- Task payload'ы для jobs engine — плоские proto-сообщения в `tasks.proto` **без
  `oneof`** (`docs/jobs_engine.md`), секреты — только `secrets.Store` по `SecretRef`.

## 4. Сбор данных через Velez-managed Alloy

### 4.1 Где работает Alloy и куда пишет

- Velez деплоит контейнер(ы) **Alloy** по builtin `.verv` дескриптору
  (`grafana/alloy`), монтируя Docker socket (read-only где возможно) и volume с
  файлом конфигурации (`config.alloy`). Управляемый контейнер несёт маркер-метку,
  по которой его отличают от любых внешних коллекторов (`velez.observability.alloy`).
- **Single-node**: один Alloy на локальной ноде.
- **Cluster**: Alloy работает на **каждой ноде Velez**, где есть контейнеры
  (per-node collector), и пишет в центральные Loki / VictoriaMetrics / Tempo
  (развёрнутые в Velez или подключённые внешние endpoints стека). При добавлении
  ноды reconciler плагина разворачивает Alloy и на ней (по тем же шаблонам
  настроек). Управление контейнером идёт через Docker client конкретной ноды.
- Alloy конвейеры в конфиге:
  - **Логи**: чтение логов контейнеров через Docker discovery (`loki.source.docker`
    или `discovery.docker` + `loki.source.file`/`loki.source.docker` — точный
    компонент по версии Alloy в дескрипторе) → relabel в метку `service`
    (значение `VERV_SERVICE`, иначе имя контейнера без ведущего `/`) →
    `loki.write` в Loki (`/loki/api/v1/push`).
  - **Метрики**: `prometheus.scrape` целей, чей порт отмечен как metrics (§4.2), и
    `cadvisor`/`node-exporter` при включённом стеке хостовых/контейнерных метрик →
    relabel в лейбл `service` → `prometheus.remote_write` в VictoriaMetrics
    (`<vm-url>/api/v1/write`).
  - **Трейсы**: `otelcol.receiver.otlp` (gRPC 4317 / HTTP 4318 внутри сети) →
    `otelcol.exporter.otlp` (OTLP endpoint Tempo `4317`/`4318`, **не** query-порт
    `3200`) в подключённый **Tempo**. Разблокировка плитки Traces — строго по
    `otel_port` в `.verv` + подключённому traces destination (§4.2). Приложение
    отправляет spans в Alloy OTLP endpoint (gRPC `:4317` / HTTP `:4318`) с
    `service.name` = имя сервиса (`OTEL_SERVICE_NAME`); Velez никогда не
    перезапускает и не меняет env работающих сервисов скрытно — явная инъекция
    env на сервисе возможна только отдельным явным действием пользователя с
    подтверждением пересоздания, и в первый объём не входит.

### 4.2 Флаги доступности сигналов в `.verv` deployment и на сервисе

В схему `deployment.yaml` (`app`, `internal/service/service_manager/vervonomicon`)
добавляются additive-поля (обратная совместимость существующих `.verv` не ломается):

- **Метка metrics-порта**: у элемента `app.ports[]` поле `metrics: true`
  (опционально `metrics_path`, по умолчанию `/metrics`), плюс явный порт
  `app.metrics_port` допускается не делать — единый источник истины: флаг на порте.
  - Metrics считается доступным на сервисе, когда метрики-порт включён (в `.verv`
    `deployment.yaml` или переключателем в секции observability на странице сервиса)
    **и** настроен приёмник метрик (подключённая VictoriaMetrics — Velez AAS или
    внешняя в плагине). Если порт включён, а VM не подключена — плитка заблокирована
    с тултипом, что не хватает подключения VictoriaMetrics.
- **Поле `otel_port`**: в `app` (`deployment.yaml`) добавляется числовое поле
  `otel_port` (порт телеметрии/OTLP сервиса) — **специально выделенное поле в `.verv`
  конфиге**, одной только переменной окружения недостаточно (решение пользователя).
  - Traces разблокируется **только при одновременном выполнении двух условий**:
    1) `otel_port` заполнен в `.verv` deployment конфиге сервиса;
    2) место экспорта трейсов настроено и подключено в плагине Velez (Tempo /
       traces endpoint в настройках плагина, включая Velez Tempo AAS).
  - Если выполнено только одно условие или ни одного — плитка/бейдж Traces остаётся
    **выключенной**, а её tooltip **прямо называет невыполненное условие**
    (например «Set otel_port in .verv deployment config» или «Link a Tempo / traces
    destination in Grafana plugin settings» и кнопка/подсказка перехода куда
    настроить).

### 4.3 Настройки скрейпа логов Alloy в плагине

Плагин настраивает скрейп логов **только для Velez-управляемого Alloy**:

- **По умолчанию скрейпятся все контейнеры** (`default_policy = scrape`, явный
  список исключений `deny` пуст).
- Пользователь может **запретить (ban/deny)** конкретные сервисы/контейнеры —
  `denylist` по точному `VERV_SERVICE` или имени контейнера.
- Пользователь может выбрать **только конкретные** сервисы/контейнеры для скрейпа —
  режим allowlist (`allowlist` имён/сервисов).
- **Поведение для вновь создаваемых контейнеров настраивается явно**
  (`new_containers`: `scrape` или `ignore`). Предикат решения для любого
  контейнера детерминирован и одинаков для генератора конфига и UI-бейджа:
  1. имя/сервис в явном `deny` → не скрейпится;
  2. имя/сервис в явном `allow` → скрейпится;
  3. иначе применяется дефолт для несконфигурированных контейнеров
     (`new_containers` / `default_scrape_policy`: `scrape` или `ignore`).
  - Для режимов UI «Скрейпить всех, кроме запрещённых», «Только выбранные»,
    «Скрейпить существующие, новые по умолчанию нет» UI собирает эту же триаду
    (`allow`, `deny`, `default_scrape`), не дублируя логику в двух местах.
- Применение настроек: Velez рендерит файл конфигурации Alloy (docker_sd targets +
  `relabel` keep/drop по `__meta_docker_container_label_verv_service` и имени
  контейнера — **без** Docker `name` подстрокового фильтра и **без** мутации меток
  работающих контейнеров) и вызывает **reload без пересоздания контейнера**
  (`POST /-/reload` на Alloy HTTP или `SIGHUP`). Alloy подхватывает старт новых
  контейнеров через Docker events и применяет к ним те же relabel-правила.
- При смене только списков allow/deny/deфолта контейнеры сервисов **не**
  пересоздаются. Перезапуск Velez перечитывает настройки из durable-хранилища и при
  расхождении с рендером сверяет конфиг с содержимым файла на volume.

### 4.4 Состояния плиток Logs / Metrics / Traces и тултипов на `/service/:key`

Общие визуальные правила из `ui-pages.md` сохраняются: нейтральные цвета
(`--fg-mid`, `--bg2`, рамка `--border-s`), иконка слева от текста в одну строку,
ширина сетки плиток равна ширине блока статистики, без отдельного заголовка
`Observability & Tools`, скругления через токены. Плитки `Errors` и `Git` пока
остаются прежними заглушками (`not available`).

Три состояния observability-плитки:
- **Unlocked (ссылка готова и сигнал доступен)**: `cursor: pointer`, клик открывает
  сформированную ссылку в новой вкладке.
- **Signal disabled (инструмент подключён, но для этого сервиса сигнал выключен)**:
  нейтральная приглушённая плитка (`cursor: not-allowed`, `aria-disabled="true"`),
  tooltip показывает **конкретную причину и где включить** (не общий текст
  `not available`). Примеры:
  - Logs: «Log collection is disabled for this service — configure in Grafana
    plugin → Log collection» (или «Banned in Grafana plugin log settings»).
  - Metrics: «No metrics port enabled — mark a metrics port in .verv or enable it
    here» / «VictoriaMetrics is not linked — connect it in Grafana plugin».
  - Traces: называет недостающее условие (`otel_port` в `.verv` или traces
    destination в плагине).
- **Not linked (Grafana вообще не привязана ни к плагину, ни к сервису)**:
  плитка заблокирована с тултипом, предлагающим подключить/привязать observability
  tool (и точкой входа в диалог линковки: выбрать Grafana из развёрнутых в Velez или
  указать внешний URL). Никакой ссылки на 404.

**Бейдж сбора логов**:
- На сервисе, для которого сбор логов Alloy включён, плитка/бейдж Logs визуально
  помечает, что сбор активен (спокойный индикатор/StatusDot или иконка-метка без
  ярких цветовых акцентов — тон задаёт нейтральный стиль `ui-pages.md`).
- При наведении (hover) на бейдж сервиса со включённым сбором логов показывается
  **чистый лаконичный тултип**: сбор логов для этого сервиса включён + точный путь,
  где это настраивается (Grafana plugin → Log collection, с указанием какое
  правило действует: all / allowlist / new-containers default). Тултип на chures
  `data-tooltip-id="root-tooltip"` (или общий Tooltip-паттерн проекта) без
  кастомных попапов.

## 5. Провизионируемые по умолчанию дашборды и datasources

В Velez-Grafana через Grafana file provisioning (`/etc/grafana/provisioning/...`,
провайдеры датасорсов и дашбордов с `allowUiUpdates: true`, чтобы пользователь мог
править их в UI Grafana):

- Datasources (UID фиксированы и стабильны, чтобы ссылки работали всегда):
  - `loki` (uid `loki`) → URL Loki;
  - `victoriametrics` (uid `victoriametrics`, type `prometheus`) → URL
    VictoriaMetrics; при подключённом VM он становится default datasource;
  - `tempo` (uid `tempo`) → URL Tempo (при необходимости trace-to-logs datasource
    config на Loki, если явно включено — только если используется стандартными
    полями Loki datasource).
- Дашборды (JSON встроены в Go через `go:embed`, **никаких секретов внутри**):
  - **`Velez Service Overview`** — UID `velez-service-overview`, переменная
    шаблона `service` (`var-service`), метрики контейнера из cAdvisor с лейблом
    `service` (CPU, memory, network, restarts) + ссылка/панель логов по `service`.
    URL-шаблон по умолчанию для Metrics:
    `/d/velez-service-overview/velez-service-overview?var-service={{service}}`.
  - **`Velez PostgreSQL`** — UID `velez-postgres`, переменная `service`
    (совпадает с `VERV_SERVICE` PG-инстанса, чтобы метки совпали), панели из
    метрик `postgres_exporter` (connections, transactions/QPS, locks, cache hit,
    database size) + контейнерные метрики. Дефолтный override для типа
    `service-pgaas`:
    `/d/velez-postgres/velez-postgres?var-service={{service}}`.
- Дефолтный шаблон Logs: ссылка на Loki Explore / Logs Drilldown с фильтром по
  лейблу `service="{{service}}"` (использует UID `loki`, например
  `/explore?left=<url-encoded JSON с datasource uid loki и expr {service="{{service}}"}>`
  или проверенный формат Logs Drilldown для версии Grafana 12 — выбирается один
  стабильный формат, проверяемый живым тестом реального открытия URL). В коде
  шаблона имя сервиса внутри JSON/query либо подставляется через `{{service}}` до
  URL-encoding с кастомной логикой для `/explore`, либо Grafana `var-service`
  drilldown URL; спецификация подстановки должна гарантировать корректный итоговый
  URL и покрываться unit-тестом с реальным `url.Parse`.
- Дефолтный шаблон Traces: TraceQL/Explore запрос по `service.name` = `{{service}}`
  с datasource `tempo` (конкретный формат проверяется на живой Tempo + Grafana).

## 6. Вкусовые принципы (сводка)

- Расширяем существующие поверхности (`ObservabilityTools`, `PluginMatrix`,
  `PluginManageDialog`, `InstanceListPage`, `CreateServiceDialog`), не плодим
  параллельных страниц и провижинеров.
- Простые декларативные URL-шаблоны с `{{service}}` вместо жёстких ссылок в коде или
  сложного конструктора дашбордов.
- Дефолт «скрейпить все логи» работает сразу; точечные allow/deny и поведение для
  новых контейнеров — явные и предсказуемые.
- Заблокированная фича всегда объясняет **причину** и **место, где её включить**;
  активный сбор логов виден на бейдже и раскрывается чистым tooltip по hover.
- Внешние чужие контейнеры и конфиги не перезаписываем и не перезапускаем без
  явного действия пользователя.

## 7. Карточки Trello (доска Verv, Artel roadmap `Velez UI improvements`)

Группа Artel roadmap `Observability: Grafana AAS и плагин`
(`c1ded338-d0d1-418d-a712-dd7dddb3618c`, roadmap `27dadac9-2705-43ad-9b2f-4ce2e5470938`):

Все пять карточек находятся в колонке `Ready to pickup` и добавлены в группу Artel roadmap:

- `6b37d7a235cd2aa9a0c588fa` — https://trello.com/c/i9jlEItC — Grafana AAS + мастер стека + провизионирование.
- `6b37dc66609553becbbd2859` — https://trello.com/c/S0DV5aqI — Loki, VictoriaMetrics, Tempo AAS + `postgres_exporter` для Postgres.
- `6b37d7a4772911838b0a0e38` — https://trello.com/c/SjEMNiwe — Плагин Grafana: Enable/линковка, форма в `PluginManageDialog`, шаблоны URL, stateless настройки.
- `6b37d7a5ba2c1188998124e9` — https://trello.com/c/IsPhAD4i — Поля `metrics`/`otel_port` в vervonomicon, состояния плиток Logs/Metrics/Traces и бейдж логов.
- `6b37d7a65334a5389e8f33ee` — https://trello.com/c/Fk6cOyb6 — Velez-managed Alloy collector, конфиг и hot reload, allow/deny/new-containers.
