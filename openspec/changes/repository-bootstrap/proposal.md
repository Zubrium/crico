# Репозиторий и SDD

## Why

Подготовить общий цикл локальной разработки и CI для двух независимо собираемых модулей.

## What Changes

- Применить утверждённые пути модулей Crico и определить минимальную линию Go.
- Создать два go.mod и отслеживаемый go.work без локальных replace.
- Проверить сборку из чистого клона для каждого модуля и работу вне workspace.

## Capabilities

### New Capabilities

- `configurator-repository-bootstrap` — репозиторий и sdd.

## Impact

Прямые зависимости — [configurator-foundation](../configurator-foundation/proposal.md). [Место в плане](../configurator-foundation/roadmap.md). Статус — проект до явного утверждения.

### Требования foundation в зоне ответственности

- [Отдельный модуль Go](../configurator-foundation/specs/configurator-cli/spec.md)
- [Два независимо собираемых модуля](../configurator-foundation/specs/configurator-development/spec.md)
- [Явное утверждение изменения до реализации](../configurator-foundation/specs/configurator-development/spec.md)
- [Приёмка по сценариям](../configurator-foundation/specs/configurator-development/spec.md)
- [Рабочее пространство Go](../configurator-foundation/specs/configurator-development/spec.md)
- [Makefile и GitHub Actions](../configurator-foundation/specs/configurator-development/spec.md)
- [Инструкции для агентов](../configurator-foundation/specs/configurator-development/spec.md)
- [Имя продукта и пути модулей](../configurator-foundation/specs/configurator-development/spec.md)
- [Технологии CLI](../configurator-foundation/specs/configurator-development/spec.md)
- [Набор проверок Go](../configurator-foundation/specs/configurator-development/spec.md)
- [Пороги покрытия Go](../configurator-foundation/specs/configurator-development/spec.md)
