# Хранилище и аренды

## Why

Дать продукту интерфейсы для сохранения привязок, операций и защиты конкурирующих записей.

## What Changes

- Определить интерфейсы привязок, списка по снимку, ревизий и эталонов drift.
- Реализовать резервирование намерения, поиск статуса и отдельные сроки хранения.
- Проверить перезапуск, просроченного владельца, потерянный ответ и истечение одного из двух сроков.

## Capabilities

### New Capabilities

- `configurator-sdk-storage` — хранилище и аренды.

## Impact

Прямые зависимости — [sdk-core](../sdk-core/proposal.md). [Место в плане](../configurator-foundation/roadmap.md). Статус — проект до явного утверждения.

### Требования foundation в зоне ответственности

- [Идентификатор проекта конфигурации](../configurator-foundation/specs/configurator-execution/spec.md)
- [Блокировки проекта и ресурсов](../configurator-foundation/specs/configurator-execution/spec.md)
- [Данные компенсации и сроки хранения](../configurator-foundation/specs/configurator-execution/spec.md)
- [Владение состоянием продукта](../configurator-foundation/specs/configurator-sdk/spec.md)
- [Хранилище предоставляет продукт](../configurator-foundation/specs/configurator-sdk/spec.md)
