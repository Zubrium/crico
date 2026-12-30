# Справочник Crico

## storage

Схема 1

### bucket

Хранилище объектов демонстрационного сервиса.

Входы

- `name` — `string`, обязательно
- `public` — `bool`

Выходы

- `url` — `string`

Пример HCL

    resource "bucket" "assets" {
      service = "storage"
      name    = "shop-assets"
      public  = false
    }
