data "bitwarden-secrets_potential_grantees" "people" {
  type = "people"
}

locals {
  developers_group_id = one([
    for g in data.bitwarden-secrets_potential_grantees.people.grantees : g.id
    if g.type == "group" && g.name == "Developers"
  ])
}

resource "bitwarden-secrets_project_group_access" "developers" {
  project_id = var.project_id
  group_id   = local.developers_group_id
  permission = "read"
}
