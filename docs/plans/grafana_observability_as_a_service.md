# Observability: Grafana AAS, плагин Grafana, Alloy и ссылки со страницы сервиса

Статус: **реализовано и проверено e2e** (продуктовые решения зафиксированы пользователем 2027-01-01) (2027-01-01, три раунда
уточнений). Канонические правила: `docs/product-rules/observability.md`, общий
AAS-контракт: `docs/product-rules/as-a-service.md` (вырезы §2.4 и §2.6 согласованы).

## 1. Что получает пользователь

1. Четыре новых AAS-движка: **Grafana** (`/grafana`), **Loki** (`/loki`),
   **VictoriaMetrics** (`/victoria-metrics`), **Tempo** (`/tempo`) — каждый со
   своим списком `InstanceListPage`, экраном в `CreateServiceDialog`, секцией
   Connection/credentials на `/service/:key` и безопасным Drop. Деплой только
   через builtin `.verv` descriptor → `CreateNewDeploy` → существующие jobs.
2. В мастере Grafana — опции стека: **Loki**, **VictoriaMetrics**, **Tempo** и
   **Alloy collector**. Выбранные бэкенды разворачиваются как самостоятельные
   AAS-инстансы; в Grafana автоматически провизионируются их datasources и два
   встроенных дашборда (`Velez Service Overview`, `Velez PostgreSQL`).
3. **Плагин Grafana** (`VervPluginType_grafana = 9`): виден в `PluginMatrix`
   (Control Plane) и в single-node списке плагинов; открывает
   `PluginManageDialog` со своей формой настроек. Работает в **single-node и
   cluster**. Включение предлагает «Deploy Grafana stack» (запускает те же AAS
   create jobs) или «Link existing/external Grafana» (пикер Velez Grafana либо
   внешний URL с `Ping`). На сервисе тоже можно привязать внешнюю или Velez
   Grafana, переопределив привязку плагина.
4. **Полный сбор данных через Velez-managed Alloy** (и только его — внешние
   Promtail/Alloy не трогаем):
   - логи контейнеров → Loki;
   - метрики отмеченных metrics-портов (+ cAdvisor для метрик контейнеров в
     `Velez Service Overview`) → VictoriaMetrics `remote_write`;
   - трейсы (OTLP receiver в Alloy) → подключённый Tempo.
5. **Скрейп логов управляется из настроек плагина**: дефолт «скрейпить всех»,
   `allow` и `deny` списки по точному сервису/`VERV_SERVICE` или имени контейнера,
   настраиваемое поведение для новых контейнеров (`scrape`/`ignore`). Применение
   через рендер `config.alloy` на volume и hot reload (`POST /-/reload` или
   `SIGHUP`), **без пересоздания сервисов** и **без изменения их Docker-меток**.
6. **Рабочие плитки Logs / Metrics / Traces на странице сервиса** с простыми
   относительными URL-шаблонами (`{{service}}`), дефолтом для всех сервисов,
   override по типу сервиса (например Postgres → `service-pgaas`) и общим Logs
   drilldown (Explore / Logs Drilldown, не обязательно дашборд). Каждая плитка
   либо ведёт на правильный контекстный URL, либо заблокирована с тултипом,
   называющим **конкретную причину и место включения**. Бейдж Logs при включённом
   сборе показывает это состояние и даёт чистый tooltip при hover с путём в
   настройки плагина.

## 2. Locked продуктовые решения (не переспрашивать)

- Модель **Unified**: плагин не имеет своего отдельного провижинера; деплой
  стека из плагина вызывает те же AAS create jobs. Никакого синглтон-стека
  плагина отдельно от AAS-инстансов (дефолтный стек создаёт именованный
  Grafana AAS + выбранные бэкенды и сразу записывает их в привязку плагина).
- **Alloy — дефолт и единственный коллектор Velez.** Promtail не деплоится и не
  конфигурируется. Внешние инструменты/коллекторы пользователя только линкуются
  по URL и не перенастраиваются.
- **VictoriaMetrics — AAS** (бэкенд метрик, не внешняя ссылка по умолчанию).
- **Полный сбор метрик и трейсов** входит в первый объём, а не «ссылки потом».
- Поверхности: `InstanceListPage` для всех четырёх бэкендов; плагин живёт в
  `PluginManageDialog` через `pluginForms` (новый enum `grafana = 9`, старые
  значения не переиспользуются и не сдвигаются).
