resource "formal_connector" "main" {
  name = "main"
}

# Formal detects the Connector's location when it connects.
resource "formal_connector_vpn" "main" {
  connector_id    = formal_connector.main.id
  enabled         = true
  allowed_regions = "eu_only"
}
