resource "bitwarden-secrets_machine_account_user_access" "example" {
  machine_account_id   = bitwarden-secrets_machine_account.ci.id
  organization_user_id = var.organization_user_id
  permission           = "read_write"
}
