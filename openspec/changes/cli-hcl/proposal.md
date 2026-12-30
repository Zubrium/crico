# Разбор HCL и миграции

## Why

Преобразовать файлы проекта в типизированные входы с привязкой к исходным диапазонам.

## What Changes

- Объединить каталог, загрузить локальные модули, переменные и locals.
- Раскрыть for_each, count, условия и dynamic со стабильными адресами.
- Проверить сохранение комментариев, конфликт общего модуля и восстановление после ошибки записи.

## Capabilities

### New Capabilities

- `configurator-cli-hcl` — разбор hcl и миграции.

## Impact

Прямые зависимости — [cli-core](../cli-core/proposal.md). [Место в плане](../configurator-foundation/roadmap.md). Статус — проект до явного утверждения.

### Требования foundation в зоне ответственности

- [Миграция схем HCL](../configurator-foundation/specs/configurator-cli/spec.md)
- [Конфигурация каталога](../configurator-foundation/specs/configurator-hcl/spec.md)
- [Вычисление HCL](../configurator-foundation/specs/configurator-hcl/spec.md)
- [Локальные модули](../configurator-foundation/specs/configurator-hcl/spec.md)
- [Версия схемы](../configurator-foundation/specs/configurator-hcl/spec.md)
- [Ссылки на файлы](../configurator-foundation/specs/configurator-hcl/spec.md)
- [Функции продукта](../configurator-foundation/specs/configurator-hcl/spec.md)
- [Вложенные и динамические блоки](../configurator-foundation/specs/configurator-hcl/spec.md)
- [Источники данных в графе](../configurator-foundation/specs/configurator-hcl/spec.md)
