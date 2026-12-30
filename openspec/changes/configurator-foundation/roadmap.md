# План реализации Crico

Карта содержит 17 изменений реализации после configurator-foundation. Текущее состояние реализации и проверок приведено в [карте приёмки](implementation-status.md). Для новых изменений сохраняется порядок SDD с отдельным явным утверждением после строгой проверки. Публикация релиза и развёртывание требуют отдельного поручения.

Порядковый номер задаёт удобную последовательность чтения. Прямые зависимости определяют необходимые результаты. SDK и CLI могут разрабатываться независимо после согласования общего контракта. Тестовые адаптеры используются до интеграции с реальными обработчиками.

| № | Change | Прямые зависимости | Основная ответственность | Требований foundation |
| --- | --- | --- | --- | ---: |
| 1 | [repository-bootstrap](../repository-bootstrap/proposal.md) · [дизайн](../repository-bootstrap/design.md) · [задачи](../repository-bootstrap/tasks.md) | foundation | Репозиторий и SDD | 11 |
| 2 | [contracts-v1](../contracts-v1/proposal.md) · [дизайн](../contracts-v1/design.md) · [задачи](../contracts-v1/tasks.md) | 1 | Сетевой контракт и артефакты | 12 |
| 3 | [sdk-core](../sdk-core/proposal.md) · [дизайн](../sdk-core/design.md) · [задачи](../sdk-core/tasks.md) | 2 | Сервер и доступ продукта | 7 |
| 4 | [sdk-schema](../sdk-schema/proposal.md) · [дизайн](../sdk-schema/design.md) · [задачи](../sdk-schema/tasks.md) | 3 | Реестр схем и правил | 6 |
| 5 | [sdk-storage](../sdk-storage/proposal.md) · [дизайн](../sdk-storage/design.md) · [задачи](../sdk-storage/tasks.md) | 3 | Хранилище и аренды | 5 |
| 6 | [sdk-execution](../sdk-execution/proposal.md) · [дизайн](../sdk-execution/design.md) · [задачи](../sdk-execution/tasks.md) | 4, 5 | Исполнение операций продукта | 12 |
| 7 | [sdk-events](../sdk-events/proposal.md) · [дизайн](../sdk-events/design.md) · [задачи](../sdk-events/tasks.md) | 6 | Доставка событий и DLQ | 3 |
| 8 | [cli-core](../cli-core/proposal.md) · [дизайн](../cli-core/design.md) · [задачи](../cli-core/tasks.md) | 2 | Публичный движок и подключения | 11 |
| 9 | [cli-hcl](../cli-hcl/proposal.md) · [дизайн](../cli-hcl/design.md) · [задачи](../cli-hcl/tasks.md) | 8 | Разбор HCL и миграции | 9 |
| 10 | [cli-planner](../cli-planner/proposal.md) · [дизайн](../cli-planner/design.md) · [задачи](../cli-planner/tasks.md) | 9 | Граф, политики и план изменений | 11 |
| 11 | [cli-execution](../cli-execution/proposal.md) · [дизайн](../cli-execution/design.md) · [задачи](../cli-execution/tasks.md) | 10, 6 | Применение и восстановление запуска | 12 |
| 12 | [cli-commands](../cli-commands/proposal.md) · [дизайн](../cli-commands/design.md) · [задачи](../cli-commands/tasks.md) | 11, 7 | Команды crico и отчёты | 14 |
| 13 | [demo-service](../demo-service/proposal.md) · [дизайн](../demo-service/design.md) · [задачи](../demo-service/tasks.md) | 12 | Демонстрационный сервис и e2e | 1 |
| 14 | [documentation](../documentation/proposal.md) · [дизайн](../documentation/design.md) · [задачи](../documentation/tasks.md) | 13 | Русскоязычный сайт VitePress | 3 |
| 15 | [skill-crico-cli](../skill-crico-cli/proposal.md) · [дизайн](../skill-crico-cli/design.md) · [задачи](../skill-crico-cli/tasks.md) | 13 | Навык оператора crico | 1 |
| 16 | [skill-crico-sdk](../skill-crico-sdk/proposal.md) · [дизайн](../skill-crico-sdk/design.md) · [задачи](../skill-crico-sdk/tasks.md) | 13 | Навык разработчика SDK | 1 |
| 17 | [release-automation](../release-automation/proposal.md) · [дизайн](../release-automation/design.md) · [задачи](../release-automation/tasks.md) | 14, 15, 16 | Поставка компонентов и двух навыков | 5 |

## Как читать карту

За каждым из 124 требований foundation закреплён один основной change. Названия требований и ссылки приведены в proposal.md каждого изменения. Для сквозного поведения реализацию проверяют также на уровне демосервиса и e2e. В дельтах добавлены критерии приёмки компонентов без повторного объявления базовых требований.

Этап навыков разделён на два изменения. Их разработка возможна независимо друг от друга после демосервиса. Общая автоматизация релизов завершает первоначальную поставку. После неё компоненты и навыки выпускаются независимо.

## Границы этапов

- 1–2. Подготовить сборку и проверяемый контракт до связывания компонентов.
- 3–7. Реализовать сервер, реестр, состояние, выполнение и доставку событий.
- 8–12. Создать библиотеку и оболочку crico, подключить серверные операции и диагностику.
- 13. Подтвердить совместимость на двух экземплярах демосервиса.
- 14–17. Проверить руководства, два навыка и каналы поставки.

Ссылки отражают расположение активных изменений. При архивации обновить ссылки на принятые требования и архивные материалы.
