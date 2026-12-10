package provider

import (
	"fmt"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"
)

const (
	envFileMemberAccTests = "../../.env.local.member"
	// Another member of the organization, granted access by the tests. It must not be the member
	// that signs in, because the creator of a machine account already has access to it.
	granteeOrganizationUserIDKey = "BW_TEST_GRANTEE_ORGANIZATION_USER_ID"
)

var accessTokenValueRegex = regexp.MustCompile(`0\.[0-9a-fA-F-]{36}\.`)

type memberAccConfig struct {
	provider                  string
	organizationID            string
	granteeOrganizationUserID string
	apiURL                    string
	identityURL               string
}

func loadMemberAccConfig(t *testing.T) memberAccConfig {
	t.Helper()
	testAccPreCheck(t, envFileMemberAccTests)

	envMap, err := readEnvFileKeys(envFileMemberAccTests, apiUrlKey, identityUrlKey, organizationIDKey,
		envClientID, envClientSecret, envMasterPassword, granteeOrganizationUserIDKey)
	if err != nil {
		t.Fatalf("Error during provider configuration build: %s", err)
	}

	return memberAccConfig{
		provider: fmt.Sprintf(`
        provider "bitwarden-secrets" {
            api_url         = %q
            identity_url    = %q
            organization_id = %q
            member_sign_in {
                client_id       = %q
                client_secret   = %q
                master_password = %q
            }
        }`, envMap[apiUrlKey], envMap[identityUrlKey], envMap[organizationIDKey],
			envMap[envClientID], envMap[envClientSecret], envMap[envMasterPassword]),
		organizationID:            envMap[organizationIDKey],
		granteeOrganizationUserID: envMap[granteeOrganizationUserIDKey],
		apiURL:                    envMap[apiUrlKey],
		identityURL:               envMap[identityUrlKey],
	}
}

func buildMemberResourcesConfig(cfg memberAccConfig, suffix string) string {
	return fmt.Sprintf(`
	resource "bitwarden-secrets_project" "test" {
		name = "Test-Project-%[1]s"
	}

	resource "bitwarden-secrets_machine_account" "test" {
		name = "Test-Machine-Account-%[1]s"
	}

	resource "bitwarden-secrets_secret" "test" {
		key        = "Test-Secret-%[1]s"
		value      = "value-%[1]s"
		note       = "acceptance test"
		project_id = bitwarden-secrets_project.test.id
	}

	resource "bitwarden-secrets_project_machine_account_access" "test" {
		project_id         = bitwarden-secrets_project.test.id
		machine_account_id = bitwarden-secrets_machine_account.test.id
		permission         = "read"
	}

	resource "bitwarden-secrets_secret_user_access" "test" {
		secret_id            = bitwarden-secrets_secret.test.id
		organization_user_id = %[2]q
		permission           = "read"
	}

	resource "bitwarden-secrets_machine_account_user_access" "test" {
		machine_account_id   = bitwarden-secrets_machine_account.test.id
		organization_user_id = %[2]q
		permission           = "read_write"
	}`, suffix, cfg.granteeOrganizationUserID)
}

func TestAccMemberSignInProviderConfigurationValid(t *testing.T) {
	cfg := loadMemberAccConfig(t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		PreCheck:                 preCheckUnsetAllEnvVars,
		Steps: []resource.TestStep{
			{
				Config: cfg.provider + `
                        data "bitwarden-secrets_projects" "projects" {}`,
			},
		},
	})
}

