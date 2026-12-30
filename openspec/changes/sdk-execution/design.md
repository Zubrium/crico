# Исполнение операций продукта

## Контекст и зависимости

Связать обработчики продукта с проверками, блокировками и восстановлением операций. Требуемые результаты — [sdk-schema](../sdk-schema/proposal.md), [sdk-storage](../sdk-storage/proposal.md).

## Решение

Диспетчер обрабатывает один шаг или утверждённую группу. Проверки доступа, условий и владения выполняются до эффекта. Состояние принятой операции доступно независимо от HTTP-соединения.

## Проверка границы

При условии «дважды поступает один ключ с одинаковым намерением» ожидается результат «оба обращения относятся к одной операции продукта». Контроль отказа — изменилась ревизия последнего шага atomic. В этом случае продукт не фиксирует ни одного изменения группы.

## Связанные материалы

Базовые сценарии перечислены в [proposal.md](proposal.md). Собственные критерии приёмки — [дельта требований](specs/configurator-sdk-execution/spec.md). При изменении публичного поведения сначала пересматриваются требования и сценарии.

- [design.md](../configurator-foundation/design.md)
- [contracts.md](../configurator-foundation/contracts.md)
- [repository.md](../configurator-foundation/repository.md)

## Файлы и контракты

Корень sdk/. Handlers описывает поддерживаемые операции продукта. Внутренний исполнитель получает авторизованную цель и один снимок реестра. Длительная задача принадлежит сервису и наблюдается через Storage независимо от жизни HTTP-запроса.

Пути и сигнатуры ниже описывают проект реализации. Обязательное поведение задано в требованиях этого изменения и связанных сценариях Crico.

### 1. `handlers.go и internal/operations/plan.go`

`ReadRequest, ReadResult, PlanRequest, ChangeSet, PreflightResult`

Получить текущее состояние и решение продукта, различить отсутствие и отказ. Проверить подстановки, квоты и права. Не вызывать резервирование или выдачу аренды на preflight.

**Проверка PreflightReadOnly.** После применимого плана и проверки готовности счётчики записей, событий и блокировок остаются нулевыми.

### 2. `internal/operations/{prepare,upload}.go`

`Prepare(ctx, manifest), AcceptFile(ctx, id, io.Reader)`

Зарезервировать ключ, связать размер и SHA-256 с file_id, ограничить чтение ожидаемым размером с обнаружением лишнего байта. Установить готовность только при совпадении.

**Проверка UploadMismatch.** Обрезанный или увеличенный поток не допускает apply, повтор prepare не теряет уже проверенные файлы.

### 3. `internal/operations/{apply,batch}.go`

`ApplyRequest, BatchRequest, BatchResult, Apply, ApplyBatch`

Проверить повторы, режим, состав и разрешения, получить аренды, повторить условия записи. В atomic фиксировать группу целиком, в independent хранить результат по step_id.

**Проверка AtomicConflict.** Смена последней ревизии оставляет все объекты прежними и не создаёт событий успеха.

### 4. `internal/operations/{status,cancel,rollback}.go`

`Status, Cancel, PlanRollback, Compensator`

Сериализовать конечный переход. При отмене вернуть фактический итог, при компенсации проверить исходный проект, операцию, rollback_ref и новые условия.

**Проверка CancelRace.** Фиксация раньше отмены возвращает succeeded. Истёкшая ссылка компенсации не запускает обработчик.

## Проект типов Go

Отсутствие необязательного обработчика исключает соответствующую возможность из discovery. Обязательные обработчики проверяются при регистрации.

```go
type Handlers struct {
    Read func(context.Context, ReadRequest) (ReadResult, error)
    Plan func(context.Context, PlanRequest) (ChangeSet, error)
    Preflight func(context.Context, PlanRequest) (PreflightResult, error)
    Create, Update, Delete MutationHandler
    Outputs OutputHandler
    Batch func(context.Context, BatchRequest) (BatchResult, error)
    Cancel func(context.Context, OperationRef) (CancelResult, error)
    Rollback map[Change]Compensator
}
type MutationHandler func(context.Context, ApplyRequest) (Operation, error)
type Compensator interface {
    Plan(context.Context, RollbackRequest) (ChangeSet, error)
    Apply(context.Context, RollbackRequest) (Operation, error)
}
```
