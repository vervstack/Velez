# План: единая реализация recreate контейнера

Статус: слайсы 0–5 выполнены: 0 — `6e734edd`, 1 — `c5a23431`, 2 — `1390d5c0`, 3 — `58985a0e`, 4 — `6157751e`, 5 — this commit.

## Контекст

Сегодня четыре независимые реализации пересоздания контейнера:

1. `internal/jobs/upgrade_smerd.go` — upgrade/autoupdate/онбординг-регистрация: захват конфига,
   staging, health-probe, swap, rollback, пересоздание sidecar'ов. Сеть восстанавливается через
   `fromContainerNetwork` (после фикса f6a35dca — сохраняет user-defined сети).
2. `internal/jobs/register_container_switch_root.go` — передача владения network namespace между
   членами группы при онбординге (`movedNetworkingConfig`, строка ~456 — корректное сохранение сетей).
3. `internal/jobs/recreate_sidecars.go` — пересоздание sidecar'ов с присоединением к новому root.
4. `internal/clients/node_clients/container_runtime/replace_container.go` — замена контейнера
   с полным копированием конфига/маунтов/портов/эндпоинтов (`replacementEndpoints`, ~613).
   Вызывается из webserver/Garage/VCN/ACME онбординга.

Баг 2026-12-08 (потеря сети verv при autoupdate artel) — прямое следствие расхождения
реализаций: правильное сохранение сетей существовало в (2) и (4), но не в (1).

## Целевое состояние

Одна примитив-реализация «пересоздать контейнер с сохранением конфигурации» в
`container_runtime` (на базе `replace_container.go`): копирование Config/HostConfig/маунтов/
портов/сетевых эндпоинтов с алиасами. Все четыре пути — её вызывающие; их специфика
(health-probe, swap-имён, rollback, передача namespace, трансформации лейблов) выражается
параметрами/хуками примитива, а не отдельным кодом создания контейнера.

## Слайсы

0. Характеризационные тесты ДО изменений: поведение каждого из четырёх путей на real Docker
   (сети с алиасами и без, маунты, порты, env, sidecar-группы, rollback-сценарии).
   Зафиксировать текущее поведение, включая известные расхождения.
1. Выделить примитив в `container_runtime` на базе `replace_container.go`; путь (4)
   переводится на него без изменения поведения (тесты слайса 0 зелёные).
2. `upgrade_smerd` переводится на примитив; `fromContainerNetwork` и ручная сборка
   HostConfig/NetworkingConfig в `create_smerd.go` уходят из пути recreate.
3. `recreate_sidecars` переводится на примитив (трансформация NetworkMode на namespace root —
   параметр).
4. `register_container_switch_root` переводится на примитив (передача namespace/портов/алиасов —
   параметр владения).
5. Удаление мёртвого кода, сведение тестов.

Каждый слайс: тесты слайса 0 + scoped `go test ./internal/jobs/... ./internal/clients/...` зелёные,
отдельный коммит.

## Продуктовое ограничение (2026-12-08, docs/product-rules/service-updates.md)

Обновление применяется per-container: recreate образа приложения не трогает sidecar'ы,
а сетевой хост (владелец namespace, напр. onboarded tailscale) не пересоздаётся никогда
при обновлении члена группы. Примитив обязан принимать и сохранять network ownership:
член группы пересоздаётся с тем же `container:<host>` NetworkMode. Текущий
upgrade_smerd этого не соблюдает (инцидент artel/germ) — слайс 2 обязан исправить.

## Риски

- Rollback-семантика различается между путями — примитив не должен её проглатывать,
  rollback остаётся у вызывающего.
- Слайс 2 меняет самый нагруженный путь (autoupdate/deploy watcher) — выкатка только после
  зелёного e2e-группа `upgrade_smerd`.

## Проверка

- Характеризационные тесты зелёные до и после каждого слайса.
- `make e2e-group GROUP=<upgrade/onboarding-группы>` перед финальным слайсом.
- Ручная проверка на ноде germ: autoupdate artel сохраняет сеть verv.