func TestAccMemberSignInExpectErrorWithAccessToken(t *testing.T) {
	cfg := loadMemberAccConfig(t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		PreCheck:                 preCheckUnsetAllEnvVars,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
                        provider "bitwarden-secrets" {
                            api_url         = %q
                            identity_url    = %q
                            organization_id = %q
                            access_token    = "mock_access_token"
                            member_sign_in {}
                        }

                        data "bitwarden-secrets_projects" "projects" {}`, cfg.apiURL, cfg.identityURL, cfg.organizationID),
				ExpectError: regexp.MustCompile(`(?s)Invalid Attribute Combination`),
			},
		},
	})
}

func TestAccMemberSignInResourcesAndGrants(t *testing.T) {
	cfg := loadMemberAccConfig(t)
	suffix := generateRandomString()
	config := cfg.provider + buildMemberResourcesConfig(cfg, suffix)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		PreCheck:                 preCheckUnsetAllEnvVars,
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("bitwarden-secrets_project.test", "name", "Test-Project-"+suffix),
					resource.TestCheckResourceAttr("bitwarden-secrets_project.test", "organization_id", cfg.organizationID),
					resource.TestCheckResourceAttr("bitwarden-secrets_machine_account.test", "name", "Test-Machine-Account-"+suffix),
					resource.TestCheckResourceAttr("bitwarden-secrets_machine_account.test", "organization_id", cfg.organizationID),
					resource.TestCheckResourceAttrSet("bitwarden-secrets_machine_account.test", "id"),
					resource.TestCheckResourceAttr("bitwarden-secrets_project_machine_account_access.test", "permission", "read"),
					resource.TestCheckResourceAttrPair("bitwarden-secrets_project_machine_account_access.test", "machine_account_id",
						"bitwarden-secrets_machine_account.test", "id"),
					resource.TestCheckResourceAttr("bitwarden-secrets_secret_user_access.test", "organization_user_id", cfg.granteeOrganizationUserID),
					resource.TestCheckResourceAttr("bitwarden-secrets_secret_user_access.test", "permission", "read"),
					resource.TestCheckResourceAttr("bitwarden-secrets_machine_account_user_access.test", "permission", "read_write"),
				),
			},
			{
				ResourceName:      "bitwarden-secrets_machine_account.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				ResourceName:      "bitwarden-secrets_project_machine_account_access.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				ResourceName:      "bitwarden-secrets_secret_user_access.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				ResourceName:      "bitwarden-secrets_machine_account_user_access.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: cfg.provider + buildMemberResourcesConfig(cfg, suffix+"-renamed"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("bitwarden-secrets_machine_account.test", "name", "Test-Machine-Account-"+suffix+"-renamed"),
					resource.TestCheckResourceAttr("bitwarden-secrets_project.test", "name", "Test-Project-"+suffix+"-renamed"),
				),
			},
		},
	})
}

func TestAccMemberSignInMachineAccountAccessToken(t *testing.T) {
	cfg := loadMemberAccConfig(t)
	suffix := generateRandomString()
	resources := cfg.provider + buildMemberResourcesConfig(cfg, suffix)
	stateFile := filepath.Join(t.TempDir(), ".bw-state-machine-account")

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		PreCheck:                 preCheckUnsetAllEnvVars,
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{
			tfversion.SkipBelow(tfversion.Version1_10_0),
		},
		Steps: []resource.TestStep{
			// The aliased provider is configured from the token, so the machine account has to
			// exist before the token is requested.
			{
				Config: resources,
			},
			{
				Config: resources + fmt.Sprintf(`
	# In-process tests serve both provider configurations from one provider server, so Close
	# would run with the token-authenticated client and fail to revoke. Destroying the
	# machine account removes the token instead.
	ephemeral "bitwarden-secrets_machine_account_access_token" "test" {
		machine_account_id = bitwarden-secrets_machine_account.test.id
		name               = "Test-Access-Token-%s"
		revoke_on_close    = false
	}

	provider "bitwarden-secrets" {
		alias           = "machine_account"
		api_url         = %q
		identity_url    = %q
		organization_id = %q
		access_token    = ephemeral.bitwarden-secrets_machine_account_access_token.test.access_token
		state_file      = %q
	}

	data "bitwarden-secrets_secret" "as_machine_account" {
		provider = bitwarden-secrets.machine_account
		id       = bitwarden-secrets_secret.test.id
	}`, suffix, cfg.apiURL, cfg.identityURL, cfg.organizationID, stateFile),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.bitwarden-secrets_secret.as_machine_account", "value", "value-"+suffix),
					checkNoAccessTokenInState,
				),
			},
		},
	})
}

func checkNoAccessTokenInState(s *terraform.State) error {
	for _, module := range s.Modules {
		for name, rs := range module.Resources {
			if rs.Primary == nil {
				continue
			}
			for attr, value := range rs.Primary.Attributes {
				if accessTokenValueRegex.MatchString(value) {
					return fmt.Errorf("access token value found in state at %s.%s", name, attr)
				}
			}
		}
	}
	return nil
}
