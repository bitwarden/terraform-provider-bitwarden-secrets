resource "bitwarden-secrets_project_machine_account_access" "example" {
  project_id         = var.project_id
  machine_account_id = bitwarden-secrets_machine_account.ci.id
  permission         = "read"
}
