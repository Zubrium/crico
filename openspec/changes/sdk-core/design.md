# Сервер и доступ продукта

## Контекст и зависимости

Предоставить продукту управляемый сервер конфигурации с его собственным решением о доступе. Требуемые результаты — [contracts-v1](../contracts-v1/proposal.md).

## Решение

Сервер связывает транспорт, middleware, AccessProvider и диспетчер. На этой стадии зависимости от реестра и хранилища проверяются тестовыми адаптерами.

## Проверка границы

При условии «продукт остановил сервер SDK» ожидается результат «основной сервер продолжает работать, новые RPC не принимаются». Контроль отказа — AccessProvider не вернул разрешение для загрузки. В этом случае SDK отвергает PUT до чтения содержимого.

## Связанные материалы

Базовые сценарии перечислены в [proposal.md](proposal.md). Собственные критерии приёмки — [дельта требований](specs/configurator-sdk-core/spec.md). При изменении публичного поведения сначала пересматриваются требования и сценарии.

- [design.md](../configurator-foundation/design.md)
- [contracts.md](../configurator-foundation/contracts.md)
- [repository.md](../configurator-foundation/repository.md)

## Файлы и контракты

Корень sdk/. Публичный конструктор принимает зависимости продукта. Для поэтапной сборки минимальные интерфейсы объявляются в месте использования, а реализации подключаются при создании сервера. До готовности реестра и Storage используются тестовые реализации.

Пути и сигнатуры ниже описывают проект реализации. Обязательное поведение задано в требованиях этого изменения и связанных сценариях Crico.

### 1. `sdk.go и server.go`

`NewServer(Config) (*Server, error), (*Server).Start(context.Context) error, Stop(context.Context) error`

Проверить адрес, наличие доступа и хранилища и оба интервала. Start возвращает управление после успешного bind. Stop прекращает приём и дожидается запросов до срока контекста, не объявляя отмену принятой записи.

**Проверка ServerLifecycle.** Повторный Start не создаёт второй listener, занятый порт не переключает сервер на случайный адрес, Stop не останавливает продукт.

### 2. `access.go и middleware.go`

`AccessProvider.Check(context.Context, AccessRequest) (AccessDecision, error), HTTPMiddleware, RPCMiddleware`

Сформировать цель из конверта и транспорта. Применить HTTP-цепочку, проверку сервиса и RPC-цепочку. Для PUT исключить RPC. Изменённую цель повторно авторизовать.

**Проверка DeniedCalls.** При отрицательном решении счётчики Reserve и обработчика равны нулю, в диагностике нет заголовков.

### 3. `internal/transport/http.go и internal/rpc/dispatch.go`

`ServeHTTP(http.ResponseWriter, *http.Request), Dispatch(ctx, req)`

Выбрать HTTPS или Unix, проверить маршрут и тип тела. Разобрать один конверт, назначить request_id, проверить метод и сформировать ответ с исходным id. Передавать PUT потоково.

**Проверка InvalidEnvelope.** Неверный метод и уведомление не вызывают запись, запрос PUT не буферизует файл в JSON.

### 4. `observability.go и errors.go`

`Observers, AuditSink, Metrics, Error.Unwrap() error`

Связать slog и OpenTelemetry с контекстом, ограничить метки метода и исхода, экспортировать только безопасную диагностику. Отдельно фиксировать приём и окончание операции.

**Проверка ObserverFailure.** Сбой экспортёра не повторяет запись, errors.As восстанавливает тип ошибки, секрет отсутствует в сигналах.

## Проект типов Go

```go
type Config struct {
    ServiceID string
    Address string
    Access AccessProvider
    Storage Storage
    Registry *Registry
    StatusTTL time.Duration
    KeyTTL time.Duration
    Observers Observers
}
type AccessProvider interface {
    Check(context.Context, AccessRequest) (AccessDecision, error)
}
type HTTPMiddleware func(http.Handler) http.Handler
type RPCMiddleware func(RPCHandler) RPCHandler
type RPCHandler func(context.Context, RPCRequest) (RPCResult, error)
```

## Транспорт net/http

Создать отдельные http.Server и http.NewServeMux на экземпляр SDK. Привязать POST /rpc и PUT загрузки к собственному mux. Использовать Server.Shutdown(ctx) для завершения приёма. Проверять маршруты через httptest, доступ к реальному Unix-сокету отдельно.
