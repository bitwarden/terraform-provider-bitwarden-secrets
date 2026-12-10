package provider

import (
	"context"
	"errors"
	"fmt"
	"github.com/bitwarden/sdk-go/v2"
	"github.com/hashicorp/terraform-plugin-framework/path"
	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	rschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"regexp"
	"strings"
	"testing"
	"unicode"
)

func TestAccResourceSecretExpectErrorOnMissingKey(t *testing.T) {
	testAccPreCheck(t)
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: buildProviderConfigFromEnvFile(t) + `
                       resource "bitwarden-secrets_secret" "test" {
                                value          = "mock-value"
                            }`,
				ExpectError: regexp.MustCompile("The argument \"key\" is required, but no definition was found."),
			},
		},
	})
}

func TestAccResourceSecretCreateSecretWithExplicitValue(t *testing.T) {
	testAccPreCheck(t)
	secretKey := "Test-Secret-" + generateRandomString()
	secretValue := generateRandomString()
	secretNote := generateRandomString()
	projectName := "Test-Project-" + generateRandomString()

	bitwardenClient, organizationId, err := newBitwardenClient()

	if err != nil {
		t.Fatalf("Error creating bitwardenClient: %s", err)
	}

	project, preCheckError := bitwardenClient.Projects().Create(organizationId, projectName)
	if preCheckError != nil {
		t.Fatal("Error creating test project for provider validation.")
	}

	config := SecretResourceConfig{}
	config.key = types.StringValue(secretKey)
	config.value = types.StringValue(secretValue)
	config.note = types.StringValue(secretNote)
	config.projectId = types.StringValue(project.ID)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: buildProviderConfigFromEnvFile(t) +
					buildSecretResourceConfig(config),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "key", secretKey),
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "value", secretValue),
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "organization_id", organizationId),
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "note", secretNote),
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "project_id", project.ID),
				),
			},
		},
		CheckDestroy: func(state *terraform.State) error {
			_, cleanUpErr := bitwardenClient.Projects().Delete([]string{project.ID})
			if cleanUpErr != nil {
				t.Fatalf("Error cleaning up test project: %s", cleanUpErr.Error())
			}
			return nil
		},
	})
}

func TestAccResourceSecretCreateSecretWithDefaultGeneratorConfig(t *testing.T) {
	testAccPreCheck(t)
	secretKey := "Test-Secret-" + generateRandomString()
	secretNote := generateRandomString()
	projectName := "Test-Project-" + generateRandomString()

	bitwardenClient, organizationId, err := newBitwardenClient()

	if err != nil {
		t.Fatalf("Error creating bitwardenClient: %s", err)
	}

	project, preCheckError := bitwardenClient.Projects().Create(organizationId, projectName)
	if preCheckError != nil {
		t.Fatal("Error creating test project for provider validation.")
	}

	config := SecretResourceConfig{}
	config.key = types.StringValue(secretKey)
	config.note = types.StringValue(secretNote)
	config.projectId = types.StringValue(project.ID)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: buildProviderConfigFromEnvFile(t) +
					buildSecretResourceConfig(config),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "key", secretKey),
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "organization_id", organizationId),
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "note", secretNote),
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "project_id", project.ID),
					func(s *terraform.State) error {
						rs, ok := s.RootModule().Resources["bitwarden-secrets_secret.test"]
						if !ok {
							return fmt.Errorf("not found: %s", "bitwarden-secrets_secret.test")
						}

						attributes := rs.Primary.Attributes

						if attributes["avoid_ambiguous"] != "false" ||
							attributes["length"] != "64" ||
							attributes["lowercase"] != "true" ||
							attributes["min_lowercase"] != "1" ||
							attributes["min_number"] != "1" ||
							attributes["min_special"] != "1" ||
							attributes["min_uppercase"] != "1" ||
							attributes["numbers"] != "true" ||
							attributes["special"] != "false" ||
							attributes["uppercase"] != "true" {
							return fmt.Errorf("secret state does not match default generator configuration: %v", rs.Primary.Attributes)
						}
						return nil
					},
				),
			},
		},
		CheckDestroy: func(state *terraform.State) error {
			_, cleanUpErr := bitwardenClient.Projects().Delete([]string{project.ID})
			if cleanUpErr != nil {
				t.Fatalf("Error cleaning up test project: %s", cleanUpErr.Error())
			}
			return nil
		},
	})
}

