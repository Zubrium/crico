# Сервер и доступ продукта

## Why

Предоставить продукту управляемый сервер конфигурации с его собственным решением о доступе.

## What Changes

- Описать Server, конфигурацию TLS и Unix и явные Start и Stop.
- Подключить AccessProvider к каждому RPC и PUT, исключить секреты из ошибок.
- Проверить занятый порт, отказ доступа, ошибку middleware и остановку при активном запросе.

## Capabilities

### New Capabilities

- `configurator-sdk-core` — сервер и доступ продукта.

## Impact

Прямые зависимости — [contracts-v1](../contracts-v1/proposal.md). [Место в плане](../configurator-foundation/roadmap.md). Статус — проект до явного утверждения.

### Требования foundation в зоне ответственности

- [Управление приёмом подключений](../configurator-foundation/specs/configurator-sdk/spec.md)
- [Собственный HTTP-сервер SDK](../configurator-foundation/specs/configurator-sdk/spec.md)
- [Расширяемая наблюдаемость](../configurator-foundation/specs/configurator-sdk/spec.md)
- [Middleware HTTP и RPC](../configurator-foundation/specs/configurator-sdk/spec.md)
- [Защита точки доступа](../configurator-foundation/specs/configurator-security/spec.md)
- [Решение о доступе принимает сервис](../configurator-foundation/specs/configurator-security/spec.md)
- [Стандартный HTTP-транспорт](../configurator-foundation/specs/configurator-sdk/spec.md)
