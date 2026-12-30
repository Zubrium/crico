# Применение и восстановление запуска

## Why

Обеспечить исполнение утверждённого графа и возобновление без повторных эффектов.

## What Changes

- Реализовать dry-run и агрегацию passed, failed и unchecked.
- Связать подтверждения с составом плана, манифестом и политиками.
- Проверить падение после отправки, запрет повторного action и отсутствие записи при dry-run.

## Capabilities

### New Capabilities

- `configurator-cli-execution` — применение и восстановление запуска.

## Impact

Прямые зависимости — [cli-planner](../cli-planner/proposal.md), [sdk-execution](../sdk-execution/proposal.md). [Место в плане](../configurator-foundation/roadmap.md). Статус — проект до явного утверждения.

### Требования foundation в зоне ответственности

- [Отложенное утверждение в CI](../configurator-foundation/specs/configurator-cli/spec.md)
- [Переносимый журнал запуска](../configurator-foundation/specs/configurator-cli/spec.md)
- [Полное уничтожение проекта](../configurator-foundation/specs/configurator-cli/spec.md)
- [Проверка применения без записи](../configurator-foundation/specs/configurator-cli/spec.md)
- [Сохранённые планы](../configurator-foundation/specs/configurator-execution/spec.md)
- [Частичный результат применения](../configurator-foundation/specs/configurator-execution/spec.md)
- [Действие при каждом новом применении](../configurator-foundation/specs/configurator-execution/spec.md)
- [Подтверждение полного удаления в сервисе](../configurator-foundation/specs/configurator-execution/spec.md)
- [Ручной откат запуска](../configurator-foundation/specs/configurator-execution/spec.md)
- [Параллельное исполнение графа](../configurator-foundation/specs/configurator-execution/spec.md)
- [Чувствительные выходные значения сервисов](../configurator-foundation/specs/configurator-security/spec.md)
- [Содержимое переносимого журнала](../configurator-foundation/specs/configurator-security/spec.md)
