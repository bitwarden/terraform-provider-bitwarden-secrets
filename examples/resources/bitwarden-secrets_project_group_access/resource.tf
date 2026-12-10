resource "bitwarden-secrets_project_group_access" "example" {
  project_id = var.project_id
  group_id   = var.group_id
  permission = "read"
}
