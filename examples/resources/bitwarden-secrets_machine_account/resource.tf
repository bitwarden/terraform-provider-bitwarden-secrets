# Requires member_sign_in in the provider configuration.
resource "bitwarden-secrets_machine_account" "ci" {
  name = "ci-pipeline"
}