func TestAccResourceSecretCreateSecretWithCustomGeneratorConfig(t *testing.T) {
	testAccPreCheck(t)
	secretKey := "Test-Secret-" + generateRandomString()
	secretNote := generateRandomString()
	projectName := "Test-Project-" + generateRandomString()

	bitwardenClient, organizationId, err := newBitwardenClient()

	if err != nil {
		t.Fatalf("Error creating bitwardenClient: %s", err)
	}

	project, preCheckError := bitwardenClient.Projects().Create(organizationId, projectName)
	if preCheckError != nil {
		t.Fatal("Error creating test project for provider validation.")
	}

	config := SecretResourceConfig{}
	config.key = types.StringValue(secretKey)
	config.note = types.StringValue(secretNote)
	config.projectId = types.StringValue(project.ID)
	config.length = types.Int64Value(27)
	config.minLowercase = types.Int64Value(9)
	config.minUppercase = types.Int64Value(9)
	config.minNumber = types.Int64Value(9)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: buildProviderConfigFromEnvFile(t) +
					buildSecretResourceConfig(config),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "key", secretKey),
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "organization_id", organizationId),
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "note", secretNote),
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "project_id", project.ID),
					func(s *terraform.State) error {
						rs, ok := s.RootModule().Resources["bitwarden-secrets_secret.test"]
						if !ok {
							return fmt.Errorf("not found: %s", "bitwarden-secrets_secret.test")
						}

						attributes := rs.Primary.Attributes

						if attributes["avoid_ambiguous"] != "false" ||
							attributes["length"] != "27" ||
							attributes["lowercase"] != "true" ||
							attributes["min_lowercase"] != "9" ||
							attributes["min_number"] != "9" ||
							attributes["min_special"] != "1" ||
							attributes["min_uppercase"] != "9" ||
							attributes["numbers"] != "true" ||
							attributes["special"] != "false" ||
							attributes["uppercase"] != "true" {
							return fmt.Errorf("secret state does not match custom generator configuration: %v", rs.Primary.Attributes)
						}

						if int64(len(attributes["value"])) != config.length.ValueInt64() {
							return fmt.Errorf("length: %d does not match custom generator config: %d", len(attributes["value"]), config.minLowercase)
						}

						lowerCaseCount, upperCaseCount, digitCount := int64(0), int64(0), int64(0)
						for _, char := range attributes["value"] {
							if unicode.IsLower(char) {
								lowerCaseCount++
							} else if unicode.IsUpper(char) {
								upperCaseCount++
							} else if unicode.IsDigit(char) {
								digitCount++
							}
						}
						if config.minLowercase.ValueInt64() > lowerCaseCount {
							return fmt.Errorf("lowerCaseCount: %d does not match custom generator config: minLowercase = %d", lowerCaseCount, config.minLowercase.ValueInt64())
						}
						if config.minUppercase.ValueInt64() > upperCaseCount {
							return fmt.Errorf("upperCaseCount: %d does not match custom generator config: minUppercase = %d", upperCaseCount, config.minUppercase.ValueInt64())
						}
						if config.minNumber.ValueInt64() > digitCount {
							return fmt.Errorf("digitCount: %d does not match custom generator config: minNumber = %d", digitCount, config.minNumber.ValueInt64())
						}

						return nil
					},
				),
			},
		},
		CheckDestroy: func(state *terraform.State) error {
			_, cleanUpErr := bitwardenClient.Projects().Delete([]string{project.ID})
			if cleanUpErr != nil {
				t.Fatalf("Error cleaning up test project: %s", cleanUpErr.Error())
			}
			return nil
		},
	})
}

func TestAccResourceSecretCreateSecretWithInvalidGeneratorConfigExpectError(t *testing.T) {
	testAccPreCheck(t)
	secretKey := "Test-Secret-" + generateRandomString()
	secretNote := generateRandomString()
	projectName := "Test-Project-" + generateRandomString()

	bitwardenClient, organizationId, err := newBitwardenClient()

	if err != nil {
		t.Fatalf("Error creating bitwardenClient: %s", err)
	}

	project, preCheckError := bitwardenClient.Projects().Create(organizationId, projectName)
	if preCheckError != nil {
		t.Fatal("Error creating test project for provider validation.")
	}

	config := SecretResourceConfig{}
	config.key = types.StringValue(secretKey)
	config.note = types.StringValue(secretNote)
	config.projectId = types.StringValue(project.ID)
	config.minLowercase = types.Int64Value(10)

	config2 := SecretResourceConfig{}
	config2.key = types.StringValue(secretKey)
	config2.note = types.StringValue(secretNote)
	config2.projectId = types.StringValue(project.ID)
	config2.minLowercase = types.Int64Value(9)
	config2.minUppercase = types.Int64Value(9)
	config2.minNumber = types.Int64Value(9)
	config2.length = types.Int64Value(26)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: buildProviderConfigFromEnvFile(t) +
					buildSecretResourceConfig(config),
				ExpectError: regexp.MustCompile("Attribute min_lowercase value must be between 1 and 9, got: 10"),
			},
			{
				Config: buildProviderConfigFromEnvFile(t) +
					buildSecretResourceConfig(config2),
				ExpectError: regexp.MustCompile("Attribute length value must be at least sum of min_lowercase"),
			},
		},
		CheckDestroy: func(state *terraform.State) error {
			_, cleanUpErr := bitwardenClient.Projects().Delete([]string{project.ID})
			if cleanUpErr != nil {
				t.Fatalf("Error cleaning up test project: %s", cleanUpErr.Error())
			}
			return nil
		},
	})
}

