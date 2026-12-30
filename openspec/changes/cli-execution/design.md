# Применение и восстановление запуска

## Контекст и зависимости

Обеспечить исполнение утверждённого графа и возобновление без повторных эффектов. Требуемые результаты — [cli-planner](../cli-planner/proposal.md), [sdk-execution](../sdk-execution/proposal.md).

## Решение

Журнал сохраняет намерение до отправки. Отложенные волны и ручная компенсация получают свои проверяемые условия. Dry-run прекращается до ветки исполнения.

## Проверка границы

При условии «первый шаг подтверждён сервисом и перенесён журнал» ожидается результат «исполнитель продолжает с первого незавершённого утверждённого шага». Контроль отказа — отсутствует результат ранее отправленной записи. В этом случае исполнитель запрашивает status и блокирует зависимые операции до сверки.

## Связанные материалы

Базовые сценарии перечислены в [proposal.md](proposal.md). Собственные критерии приёмки — [дельта требований](specs/configurator-cli-execution/spec.md). При изменении публичного поведения сначала пересматриваются требования и сценарии.

- [design.md](../configurator-foundation/design.md)
- [contracts.md](../configurator-foundation/contracts.md)
- [repository.md](../configurator-foundation/repository.md)

## Файлы и контракты

Корень cli/internal/. Исполнение отделено от планирования. Входом служат утверждённые шаги и условия. Выходом служит RunResult с частичным отчётом даже при отмене контекста.

Пути и сигнатуры ниже описывают проект реализации. Обязательное поведение задано в требованиях этого изменения и связанных сценариях Crico.

### 1. `execution/preflight.go`

`Preflight(ctx, plan), CheckResult, Readiness`

Проверить привязки и актуальность, локальные файлы и доступные проверки продукта. Вернуть failed при ошибке либо unchecked для недоступного условия. Не создавать операций или разрешений.

**Проверка NoDryRunMutation.** При шаге с файлом и action отсутствуют prepare, PUT, apply, резервирование и записи в журнал.

### 2. `journal/{store,resume}.go`

`Checkpoint, SaveIntent, RecordOutcome, Reconcile`

До отправки атомарно сохранить run_id, step_id и ключ, после ответа сохранить исход. При восстановлении проверить проект, сервисы и status до разрешения повтора. Не сохранять значения секретов.

**Проверка CrashAfterSend.** При потере первого ответа сверка по ключу находит готовую операцию, новый action не отправляется.

### 3. `execution/{scheduler,upload,batch}.go`

`ReadyQueue, Limiters, ExecuteGroup, StreamFile`

Занять места по service_id и глобальному лимиту. Повторно проверить манифест файлов. Связать ответы группы по step_id, дождаться подтверждения и разблокировать только успешных поставщиков.

**Проверка MixedGroup.** Перестановка ответов не меняет адреса результатов. Неизвестный исход atomic блокирует всех потребителей.

### 4. `execution/{resume,cancel,rollback}.go`

`Resume, RequestCancel, BuildRollback`

Передать зависимый план на новое согласие, сверить версии после паузы. Запрашивать отмену отдельно от отмены ожидания. Компенсировать только подтверждённые эффекты в обратном порядке.

**Проверка ExpiredRollback.** Недоступный rollback_ref отмечает шаг необратимым, удаление его поставщика не выполняется.

## Проект типов Go

ExecutionAPI описывает часть публичного Engine в cli/engine.go. Внутренние исполнители не импортируют корневой пакет.

```go
type ExecutionAPI interface {
    Preflight(context.Context, Plan) (Readiness, error)
    Apply(context.Context, Plan, Approvals) (RunResult, error)
    Resume(context.Context, Checkpoint, Approvals) (RunResult, error)
    Status(context.Context, RunRef) (RunResult, error)
    Cancel(context.Context, OperationRef) (CancelResult, error)
    PlanRollback(context.Context, RunRef) (Plan, error)
}
```
