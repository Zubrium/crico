# Публичный движок и подключения

## Why

Дать терминалу и встраиваемому приложению общий клиентский движок.

## What Changes

- Создать Engine и типы результатов без зависимости от терминала.
- Реализовать слияние HCL, YAML, окружения и явных параметров.
- Проверить отсутствие фоновых изменений, утечек секретов и перезаписи файлов при ошибке.

## Capabilities

### New Capabilities

- `configurator-cli-core` — публичный движок и подключения.

## Impact

Прямые зависимости — [contracts-v1](../contracts-v1/proposal.md). [Место в плане](../configurator-foundation/roadmap.md). Статус — проект до явного утверждения.

### Требования foundation в зоне ответственности

- [Удалённая точка настройки](../configurator-foundation/specs/configurator-cli/spec.md)
- [Публичный Go API модуля CLI](../configurator-foundation/specs/configurator-cli/spec.md)
- [Источники настроек подключения](../configurator-foundation/specs/configurator-cli/spec.md)
- [Приоритет параметров подключения](../configurator-foundation/specs/configurator-cli/spec.md)
- [Переносимый манифест проекта](../configurator-foundation/specs/configurator-cli/spec.md)
- [Явная подготовка манифеста YAML](../configurator-foundation/specs/configurator-cli/spec.md)
- [Встроенные расширения Go](../configurator-foundation/specs/configurator-cli/spec.md)
- [Обработка секретов](../configurator-foundation/specs/configurator-security/spec.md)
- [Расширяемые способы подключения](../configurator-foundation/specs/configurator-security/spec.md)
- [Получение секретов через SecretProvider](../configurator-foundation/specs/configurator-security/spec.md)
- [Единый декодер YAML](../configurator-foundation/specs/configurator-cli/spec.md)
