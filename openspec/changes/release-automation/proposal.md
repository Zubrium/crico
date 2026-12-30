# Поставка компонентов и двух навыков

## Why

Автоматизировать независимые выпуски SDK, CLI и архивов навыков через GitHub Actions.

## What Changes

- Проверить пути модулей Crico и согласовать реестры, теги и целевые каналы выпуска.
- Реализовать отдельные проверки SDK и CLI для двух линий Go и шести сочетаний ОС и архитектуры.
- Проверить выпуск без публикации, затем в рамках утверждённого выпуска проверить загрузку и установку опубликованных артефактов.

## Capabilities

### New Capabilities

- `configurator-release-automation` — поставка компонентов и двух навыков.

## Impact

Прямые зависимости — [documentation](../documentation/proposal.md), [skill-crico-cli](../skill-crico-cli/proposal.md), [skill-crico-sdk](../skill-crico-sdk/proposal.md). [Место в плане](../configurator-foundation/roadmap.md). Статус — проект до явного утверждения.

### Требования foundation в зоне ответственности

- [Независимые версии](../configurator-foundation/specs/configurator-release/spec.md)
- [Поставка crico](../configurator-foundation/specs/configurator-release/spec.md)
- [Платформы и версии Go](../configurator-foundation/specs/configurator-release/spec.md)
- [Раздельная публикация навыков](../configurator-foundation/specs/configurator-skills/spec.md)
- [Сохранение лицензии проекта](../configurator-foundation/specs/configurator-release/spec.md)