- **URL-шаблоны**: относительные пути с `/` от browser-reachable base URL
  выбранной Grafana или полные `http(s)` URL; плейсхолдер `{{service}}` (и
  опционально `{{service_type}}`, `{{container}}`). Приоритет: override типа
  сервиса → дефолт сигнала; base URL: линковка сервиса → линковка плагина.
- **Metrics unlock**: флаг `metrics: true` (и опциональный `metrics_path`) на
  порте `app.ports[]` в `deployment.yaml` ИЛИ включённый переключатель metrics
  порта в секции observability сервиса; при отсутствии подключённой
  VictoriaMetrics — остаётся заблокированной с указанием этого в tooltip.
- **Traces unlock (строго оба условия)**: (1) в `.verv` `deployment.yaml`
  заполнено специальное поле `app.otel_port` (одной env-переменной недостаточно)
  **и** (2) в плагине настроен и подключён traces destination (Tempo / traces
  endpoint). Иначе Traces заблокирована и tooltip называет невыполненное
  условие. При включении трейсинга и явном recreate сервиса ему задаются
  `OTEL_EXPORTER_OTLP_ENDPOINT` (на Alloy OTLP receiver) и
  `OTEL_SERVICE_NAME` (имя сервиса).
- **Стандартные дашборды провизионируются** (`Velez Service Overview` и
  `Velez PostgreSQL`), к Postgres AAS добавляется sidecar `postgres_exporter`
  (порт `9187`, метка `metrics: true`), включённый по умолчанию когда PG
  привязан к VM-стеку. Для переключения существующих PG AAS добавление
  сайдкара идёт явной операцией («Enable Postgres metrics») с пересозданием
  только этой PG-группы и предупреждением — никаких фоновых пересозданий чужих БД.
- **Согласованные вырезы AAS**: §2.6 onboarding существующих контейнеров — нет
  (внешняя Grafana линкуется URL); §2.4 typed sub-resource CRUD UI — нет.
  Остальные части §2 (списки, мастера, Connection/credentials, Drop, иконки,
  тесты) обязательны.

## 3. Архитектура и контракты

### 3.1 Общие решения по данным и stateless

- **Почему не `velez.plugins` для конфига**: `velez.plugins` хранит только
  `(plugin_type PK, service_id)` и существует только в Postgres. Для конфига
  плагина и линковок нужна отдельная модель хранения, единая для обоих режимов:
  - новые proto `api/grpc/grafana_api.proto` (`GrafanaAPI`), `loki_api.proto`
    (`LokiAPI`), `victoria_metrics_api.proto` (`VictoriaMetricsAPI`),
    `tempo_api.proto` (`TempoAPI`) с `Create...Instance`/`List...Instances`/
    `Drop...Instance`/`Get...InstanceCredentials` — создание Grafana с опциями
    `include_loki`/`include_victoria_metrics`/`include_tempo`/`include_alloy`
    разворачивает весь выбранный стек одной durable-задачей (поэтому отдельного
    `DeployObservabilityStack` RPC нет — мастер и кнопка Deploy stack в плагине
    вызывают `GrafanaAPI.CreateGrafanaInstance`), а `observability_api.proto`
    (`ObservabilityAPI`) содержит методы:
    - `GetObservabilityConfig` / `UpdateObservabilityConfig` (глобальная привязка
      Grafana — source: `velez_instance` с `service_key` или `external` с `url`;
      traces destination (Tempo URL / instance); metrics backend (VM URL /
      instance); шаблоны `logs`, `metrics`, `traces` default + `type_overrides`
      map ключ `service-pgaas` → URL; политика скрейпа `log_scrape`: `default_scrape`
      bool, `allow` repeated string, `deny` repeated string);
    - `GetServiceObservability` / `UpdateServiceObservability` (per-service:
      override привязки Grafana — instance или external URL + Ping проверка;
      override включённости metrics-порта (`enabled` / `port` / `path`);
      вычисленный сервером view для плиток: для каждого сигнала
      `state: unlocked|signal_disabled|not_linked`, `resolved_url`, `reason`,
      `tooltip`, `log_scraping_enabled` + эффективное правило — чтобы UI
      **не дублировал** логику allow/deny и `otel_port` в TypeScript).
  - **Хранилище**: новый узкий интерфейс в `internal/storage`
    (`ObservabilityConfigStorage`: `Get`, `Save`, `GetServiceOverride`,
    `UpsertServiceOverride`, `DeleteServiceOverride`) с реализациями:
    - Postgres: миграция goose (`velez.observability_settings` одна строка
      `id=1` + JSONB `config`, и `velez.service_observability_overrides`
      `service_name PK, config JSONB`) — sqlc запросы, регенерация sqlc пиннутой
      версии `v1.30.0`;
    - Single-node `local_storage`: реализация того же интерфейса на базе
      разрешённого механизма mounted-volume хранения (по аналогии с
      `local_storage/settings.go` / `secrets.Store` file backend — атомарная
      запись файла `0600` на томе `local_state_path` внутри storage-пакета,
      никаких прямых обращений к файлам из feature-кода и никакого in-memory
      кэша). Перезапуск читает с volume/из Postgres.
