# План: vervonomicon — золотая копия состояния сервиса

Статус: решения приняты (квиз 2026-12-08), слайс 1 в работе.

## Модель

Vervonomicon — НЕ зеркало фактического состояния и не сид из `.verv/`. Это желаемое
состояние сервиса (golden copy, модель helm): любое изменение сначала записывается в
vervonomicon, затем применяется к контейнерам.

- Пишет в vervonomicon только Velez: каждая точка входа, меняющая форму контейнера
  (образ/версия, сети, порты, env, sidecar'ы), сначала обновляет сохранённый vervonomicon,
  затем запускает применение. Автоапгрейд образа — тоже запись в vervonomicon.
- Применение: новый durable-job `sync_vervonomicon` в jobs engine (`internal/jobs`):
  читает сохранённый vervonomicon, диффает с живыми контейнерами, применяет.
  Чекпоинты/ретраи — из коробки jobs engine (правила: `docs/jobs_engine.md`).
- Ошибка применения: vervonomicon остаётся с новым желаемым состоянием, сервис помечается
  out-of-sync; следующий sync ретраит. Отката vervonomicon нет.
- UI: vervonomicon только для чтения. Редактора нет.
- Хранение: single-node — файл на примонтированном volume; cluster — Postgres
  (правило statelessness).
- Существующие сервисы: кнопка «Build vervonomicon» в секции vervonomicon на overview —
  строит дескриптор из inspect работающего контейнера и сохраняет. Новые сервисы проходят
  через vervonomicon с момента создания.
- Зависимости сервиса декларируются в vervonomicon и из него попадают в
  `service_dependencies` / `VERV_DEPENDS_ON` — граф и Resources читают один источник.
  Никакого автодетекта из env.

## Слайсы (инкрементально, каждый зелёный и отдельным коммитом)

1. Хранилище + read-path + «Build vervonomicon»:
   интерфейс хранилища, реализации (файл на volume / Postgres + миграция), генератор
   дескриптора из inspect, RPC build, кнопка на overview, API чтения переключается на
   хранилище (fallback на образ, если ничего не сохранено).
2. Образ: upgrade/autoupdate пишут версию образа в vervonomicon, `sync_vervonomicon`
   применяет (переиспользует upgrade-путь; унификация recreate — отдельная задача).
3. Сети: connect/disconnect через vervonomicon + sync.
4. Порты/env/sidecar'ы через vervonomicon + sync.
5. Зависимости из vervonomicon → граф и Resources; удаление прямых записей в
   `service_dependencies` вне vervonomicon-пути.

## Решения по схеме (квиз 2026-12-08)

- Сети: список в deployment (`networks: [{type, name, aliases}]`), type = `docker` | `vcn`.
  VCN-запись (tailscale-based) применяется через VCN-флоу Velez, docker-запись — через
  network connect. Sync — полная реконсиляция в обе стороны: сети из списка подключаются,
  сети вне списка отключаются (кроме bridge/default); ручные подключения мимо Velez
  откатываются синком.
- Sidecar'ы и владение namespace: deployments остаются списком контейнеров; корневое поле
  помечает контейнер — сетевой хост (network namespace host). Члены группы — с network mode
  `container:<host>`. Recreate-логика читает владение отсюда (см. docs/product-rules/service-updates.md).
- Env: vervonomicon — единственный писатель env. Поля oneof: `value` (plain, не-секрет) или
  `verv_variable` (ссылка на matreshka, резолвится при sync). Текущий overlay matreshka в
  upgrade заменяется резолвом через дескриптор; миграция мапит существующие переменные.
  Секреты — только verv_variable.
- Порты: `published: [{host, container, proto}]` в deployment. Diff портов при sync =
  recreate app-контейнера через guarded upgrade-машинерию (хост namespace не трогаем,
  sidecar'ы сохраняются), как и смена образа.
- Sidecar'ы: полное провижионирование из дескриптора — sync может создавать отсутствующие
  sidecar'ы (включая tailscale-attach через флоу connect_service_to_vpn), пересоздавать
  member-sidecar'ы при изменении их записи; сетевой хост не пересоздаётся никогда.
  Слайс 4 делится: 4a — env + порты, 4b — провижионирование sidecar'ов.

## Проверка

- Слайс 1: e2e — build vervonomicon для онбордженного контейнера без `.verv/`, дескриптор
  виден на странице сервиса и переживает рестарт Velez.
- Слайс 2+: e2e — autoupdate меняет vervonomicon, sync применяет; ошибка применения →
  out-of-sync, ретрай успешен.
- Ручная проверка на germ: artel — build vervonomicon, затем autoupdate через vervonomicon.
