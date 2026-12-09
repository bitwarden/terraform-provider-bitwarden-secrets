resource "bitwarden-secrets_project_user_access" "example" {
  project_id           = var.project_id
  organization_user_id = var.organization_user_id
  permission           = "read_write"
}
