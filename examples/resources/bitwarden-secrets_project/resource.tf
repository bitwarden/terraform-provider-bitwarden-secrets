resource "bitwarden-secrets_project" "example" {
  name = "terraform-example-project"
}

resource "bitwarden-secrets_secret" "example" {
  key        = "db_service_account"
  project_id = bitwarden-secrets_project.example.id
}
