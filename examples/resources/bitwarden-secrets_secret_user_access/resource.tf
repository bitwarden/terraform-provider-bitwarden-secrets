resource "bitwarden-secrets_secret_user_access" "example" {
  secret_id            = var.secret_id
  organization_user_id = var.organization_user_id
  permission           = "read"
}