- **Статус плагина в `ListPlugins`**: сейчас `plugin_service.go` собирает
  `active` из `storage.Plugins().ListPlugins()` и дополняет `auto_update`.
  Добавить `grafana` в выдачу: в cluster — по данным `velez.plugins` +
  наличия конфига/контейнеров стека, в single-node — расширить
  `dockerPluginsStorage` обнаружением по маркер-лейблу `velez.plugin=grafana`
  (или Velez-managed Alloy/Grafana меткам стека) и/или сохранённому конфигу,
  не ломая `pluginContainerNames` (его тесты ожидают прежние строки — проверить
  существующие тесты `plugin_service_test.go` и дополнить). `EnablePlugin` case
  `pb.VervPluginType_grafana`: enqueue плоского task payload
  `EnableGrafanaPluginTaskPayload` (без `oneof` в `tasks.proto`!), чей job graph
  вызывает существующие AAS create jobs (Grafana + выбранные Loki/VM/Tempo +
  Alloy) и сохраняет получившиеся инстансы как привязку плагина.
- **`tasks.proto`**: все новые payload'ы задач — плоские сообщения без `oneof`,
  секреты (пароль админа Grafana, токены Loki если включается auth) — в
  `secrets.Store` через `SecretRef`, в payload только ссылки/имена.

### 3.2 Builtin дескрипторы `.verv` и сети

- Новые каталоги в `internal/service/service_manager/vervonomicon/builtin/`:
  - `grafana/` — `grafana/grafana` (версия pinned, например `12.3` или
    актуальный стабильный тег — зафиксировать конкретный тег, не `latest`), порт
    `3000`, volume `/var/lib/grafana`, env admin через overlay сервис-слоя,
    healthcheck на `/api/health`, монтирование volume с provisioning файлами
    (`/etc/grafana/provisioning`), маркер `velez.grafana=true` и
    `DisplayNameLabel`. Проверить: Grafana provisioning пути volume монтируются
    через `volumes` или `FileConfig` (в builtin используются `volumes` +
    генерация файлов в volume либо `CreateSmerd` `FileConfig` — предпочесть
    `FileConfig` для `datasources.yaml`, `dashboards.yaml` и JSON дашбордов,
    чтобы `build`/redeploy воспроизводил их без записи в чужой volume; см. как
    уже применяется `FileConfig` в `create_smerd` и тесте
    `create_smerd_request_roundtrip_test.go`).
  - `loki/` — `grafana/loki` (pinned tag), порт `3100`, volume `/loki`,
    `FileConfig` минимального single-binary конфига (`auth_enabled: false`,
    filesystem storage + WAL на `/loki`), healthcheck `/ready`.
  - `victoriametrics/` — `victoriametrics/victoria-metrics` (pinned tag), порт
    `8428`, volume `/storage`, healthcheck `/health`.
  - `tempo/` — `grafana/tempo` (pinned tag), порты `3200` (HTTP), `4317`/`4318`
    (OTLP gRPC/HTTP), volume для trace blocks, `FileConfig` `tempo.yaml` с
    `distributor.receivers.otlp` (grpc `0.0.0.0:4317`, http `0.0.0.0:4318`) и
    `storage.trace.backend: local`, healthcheck `/ready`.
  - `alloy/` — `grafana/alloy` (pinned tag), config `/etc/alloy/config.alloy`
    (`FileConfig` или volume + генерация; volume нужен для мгновенного rewrite
    файла + `POST /-/reload` без пересоздания контейнера Alloy — **выбрать
    named volume** с конфигом Alloy, смонтированный и в Alloy, и записываемый
    через helper/exec в контейнере Alloy либо bind на node state dir. Наиболее
    простой путь без хелперов: Docker API `CopyToContainer` (`PUT /containers/{id}/archive`)
    tar-архива с `config.alloy` в существующий контейнер Alloy + `POST /-/reload`
    — не требует bind-хост путей и работает на удалённых нодах кластера через
    node Docker client!). Монтирования: `/var/run/docker.sock` (для
    `discovery.docker` / `loki.source.docker`) и volume для позиционных файлов
    Alloy (`/var/lib/alloy`). Маркер-метка `velez.observability.alloy=true`.
  - `postgres` — НЕ ломать существующий дескриптор: сайдкар `postgres_exporter`
    добавляется на уровне AAS job/overlay (либо `sidecars` в overlay
    `deployment.yaml` для новых PG с включённой опцией, env
    `DATA_SOURCE_NAME` из секретов PG через `secrets.Store`), с `ports` портом
    `9187` и `metrics: true`, чтобы штатный механизм меток портов его скрейпил.
