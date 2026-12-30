project "shop" {}
service "origin" { schema_version = "1" }
service "edge" { schema_version = "1" }

resource "bucket" "source" {
  service = "origin"
  name    = "source"
}

resource "bucket" "consumer" {
  service = "edge"
  name    = resource.bucket.source.outputs.url
}
