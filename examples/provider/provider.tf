terraform {
  required_providers {
    bitwarden-secrets = {
      source = "registry.terraform.io/bitwarden/bitwarden-secrets"
    }
  }
}

provider "bitwarden-secrets" {
  api_url         = "https://api.bitwarden.com"
  identity_url    = "https://identity.bitwarden.com"
  access_token    = "< secret machine account access token >"
  organization_id = "< your organization uuid >"
}

# Sign in as an organization member instead of a machine account. Use this
# provider block in place of the access_token one above.
# client_id, client_secret and master_password are read from
# BW_CLIENT_ID, BW_CLIENT_SECRET and BW_MASTER_PASSWORD.
provider "bitwarden-secrets" {
  alias           = "member"
  api_url         = "https://api.bitwarden.com"
  identity_url    = "https://identity.bitwarden.com"
  organization_id = "< your organization uuid >"

  member_sign_in {}
}
