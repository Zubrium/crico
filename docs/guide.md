# Первый проект

Подключите продукт, который запустил конфигурационный RPC Core. Укажите адрес, ожидаемый system ID, CA, клиентский сертификат и ключ. Credential передаётся через выбранную переменную из файла .env.

```sh
crico describe --url https://localhost:9443 --system demo --ca ca.pem --cert client.pem --key client-key.pem --token-env CORE_TOKEN --env-file .env --timeout 30s
```

Описание возвращает доступные типы, поля и выходы. Имена в примере должны соответствовать схеме вашего продукта.

```hcl
resource "button" "primary" {
  intent = "manage"
  label  = secret("BUTTON_LABEL")
}
resource "page" "home" {
  intent = "manage"
  title  = resource.button.primary.id
}
```

Постройте план с теми же параметрами подключения.

```sh
crico plan --url https://localhost:9443 --system demo --ca ca.pem --cert client.pem --key client-key.pem --token-env CORE_TOKEN --env-file .env --timeout 30s --file main.hcl --out plan.json
crico apply --url https://localhost:9443 --system demo --ca ca.pem --cert client.pem --key client-key.pem --token-env CORE_TOKEN --env-file .env --timeout 30s --file main.hcl --plan plan.json --yes
```

План создаётся только в новом файле. Для повторного запуска используйте тот же план и журнал. Изменённые входы требуют нового плана. Значения из .env не раскрываются в плане.
