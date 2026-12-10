package provider

import (
	"context"
	"github.com/bitwarden/sdk-go/v2"
	fwdatasource "github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"regexp"
	"testing"
)

const (
	invalidSecretUUID1 = "df636133-c709-4a5f-a3dc-da28790xxxxx"
	invalidSecretUUID2 = "df636133-c709-4a5f-a3dc-da28790657b"
)

func TestAccDatasourceSecretExpectErrorOnMissingSecretId(t *testing.T) {
	testAccPreCheck(t)
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: buildProviderConfigFromEnvFile(t) + `
                       data "bitwarden-secrets_secret" "test" {}`,
				ExpectError: regexp.MustCompile("The argument \"id\" is required, but no definition was found"),
			},
		},
	})
}

func TestAccDatasourceSecretExpectErrorOnInvalidSecretId(t *testing.T) {
	testAccPreCheck(t)
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: buildProviderConfigFromEnvFile(t) + `
                        data "bitwarden-secrets_secret" "test" {
                            id = "` + invalidSecretUUID1 + `"
                        }`,
				ExpectError: regexp.MustCompile("string attribute not a valid UUID"),
			},
			{
				Config: buildProviderConfigFromEnvFile(t) + `
                        data "bitwarden-secrets_secret" "test" {
                            id = "` + invalidSecretUUID2 + `"
                        }`,
				ExpectError: regexp.MustCompile("string attribute not a valid UUID"),
			},
		},
	})
}

func TestAccDatasourceSecretVerifySecretData(t *testing.T) {
	testAccPreCheck(t)
	var secretId, projectId string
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
	projectId = project.ID

	secret, preCheckError := bitwardenClient.Secrets().Create(
		secretKey,
		secretValue,
		secretNote,
		organizationId,
		[]string{projectId},
	)
	if preCheckError != nil {
		t.Fatal("Error creating test secret for provider validation.")
	}
	secretId = secret.ID

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: buildProviderConfigFromEnvFile(t) + `
                            data "bitwarden-secrets_secret" "secret" {
                                id ="` + secretId + `"
                            }`,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("data.bitwarden-secrets_secret.secret", "id", secretId),
					resource.TestCheckResourceAttr("data.bitwarden-secrets_secret.secret", "value", secretValue),
					resource.TestCheckResourceAttr("data.bitwarden-secrets_secret.secret", "note", secretNote),
					resource.TestCheckResourceAttr("data.bitwarden-secrets_secret.secret", "organization_id", organizationId),
					resource.TestCheckResourceAttr("data.bitwarden-secrets_secret.secret", "project_id", projectId),
				),
			},
		},
		CheckDestroy: func(state *terraform.State) error {
			_, cleanUpErr := bitwardenClient.Secrets().Delete([]string{secretId})
			if cleanUpErr != nil {
				t.Fatalf("Error cleaning up test secret: %s", cleanUpErr)
			}
			_, cleanUpErr = bitwardenClient.Projects().Delete([]string{projectId})
			if cleanUpErr != nil {
				t.Fatalf("Error cleaning up test project: %s", cleanUpErr)
			}
			return nil
		},
	})
}

func TestSecretDataSourceReadHandlesSecretWithoutProject(t *testing.T) {
	ctx := context.Background()
	client := newFakeBitwardenClient()
	client.secrets.getResponse = &sdk.SecretResponse{
		ID:             fakeSecretID,
		Key:            "key",
		Value:          "value",
		OrganizationID: fakeOrganizationID,
		ProjectID:      nil,
	}
	d := &secretDataSource{bitwardenClient: client, organizationId: fakeOrganizationID}

	schemaResp := &fwdatasource.SchemaResponse{}
	d.Schema(ctx, fwdatasource.SchemaRequest{}, schemaResp)
	objType := schemaResp.Schema.Type().TerraformType(ctx).(tftypes.Object)
	values := map[string]tftypes.Value{}
	for name, typ := range objType.AttributeTypes {
		values[name] = tftypes.NewValue(typ, nil)
	}
	values["id"] = tftypes.NewValue(tftypes.String, fakeSecretID)
	raw := tftypes.NewValue(objType, values)

	resp := &fwdatasource.ReadResponse{State: tfsdk.State{Schema: schemaResp.Schema, Raw: raw}}
	d.Read(ctx, fwdatasource.ReadRequest{Config: tfsdk.Config{Schema: schemaResp.Schema, Raw: raw}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	var got secretDataSourceModel
	if diags := resp.State.Get(ctx, &got); diags.HasError() {
		t.Fatalf("unexpected diagnostics: %v", diags)
	}
	if !got.ProjectID.IsNull() {
		t.Errorf("expected project_id to be null, got %q", got.ProjectID.ValueString())
	}
	if got.Key.ValueString() != "key" {
		t.Errorf("unexpected key %q", got.Key.ValueString())
	}
}
