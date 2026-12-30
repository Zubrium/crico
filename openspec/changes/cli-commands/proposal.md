# Команды crico и отчёты

## Why

Предоставить единый набор операций в библиотеке, терминале и CI.

## What Changes

- Связать init, manifest, fmt, validate, migrate, schema и doctor с Engine.
- Добавить plan, diff, inspect, import, принятие и apply с dry-run и --target.
- Сравнить эффекты библиотечного и консольного вызовов на одинаковых входах.

## Capabilities

### New Capabilities

- `configurator-cli-commands` — команды crico и отчёты.

## Impact

Прямые зависимости — [cli-execution](../cli-execution/proposal.md), [sdk-events](../sdk-events/proposal.md). [Место в плане](../configurator-foundation/roadmap.md). Статус — проект до явного утверждения.

### Требования foundation в зоне ответственности

- [Команды и вывод](../configurator-foundation/specs/configurator-cli/spec.md)
- [Импорт](../configurator-foundation/specs/configurator-cli/spec.md)
- [Явное принятие под управление](../configurator-foundation/specs/configurator-cli/spec.md)
- [Команда crico](../configurator-foundation/specs/configurator-cli/spec.md)
- [Инициализация проекта](../configurator-foundation/specs/configurator-cli/spec.md)
- [Выявление внешних изменений](../configurator-foundation/specs/configurator-cli/spec.md)
- [Отдельный результат ignored](../configurator-foundation/specs/configurator-cli/spec.md)
- [Диагностика проекта](../configurator-foundation/specs/configurator-cli/spec.md)
- [Отмена длительной операции](../configurator-foundation/specs/configurator-cli/spec.md)
- [Управление недоставленными событиями](../configurator-foundation/specs/configurator-cli/spec.md)
- [Справочник из зарегистрированных схем](../configurator-foundation/specs/configurator-documentation/spec.md)
- [Локализация консоли](../configurator-foundation/specs/configurator-cli/spec.md)
- [Режимы вывода](../configurator-foundation/specs/configurator-cli/spec.md)
- [Оформление терминала](../configurator-foundation/specs/configurator-cli/spec.md)
