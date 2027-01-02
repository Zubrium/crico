# Example for a product exposing button and page resources.
resource "button" "primary" {
  intent = "manage"
  label  = secret("BUTTON_LABEL")
}
resource "page" "home" {
  intent = "manage"
  title  = resource.button.primary.id
}
