# Реестр схем и правил

## Why

Описывать возможности продукта явным Go API и публиковать согласованные версии.

## What Changes

- Создать конструкторы типов, вложенных полей, default, nullable и sensitive.
- Зарегистрировать ресурсы, действия, функции, data, выходы и роли обработчиков.
- Проверить дубликаты правил, конфликты версий и одновременное чтение реестра.

## Capabilities

### New Capabilities

- `configurator-sdk-schema` — реестр схем и правил.

## Impact

Прямые зависимости — [sdk-core](../sdk-core/proposal.md). [Место в плане](../configurator-foundation/roadmap.md). Статус — проект до явного утверждения.

### Требования foundation в зоне ответственности

- [Подключение продукта](../configurator-foundation/specs/configurator-sdk/spec.md)
- [Версия схемы](../configurator-foundation/specs/configurator-sdk/spec.md)
- [Выходные значения сервиса](../configurator-foundation/specs/configurator-sdk/spec.md)
- [Явная схема ресурса](../configurator-foundation/specs/configurator-sdk/spec.md)
- [Регистрация источников данных](../configurator-foundation/specs/configurator-sdk/spec.md)
- [Валидация полей и ресурса](../configurator-foundation/specs/configurator-sdk/spec.md)