- **Alloy в cluster**: job реконсиляции обходит активные ноды Velez (через
  node clients / Docker clients нод), на каждой создаёт или обновляет
  контейнер Alloy по точной метке `velez.observability.alloy=true` в общей сети
  окружения (или сети стека с доступом к Loki/VM/Tempo endpoints; endpoints
  для Alloy — reachable `host:port` ноды-хранителя или VCN адреса — выбирать
  reachable адрес из `AddressBook`, не предполагать одинаковый Docker DNS
  между разными нодами!). Для доступа к logs контейнеров на чужих нодах Alloy
  читает локальный Docker socket этой ноды.

### 3.3 Генератор конфига Alloy (единая функция)

- `internal/service/service_manager/observability/` — новый пакет с чистыми
  функциями (без глобального состояния):
  - `RenderAlloyConfig(cfg Config, endpoints Endpoints) string` — рендерит
    `config.alloy`:
    - `discovery.docker` по Docker socket; relabel rules из
      `cfg.LogScrape` (`deny` → `action = "drop"` до keep, `allow` + `default_scrape`
      → точное правило `action = "keep"`/`"drop"` по regex-списку с экранированием
      regexp.QuoteMeta каждого имени!). Метки логов: `service` (из `VERV_SERVICE`
      лейбла или container name), `container`, `job`.
    - метрики: `discovery.docker` (или статические/динамические target-списки
      по контейнерам с metrics-меткой — надёжнее `discovery.docker` + relabel
      `keep` по списку портов/контейнеров с включённым metrics портом, либо
      `prometheus.scrape` targets от discovery, обновляемые тем же job при
      добавлении/снятии metrics-порта), `__address__` = внутренний IP/имя
      контейнера:metrics_port, метка `service` = `VERV_SERVICE`, `metrics_path`
      из дескриптора → `prometheus.remote_write` в `<vm>/api/v1/write`. Также
      scrape cAdvisor endpoint (если cAdvisor деплоится/включается для метрик
      контейнеров — если на ноде cAdvisor не запущен, чтобы `Velez Service Overview`
      был живым из коробки, стек включает маленький контейнер `cadvisor` с
      `metrics`-меткой или Alloy собирает `prometheus.scrape` с builtin
      cAdvisor companion стека; решение: включить `cadvisor` как небольшой
      компаньон коллектора на ноде, как в текущем прод-стеке, в сети `metrics`
      или стека, и скрейпить его в Alloy с сохранением `container` и
      `container_label_verv_service` → `service`). cAdvisor отдаёт лейблы
      контейнеров как `container_label_verv_service` (проверить, что Docker
      labels включены в cAdvisor по умолчанию — в стандартном cadvisor образе
      включены; метка `container_label_verv_service` релейблится в `service`,
      а метрики без этого лейбла получают `service` из container name через
      relabel fallback — иначе дашборд по `var-service` останется пустым).
    - трейсы: `otelcol.receiver.otlp` (gRPC `0.0.0.0:4317`, HTTP `0.0.0.0:4318`)
      → `otelcol.exporter.otlp` в endpoint Tempo → `service` pipelines traces.
  - `EvaluateLogScrape(rule, serviceName, containerName)` — та же триада
    предиката для тестов (`deny` → false; `allow` → true; иначе `default_scrape`).
- После записи архива через `CopyToContainer`: вызов `POST /-/reload` на HTTP
  адрес Alloy (`http://<alloy-ip>:12345/-/reload`, запрос выполняется из Velez
  если сетевой доступ есть, или через `Exec` в контейнере `wget`/`curl -X POST
  http://127.0.0.1:12345/-/reload` — exec внутри самого контейнера работает
  всегда и не зависит от сети Velez→контейнер!). Проверять HTTP status и при
  неуспехе fallback на `SIGHUP` (`kill -HUP 1` через `Exec`), а задача фейлится
  с читаемой ошибкой, если конфиг невалиден и не применился.

### 3.4 Vervonomicon `metrics` и `otel_port`

