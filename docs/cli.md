# Команды

| Команда | Назначение |
| --- | --- |
| `describe` | Получить схемы и идентификатор системы |
| `read --source actual --address TYPE.NAME` | Прочитать фактическое состояние |
| `read --source configuration --address TYPE.NAME` | Прочитать сохранённую конфигурацию |
| `read --source operation --operation ID` | Проверить результат операции |
| `plan --file FILE --out FILE` | Проверить HCL и сохранить разрешения на применение |
| `apply --file FILE --plan FILE --yes` | Применить план по зависимостям |
| `--version` | Показать версию CLI |

Для всех RPC-команд обязательны `--url`, `--system`, `--ca`, `--cert`, `--key`, `--token-env` и `--timeout`. Передайте `--env-file` для чтения .env или `--allow-env` для доступа к окружению процесса. Переменные процесса имеют приоритет при явном включении.

В HCL задайте `intent` со значением `manage`, `adopt` или `delete`. Допустимость операции проверяет продукт. `depends_on = [resource.TYPE.NAME]` добавляет зависимость. Ссылка `resource.TYPE.NAME.OUTPUT` передаёт типизированный выход. Вложенные блоки определяются схемой Describe. `secret("KEY")` читает значение из явно разрешённого окружения.
