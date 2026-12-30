# Доставка событий и DLQ

## Контекст и зависимости

Сохранить возможность доставлять события подписчикам после перезапуска продукта. Требуемые результаты — [sdk-execution](../sdk-execution/proposal.md).

## Решение

События фиксируются вместе с переходом операции. Каждая доставка арендуется отдельно, подтверждение привязано к подписчику и событию.

## Проверка границы

При условии «один подписчик подтвердил доставку, другой исчерпал лимит» ожидается результат «в DLQ находится только последняя неподтверждённая доставка». Контроль отказа — два оператора повторяют одну доставку. В этом случае активной остаётся одна запись с исходным event_id.

## Связанные материалы

Базовые сценарии перечислены в [proposal.md](proposal.md). Собственные критерии приёмки — [дельта требований](specs/configurator-sdk-events/spec.md). При изменении публичного поведения сначала пересматриваются требования и сценарии.

- [design.md](../configurator-foundation/design.md)
- [contracts.md](../configurator-foundation/contracts.md)
- [repository.md](../configurator-foundation/repository.md)

## Файлы и контракты

Корень sdk/. Доставки обслуживает отдельный диспетчер продукта. Ключ подтверждения — пара subscriber_id и event_id. Управление очередью через RPC использует тот же Store и проверку полномочий, что и публичный API.

Пути и сигнатуры ниже описывают проект реализации. Обязательное поведение задано в требованиях этого изменения и связанных сценариях Crico.

### 1. `events.go`

`Event, EventHandler.Handle(context.Context, Event) error, Subscribe, RegisterEvent`

Проверить имя, версию и схему нагрузки. Сформировать события перехода и зафиксировать список адресатов на момент записи. Отфильтровать секреты.

**Проверка DuplicateTransition.** Повторная фиксация возвращает прежние event_id, операция и ресурс имеют различные события.

### 2. `internal/events/dispatcher.go`

`Claim, Delivery, Ack, Retry, DeadLetter`

Получить аренду попытки, вызвать обработчик, подтвердить успех по актуальной аренде. При ошибке выбрать ограниченную задержку либо DLQ с учётом номера попытки.

**Проверка LostAck.** После аварии до Ack подписчик получает прежний event_id и не воспроизводит второй эффект.

### 3. `internal/events/policy.go`

`RetryPolicy{MaxAttempts, InitialDelay, MaxDelay}, NextAttempt`

Различить конечную и неограниченную стратегии. Увеличивать задержку до верхней границы, сохранять время следующей попытки между перезапусками.

**Проверка RetryLimit.** При max_attempts=3 третья ошибка создаёт одну запись DLQ, успешный соседний подписчик не получает повтор.

### 4. `internal/events/dlq.go`

`ListDeadLetters, Redrive, DLQPage`

Разделить разрешения просмотра и повторной постановки. К сравнению revision добавить проверку состояния, сохранить идентификатор события и историю предыдущего цикла.

**Проверка RedriveRace.** Два конкурентных запроса создают одну активную доставку, в ответах нет сырой нагрузки.

## Проект типов Go

```go
type Subscription struct {
    ID string
    Filter EventFilter
    Retry RetryPolicy
    Handler EventHandler
}
type EventHandler interface {
    Handle(context.Context, Event) error
}
type DeadLetterAdmin interface {
    ListDeadLetters(context.Context, DLQQuery) (DLQPage, error)
    Redrive(context.Context, RedriveRequest) (Delivery, error)
}
```