- `internal/domain/vervonomicon/deployment.go`:
  - `Port`: `Metrics bool \`yaml:"metrics,omitempty"\``,
    `MetricsPath string \`yaml:"metrics_path,omitempty"\``.
  - `App`: `OtelPort int \`yaml:"otel_port,omitempty"\``.
- Проверить прохождение новых полей через:
  - `vervonomicon.MergeEnvironment` (`overlay.go` — base сохраняется, когда
    overlay не указал поле; добавить unit-тест merge);
  - валидацию неизвестных полей / `onboard_blocks.go` и `build.go` — новые
    поля не должны подсвечиваться как неподдерживаемые ошибки при штатном
    parse/reconcile; в `build` не сбрасывать существующие флаги без причины;
  - сохранение в `local_storage`/`postgres` vervonomicons (`YAML` round-trip
    тест на `metrics: true` и `otel_port: 4317`).
- Сигнал metrics/traces считается заданным из сохранённого `.verv` дескриптора
  сервиса + ручного override в `service_observability_overrides`. Для сервисов
  с контейнером, у которого дескриптор ещё не собран (есть кнопка `Build
  vervonomicon`), UI объясняет, что нужно собрать/обновить `.verv` дескриптор
  либо включить metrics-порт вручную в секции observability.

### 3.5 Ссылка и шаблоны (backend + frontend)

- Backend резолвер URL-шаблона (`internal/service/service_manager/observability/links.go`):
  - подстановка `{{service}}`, `{{service_type}}`, `{{container}}` с корректным
    escaping; для обычных query (`var-service={{service}}`) — стандартная
    подстановка `url.QueryEscape`; для `/explore?left=<json>` заранее
    зафиксировать шаблон с плейсхолдером внутри готового URL-encoded JSON —
    проще и надёжнее хранить дефолтный Logs шаблон как готовую строку с
    URL-encoded `%7B...%7D` или использовать `var-service` формат Logs
    Drilldown (`/a/grafana-lokiexplore-app/explore/service/{{service}}/logs`
    для Grafana 12) и проверить реальным браузером/Grafana API на e2e. В
    unit-тесте разбирать итог через `net/url` и проверять, что query не
    ломается и значение сервиса читается обратно.
  - `GetService` / `ServiceBaseInfo` (additive поле, например
    `ServiceObservabilitySummary observability = N` или отдельный лёгкий
    batch RPC `GetServicesObservability`) — лучше отдельный RPC
    `GetServiceObservability(service_key)` на странице сервиса (Hero запрашивает
    его для текущего сервиса, React Query кэширует/инвалидирует при смене
    настроек), чтобы не раздувать `ListServices` и не менять контракт списка.

### 3.6 Frontend (`pkg/web/Velez-UI`)

- **Иконки**: добавить иконки в `components/base/icons/` (Grafana, Loki,
  VictoriaMetrics, Tempo — SVG в стиле существующих иконок) и зарегистрировать
  в `serviceHeroIcons.tsx` (`AAS_HERO_ICONS`, `SERVICE_LABEL_HERO_ICONS` для
  `service-grafana`, `service-loki`, `service-victoriametrics`, `service-tempo`,
  `PRODUCT_SCREEN_HERO_ICONS` для новых экранов `serviceScreen.ts`).
- **Роуты и сайдбар**: `/grafana`, `/loki`, `/victoria-metrics`, `/tempo` в
  `Routes.ts`, `Router.tsx`, `MainLayout.tsx` (с учётом блока `Show more` и
  правила подсветки пункта сайдбара на `/service/:key` — `serviceNavId.ts` по
  новым derived labels; `aasRoutes.ts` для пост-Drop возврата).
- **Страницы списков**: адаптеры `InstanceListPage` (по образцу
  `PostgresPage.tsx`/`S3Page.tsx`) с `ItemComponent`, `useItems` query hooks,
  `provisioning` из `List...Response.provisioning` и `isInstanceProvisioning`.
- **Мастер создания**: экраны `<Engine>Screen` для 4 движков + Grafana stack
  options (Loki, VictoriaMetrics, Tempo, Alloy collector чекбоксы — Alloy по
  умолчанию включён, если выбран хотя бы один бэкенд), `BoxSelector`,
  `PortExposure`, `TaskProgressScreen`. В `CreateServiceDialog` зарегистрировать
  в `PRODUCT_CARDS` и `SCREEN_TITLES`.
