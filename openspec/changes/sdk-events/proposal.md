# Доставка событий и DLQ

## Why

Сохранить возможность доставлять события подписчикам после перезапуска продукта.

## What Changes

- Реализовать стандартный каталог, пользовательские схемы и фильтры.
- Связать переходы с атомарным сохранением стабильных event_id.
- Проверить сбой после эффекта подписчика, повтор по event_id и два одновременных redrive.

## Capabilities

### New Capabilities

- `configurator-sdk-events` — доставка событий и dlq.

## Impact

Прямые зависимости — [sdk-execution](../sdk-execution/proposal.md). [Место в плане](../configurator-foundation/roadmap.md). Статус — проект до явного утверждения.

### Требования foundation в зоне ответственности

- [Надёжная доставка событий продукта](../configurator-foundation/specs/configurator-sdk/spec.md)
- [Стандартные и пользовательские события](../configurator-foundation/specs/configurator-sdk/spec.md)
- [Стратегия доставки подписчика](../configurator-foundation/specs/configurator-sdk/spec.md)
