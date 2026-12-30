# Сетевой контракт и артефакты

## Why

Сделать совместимость CLI и SDK проверяемой до реализации транспорта.

## What Changes

- Зафиксировать версии, идентификаторы, методы и коды ошибок из contracts.md.
- Описать OpenRPC, схемы конвертов и типов, PUT и ссылки на файлы.
- Добавить проверку ссылок, примеры valid и invalid для каждого метода и проверку несовместимых изменений.

## Capabilities

### New Capabilities

- `configurator-contracts-v1` — сетевой контракт и артефакты.

## Impact

Прямые зависимости — [repository-bootstrap](../repository-bootstrap/proposal.md). [Место в плане](../configurator-foundation/roadmap.md). Статус — проект до явного утверждения.

### Требования foundation в зоне ответственности

- [Согласование контракта](../configurator-foundation/specs/configurator-rpc/spec.md)
- [Различение значений](../configurator-foundation/specs/configurator-rpc/spec.md)
- [Однозначный результат запроса](../configurator-foundation/specs/configurator-rpc/spec.md)
- [Вызовы расширений продукта](../configurator-foundation/specs/configurator-rpc/spec.md)
- [Связь операций с запуском](../configurator-foundation/specs/configurator-rpc/spec.md)
- [Описание возможностей v1](../configurator-foundation/specs/configurator-rpc/spec.md)
- [Метаданные справочника и проверка состояния](../configurator-foundation/specs/configurator-rpc/spec.md)
- [Описание протокола OpenRPC и JSON Schema](../configurator-foundation/specs/configurator-rpc/spec.md)
- [Типизированные ошибки](../configurator-foundation/specs/configurator-rpc/spec.md)
- [Согласованные страницы результатов](../configurator-foundation/specs/configurator-rpc/spec.md)
- [Объявление дополнительных возможностей](../configurator-foundation/specs/configurator-rpc/spec.md)
- [Проверки без записи](../configurator-foundation/specs/configurator-rpc/spec.md)
