resource "bitwarden-secrets_machine_account_group_access" "example" {
  machine_account_id = bitwarden-secrets_machine_account.ci.id
  group_id           = var.group_id
  permission         = "read_write"
}
