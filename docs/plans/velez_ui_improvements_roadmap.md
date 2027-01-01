# Velez UI Improvements — Roadmap

Цель: серьёзный, единообразный UI без «зоопарка» паттернов. Одна Velez = одно окружение.
Правила зафиксированы в `docs/product-rules/ui-pages.md`.

## Этап 1 — Списки экземпляров и страница сервиса (в работе)

- [x] **Подсветка типа открытого сервиса в сайдбаре вместо Services** (карточка Trello `6b32ba92695805a5caa0af1b`, https://trello.com/c/1JMn4JP9, группа Этапа 1 в Artel roadmap): `MainLayout` на `/service/:key` вычисляет `activeNav` через `serviceTypeToNavId` по лейблам/`isDind`/`isVcn`/префиксу имени, свёрнутый хвост `Show more` раскрывается для активного пункта, пункт получает `aria-current="page"`.

- [x] **Иконки Hero для всех AAS-сервисов и pre-commit проверка покрытия** (карточка Trello `6b32b8c8b02fe3250f49549b`, https://trello.com/c/25a8Gpy8, группа Этапа 1 в Artel roadmap): единый реестр `serviceHeroIcons.tsx` (`AAS_HERO_ICONS`, `SERVICE_LABEL_HERO_ICONS`, `PRODUCT_SCREEN_HERO_ICONS`), отдельные `CouchdbIcon`/`WebServerIcon` в Hero и пикере, классификация `GetService` по marker-лейблам контейнера (`service-registry`, `service-dind` и др.), отказ от буквенного `IconBadge`; сторожевой тест `serviceHeroIcons.test.ts` на все `LabelService*` добавлен в `.githooks/pre-commit`.

- [x] **Универсальная страница списка экземпляров сервиса с центральной кнопкой первого элемента и скелетоном** (карточка Trello `6b32b29005592cb800b933fa`, https://trello.com/c/khWxgIqN, группа Этапа 1 в Artel roadmap): общий `InstanceListPage` на `AnimatedList` принимает `ItemComponent` и `useItems`-запрос и внедрён в Postgres, S3, CouchDB, VCN, HAProxy, WebServers, Runners, Docker daemons, Container Registries и DMS; скелетон на время запроса, по центру `Let's create your first <noun>` с ракетой при пустом списке, кнопка `Create <...>` в правом верхнем углу при наличии элементов.
- [ ] **Списки (PG, VCN, S3, CouchDB, HAProxy):**
  - [x] клик по имени открывает страницу (никаких кнопок `Details` для внутренних сервисов);
  - [x] убрать колонки `Environment`, порты/маппинг портов, логины и кнопки/раскрытия `Credentials` (PG, VCN, S3, CouchDB, HAProxy; Registry/WebServers — в Этапе 4 по аудиту);
  - [x] оставить краткую идентификацию: статус, имя, ключевой идентификатор, `Created`;
  - [x] убрать `Replicate` из тулбара страницы Postgres.
- [x] **Replicate для Postgres:** перенести на страницу сервиса Postgres (Overview), с предвыбранным исходным инстансом; кнопки в диалоге — с `gap`, без склеивания и прилипания влево.
- [x] **Страница сервиса — панель действий:** (реализовано, визуальная проверка в браузере за пользователем)
  - удалить `Deploy` вместе с диалогом `DeployMenu` (неиспользуемый код убрать; backend RPC не трогаем);
  - удалить `Remove`, `Drop`, `Proxy`, `VCN` из верхней панели;
  - оставить `Restart` + split-кнопка с шевроном (меню `Start`/`Stop` по статусу; WebServer Reload — в меню/отдельно без перегруза);
  - вопрос на доработку (roadmap ниже): где живёт безопасное удаление (`Drop`) — предложение: секция Danger zone на вкладке настроек/обзора с `ConfirmDialog`, а не в шапке.
- [x] **Табы:** `Overview` — дефолтный таб у всех сервисов; полоса табов на отдельной строке на всю ширину (не теснится кнопками), чтобы на VCN хватало места.
- [x] **Hero:**
  - [x] иконка типа сервиса для всех типов (маппинг по labels/type/name + fallback-бейдж, не только gitlab/VCN);
  - [x] убрать cyan-тег типа, чип `team`, чип `env`;
  - [x] сохранить статус, имя и метрики.
- [x] **Overview:** убрать блок `Observability & Tools`; инструменты (logs, metrics, traces, errors, git) разместить прямо под блоком статистики той же ширины и в той же сетке.

## Этап 2 — Удаление environments из UI (жёсткое разделение) — выполнено (UI)

- [x] Удалить `useEnvironmentStore` как переключатель контекста и авто-подстановку `selectedEnvironment` в `processes/api/velez.ts`, `verv_api.ts`, `service.ts`, `Smerds.ts` — запросы идут без `environment` (дефолт бэкенда).
- [x] Удалить Environment `Dropdown` во всех экранах `CreateServiceDialog` (CouchDB, S3, Postgres, Registry, WebServerScreen, WebServerDetailsStep, Runner/Dind — проверить аудитом) и текстовые вводы окружения (единый паттерн: ни пикеров, ни инпутеров).
- [x] Удалить `EnvironmentsSettings` из `SettingsPage`, диалоги `EnvironmentCreateDialog`, `EnvironmentManageDialog`, `EnvironmentDeleteDialog`, связанные запросы/мутации и тесты.
- [x] Убрать оставшиеся отображения `instance.environment` и фильтрации по environment (например HAProxy `PostgresDetail`) — проверить, что HAProxy backend selection не ломается при одном окружении.
- [x] **Backend Go/Postgres multi-environments — удалить (решение 2026-12-28):** убрать `environments` CRUD/хранилище и переключение Docker runtime/suffix по `environment`; удалить таблицу `velez.environments` и `environment_id` колонки миграцией с регенерацией `sqlc` пиннутой версии `v1.30.0`. Wire proto сигнатуры и поля сохранить (совместимость клиентов): `environment` в запросах игнорируется, `ListEnvironments` отдаёт один дефолтный контур, CRUD RPC возвращают ошибку отключения. Trello card: `6b3221f123229b81b46d8082`.
- [ ] **Danger zone для Drop/Remove на странице сервиса** (карточка Trello `6b3221d7a514436a8ddcd010`, добавлена в Artel roadmap группу Этапа 1): отдельная секция внизу страницы сервиса с `ConfirmDialog`, не в шапке.

## Этап 3 — Дизайн-система, общие компоненты и PortManager

- [x] **Chures-атомы как база (Button и Input):** локальные `components/base/Button` и `Input` переведены на тонкие адаптеры над `@vervstack/chures` с сохранением публичных props (147 и 49 вызывающих файлов автоматически на chures) и восстановленным `role="alert"` для ошибок.
- [ ] **Остальные атомы:** проверить в браузере визуальные стили chures-адаптеров; аналогично перевести `Toggle`, `Checkbox`, `Choice`/`IconButton` и прямые raw `<button>` вне базовых обёрток.
- [ ] **PortManager / порты:** разобрать сосуществование `widgets/PortExposure`, `widgets/PortsWidget.tsx`, `components/smerd/PortMapping.tsx`, `dialogs/CreateServiceDialog/components/PortMappingTable` и `widgets/DindPortRangesEditor`. Выбрать канонический общий компонент и перевести все диалоги создания/настройки на него (без локальных копий).
- [ ] **Другие общие компоненты:** `SimpleTable` (с `ThreeDotMenu` и `ConfirmDialog`), `DialogShell`, `StatusDot`, индикаторы загрузки, пустые состояния. Убрать ad-hoc таблицы с ручными grid-колонками там, где нужна `SimpleTable` (или зафиксировать обоснованное исключение).
- [ ] **Отступы и кнопочные группы:** единые flex/grid-группы с `gap` (`0.5rem`–`0.75rem`), запрет склеенных кнопок и магических inline-стилей. Проверить диалоги (Replicate, создание сервисов, HAProxy screens).
- [ ] **Отступ тостов и анимация ошибки на логине** (карточка Trello `6b323509f70f637bbf6f91e3`, группа Этапа 3 в Artel roadmap): отступ тостов от правого края вьюпорта, плавные enter/exit переходы алерта ошибки без условного снапа.
- [ ] **Control Plane: радиусы, статистика 2×2 под блюром, Node Health и высокий баннер ноды** (карточка Trello `6b323909156588242d6d58af`, https://trello.com/c/mOM0tBNJ, группа Этапа 3 в Artel roadmap): единые токены `--radius`/`--radius-sm` (12/8px), удалена секция `NODES`, `Redeploy` перенесён в шапку `Node Health` (и `Node Topology`), статистика 2×2 в single-node закрыта анимированной блюр-шторкой с замком и `Setup cluster`, CPU и Memory сложены вертикально в высоком `NodeCard`.
- [ ] **Redeploy в карточку ноды, ImageTagPicker с тегами и TopBar flush-right** (карточка Trello `6b323e6e38af69f010b5f16d`, https://trello.com/c/AStdDmhh, группа Этапа 3 в Artel roadmap): столбец Redeploy/shell/drain одинаковых кнопок на каждой карточке ноды (в т.ч. cluster mode), статистика ближе к имени; узкий диалог Redeploy с дефолтом `vervstack/velez:latest` и общим `ImageTagPicker` (Dropdown версий строго выбранного репозитория через новое поле `image` в `ListContainerImageVersions`, `moti g`); прямые углы шапки/сайдбара и прижатый вправо блок `Single node mode`.
- [ ] **Сетка ресурсов 2×2 на карточке ноды + RPC ListVolumes** (карточка Trello `6b324361853f87f818faa175`, https://trello.com/c/XuqCsLhK, группа Этапа 3 в Artel roadmap): плитки services→`/services`, containers→`/deployments`, networks→`/networks`, volumes (количество + объём MB/GB) через новый `GET /api/volumes` (Docker `DiskUsage` только по томам); до появления страницы Volumes клик по volumes даёт явный toast (из-за `*` редиректа на `/`), затем переводится на `navigate(Routes.Volumes)`.
- [ ] **Страница Volumes (отдельная карточка)** (карточка Trello `6b324364928e514bf05b12d6`, https://trello.com/c/uhRaZq6x, группа Этапа 3 в Artel roadmap): страница `/volumes` (`Routes.Volumes`), роут в `Router.tsx` и пункт в сайдбаре, `SimpleTable` имён и размеров томов через общий `useListVolumesQuery`, финальная навигация из плитки `volumes` на `/cp`.
- [ ] [Убрать остатки окружений с Deployments и карточек сервисов](https://trello.com/c/5WrfKiD0) — удалить фильтры `prod`/`stage`, чипы `EnvChip` на карточках/строках Deployments и Services и fallback `env: 'prod'` в маппинге.
- [ ] [Разделить Services и Containers и удалить страницу Deployments](https://trello.com/c/SLhq8DKT) — отдельный `/containers` под `Networks`, общий `FilterBar` без тоглов, скрытый верхний `Create service` при пустом списке.
- [ ] [Ограничить Available onboardings двумя строками с аккордеоном и поиском](https://trello.com/c/Pk7bZKJr) — 2 строки по умолчанию, плавный `Show all (N)`, фильтрация общим поиском Services.
- [ ] [Переиспользуемый анимированный список](https://trello.com/c/klSwttWY) — `AnimatedList` (framer-motion popLayout, удаление вверх с угасанием, обратное появление) на списках сервисов, onboardings, контейнеров; анимированная кнопка `Create service` и ровный шаг сетки.
- [ ] [Тогл Show VervStack Services и размер кнопок](https://trello.com/c/Ga7whQhY) — chures `Toggle` на высоте строки `2.5rem`, иконки ракеты/стрелки и общий размер через CSS-переменные `--btn-height` и `--btn-icon-size`.
- [ ] **Containers — строки compose и фильтр:** compose-группы снова на всю ширину строки и выше обычных контейнеров, добавлен фильтр `All / Compose / No compose` (Trello `sBcDmfHM`).
- [ ] **Auto-update: луна RC, скрытые треки self-upgrade, крупный Settings и Add service** (карточка Trello `6b32591a94ec53fc81942542`, https://trello.com/c/5r66l1KD, группа Этапа 3 в Artel roadmap): иконка луны вместо календаря `MON` у RC; треки self-upgrade рендерятся и доступны только при включённом тогле self-upgrade и раскрываются анимацией; крупная кнопка `Settings` с `SettingsIcon` на токенах `--btn-height`/`--btn-icon-size` и `Add service` (`CreateServiceDialog`) в тулбаре и пустом состоянии с рефетчем списка после закрытия диалога.
- [ ] **DinD: Sysbox только при наличии рантайма, анимация mTLS и авто-порт сокета** (карточка Trello `6b32702f6fece8b117747307`, группа Этапа 3 в Artel roadmap): чекбокс `Sysbox isolation` выключен и `disabled`, если `sysbox-runc` не зарегистрирован (`GetSysboxStatus.is_runtime_registered`); блок полей mTLS-сокета раскрывается/скрывается через общий `AnimatedReveal`; порт хоста сокета необязателен — пустое значение отдаёт выбор случайного свободного порта `portManager`, `Create` не заблокирован, а реальный привязанный порт читается из inspect контейнера.
- [x] **Панель Restart справа от табов и цветные иконки Observability** (карточка Trello `6b32af4a437293a4ce3135a2`, https://trello.com/c/cGe1O6bz, группа Этапа 3 в Artel roadmap): split-кнопка `Restart` с иконкой и узким шевроном `2rem` в одной строке справа напротив табов; меню на chures `Dropdown` (`portal={false}`) шириной во всю split-кнопку с простыми пунктами `Stop`/`Start`/`Reload` без рамок кнопок; плитки `Logs`/`Metrics`/`Traces`/`Errors`/`Git` с собственными иконками и цветовыми акцентами.
- [ ] **Спокойные плитки инструментов, статусы ресурсов и табы DinD** (карточка Trello `6b32c279786c67f77b9cdac7`, https://trello.com/c/upULe7mQ, группа Этапа 1 в Artel roadmap): нейтральные плитки Logs/Metrics/… с иконкой слева, `not-allowed` и тултипом `not available`; `StatusDot` контейнеров в Resources; отступ в пустом Vervonomicon; вынос DinD Certificate и Port exposure из Overview в отдельные табы, страница сертификатов с копированием PEM и `IP:port`; Containers без счётчика, со скелетоном и центрированной пустотой.
- [ ] **Фикс копирования сертификатов и кнопки Copy внутри PEM-блока** (карточка Trello `6b32c614c8f7b82ffa04cac3`, https://trello.com/c/YedVM120, группа Этапа 1 в Artel roadmap): копирование через общий `copyText` (fallback на HTTP, где `navigator.clipboard` недоступен, и тост ошибки); заголовок `Client certificates` над блоком сертификатов; кнопка Copy с `CopyIcon` в правом верхнем углу внутри текстового блока каждого PEM.
- [ ] **Единый размер диалога прогресса онбординга и Details на Services** (карточка Trello `6b33c22b508f3458f451ea59`, https://trello.com/c/8xFfeChs, группа Этапа 1 в Artel roadmap): общий `.DialogSurface` (`width: min(64rem, 90vw)`, `height: auto` до `90vh`) для финального шага `StepsDialog` и `ProvisioningProgressDialog`; убраны `85vh` с пустотой снизу и узкие `28rem`, где помещалось 2 чипа; правило в `docs/product-rules/ui-pages.md` и тесты-стражи.
- [ ] **Предупреждение при выборе существующего Tailscale-сайдкара сетевым корнем** (карточка Trello `6b34bb7331f1c11e7748e023`, https://trello.com/c/f2CBL6QD, группа Этапа 1 в Artel roadmap): на шаге Containers мастера онбординга рядом с `RootChangeWarning` показывать явное предупреждение о перезапуске Tailscale-туннеля, временной недоступности его Tailscale IP и зависимости namespace сервиса от сайдкара; бэкенд-правило pre-flight + health-gate в `docs/product-rules/as-a-service.md`.
- [ ] **Скиллы и правила:** добавить UI skill / правила в `docs/product-rules/` + eslint/stylelint проверки, где реально ловить нарушения автоматически (например запрет raw `<button>` вне базовых компонентов — отдельным решением после оценки объёма).

## Этап 4 — Полный аудит UI-несоответствий и полировка

Полный отчёт аудита: [`velez_ui_audit.md`](velez_ui_audit.md).
Дополнительные находки из него в ближайшие партии:
- `RegistryInstanceRow` (список Container Registry): убрать environment, порт, раскрытие `Credentials` и видимый `Drop` в строке (по общему правилу списков).
- `WebServersPage`: убрать колонки `Environment`, HTTP/HTTPS порты (оставить краткую идентификацию + имя-ссылку).
- `DmsPage` / `DmsServicePage`: убрать отображение environment.
- Перевести локальные `components/base/Button` (147 файлов) и `Input` (49 файлов) на тонкие адаптеры над `@vervstack/chures` с сохранением публичных props — это закроет большую часть UI одной точкой входа.

- [ ] Пройтись по всем страницам (`postgres`, `vcn`, `s3`, `couchdb`, `haproxy`, `s3`, `dinds`, `runners`, `webservers`, `networks`, `services`, `service`, `settings`, `container`) и выписать расхождения паттернов: пикеры vs инпуты, навигация по имени vs кнопки, модалки подтверждения, отображение секретов, пустые состояния, статусы.
- [ ] Дополнить этот roadmap результатами автоматического UI-аудита и закрыть находки партиями.

## Открытые вопросы к пользователю

1. **Drop/Remove:** решено — карточка `Danger zone` заведена (`6b3221d7a514436a8ddcd010`) и добавлена в Artel roadmap; реализация отдельной партией.
2. **Бэкенд environments:** решено — multi-environments удаляем из Go и Postgres сразу (wire proto сохраняем для совместимости).

## Заметки по внешним агентам и reg.cloud

- Используются `codex` (`gpt-6.1-terra`, effort `low`) и `agy` (`gemini-4-hydrogen-low`, effort `low`) параллельно, без fallback на harness-субагентов.
- Каждому запуску ведётся отчёт и запись в `~/.artel/agent-reports/` (модель, задача, длительность, exit code, результат проверок, оценка качества).
- reg.cloud Foundation Models: endpoint `https://foundation-models.api.cloud.ru/v1` (OpenAI-compatible). Ключ из сессии проходит `GET /models`, но `POST /chat/completions` возвращает `invalid api key secret` — нужен рабочий ключ инференса (или проверка прав/секрета ключа в консоли reg.cloud). Дешёвые модели там: `qwen/qwen3.7-flash`, `deepseek-ai/DeepSeek-V4.1-Flash-1214`, `z-ai/glm-4.7-flash`; из запрошенных — `moonshotai/kimi-k2.7-code` и `MiniMaxAI/MiniMax-M3` (проверить стоимость в биллинге перед массовыми прогонами). Для запуска ничего доустанавливать не нужно — достаточно прямых HTTP-вызовов или флагов `-c model_providers...` у Codex CLI.

## Observability: Grafana AAS и плагин (решения зафиксированы 2027-01-01, группа Artel roadmap `c1ded338-d0d1-418d-a712-dd7dddb3618c`)

Канонические продуктовые правила: `docs/product-rules/observability.md`. План реализации: `docs/plans/grafana_observability_as_a_service.md`. Реализация, юнит-тесты, real-Docker интеграции и e2e группа `observability` пройдены; все пять карточек переводятся в `review/test` (визуальная проверка UI в браузере — за пользователем) на доске Verv и в группе `Observability: Grafana AAS и плагин` в Artel roadmap. Согласованные вырезы AAS: §2.4 (typed sub-resource CRUD UI) и §2.6 (онбординг существующих контейнеров) для всех четырёх observability AAS.

- [x] **Grafana AAS + мастер стека + провизионирование** (карточка `6b37d7a235cd2aa9a0c588fa`, https://trello.com/c/i9jlEItC): `/grafana` на `InstanceListPage`, `GrafanaScreen` с опциями Loki/VictoriaMetrics/Tempo/Alloy collector, авто-provisioning datasources и дашбордов `Velez Service Overview` (`velez-service-overview`) и `Velez PostgreSQL` (`velez-postgres`), Connection/credentials и Drop. Single-node и cluster.
- [x] **Loki, VictoriaMetrics, Tempo AAS + postgres_exporter** (карточка `6b37dc66609553becbbd2859`, https://trello.com/c/S0DV5aqI): три AAS на `InstanceListPage` (`/loki`, `/victoria-metrics`, `/tempo`), builtin `.verv` дескрипторы, Create/Drop, Connection и иконки; `postgres_exporter` sidecar (`9187`, `metrics: true`) по умолчанию для новых PG с VM-стеком и явная кнопка для существующих PG.
- [x] **Плагин Grafana: Enable/линковка, шаблоны и stateless настройки** (карточка `6b37d7a4772911838b0a0e38`, https://trello.com/c/SjEMNiwe): `VervPluginType_grafana = 9` на `PluginMatrix`, форма в `PluginManageDialog` (Link / Dashboard links / Log collection); линковка Velez Grafana или внешнего URL с Ping; относительные URL-шаблоны с `{{service}}` (дефолт Metrics + override по типу `service-pgaas` и др., общий Logs drilldown, Traces); хранение в Postgres (cluster) и mounted-volume storage (single-node).
- [x] **Плитки Logs, Metrics, Traces и бейдж логов на странице сервиса + поля verv** (карточка `6b37d7a5ba2c1188998124e9`, https://trello.com/c/IsPhAD4i): поля `Port.metrics`/`metrics_path` и `App.otel_port`; backend `GetServiceObservability` решает state/url/reason; Logs от политики скрейпа, Metrics от metrics-порта + VM, Traces строго от `otel_port` И подключённого traces destination; заблокированные плитки объясняют причину и место настройки; бейдж Logs со включённым сбором и чистым тултипом.
- [x] **Velez-managed Alloy collector, скрейп и hot reload** (карточка `6b37d7a65334a5389e8f33ee`, https://trello.com/c/Fk6cOyb6): только Alloy (Promtail и чужие внешние коллекторы не трогаем), 1 на single-node и per-node в cluster; логи → Loki, metrics-порты/cAdvisor → VictoriaMetrics remote_write, OTLP → Tempo; allow/deny/default_scrape в рендере `config.alloy` + reload без пересоздания сервисов.

## Auth-токены для бинарей (новая страница Auth)

- [ ] **Страница Auth и scoped-токены** (карточка `6b32959c369d5e8f9b85ea86`): выпуск отдельного токена на каждый логин бинаря, таблица токенов (revoke, без хранения plaintext), дерево чекбоксов по proto-сервисам и RPC-методам, быстрые фильтры/выбор `Read-only` / `Read-write` / `Delete`; мастер `VelezKey` сохраняет полный доступ для обратной совместимости. Детали: `docs/product-rules/auth-tokens.md` после подтверждения открытых продуктовых решений.