func TestAccResourceSecretUpdateSecretWithExplicitValue(t *testing.T) {
	testAccPreCheck(t)
	secretKey := "Test-Secret-" + generateRandomString()
	updatedSecretKey := "Test-Secret-" + generateRandomString()
	secretValue := generateRandomString()
	updatedSecretValue := generateRandomString()
	secretNote := generateRandomString()
	updatedSecretNote := generateRandomString()
	projectName := "Test-Project-" + generateRandomString()
	updatedProjectName := "Test-Project-" + generateRandomString()

	bitwardenClient, organizationId, err := newBitwardenClient()

	if err != nil {
		t.Fatalf("Error creating bitwardenClient: %s", err)
	}

	project, preCheckError := bitwardenClient.Projects().Create(organizationId, projectName)
	if preCheckError != nil {
		t.Fatal("Error creating test project for provider validation.")
	}

	updatedProject, preCheckError := bitwardenClient.Projects().Create(organizationId, updatedProjectName)
	if preCheckError != nil {
		t.Fatal("Error creating test project for provider validation.")
	}

	config := SecretResourceConfig{}
	config.key = types.StringValue(secretKey)
	config.value = types.StringValue(secretValue)
	config.note = types.StringValue(secretNote)
	config.projectId = types.StringValue(project.ID)

	config2 := config
	config2.value = types.StringValue(updatedSecretValue)

	config3 := config2
	config3.note = types.StringValue(updatedSecretNote)

	config4 := config3
	config4.key = types.StringValue(updatedSecretKey)

	config5 := config4
	config5.projectId = types.StringValue(updatedProject.ID)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: buildProviderConfigFromEnvFile(t) +
					buildSecretResourceConfig(config),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "key", secretKey),
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "value", secretValue),
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "organization_id", organizationId),
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "note", secretNote),
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "project_id", project.ID),
				),
			},
			{
				Config: buildProviderConfigFromEnvFile(t) +
					buildSecretResourceConfig(config2),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "key", secretKey),
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "value", updatedSecretValue),
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "organization_id", organizationId),
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "note", secretNote),
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "project_id", project.ID),
				),
			},
			{
				Config: buildProviderConfigFromEnvFile(t) +
					buildSecretResourceConfig(config3),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "key", secretKey),
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "value", updatedSecretValue),
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "organization_id", organizationId),
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "note", updatedSecretNote),
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "project_id", project.ID),
				),
			},
			{
				Config: buildProviderConfigFromEnvFile(t) +
					buildSecretResourceConfig(config4),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "key", updatedSecretKey),
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "value", updatedSecretValue),
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "organization_id", organizationId),
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "note", updatedSecretNote),
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "project_id", project.ID),
				),
			},
			{
				Config: buildProviderConfigFromEnvFile(t) +
					buildSecretResourceConfig(config5),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "key", updatedSecretKey),
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "value", updatedSecretValue),
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "organization_id", organizationId),
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "note", updatedSecretNote),
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "project_id", updatedProject.ID),
				),
			},
		},
		CheckDestroy: func(state *terraform.State) error {
			_, cleanUpErr := bitwardenClient.Projects().Delete([]string{project.ID})
			if cleanUpErr != nil {
				t.Fatalf("Error cleaning up test project: %s", cleanUpErr.Error())
			}
			_, cleanUpErr = bitwardenClient.Projects().Delete([]string{updatedProject.ID})
			if cleanUpErr != nil {
				t.Fatalf("Error cleaning up test project: %s", cleanUpErr.Error())
			}
			return nil
		},
	})
}

func TestAccResourceSecretDeleteSecretWithExplicitValue(t *testing.T) {
	testAccPreCheck(t)
	secretKey := "Test-Secret-" + generateRandomString()
	secretValue := generateRandomString()
	secretNote := generateRandomString()
	projectName := "Test-Project-" + generateRandomString()

	bitwardenClient, organizationId, err := newBitwardenClient()
	if err != nil {
		t.Fatalf("Error creating bitwardenClient: %s", err)
	}

	project, preCheckError := bitwardenClient.Projects().Create(organizationId, projectName)
	if preCheckError != nil {
		t.Fatal("Error creating test project for provider validation.")
	}

	var secretID string

	config := SecretResourceConfig{}
	config.key = types.StringValue(secretKey)
	config.value = types.StringValue(secretValue)
	config.note = types.StringValue(secretNote)
	config.projectId = types.StringValue(project.ID)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: buildProviderConfigFromEnvFile(t) +
					buildSecretResourceConfig(config),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "key", secretKey),
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "value", secretValue),
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "organization_id", organizationId),
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "note", secretNote),
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "project_id", project.ID),
					func(s *terraform.State) error {
						rs, ok := s.RootModule().Resources["bitwarden-secrets_secret.test"]
						if !ok {
							return fmt.Errorf("not found: %s", "bitwarden-secrets_secret.test")
						}
						secretID = rs.Primary.ID
						return nil
					},
				),
			},
			{
				Config: buildProviderConfigFromEnvFile(t),
				Check: func(s *terraform.State) error {
					// Verify the secret no longer exists
					_, checkErr := bitwardenClient.Secrets().Get(secretID)
					if checkErr == nil {
						return fmt.Errorf("secret still exists: %s", secretID)
					}

					if !strings.Contains(checkErr.Error(), "404 Not Found") {
						return fmt.Errorf("expected api error message to contain: '404 Not Found', got: %s", checkErr.Error())
					}

					return nil
				},
			},
			{
				Config: buildProviderConfigFromEnvFile(t),
				Check: func(s *terraform.State) error {
					// Clean up test project
					// Needs to run here because CheckDestroy is not executed after previous Delete step
					_, cleanUpErr := bitwardenClient.Projects().Delete([]string{project.ID})
					if cleanUpErr != nil {
						t.Fatalf("Error cleaning up test project: %s", cleanUpErr.Error())
					}

					return nil
				},
			},
		},
	})
}

