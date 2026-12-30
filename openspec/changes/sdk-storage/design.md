# Хранилище и аренды

## Контекст и зависимости

Дать продукту интерфейсы для сохранения привязок, операций и защиты конкурирующих записей. Требуемые результаты — [sdk-core](../sdk-core/proposal.md).

## Решение

Продукт реализует Storage. Контрактные тесты используют тестовый адаптер и управляемое время. Данные компенсации остаются в продукте.

## Проверка границы

При условии «после истечения срока новый запуск получил тот же ключ» ожидается результат «актуальный владелец может выполнить условную запись». Контроль отказа — предыдущий владелец освобождает ключ или фиксирует результат. В этом случае поколение не совпадает и новая аренда не затрагивается.

## Связанные материалы

Базовые сценарии перечислены в [proposal.md](proposal.md). Собственные критерии приёмки — [дельта требований](specs/configurator-sdk-storage/spec.md). При изменении публичного поведения сначала пересматриваются требования и сценарии.

- [design.md](../configurator-foundation/design.md)
- [contracts.md](../configurator-foundation/contracts.md)
- [repository.md](../configurator-foundation/repository.md)

## Файлы и контракты

Корень sdk/. Интерфейсы реализуются продуктом. Набор контрактных испытаний принимает фабрику адаптера, управляемое время и возможность повторного открытия данных. Встроенная производственная БД не создаётся.

Пути и сигнатуры ниже описывают проект реализации. Обязательное поведение задано в требованиях этого изменения и связанных сценариях Crico.

### 1. `storage.go и bindings.go`

`Binding, BindingPage, ListBindings, GetBinding, CommitBinding, MoveBinding, RemoveBinding`

Область поиска включает service_id и project_id. Условно менять адрес по ожидаемой ревизии, сохранять зависимости, защиту и эталон. Курсор привязать к снимку и субъекту.

**Проверка MoveConflict.** Занятый адрес не меняет ни одну привязку, чужой курсор не возвращает элементы.

### 2. `operations.go`

`Reservation, Reserve(ctx, intent), FindByKey, GetOperation, ListByRun`

Атомарно сопоставить ключ и намерение. Отличить новую запись, повтор и конфликт. При раздельной очистке статуса и ключа сохранять сведения для безопасной сверки.

**Проверка ReserveRace.** Два конкурирующих клиента получают один operation_id, повтор при другом адресе получает KEY_CONFLICT.

### 3. `leases.go`

`Lease{ID, Owner, Generation, ExpiresAt}, Acquire, Renew, Release`

Проверить конфликты проекта и ресурсов, упорядочить ключи. Для нового владельца увеличить поколение. Фиксация, продление и освобождение проверяют владельца и поколение.

**Проверка ExpiredOwner.** После перевода тестовых часов за предел аренды прежний владелец не может освободить или изменить новый объект.

### 4. `transitions.go и storagetest/suite.go`

`Transition, CommitTransition, Reconcile, RunSuite`

Связать привязку, rollback_ref, статус и события одной фиксацией. Для внешнего эффекта восстановить результат через сверку, не вызывая повторную запись.

**Проверка CrashWindow.** После сбоя между эффектом и журналом перезапуск находит подтверждённый результат либо оставляет unknown без повторной операции.

## Проект типов Go

CommitTransition принадлежит EventStore из contracts.md и связывает операции, привязки и события в общей области фиксации Storage.

```go
type Storage interface {
    BindingStore
    OperationStore
    LeaseStore
    EventStore
}
type LeaseStore interface {
    Acquire(context.Context, LeaseRequest) (Lease, error)
    Renew(context.Context, Lease) (Lease, error)
    Release(context.Context, Lease) error
}
type OperationStore interface {
    Reserve(context.Context, Intent) (Reservation, error)
    FindByKey(context.Context, KeyRef) (Operation, error)
    GetOperation(context.Context, OperationRef) (Operation, error)
    ListByRun(context.Context, RunQuery) (OperationPage, error)
}
```
