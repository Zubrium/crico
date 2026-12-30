# Исполнение операций продукта

## Why

Связать обработчики продукта с проверками, блокировками и восстановлением операций.

## What Changes

- Реализовать list, read, drift, adopt и вычисление plan без записи.
- Добавить preflight без резервирования, проверки квот и конфликтов при записи.
- Проверить отмену при фиксации, сбой транзакции и восстановление после потери ответа.

## Capabilities

### New Capabilities

- `configurator-sdk-execution` — исполнение операций продукта.

## Impact

Прямые зависимости — [sdk-schema](../sdk-schema/proposal.md), [sdk-storage](../sdk-storage/proposal.md). [Место в плане](../configurator-foundation/roadmap.md). Статус — проект до явного утверждения.

### Требования foundation в зоне ответственности

- [Планирование и применение](../configurator-foundation/specs/configurator-execution/spec.md)
- [Удаление управляемых ресурсов](../configurator-foundation/specs/configurator-execution/spec.md)
- [Восстановление операций](../configurator-foundation/specs/configurator-execution/spec.md)
- [Зарегистрированные действия](../configurator-foundation/specs/configurator-execution/spec.md)
- [Повтор запроса изменения](../configurator-foundation/specs/configurator-execution/spec.md)
- [Конкуренция завершения и отмены](../configurator-foundation/specs/configurator-execution/spec.md)
- [Пакетное выполнение](../configurator-foundation/specs/configurator-execution/spec.md)
- [Транзакционная группа](../configurator-foundation/specs/configurator-execution/spec.md)
- [Загрузка файлов](../configurator-foundation/specs/configurator-hcl/spec.md)
- [Защита хранится у продукта](../configurator-foundation/specs/configurator-lifecycle/spec.md)
- [Обработчики по возможностям](../configurator-foundation/specs/configurator-sdk/spec.md)
- [Привязка секретов к сохранённым планам](../configurator-foundation/specs/configurator-security/spec.md)