func TestAccResourceSecretImportSecret(t *testing.T) {
	testAccPreCheck(t)
	secretKey := "Test-Secret-" + generateRandomString()
	secretValue := generateRandomString()
	secretNote := generateRandomString()
	projectName := "Test-Project-" + generateRandomString()

	bitwardenClient, organizationId, err := newBitwardenClient()
	if err != nil {
		t.Fatalf("Error creating bitwardenClient: %s", err)
	}

	project, preCheckError := bitwardenClient.Projects().Create(organizationId, projectName)
	if preCheckError != nil {
		t.Fatal("Error creating test project for provider validation.")
	}

	secret, preCheckError := bitwardenClient.Secrets().Create(
		secretKey,
		secretValue,
		secretNote,
		organizationId,
		[]string{project.ID},
	)
	if preCheckError != nil {
		t.Fatal("Error creating test secret for provider validation.")
	}

	secretId := secret.ID

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				ResourceName:  "bitwarden-secrets_secret.test",
				ImportState:   true,
				ImportStateId: secretId,
				Config: buildProviderConfigFromEnvFile(t) + `
                                    resource "bitwarden-secrets_secret" "test" {}`,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "key", secretKey),
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "value", secretValue),
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "organization_id", organizationId),
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "note", secretNote),
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "project_id", project.ID),
				),
			},
			{
				Config: buildProviderConfigFromEnvFile(t),
				Check: func(s *terraform.State) error {
					// Clean up test project and secret
					// Needs to run here because CheckDestroy is not executed after previous Delete step
					_, cleanUpErr := bitwardenClient.Secrets().Delete([]string{secretId})
					if cleanUpErr != nil {
						t.Fatalf("Error cleaning up test secret: %s", cleanUpErr)
					}
					_, cleanUpErr = bitwardenClient.Projects().Delete([]string{project.ID})
					if cleanUpErr != nil {
						t.Fatalf("Error cleaning up test project: %s", cleanUpErr)
					}
					return nil
				},
			},
		},
	})
}

// This acceptance test validates that our provider implementation is compatible with Dynamic Secrets.
// Dynamic Secrets are secrets that support updated secret values and automated secret value rotation.
// To support this, our provider imports updated secret values into its own state even if terraform owns
// or manages the secret and its value was updated outside terraform. However, this feature only works
// for secret resources were no explicit value is provided in the terraform configuration.
func TestAccResourceSecretDynamicSecret(t *testing.T) {
	testAccPreCheck(t)
	secretKey := "Test-Secret-" + generateRandomString()
	updatedSecretValue := generateRandomString()
	secretNote := generateRandomString()
	projectName := "Test-Project-" + generateRandomString()

	bitwardenClient, organizationId, err := newBitwardenClient()
	if err != nil {
		t.Fatalf("Error creating bitwardenClient: %s", err)
	}

	project, preCheckError := bitwardenClient.Projects().Create(organizationId, projectName)
	if preCheckError != nil {
		t.Fatal("Error creating test project for provider validation.")
	}

	config := SecretResourceConfig{}
	config.key = types.StringValue(secretKey)
	config.note = types.StringValue(secretNote)
	config.projectId = types.StringValue(project.ID)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				// This step creates a secret resource, meaning, terraform owns this resource
				// IMPORTANT: the empty value passed to buildSecretResourceConfig() creates a terraform plan
				// without an explicitly provided secret value. The secret value gets generated by the provider.
				Config: buildProviderConfigFromEnvFile(t) +
					buildSecretResourceConfig(config),
				Check: resource.ComposeTestCheckFunc(
					// The following checks validate that the secret was creates successfully
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "key", secretKey),
					resource.TestCheckResourceAttrSet("bitwarden-secrets_secret.test", "value"),
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "organization_id", organizationId),
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "note", secretNote),
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "project_id", project.ID),

					// In this "check" is used to update the secret value outside terraform.
					func(s *terraform.State) error {
						rs, ok := s.RootModule().Resources["bitwarden-secrets_secret.test"]
						if !ok {
							return fmt.Errorf("not found: %s", "bitwarden-secrets_secret.test")
						}
						_, updateErr := bitwardenClient.Secrets().Update(
							rs.Primary.ID,
							secretKey,
							updatedSecretValue,
							secretNote,
							organizationId,
							[]string{project.ID},
						)
						if updateErr != nil {
							return fmt.Errorf("unable to Update Secret: %s", updateErr.Error())
						}
						return nil
					},
				),
			},
			{
				// The generated config in this step is the same as before. However, the secret value changed outside
				// terraform. But, since the provider supports Dynamic Secrets, the updated secret value does not
				// create a new plan: `ExpectNonEmptyPlan: false` and the value inside the terraform state has
				// the expected value: `TestCheckResourceAttr("bitwarden-secrets_secret.test", "value", updatedSecretValue)`
				Config: buildProviderConfigFromEnvFile(t) +
					buildSecretResourceConfig(config),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "key", secretKey),
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "value", updatedSecretValue),
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "organization_id", organizationId),
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "note", secretNote),
					resource.TestCheckResourceAttr("bitwarden-secrets_secret.test", "project_id", project.ID),
				),
				ExpectNonEmptyPlan: false,
			},
		},
		CheckDestroy: func(state *terraform.State) error {
			_, cleanUpErr := bitwardenClient.Projects().Delete([]string{project.ID})
			if cleanUpErr != nil {
				t.Fatalf("Error cleaning up test project: %s", cleanUpErr.Error())
			}
			return nil
		},
	})
}

