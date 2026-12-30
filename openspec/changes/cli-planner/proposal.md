# Граф, политики и план изменений

## Why

Получить однозначный план с областью применения, ограничениями и условиями продолжения.

## What Changes

- Построить граф, проверить циклы и выделить --target с зависимостями.
- Сопоставить ключи проекта, moved, исчезнувшие объекты и обратный порядок удаления.
- Проверить изменение политик, недоступный сервис, замену и неполный набор ресурсов.

## Capabilities

### New Capabilities

- `configurator-cli-planner` — граф, политики и план изменений.

## Impact

Прямые зависимости — [cli-hcl](../cli-hcl/proposal.md). [Место в плане](../configurator-foundation/roadmap.md). Статус — проект до явного утверждения.

### Требования foundation в зоне ответственности

- [Выбор цели](../configurator-foundation/specs/configurator-cli/spec.md)
- [Межсервисные зависимости](../configurator-foundation/specs/configurator-execution/spec.md)
- [Полнота конфигурации для удаления](../configurator-foundation/specs/configurator-execution/spec.md)
- [Автоматический выбор режима пакета](../configurator-foundation/specs/configurator-execution/spec.md)
- [Политики выполнения](../configurator-foundation/specs/configurator-execution/spec.md)
- [Проверка графа до применения](../configurator-foundation/specs/configurator-hcl/spec.md)
- [Сопоставление состояния](../configurator-foundation/specs/configurator-lifecycle/spec.md)
- [Явное перемещение адреса](../configurator-foundation/specs/configurator-lifecycle/spec.md)
- [Удаление по сохранённым зависимостям](../configurator-foundation/specs/configurator-lifecycle/spec.md)
- [Замена ресурса](../configurator-foundation/specs/configurator-lifecycle/spec.md)
- [Правила lifecycle в HCL](../configurator-foundation/specs/configurator-lifecycle/spec.md)