- **Страница сервиса**:
  - секция Connection/credentials для 4 типов (маскированные секреты, Reveal/Copy,
    `Get...Credentials`, external/browser URL отдельно от internal endpoint),
    ветка Drop в `ServiceLifecycleActions` (либо общий обработчик по типу) с
    `ConfirmDialog` и `aasRoutes` возвратом;
  - `Postgres` Connection/секция observability: кнопка/тогл `postgres metrics`
    (`postgres_exporter` sidecar) для существующих инстансов с явным
    подтверждением пересоздания PG-группы;
  - `ObservabilityTools.tsx` (в `ServiceHero`): получает данные
    `GetServiceObservability`; рендерит Logs/Metrics/Traces по §4.4 правилам
    `observability.md` (neutral стиль `ui-pages.md`, `aria-disabled`,
    `data-tooltip-id="root-tooltip"` с конкретным текстом причины/места
    настройки; при unlocked — `<a href={url} target="_blank"
    rel="noopener noreferrer">` с `cursor: pointer`). Бейдж/индикатор включённого
    сбора логов на Logs с tooltip «Log collection is on (<правило>) —
    configure in Grafana plugin → Log collection». Errors/Git — без изменений.
  - Действие «Link observability / Configure» (небольшая кнопка рядом или в
    тултипе не сделать кнопку — лучше рядом ненавязчивой иконкой-ссылкой/в
    выпадающем меню или в секции Connection/Overview настроек observability,
    НЕ меняя одобренную верхнюю панель Restart и не возвращая заголовок
    `Observability & Tools`) открывает диалог линковки сервиса: выбор Grafana
    из развёрнутых в Velez или внешний URL + Ping, включение metrics-порта,
    переключение политики логов сервиса (allow/deny override → пишет в списки
    плагина с переходом на полные настройки).
- **Плагин в Control Plane / Plugins**: `VervPluginType_grafana` добавится в
  сгенерированный TS enum после `make codegen` (пиннутые версии инструментов из
  `tools/codegen-versions.txt`, не перегенерировать вслепую `latest`). Добавить
  пункт в `pluginForms` (`PluginManageDialog.tsx`) с новой формой:
  - вкладки/секции внутри модалки (один экран, аккуратные секции): `Link`
    (radio: развёрнутая в Velez Grafana из списка vs External URL + Ping;
    traces destination: Velez Tempo picker или external; metrics backend:
    Velez VM picker или external; кнопка `Deploy stack` с мини-выбором бэкендов
    и прогрессом задачи);
  - `Dashboard links`: три группы (Metrics default + таблица overrides «Тип
    сервиса (Dropdown: General/Postgres/S3/...) → URL-шаблон» с `+` в правом
    верхнем углу таблицы по `ui-pages.md`, редактирование через диалог,
    удаление через `ThreeDotMenu` + `ConfirmDialog`; Logs общий drilldown URL;
    Traces URL) с подсказкой про `{{service}}`;
  - `Log collection (Alloy)`: дефолтный режим (все кроме запрещённых / только
    выбранные / явный default для новых), тогл `Scrape newly created containers
    by default`, две таблицы `Allow` / `Deny` через `SimpleTable` или общий
    паттерн (`+` справа сверху, редактирование в диалоге, удаление в меню трёх
    точек с подтверждением — строго `ui-pages.md`). Сохранение — одной явной
    кнопкой `Save` внизу с отображением прогресса применения/reload Alloy.

## 4. Разбиение на партии реализации (порядок вертикальных срезов)

1. **Контракт и codegen (общий фундамент, делается первым одним куском)**:
   `VervPluginType_grafana = 9` в `control_plane_api.proto`, новый
   отдельные proto по образцу `redis_api.proto` для каждого движка
   (`grafana_api.proto`, `loki_api.proto`, `victoria_metrics_api.proto`,
   `tempo_api.proto` с `Create/List/Drop/GetCredentials` и единый generic core
   в `observabilityaas`) + `observability_api.proto` (`ObservabilityAPI`),
   плоские payload'ы в `tasks.proto`, миграция + sqlc для конфига плагина и
   overrides, новые `LabelService*` + `classifySmerdLabels` + `service_labels.go`,
   vervonomicon поля `metrics`, `metrics_path`, `otel_port`. Запуск `make codegen`
   пиннутыми версиями. Не раздавать параллельным агентам пересекающиеся proto/
   `tasks.proto`/`service_labels.go` одновременно.
2. **Срез A — Бэкенды Loki, VictoriaMetrics, Tempo AAS + Alloy дескриптор +
   генератор `RenderAlloyConfig`** (можно параллельно по движкам в отдельных
   каталогах после среза 1): builtin дескрипторы, create/drop jobs, секреты,
   `Get...Credentials`, хранение/лейблы stateless, transport impl, списки UI,
   экраны создания, Connection, Drop, иконки. Генератор конфига Alloy с unit-
   тестами предиката allow/deny/default и корректного HCL-синтаксиса.
