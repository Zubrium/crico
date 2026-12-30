# Публичный движок и подключения

## Контекст и зависимости

Дать терминалу и встраиваемому приложению общий клиентский движок. Требуемые результаты — [contracts-v1](../contracts-v1/proposal.md).

## Решение

Пакет cli экспортирует параметры, контекст, модель результата и согласий. Транспорт сверяет версии и привязку получателя до передачи секретов. Тесты используют ответы из contracts/v1.

## Проверка границы

При условии «приложение выполняет discovery без терминала» ожидается результат «оно получает типизированный результат без os.Exit и интерактивного ввода». Контроль отказа — адрес переопределён на другого получателя. В этом случае клиент не передаёт секрет прежнего адреса.

## Связанные материалы

Базовые сценарии перечислены в [proposal.md](proposal.md). Собственные критерии приёмки — [дельта требований](specs/configurator-cli-core/spec.md). При изменении публичного поведения сначала пересматриваются требования и сценарии.

- [design.md](../configurator-foundation/design.md)
- [contracts.md](../configurator-foundation/contracts.md)
- [repository.md](../configurator-foundation/repository.md)

## Файлы и контракты

Корень cli/. Пакет cli экспортирует Engine и типы предметной области. Cobra находится только в оболочке. Источники конфигурации, HTTP-клиент, хранилище журнала и провайдеры передаются при создании движка.

Пути и сигнатуры ниже описывают проект реализации. Обязательное поведение задано в требованиях этого изменения и связанных сценариях Crico.

### 1. `engine.go и types.go`

`New(Options) (Engine, error), Source, Diagnostic, RunResult, Approvals`

Создать независимый экземпляр с переданными зависимостями. Передавать context.Context первым параметром, возвращать частичный результат вместе с ошибкой. Не читать терминал и глобальные флаги.

**Проверка ConcurrentEngines.** Два движка с разными адресами и языками одновременно выполняют запросы без смешивания контекстов.

### 2. `internal/config/{load,merge}.go`

`Connection, SourceOrigin, Merge(hcl, yaml, env, explicit)`

Слить только явно указанные поля по возрастанию приоритета. Различить отсутствующее значение и явное false. До отправки credentials проверить область получателя.

**Проверка OverrideEndpoint.** Флаг меняет адрес, таймаут остаётся из YAML, ранее привязанный к другому адресу токен не отправляется.

### 3. `internal/transport/{client,rpc}.go и errors.go`

`Call(ctx, method, params, result), Discover, Error`

Согласовать RPC до предметных запросов, сверять id, версии, тип результата и принадлежность. Сохранить code и retryable без анализа текста. Не повторять неподтверждённую запись в транспорте.

**Проверка WrongResponseID.** При неверном id ответ записи передаётся исполнителю как неопределённый исход для сверки.

### 4. `extensions.go и internal/manifest/yaml.go`

`SecretProvider.Resolve, RegisterProvider, Manifest, Check, Update`

Разрешать ENV и File только через явный реестр. Проверять дубликаты YAML, сортировать service_id и заменять файл через временный файл только по запросу update.

**Проверка ManifestStability.** Повторный update даёт те же байты, check с недоступным сервисом не перезаписывает список.

## Проект типов Go

```go
type Options struct {
    Connections []Connection
    Providers map[string]SecretProvider
    Policies []Policy
    Parallelism int
}
type SecretProvider interface {
    Resolve(context.Context, SecretRef) (SecretValue, error)
}
type Diagnostic struct {
    Code, Category, Message, Hint string
    Context map[string]string
    Retryable bool
}
type RunResult struct {
    RunID, Status string
    Operations []StepResult
    Diagnostics []Diagnostic
    Checkpoint *Checkpoint
}
```

## Декодирование go.yaml.in/yaml/v3

Разбирать один документ через yaml.Decoder. До объединения настроек проверить ключи и типы узлов, затем структуру и окончание потока. Для манифеста отклонять неизвестную версию и дублирующиеся идентификаторы до замены файла.