func TestAccResourceSecretRecreatedWhenDeletedOutsideTerraform(t *testing.T) {
	testAccPreCheck(t)
	secretKey := "Test-Secret-" + generateRandomString()
	secretValue := generateRandomString()
	projectName := "Test-Project-" + generateRandomString()

	bitwardenClient, organizationId, err := newBitwardenClient()
	if err != nil {
		t.Fatalf("Error creating bitwardenClient: %s", err)
	}

	project, preCheckError := bitwardenClient.Projects().Create(organizationId, projectName)
	if preCheckError != nil {
		t.Fatal("Error creating test project for provider validation.")
	}

	var secretID string

	config := SecretResourceConfig{}
	config.key = types.StringValue(secretKey)
	config.value = types.StringValue(secretValue)
	config.projectId = types.StringValue(project.ID)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: buildProviderConfigFromEnvFile(t) + buildSecretResourceConfig(config),
				Check: func(s *terraform.State) error {
					secretID = s.RootModule().Resources["bitwarden-secrets_secret.test"].Primary.ID
					return nil
				},
			},
			{
				PreConfig: func() {
					if _, deleteErr := bitwardenClient.Secrets().Delete([]string{secretID}); deleteErr != nil {
						t.Fatalf("Error deleting secret outside of terraform: %s", deleteErr)
					}
				},
				Config:             buildProviderConfigFromEnvFile(t) + buildSecretResourceConfig(config),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
		},
		CheckDestroy: func(state *terraform.State) error {
			_, cleanUpErr := bitwardenClient.Projects().Delete([]string{project.ID})
			if cleanUpErr != nil {
				t.Fatalf("Error cleaning up test project: %s", cleanUpErr.Error())
			}
			return nil
		},
	})
}

func newTestSecretState(t *testing.T, r *secretResource) tfsdk.State {
	t.Helper()
	ctx := context.Background()

	schemaResp := &fwresource.SchemaResponse{}
	r.Schema(ctx, fwresource.SchemaRequest{}, schemaResp)
	if schemaResp.Diagnostics.HasError() {
		t.Fatalf("unexpected schema diagnostics: %v", schemaResp.Diagnostics)
	}

	state := tfsdk.State{Schema: schemaResp.Schema}
	diags := state.Set(ctx, secretResourceModel{
		ID:             types.StringValue(fakeSecretID),
		Key:            types.StringValue("key"),
		Value:          types.StringValue("value"),
		Note:           types.StringValue(""),
		ProjectID:      types.StringValue(fakeProjectID),
		OrganizationID: types.StringValue(fakeOrganizationID),
		CreationDate:   types.StringValue("2026-01-01 00:00:00 +0000 UTC"),
		RevisionDate:   types.StringValue("2026-01-01 00:00:00 +0000 UTC"),
		AvoidAmbiguous: types.BoolValue(false),
		Length:         types.Int64Value(64),
		Lowercase:      types.BoolValue(true),
		MinLowercase:   types.Int64Value(1),
		MinNumber:      types.Int64Value(1),
		MinSpecial:     types.Int64Value(1),
		MinUppercase:   types.Int64Value(1),
		Numbers:        types.BoolValue(true),
		Special:        types.BoolValue(false),
		Uppercase:      types.BoolValue(true),
	})
	if diags.HasError() {
		t.Fatalf("unexpected state diagnostics: %v", diags)
	}
	return state
}