3. **Срез B — Grafana AAS + мастер стека + провизионирование дашбордов и
   datasources**: Grafana builtin дескриптор с admin secret в `secrets.Store`,
   create/drop jobs (включая компаньонов из опций), Grafana provisioning
   datasources (`loki`, `victoriametrics`, `tempo` стабильных UID) и JSON двух
   дашбордов (`go:embed`), `GrafanaScreen` с опциями Loki/VM/Tempo/Alloy, `/grafana`
   список, Connection/credentials, Drop, иконки. Живой тест: Grafana отвечает
   `/api/health`, datasources добавлены (`/api/datasources`), оба дашборда
   отдаются по UID через `/api/dashboards/uid/<uid>`.
4. **Срез C — Плагин Grafana, привязки, шаблоны и `ObservabilityAPI`**:
   `EnablePlugin` case `grafana` + task payload + job деплоя стека через те же
   AAS пути; `PluginMatrix` + форма в `PluginManageDialog` (`Link`, `Dashboard
   links`, `Log collection`); хранение в Postgres (cluster) и mounted-volume
   storage (single-node); single-node `dockerPluginsStorage` + `ListPlugins`
   без поломки старых плагинов; Ping проверки внешних URL; резолвер ссылок с
   unit-тестами.
5. **Срез D — Alloy деплой на ноды, reload и `GetServiceObservability` + плитки
   страницы сервиса**: per-node Alloy reconcile (single = 1 нода, cluster = все
   ноды с меткой), запись `config.alloy` через Docker `CopyToContainer` +
   reload `/‑/reload`/SIGHUP через `Exec`, метрики scrape (metrics-порты +
   cAdvisor) → VM, логи → Loki, OTLP traces → Tempo; `GetServiceObservability`
   возвращает unlocked/locked + URL + причина + `log_scraping_enabled`;
   обновлённый `ObservabilityTools` в Hero с тултипами и бейджем логов, диалог
   линковки сервиса и тогл metrics-порта; Vitest на `ObservabilityTools`.
6. **Срез E — `postgres_exporter` sidecar + e2e группа `observability`**:
   `postgres_exporter` для PG AAS (создание PG с VM стеком и явная кнопка
   включения для существующего PG), метрика/панели дашборда `velez-postgres`
   заполнены реальными рядами; scoped e2e `tests/e2e` группа `observability`
   (`make e2e-group GROUP=observability`) на реальном Docker.

## 5. Проверка и критерии приёмки

- **Сборка и статика**: `go build ./...`, `golangci-lint run` (отдельные
  `err = ...` и `if err != nil`; struct literals в переменную перед вызовом;
  `wsl_v5`), `cd pkg/web/Velez-UI && bun run build` (или команда проекта) и
  `vitest` на затронутые компоненты (`serviceHeroIcons.test.ts` обязательно).
- **Настоящие интеграции (без новых ручных фейков)**: реальный Docker для
  runtime/дескрипторов/Alloy reload (`ExecInspectedContainer`, `CopyToContainer`),
  реальный disposable Postgres для cluster-хранилища конфигурации; unit-тесты
  чистых функций рендера конфига и резолва ссылок допустимы без сетевых фейков.
