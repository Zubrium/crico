# Разработка, документация и выпуск

Номера относятся к [общей карте](REPORT.md). Проверки релиза на предыдущей ревизии подтверждают работоспособность процесса на той ревизии. Для установки из опубликованного выпуска требуется существующий тег.

| № | Реализация | Проверка и границы |
|---|---|---|
|29|sdk/go.mod и cli/go.mod независимы|Makefile test отключает workspace, тесты интеграции используют публичные пакеты|
|30|AGENTS.md, раздел «До правок»|Ручная проверка согласования. Наличие отдельных исторических согласований из Git установить нельзя|
|31|Сценарии OpenSpec, contracts/v1 и tests/integration|make contract-test и интеграция. Привязка требования к тесту не доказывает прохождение всех его ветвей|
|32|go.work подключает два модуля|make build из корня и отдельный GOWORK=off go test в каждом модуле|
|33|Makefile, .github/workflows/ci.yml, release-*.yml|Проверки до публикации. В заданиях SDK и навыков добавлен make check|
|34|AGENTS.md|Проверено чтением. Инструкции требуют SDD, согласование, тесты, сохранение MIT и запрет публикации без поручения|
|35|sdk/presentation/demo-service, examples/basic, examples/multi-service|tests/e2e/basic.sh проверяет create и noop. multi.sh запускает два независимых процесса, проверяет передачу URL, повторный план, подмену адреса и удаление|
|36|Пути модулей, cli/presentation/crico|scripts/test-go-install.py изолирует установку CLI через локальный прокси. tests/integration импортирует оба публичных модуля|
|37|cli/presentation/command, cli/infrastructure/config, cli/application/engine.go|TestEngine вызывает библиотеку напрямую, TestCommands проверяет Cobra. HCL v2, cty и YAML закреплены в cli/go.mod|
|38|sdk/application/sdk_test.go, cli/infrastructure/config, contracts/v1|make fuzz запускает FuzzRequest и FuzzLoad. make contract-test проверяет примеры и совместимость|
|39|scripts/coverage.py объединяет блоки покрытия без округления|scripts/test_coverage.py проверяет границу 80/90 и отказ при локальном провале|
|40|docs/.vitepress/config.mts и locales/ru.ts, docs/guide.md|make docs проверяет сборку и ссылки, scripts/check_docs.py сверяет вызовы из строк примеров с Cobra help|
|41|docs/operations.md и docs/sdk.md|tests/e2e/basic.sh проверяет защиту, снятие защиты и destroy. Реализация доступа и Store показана в demo-service|
|42|cli/application/project.go, docs/reference/generated|TestReferenceDescribesNestedFieldsWithoutSecrets, побайтовое сравнение Markdown и JSON в basic.sh|
|43|.github/workflows/docs.yml, base /crico/|Сборка сайта в CI. Публикация вручную после make check, фактическое развёртывание не запускалось|
|81|release-sdk.yml и release-cli.yml с отдельными фильтрами тегов|Раздельные процессы, TestRPC проверяет несовместимую версию RPC|
|82|scripts/package.py, packaging, release-cli.yml|Этапы установки из локального прокси, DEB/RPM, Docker, Homebrew и MSI. Публичный тег не создавался|
|83|PLATFORMS в scripts/package.py, матрица stable и oldstable в ci.yml|Шесть кросс-сборок. Установка на Windows ARM64 и Homebrew на ARM64 не подтверждена|
|84|Корневой LICENSE, копии в модулях и пакетах|cmp в Makefile и scripts/test_release.py проверяют отсутствие подмены текста и суммы архива|
|122|skills/crico-cli/SKILL.md|scripts/check_skills.py проверяет обязательные инструкции. multi.sh воспроизводит утверждение этапа. Поведение внешней модели не тестируется|
|123|skills/crico-sdk/SKILL.md|Проверка инструкций SDD, доступа, повторов и сверки. TestProductAuthorizesAndReceivesSubject и TestIdempotencyAndCancellation проверяют API|
|124|release-skills.yml, scripts/package.py|Проверка структуры и независимого содержимого каждого архива, контрольной суммы и лицензии. Реальная публикация исключена|
