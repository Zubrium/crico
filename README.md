# Crico

Crico состоит из Go SDK для встраивания в продукт и библиотеки CLI с командой `crico`. CLI читает HCL, получает схемы сервисов по JSON-RPC, строит план и применяет подтверждённые изменения. Состояние ресурсов и решения об авторизации принадлежат продукту.

## Быстрый старт

Из корня репозитория в Linux или macOS с Go 1.24+:

```sh
make build
bin/demo-service --socket examples/basic/crico.sock --data /tmp/crico-demo-state.json
```

Во втором терминале:

```sh
bin/crico --dir examples/basic doctor
bin/crico --dir examples/basic validate
bin/crico --dir examples/basic plan --output json
bin/crico --dir examples/basic apply --dry-run
bin/crico --dir examples/basic apply --yes
bin/crico --dir examples/basic drift
```

Демонстрационный сервис хранит состояние в указанном файле. Для полного удаления сначала просмотрите `destroy --dry-run`, затем подтвердите удаление через `destroy --yes --confirm-delete storage`. Для остановки сервиса нажмите Ctrl+C.

## Разработка

Нужны Go, Node.js 24, npm, make и Python 3.

```sh
npm ci --ignore-scripts
make check
make race
make fuzz
make docs-dev
```

Модули `sdk/` и `cli/` собираются независимо. Для разработки вместе используется `go.work`. `make check` проверяет OpenSpec, RPC, форматирование, анализ Go, пороги покрытия, e2e и сайт. Полнота реализации и результаты проверок фиксируются в [карте приёмки](openspec/changes/configurator-foundation/implementation-status.md).

- [Руководство](docs/guide.md) и [команды](docs/cli.md)
- [Интеграция SDK и библиотеки CLI](docs/sdk.md)
- [Контракт RPC](contracts/v1/openrpc.json)
- [Работа по SDD](AGENTS.md) и [план изменений](openspec/changes/configurator-foundation/roadmap.md)
- [Навык оператора](skills/crico-cli/SKILL.md) и [навык интегратора](skills/crico-sdk/SKILL.md)

Лицензия [MIT](LICENSE).
