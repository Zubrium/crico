project "shop" {}

service "storage" {
  schema_version = "1"
}

resource "bucket" "assets" {
  service = "storage"
  name    = "shop-assets"
  public  = false
}
