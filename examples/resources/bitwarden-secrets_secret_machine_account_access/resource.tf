resource "bitwarden-secrets_secret_machine_account_access" "example" {
  secret_id          = var.secret_id
  machine_account_id = bitwarden-secrets_machine_account.ci.id
  permission         = "read"
}
