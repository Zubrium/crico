# Реестр схем и правил

## Контекст и зависимости

Описывать возможности продукта явным Go API и публиковать согласованные версии. Требуемые результаты — [sdk-core](../sdk-core/proposal.md).

## Решение

Реестр проверяет новый снимок до его публикации. Валидаторы входов отделены от проверок предметного состояния. Миграции передаются как декларативные правила.

## Проверка границы

При условии «во время чтения регистрируется новая версия» ожидается результат «клиент получает один полный снимок без смешивания версий». Контроль отказа — обнаружен конфликт имён при регистрации миграции. В этом случае действующая версия реестра сохраняется.

## Связанные материалы

Базовые сценарии перечислены в [proposal.md](proposal.md). Собственные критерии приёмки — [дельта требований](specs/configurator-sdk-schema/spec.md). При изменении публичного поведения сначала пересматриваются требования и сценарии.

- [design.md](../configurator-foundation/design.md)
- [contracts.md](../configurator-foundation/contracts.md)
- [repository.md](../configurator-foundation/repository.md)

## Файлы и контракты

Корень sdk/. Реестр публикует только проверенный снимок. Типы конструктора и обработчиков экспортируются из sdk/schema и sdk, внутреннее представление не выходит в публичные сигнатуры.

Пути и сигнатуры ниже описывают проект реализации. Обязательное поведение задано в требованиях этого изменения и связанных сценариях Crico.

### 1. `schema/{field,resource,block}.go`

`Field, Resource, Block, String(), Bool(), Required(), Default(v), RequiresReplace()`

Собрать рекурсивное дерево с типами и ограничениями кратности. Различить отсутствие, null и default. Проверить совместимость констант и конфликтующие ограничения до публикации.

**Проверка FieldDefaults.** Явный null не подменяется default, неверное значение в списке сообщает путь с индексом.

### 2. `registry.go и internal/registry/snapshot.go`

`RegisterResource(schema.Resource, Handlers) error, RegisterAction, RegisterData, RegisterFunction, Snapshot`

Скопировать описание и таблицу обработчиков, проверить уникальность имён и заявленные возможности, затем атомарно заменить активный снимок и версию.

**Проверка ConcurrentSnapshot.** Чтение одновременно с регистрацией видит старый либо новый комплект целиком, неудачная регистрация не меняет версию.

### 3. `schema/validation.go и handlers.go`

`Rule{ID, Paths}, Diagnostic, Validate(ctx, inputs)`

Сначала проверить типы, затем правила полей и объекта. Пропустить зависимые от некорректного ввода правила, отложить только неизвестные пути. Передавать валидатору только входы.

**Проверка DeferredRule.** Неизвестный max откладывает проверку диапазона, но обнаруживается независимое неверное имя.

### 4. `schema/migration.go и internal/registry/discovery.go`

`Migration{From, To, RuleID, Steps}, RegisterMigration, ListMigrations`

Проверить направленные переходы и типы разрешённых правок. Публиковать только доступную схему, сигнатуры, режимы групп и правила перехода для старого HCL.

**Проверка OldSourceVersion.** Версия 1 доступна как источник правил для версии 2, попытка записи со схемой 1 отклоняется.

## Проект типов Go

```go
type Registrar interface {
    RegisterResource(schema.Resource, Handlers) error
    RegisterData(schema.DataSource, DataHandler) error
    RegisterAction(schema.Action, ActionHandler) error
    RegisterFunction(schema.Function, FunctionHandler) error
    RegisterMigration(schema.Migration) error
}
type InputRule interface {
    ID() string
    Paths() []string
    Validate(context.Context, Inputs) []Diagnostic
}
```