func TestSecretResourceReadRemovesResourceWhenNotFound(t *testing.T) {
	ctx := context.Background()
	client := newFakeBitwardenClient()
	client.secrets.getErr = errFakeNotFound
	client.secrets.listResponse = &sdk.SecretIdentifiersResponse{}
	r := &secretResource{bitwardenClient: client, organizationId: fakeOrganizationID}
	state := newTestSecretState(t, r)

	resp := &fwresource.ReadResponse{State: state}
	r.Read(ctx, fwresource.ReadRequest{State: state}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	if !resp.State.Raw.IsNull() {
		t.Fatal("expected the secret to be removed from state")
	}
}

func TestSecretResourceReadKeepsStateWhenOrganizationUnreachable(t *testing.T) {
	ctx := context.Background()
	for name, tc := range map[string]struct {
		listResponse *sdk.SecretIdentifiersResponse
		listErr      error
	}{
		"listing forbidden": {listErr: errors.New("API error: Received error message from server: [404 Not Found] ")},
		"listing text 404":  {listErr: errors.New("API error: error in response: status code 404 Not Found: ")},
		"still listed":      {listResponse: &sdk.SecretIdentifiersResponse{Data: []sdk.SecretIdentifierResponse{{ID: fakeSecretID}}}},
	} {
		t.Run(name, func(t *testing.T) {
			client := newFakeBitwardenClient()
			client.secrets.getErr = errFakeNotFound
			client.secrets.listResponse = tc.listResponse
			client.secrets.listErr = tc.listErr
			r := &secretResource{bitwardenClient: client, organizationId: fakeOrganizationID}
			state := newTestSecretState(t, r)

			resp := &fwresource.ReadResponse{State: state}
			r.Read(ctx, fwresource.ReadRequest{State: state}, resp)
			if !resp.Diagnostics.HasError() {
				t.Fatal("expected an error diagnostic")
			}
			if resp.State.Raw.IsNull() {
				t.Fatal("expected the secret to stay in state")
			}
		})
	}
}

func TestSecretResourceReadReportsOtherErrors(t *testing.T) {
	ctx := context.Background()
	client := newFakeBitwardenClient()
	client.secrets.getErr = fmt.Errorf("API error: error in response: status code 401 Unauthorized: ")
	r := &secretResource{bitwardenClient: client, organizationId: fakeOrganizationID}
	state := newTestSecretState(t, r)

	resp := &fwresource.ReadResponse{State: state}
	r.Read(ctx, fwresource.ReadRequest{State: state}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected an error diagnostic")
	}
}

func TestSecretResourceReadHandlesSecretWithoutProject(t *testing.T) {
	ctx := context.Background()
	client := newFakeBitwardenClient()
	client.secrets.getResponse = &sdk.SecretResponse{
		ID:             fakeSecretID,
		Key:            "key",
		Value:          "value",
		OrganizationID: fakeOrganizationID,
		ProjectID:      nil,
	}
	r := &secretResource{bitwardenClient: client, organizationId: fakeOrganizationID}
	state := newTestSecretState(t, r)

	resp := &fwresource.ReadResponse{State: state}
	r.Read(ctx, fwresource.ReadRequest{State: state}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	var got secretResourceModel
	resp.State.Get(ctx, &got)
	if !got.ProjectID.IsNull() {
		t.Errorf("expected project_id to be null, got %q", got.ProjectID.ValueString())
	}
}

func TestSecretResourceDeleteIgnoresNotFound(t *testing.T) {
	ctx := context.Background()
	client := newFakeBitwardenClient()
	client.secrets.deleteErr = errFakeNotFound
	client.secrets.listResponse = &sdk.SecretIdentifiersResponse{}
	r := &secretResource{bitwardenClient: client, organizationId: fakeOrganizationID}
	state := newTestSecretState(t, r)

	resp := &fwresource.DeleteResponse{State: state}
	r.Delete(ctx, fwresource.DeleteRequest{State: state}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
}

func TestSecretResourceDeleteReportsNotFoundWhenNotConfirmedGone(t *testing.T) {
	ctx := context.Background()
	for name, tc := range map[string]struct {
		listResponse *sdk.SecretIdentifiersResponse
		listErr      error
	}{
		"listing fails": {listErr: errors.New("API error: error in response: status code 404 Not Found: ")},
		"still listed":  {listResponse: &sdk.SecretIdentifiersResponse{Data: []sdk.SecretIdentifierResponse{{ID: fakeSecretID}}}},
	} {
		t.Run(name, func(t *testing.T) {
			client := newFakeBitwardenClient()
			client.secrets.deleteErr = errFakeNotFound
			client.secrets.listResponse = tc.listResponse
			client.secrets.listErr = tc.listErr
			r := &secretResource{bitwardenClient: client, organizationId: fakeOrganizationID}
			state := newTestSecretState(t, r)

			resp := &fwresource.DeleteResponse{State: state}
			r.Delete(ctx, fwresource.DeleteRequest{State: state}, resp)
			if !resp.Diagnostics.HasError() {
				t.Fatal("expected an error diagnostic")
			}
		})
	}
}

type notFoundUpdateSecrets struct{ *fakeSecrets }

func (notFoundUpdateSecrets) Update(string, string, string, string, string, []string) (*sdk.SecretResponse, error) {
	return nil, errFakeNotFound
}

type updateNotFoundClient struct{ *fakeBitwardenClient }

func (c *updateNotFoundClient) Secrets() sdk.SecretsInterface {
	return notFoundUpdateSecrets{c.secrets}
}

func TestSecretResourceUpdateNotFoundReportsVerificationError(t *testing.T) {
	ctx := context.Background()
	client := newFakeBitwardenClient()
	client.secrets.listErr = errors.New("API error: error in response: status code 404 Not Found: ")
	r := &secretResource{bitwardenClient: &updateNotFoundClient{fakeBitwardenClient: client}, organizationId: fakeOrganizationID}
	state := newTestSecretState(t, r)

	resp := &fwresource.UpdateResponse{State: state}
	r.Update(ctx, fwresource.UpdateRequest{State: state, Plan: tfsdk.Plan{Schema: state.Schema, Raw: state.Raw}}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected an error diagnostic")
	}
	if !strings.Contains(resp.Diagnostics.Errors()[0].Detail(), "could not be listed") {
		t.Fatalf("expected the verification error, got %q", resp.Diagnostics.Errors()[0].Detail())
	}
}

func TestSecretResourceDeleteHandlesEmptyResponse(t *testing.T) {
	ctx := context.Background()
	client := newFakeBitwardenClient()
	client.secrets.deleteResponse = &sdk.SecretsDeleteResponse{}
	r := &secretResource{bitwardenClient: client, organizationId: fakeOrganizationID}
	state := newTestSecretState(t, r)

	resp := &fwresource.DeleteResponse{State: state}
	r.Delete(ctx, fwresource.DeleteRequest{State: state}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected an error diagnostic")
	}
}

func TestProjectIDHelpers(t *testing.T) {
	empty := ""
	id := fakeProjectID
	if !projectIDState(nil).IsNull() || !projectIDState(&empty).IsNull() {
		t.Error("expected a missing project id to map to null")
	}
	if projectIDState(&id).ValueString() != id {
		t.Error("expected the project id to be kept")
	}
	if projectIDsArgument("") != nil {
		t.Error("expected no project ids for an empty project id")
	}
	if got := projectIDsArgument(id); len(got) != 1 || got[0] != id {
		t.Errorf("unexpected project ids: %v", got)
	}
}

func TestSecretImportStateSetsGeneratorDefaults(t *testing.T) {
	ctx := context.Background()
	r := &secretResource{}
	schemaResp := &fwresource.SchemaResponse{}
	r.Schema(ctx, fwresource.SchemaRequest{}, schemaResp)
	state := tfsdk.State{Schema: schemaResp.Schema, Raw: tftypes.NewValue(schemaResp.Schema.Type().TerraformType(ctx), nil)}

	resp := &fwresource.ImportStateResponse{State: state}
	r.ImportState(ctx, fwresource.ImportStateRequest{ID: fakeSecretID}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	var got secretResourceModel
	if diags := resp.State.Get(ctx, &got); diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	if got.Length.ValueInt64() != 64 || got.MinLowercase.ValueInt64() != 1 || got.MinSpecial.ValueInt64() != 1 ||
		!got.Lowercase.ValueBool() || !got.Numbers.ValueBool() || !got.Uppercase.ValueBool() ||
		got.Special.ValueBool() || got.AvoidAmbiguous.ValueBool() {
		t.Fatalf("generator attributes are not at their defaults: %+v", got)
	}

	// With defaults in state, a plan with default config is not a new generator config,
	// so Update keeps the imported value.
	plan := secretResourceModel{
		AvoidAmbiguous: types.BoolValue(false), Length: types.Int64Value(64), Lowercase: types.BoolValue(true),
		MinLowercase: types.Int64Value(1), MinNumber: types.Int64Value(1), MinSpecial: types.Int64Value(1),
		MinUppercase: types.Int64Value(1), Numbers: types.BoolValue(true), Special: types.BoolValue(false),
		Uppercase: types.BoolValue(true),
	}
	if newGeneratorConfig(&plan, &got) {
		t.Fatal("expected no new generator config after import")
	}
}

func lengthValidatorConfig(t *testing.T, attrs map[string]tftypes.Value) tfsdk.Config {
	t.Helper()
	ctx := context.Background()
	schemaResp := &fwresource.SchemaResponse{}
	(&secretResource{}).Schema(ctx, fwresource.SchemaRequest{}, schemaResp)
	objType := schemaResp.Schema.Type().TerraformType(ctx).(tftypes.Object)
	values := map[string]tftypes.Value{}
	for name, typ := range objType.AttributeTypes {
		values[name] = tftypes.NewValue(typ, nil)
	}
	for name, v := range attrs {
		values[name] = v
	}
	return tfsdk.Config{Schema: schemaResp.Schema, Raw: tftypes.NewValue(objType, values)}
}

func TestLengthAtLeastMinimumsValidatorCountsDefaults(t *testing.T) {
	num := func(n int64) tftypes.Value { return tftypes.NewValue(tftypes.Number, n) }
	cases := []struct {
		name    string
		attrs   map[string]tftypes.Value
		length  int64
		wantErr bool
	}{
		{"defaults sum to 4, length 3", map[string]tftypes.Value{"length": num(3)}, 3, true},
		{"length equals default sum", map[string]tftypes.Value{"length": num(4)}, 4, false},
		{"2+2+2 plus default 1, length 7", map[string]tftypes.Value{"length": num(7), "min_lowercase": num(2), "min_uppercase": num(2), "min_number": num(2)}, 7, false},
		{"2+2+2 plus default 1, length 6", map[string]tftypes.Value{"length": num(6), "min_lowercase": num(2), "min_uppercase": num(2), "min_number": num(2)}, 6, true},
		{"unknown minimum is skipped", map[string]tftypes.Value{"length": num(3), "min_lowercase": tftypes.NewValue(tftypes.Number, tftypes.UnknownValue)}, 3, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := validator.Int64Request{
				Path:        path.Root("length"),
				Config:      lengthValidatorConfig(t, tc.attrs),
				ConfigValue: types.Int64Value(tc.length),
			}
			resp := &validator.Int64Response{}
			lengthAtLeastMinimumsValidator{}.ValidateInt64(context.Background(), req, resp)
			if resp.Diagnostics.HasError() != tc.wantErr {
				t.Fatalf("wantErr=%v, diagnostics: %v", tc.wantErr, resp.Diagnostics)
			}
		})
	}
}

func TestSecretNoteRegex(t *testing.T) {
	for _, v := range []string{"", "a", "two words", "multi\nline"} {
		if !secretNoteRegex.MatchString(v) {
			t.Errorf("expected %q to be a valid note", v)
		}
	}
	for _, v := range []string{" ", " a", "a ", "\tx", "x\n", "nbsp "} {
		if secretNoteRegex.MatchString(v) {
			t.Errorf("expected %q to be an invalid note", v)
		}
	}
}

func TestSecretResourceReadRejectsImportFromOtherOrganization(t *testing.T) {
	ctx := context.Background()
	for name, tc := range map[string]struct {
		secretOrg string
		wantErr   bool
	}{
		"different organization":  {secretOrg: "11111111-2222-3333-4444-555555555555", wantErr: true},
		"same organization":       {secretOrg: fakeOrganizationID},
		"upper-case organization": {secretOrg: strings.ToUpper(fakeOrganizationID)},
	} {
		t.Run(name, func(t *testing.T) {
			client := newFakeBitwardenClient()
			client.secrets.getResponse = &sdk.SecretResponse{
				ID:             fakeSecretID,
				Key:            "key",
				Value:          "value",
				OrganizationID: tc.secretOrg,
			}
			r := &secretResource{bitwardenClient: client, organizationId: fakeOrganizationID}
			state := newTestSecretState(t, r)
			var model secretResourceModel
			if diags := state.Get(ctx, &model); diags.HasError() {
				t.Fatalf("unexpected diagnostics: %v", diags)
			}
			model.OrganizationID = types.StringNull()
			if diags := state.Set(ctx, &model); diags.HasError() {
				t.Fatalf("unexpected diagnostics: %v", diags)
			}

			resp := &fwresource.ReadResponse{State: state}
			r.Read(ctx, fwresource.ReadRequest{State: state}, resp)
			if resp.Diagnostics.HasError() != tc.wantErr {
				t.Fatalf("wantErr=%v, diagnostics: %v", tc.wantErr, resp.Diagnostics)
			}
		})
	}
}

func TestSecretProjectIDRejectsEmptyString(t *testing.T) {
	ctx := context.Background()
	r := &secretResource{}
	schemaResp := &fwresource.SchemaResponse{}
	r.Schema(ctx, fwresource.SchemaRequest{}, schemaResp)
	attr, ok := schemaResp.Schema.Attributes["project_id"].(rschema.StringAttribute)
	if !ok {
		t.Fatal("project_id is not a string attribute")
	}
	for _, v := range attr.Validators {
		resp := &validator.StringResponse{}
		v.ValidateString(ctx, validator.StringRequest{ConfigValue: types.StringValue("")}, resp)
		if resp.Diagnostics.HasError() {
			return
		}
	}
	t.Fatal("expected an empty project_id to be rejected")
}
