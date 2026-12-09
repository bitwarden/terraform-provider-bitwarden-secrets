resource "bitwarden-secrets_secret_group_access" "example" {
  secret_id  = var.secret_id
  group_id   = var.group_id
  permission = "read"
}