- **Живой end-to-end сценарий (single-node и проверка путей cluster)**:
  1. Из `CreateServiceDialog` развернуть Grafana с Loki, VictoriaMetrics, Tempo
     и Alloy → все AAS появляются на своих `/...` списках (с `ProvisioningRow`
     в ходе задачи) и открываются на `/service/:key` с Connection и credentials;
     в Grafana через API видны 3 datasource и 2 дашборда.
  2. В плагине `grafana` (открытие через `PluginManageDialog`) привязать эту
     Velez Grafana + Loki/VM/Tempo endpoints → сохранить; перезапустить Velez →
     привязка, шаблоны и настройки скрейпа восстановлены полностью.
  3. Развернуть два обычных сервиса (например generic hello_world и Postgres AAS
     с метриками): в Alloy конфиге по умолчанию логи скрейпятся обоих → в Loki
     через API/query реально находятся строки с лейблом `service` нужного сервиса.
     Внести сервис A в `deny` → после reload (без рестарта контейнеров сервисов —
     сверить Docker container IDs до и после!) новые логи сервиса A перестают
     попадать в Loki, а сервиса B продолжают. Включить `allow` для B и
     `default_scrape=false` → только B скрейпится; новый сервис C не скрейпится,
     пока его явно не добавят в `allow`. Включить `default_scrape=true` → C
     скрейпится автоматически без ручного перезапуска Alloy.
  4. Отметить порт сервиса `metrics: true` (или включить метрики для PG) →
     `GetServiceObservability` отдаёт `unlocked` и в VictoriaMetrics появляются
     ряды с лейблом `service` этого сервиса; клик по плитке Metrics открывает
     `/d/velez-service-overview...?var-service=<service>` (для Postgres —
     `/d/velez-postgres...?var-service=<pg>`) и на дашборде есть данные.
  5. Traces: сервис без `otel_port` → плитка заблокирована с тултипом про
     `otel_port`; сервис с `otel_port`, но без traces destination в плагине →
     заблокирована с тултипом про traces destination. Заполнить `otel_port` и
     привязать Tempo в плагине + явно задеплоить сервис с `OTEL_EXPORTER_OTLP_
     ENDPOINT`/`OTEL_SERVICE_NAME` → приложение отправляет OTLP span → span
     находится в Tempo через TraceQL по `service.name` → плитка Traces ведёт на
     открывающую этот TraceQL URL.
  6. Logs drilldown: клик по Logs ведёт на сформированный URL, открывающий логи
     именно этого сервиса (проверено реальным запросом URL → HTTP 200 и
     параметрами запроса). Hover на бейдже Logs сервиса со включённым сбором
     показывает тултип, что сбор включён и где он настраивается.
  7. Перезапуск Velez после создания: credentials, инстансы, плагин, шаблоны и
     конфиг Alloy читаются из Postgres/контейнеров/volume, без потери состояния
     и без обращения к внешнему чужому Promtail.


## 6. Статус реализации и фактическая верификация (2027-01-01)

Реализовано и проверено на живом Docker (без моков Docker/Postgres):
- Четыре AAS-движка (label-derived, без satellite таблиц и in-memory кэшей) +
  builtin дескрипторы `grafana` (`grafana/grafana:12.3`), `loki` (`grafana/loki:3.4.2`),
  `victoriametrics` (`victoriametrics/victoria-metrics:v1.115.0`), `tempo`
  (`grafana/tempo:2.7.2`), `alloy` (`grafana/alloy:v1.9.1`, команда positional path
  `run /etc/alloy/config.alloy` — у Alloy v1.9 нет флага `--config.file`).
- Grafana create задача разворачивает выбранных компаньонов и Grafana, пишет
  datasource YAML (UID `loki`, `victoriametrics`, `tempo`) и дашборды
  `velez-service-overview`/`velez-postgres` и синхронизирует линковку плагина,
  затем ставит задачу `apply_observability_config`. Отдельного RPC
  `DeployObservabilityStack` нет — UI использует `CreateGrafanaInstance`.
- `ObservabilityAPI` (7 RPC): `GetObservabilityConfig`, `UpdateObservabilityConfig`,
  `PingObservabilityTarget`, `GetServiceObservability`, `UpdateServiceObservability`,
  `SetPostgresMetricsExporter` (6 RPC в proto:
  Alloy apply ставится через `UpdateObservabilityConfig`/`UpdateServiceObservability`
  или автоматически в конце create задачи). Изменение metrics-override в
  `UpdateServiceObservability` тоже ставит задачу `apply_observability_config` и
  возвращает `entity_id`/`action` в ответе — ручной повторный `UpdateConfig` для
  применения метрик не требуется.
- Cross-slice `docker_it` (7 тестов на реальном Docker, `-p 1`) прошли на итоговом дереве.
- Группа e2e `observability` (`make e2e-group GROUP=observability`, DinD изолирован):
  3 теста `Test_Observability*` (`parallel: 1`) прошли дважды подряд и дополнительно
  повторены после добавления авто-apply метрик. Образ `velez:e2e` собирался из текущего
  дерева. Дополнительно в `tests/e2e/helper_environment.go` исправлен пропущенный
  `grpc.WithStreamInterceptor` auth заголовка для `WatchTask` стримов.
- Известные ограничения первого объёма: cluster multi-node раскладка Alloy на
  удалённые ноды ходит на их Docker TCP `2375` (`cluster_apply.go`) — если у нод
  Docker TCP закрыт, Alloy ставится на локальную ноду и ошибки удалённых нод
  агрегируются; автоматической инъекции `OTEL_*` env в работающие сервисы без
  пересоздания нет (приложения экспортируют OTLP в endpoint Alloy).
