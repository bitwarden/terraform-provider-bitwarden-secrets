# Short-lived token used only during the run. It is revoked when the run
# finishes and its value never lands in state or plan files.
ephemeral "bitwarden-secrets_machine_account_access_token" "run" {
  machine_account_id = bitwarden-secrets_machine_account.ci.id
  name               = "terraform-run"
}

# Token handed to a write-only attribute of another resource, which keeps it.
# Keep the token after the run and give it an expiry.
ephemeral "bitwarden-secrets_machine_account_access_token" "deploy" {
  machine_account_id = bitwarden-secrets_machine_account.ci.id
  name               = "ci-deploy"
  expire_at          = "2027-06-30T00:00:00Z"
  revoke_on_close    = false
}
