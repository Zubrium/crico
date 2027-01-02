# Crico

Crico читает HCL и управляет ресурсами продукта через конфигурационный RPC Core. Core проверяет схему, права и ревизии. Crico определяет порядок применения и сохраняет локальный журнал.

- [Первый проект](docs/guide.md)
- [Команды](docs/cli.md)
- [Архитектура](docs/architecture.md)
- [Эксплуатация](docs/operations.md)
- [Установка](docs/installation.md)

Сборка и проверки

```sh
npm ci --ignore-scripts
make check
make race fuzz
```

Контракт сервера принадлежит Core. Для подключения нужны HTTPS с взаимной TLS-аутентификацией, идентификатор системы и действующий credential Core. Пример HCL находится в [examples/basic/main.hcl](examples/basic/main.hcl).
