package provider

import (
	"context"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

const (
	validProjectUUID    = "df636133-c709-4a5f-a3dc-da28790657b5"
	invalidProjectUUID1 = "df636133-c709-4a5f-a3dc-da28790xxxxx"
	invalidProjectUUID2 = "df636133-c709-4a5f-a3dc-da28790657b"
)

func TestAccProviderExpectErrorOnMissingApiUrlInProviderConfigString(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		PreCheck:                 preCheckUnsetAllEnvVars,
		Steps: []resource.TestStep{
			{
				Config: `provider "bitwarden-secrets" {
                            identity_url = "https://identity.example.com"
                            access_token = "mock_access_token"
                            organization_id = "` + validProjectUUID + `"
                        }

                        data "bitwarden-secrets_projects" "projects" {}`,
				ExpectError: regexp.MustCompile("Missing URI for Bitwarden Secrets Manager API endpoint"),
			},
		},
	})
}

func TestAccProviderExpectErrorOnMissingIdentityUrlInProviderConfigString(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		PreCheck:                 preCheckUnsetAllEnvVars,
		Steps: []resource.TestStep{
			{
				Config: `provider "bitwarden-secrets" {
                            api_url      = "https://api.example.com"
                            access_token = "mock_access_token"
                            organization_id = "` + validProjectUUID + `"
                        }

                        data "bitwarden-secrets_projects" "projects" {}`,
				ExpectError: regexp.MustCompile("Missing URI for Bitwarden Secrets Manager IDENTITY endpoint"),
			},
		},
	})
}

func TestAccProviderExpectErrorOnMissingApiAndIdentityUrlInProviderConfigString1(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		PreCheck:                 preCheckUnsetAllEnvVars,
		Steps: []resource.TestStep{
			{
				Config: `provider "bitwarden-secrets" {
                            access_token = "mock_access_token"
                            organization_id = "` + validProjectUUID + `"
                        }

                        data "bitwarden-secrets_projects" "projects" {}`,
				ExpectError: regexp.MustCompile("Missing URI for Bitwarden Secrets Manager API endpoint"),
			},
		},
	})
}

func TestAccProviderExpectErrorOnMissingApiAndIdentityUrlInProviderConfigString2(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		PreCheck:                 preCheckUnsetAllEnvVars,
		Steps: []resource.TestStep{
			{
				Config: `provider "bitwarden-secrets" {
                            access_token = "mock_access_token"
                            organization_id = "` + validProjectUUID + `"
                        }

                        data "bitwarden-secrets_projects" "projects" {}`,
				ExpectError: regexp.MustCompile("Missing URI for Bitwarden Secrets Manager IDENTITY endpoint"),
			},
		},
	})
}

func TestAccProviderExpectErrorOnMissingAccessTokenInProviderConfigString(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		PreCheck:                 preCheckUnsetAllEnvVars,
		Steps: []resource.TestStep{
			{
				Config: `provider "bitwarden-secrets" {
                            api_url      = "https://api.example.com"
                            identity_url = "https://identity.example.com"
                            organization_id = "` + validProjectUUID + `"
                        }

                        data "bitwarden-secrets_projects" "projects" {}`,
				ExpectError: regexp.MustCompile("Missing Bitwarden Secrets Manager Access Token"),
			},
		},
	})
}

func TestAccProviderExpectErrorOnMissingOrganizationIdInProviderConfigString(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		PreCheck:                 preCheckUnsetAllEnvVars,
		Steps: []resource.TestStep{
			{
				Config: `provider "bitwarden-secrets" {
                            api_url      = "https://api.example.com"
                            identity_url = "https://identity.example.com"
                            access_token = "mock_access_token"
                        }

                        data "bitwarden-secrets_projects" "projects" {}`,
				ExpectError: regexp.MustCompile("Missing Bitwarden Secrets Manager Organization ID"),
			},
		},
	})
}

func TestAccProviderExpectErrorOnOrganizationIdNotAValidUUID(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		PreCheck:                 preCheckUnsetAllEnvVars,
		Steps: []resource.TestStep{
			{
				Config: `provider "bitwarden-secrets" {
                            api_url         = "https://api.example.com"
                            identity_url    = "https://identity.example.com"
                            access_token    = "mock_access_token"
                            organization_id = "` + invalidProjectUUID1 + `"
                        }

                        data "bitwarden-secrets_projects" "projects" {}`,
				ExpectError: regexp.MustCompile("string attribute not a valid UUID"),
			},
			{
				Config: `provider "bitwarden-secrets" {
                            api_url         = "https://api.example.com"
                            identity_url    = "https://identity.example.com"
                            access_token    = "mock_access_token"
                            organization_id = "` + invalidProjectUUID2 + `"
                        }

                        data "bitwarden-secrets_projects" "projects" {}`,
				ExpectError: regexp.MustCompile("string attribute not a valid UUID"),
			},
		},
	})
}

func TestAccProviderExpectErrorOnMissingApiUrlInEnvVars(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		PreCheck: func() {
			preCheckUnsetAllEnvVars()

			err := os.Setenv("BW_IDENTITY_API_URL", "https://identity.example.com")
			if err != nil {
				t.Fatal("Setting BW_IDENTITY_API_URL in acceptance tests failed")
			}
			err = os.Setenv("BW_ACCESS_TOKEN", "mock_access_token")
			if err != nil {
				t.Fatal("Setting BW_ACCESS_TOKEN in acceptance tests failed")
			}
			err = os.Setenv("BW_ORGANIZATION_ID", validProjectUUID)
			if err != nil {
				t.Fatal("Setting BW_ORGANIZATION_ID in acceptance tests failed")
			}
		},
		Steps: []resource.TestStep{
			{
				Config:      `data "bitwarden-secrets_projects" "projects" {}`,
				ExpectError: regexp.MustCompile("Missing URI for Bitwarden Secrets Manager API endpoint"),
			},
		},
		CheckDestroy: checkDestroyUnsetAllEnvVars,
	})
}

func TestAccProviderExpectErrorOnMissingIdentityUrlInEnvVars(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		PreCheck: func() {
			preCheckUnsetAllEnvVars()

			err := os.Setenv("BW_API_URL", "https://api.example.com")
			if err != nil {
				t.Fatal("Setting BW_API_URL in acceptance tests failed")
			}
			err = os.Setenv("BW_ACCESS_TOKEN", "mock_access_token")
			if err != nil {
				t.Fatal("Setting BW_ACCESS_TOKEN in acceptance tests failed")
			}
			err = os.Setenv("BW_ORGANIZATION_ID", validProjectUUID)
			if err != nil {
				t.Fatal("Setting BW_ORGANIZATION_ID in acceptance tests failed")
			}
		},
		Steps: []resource.TestStep{
			{
				Config:      `data "bitwarden-secrets_projects" "projects" {}`,
				ExpectError: regexp.MustCompile("Missing URI for Bitwarden Secrets Manager IDENTITY endpoint"),
			},
		},
		CheckDestroy: checkDestroyUnsetAllEnvVars,
	})
}

func TestAccProviderExpectErrorOnMissingApiAndIdentityUrlInEnvVars(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		PreCheck: func() {
			preCheckUnsetAllEnvVars()

			err := os.Setenv("BW_ACCESS_TOKEN", "mock_access_token")
			if err != nil {
				t.Fatal("Setting BW_ACCESS_TOKEN in acceptance tests failed")
			}
			err = os.Setenv("BW_ORGANIZATION_ID", validProjectUUID)
			if err != nil {
				t.Fatal("Setting BW_ORGANIZATION_ID in acceptance tests failed")
			}
		},
		Steps: []resource.TestStep{
			{
				Config:      `data "bitwarden-secrets_projects" "projects" {}`,
				ExpectError: regexp.MustCompile("Missing URI for Bitwarden Secrets Manager API endpoint"),
			},
		},
		CheckDestroy: checkDestroyUnsetAllEnvVars,
	})
}

func TestAccProviderExpectErrorOnMissingAccessTokenInEnvVars(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		PreCheck: func() {
			preCheckUnsetAllEnvVars()

			err := os.Setenv("BW_API_URL", "https://api.example.com")
			if err != nil {
				t.Fatal("Setting BW_API_URL in acceptance tests failed")
			}
			err = os.Setenv("BW_IDENTITY_API_URL", "https://identity.example.com")
			if err != nil {
				t.Fatal("Setting BW_IDENTITY_API_URL in acceptance tests failed")
			}
			err = os.Setenv("BW_ORGANIZATION_ID", validProjectUUID)
			if err != nil {
				t.Fatal("Setting BW_ORGANIZATION_ID in acceptance tests failed")
			}
		},
		Steps: []resource.TestStep{
			{
				Config:      `data "bitwarden-secrets_projects" "projects" {}`,
				ExpectError: regexp.MustCompile("Missing Bitwarden Secrets Manager Access Token"),
			},
		},
		CheckDestroy: checkDestroyUnsetAllEnvVars,
	})
}

func TestAccProviderExpectErrorOnMissingOrganizationIdInEnvVars(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		PreCheck: func() {
			preCheckUnsetAllEnvVars()

			err := os.Setenv("BW_API_URL", "https://api.example.com")
			if err != nil {
				t.Fatal("Setting BW_API_URL in acceptance tests failed")
			}
			err = os.Setenv("BW_IDENTITY_API_URL", "https://identity.example.com")
			if err != nil {
				t.Fatal("Setting BW_IDENTITY_API_URL in acceptance tests failed")
			}
			err = os.Setenv("BW_ACCESS_TOKEN", "mock_access_token")
			if err != nil {
				t.Fatal("Setting BW_ACCESS_TOKEN in acceptance tests failed")
			}
		},
		Steps: []resource.TestStep{
			{
				Config:      `data "bitwarden-secrets_projects" "projects" {}`,
				ExpectError: regexp.MustCompile("Missing Bitwarden Secrets Manager Organization ID"),
			},
		},
		CheckDestroy: checkDestroyUnsetAllEnvVars,
	})
}

func TestAccProviderConfigurationValid(t *testing.T) {
	testAccPreCheck(t)
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		PreCheck:                 preCheckUnsetAllEnvVars,
		Steps: []resource.TestStep{
			{
				Config: buildProviderConfigFromEnvFile(t) + `
                        data "bitwarden-secrets_projects" "projects" {}`,
			},
		},
	})
}

const testMemberOrganizationID = "a3b8c9d0-1111-4a5f-a3dc-da28790657b5"

func envFrom(vars map[string]string) func(string) string {
	return func(key string) string { return vars[key] }
}

func TestResolveProviderConfig(t *testing.T) {
	base := map[string]string{
		envAPIURL:         "http://localhost:4000",
		envIdentityURL:    "http://localhost:33656",
		envOrganizationID: validProjectUUID,
	}
	withEnv := func(extra map[string]string) map[string]string {
		vars := map[string]string{}
		for k, v := range base {
			vars[k] = v
		}
		for k, v := range extra {
			vars[k] = v
		}
		return vars
	}
	nullModel := func() BitwardenSecretsManagerProviderModel {
		return BitwardenSecretsManagerProviderModel{
			ApiUrl:         types.StringNull(),
			IdentityUrl:    types.StringNull(),
			AccessToken:    types.StringNull(),
			OrganizationId: types.StringNull(),
			StateFile:      types.StringNull(),
		}
	}
	nullMember := func() *memberSignInModel {
		return &memberSignInModel{
			ClientID:        types.StringNull(),
			ClientSecret:    types.StringNull(),
			MasterPassword:  types.StringNull(),
			UseKeyConnector: types.BoolNull(),
			KeyConnectorURL: types.StringNull(),
		}
	}
	memberEnv := map[string]string{envClientID: "user.abc", envClientSecret: "secret", envMasterPassword: "pw"}

	tests := []struct {
		name       string
		model      func() BitwardenSecretsManagerProviderModel
		env        map[string]string
		wantErr    string
		wantWarn   string
		wantMember bool
		check      func(t *testing.T, cfg authConfig)
	}{
		{
			name: "config access token uses default state file",
			model: func() BitwardenSecretsManagerProviderModel {
				m := nullModel()
				m.AccessToken = types.StringValue("token")
				return m
			},
			env: withEnv(nil),
			check: func(t *testing.T, cfg authConfig) {
				if cfg.AccessToken != "token" || cfg.StateFile != defaultStateFile {
					t.Errorf("got token %q state file %q", cfg.AccessToken, cfg.StateFile)
				}
			},
		},
		{
			name:  "env access token and state file",
			model: nullModel,
			env:   withEnv(map[string]string{envAccessToken: "env-token", envStateFile: "/tmp/state"}),
			check: func(t *testing.T, cfg authConfig) {
				if cfg.AccessToken != "env-token" || cfg.StateFile != "/tmp/state" {
					t.Errorf("got token %q state file %q", cfg.AccessToken, cfg.StateFile)
				}
			},
		},
		{
			name: "config state file wins over env",
			model: func() BitwardenSecretsManagerProviderModel {
				m := nullModel()
				m.StateFile = types.StringValue("config-state")
				return m
			},
			env: withEnv(map[string]string{envAccessToken: "env-token", envStateFile: "env-state"}),
			check: func(t *testing.T, cfg authConfig) {
				if cfg.StateFile != "config-state" {
					t.Errorf("got state file %q", cfg.StateFile)
				}
			},
		},
		{
			name: "config access token wins over member env",
			model: func() BitwardenSecretsManagerProviderModel {
				m := nullModel()
				m.AccessToken = types.StringValue("token")
				return m
			},
			env: withEnv(memberEnv),
		},
		{
			name: "config access token and member block conflict",
			model: func() BitwardenSecretsManagerProviderModel {
				m := nullModel()
				m.AccessToken = types.StringValue("token")
				m.MemberSignIn = nullMember()
				return m
			},
			env:     withEnv(memberEnv),
			wantErr: "Conflicting Bitwarden Secrets Manager authentication",
		},
		{
			name:    "env access token and client id conflict",
			model:   nullModel,
			env:     withEnv(map[string]string{envAccessToken: "token", envClientID: "user.abc"}),
			wantErr: "Conflicting Bitwarden Secrets Manager authentication",
		},
		{
			name:    "no authentication",
			model:   nullModel,
			env:     withEnv(nil),
			wantErr: "Missing Bitwarden Secrets Manager Access Token or member sign-in",
		},
		{
			name: "member block without client id",
			model: func() BitwardenSecretsManagerProviderModel {
				m := nullModel()
				m.MemberSignIn = nullMember()
				return m
			},
			env:     withEnv(nil),
			wantErr: "Missing member client_id",
		},
		{
			name: "empty config access token",
			model: func() BitwardenSecretsManagerProviderModel {
				m := nullModel()
				m.AccessToken = types.StringValue("")
				return m
			},
			env:     withEnv(nil),
			wantErr: "Missing Bitwarden Secrets Manager Access Token",
		},
		{
			name:       "member from env with master password",
			model:      nullModel,
			env:        withEnv(memberEnv),
			wantMember: true,
			check: func(t *testing.T, cfg authConfig) {
				m := cfg.Member
				if m.ClientID != "user.abc" || m.ClientSecret != "secret" || m.MasterPassword == nil || *m.MasterPassword != "pw" {
					t.Errorf("unexpected member config %+v", m)
				}
				if cfg.StateFile != "" || cfg.AccessToken != "" {
					t.Errorf("member mode must not use a state file or token, got %q %q", cfg.StateFile, cfg.AccessToken)
				}
			},
		},
		{
			name: "member block fields win over env",
			model: func() BitwardenSecretsManagerProviderModel {
				m := nullModel()
				m.MemberSignIn = nullMember()
				m.MemberSignIn.ClientID = types.StringValue("user.config")
				m.MemberSignIn.KeyConnectorURL = types.StringValue("https://kc.example.com")
				return m
			},
			env:        withEnv(map[string]string{envClientID: "user.env", envClientSecret: "secret", envAccessToken: "ignored"}),
			wantMember: true,
			check: func(t *testing.T, cfg authConfig) {
				if cfg.Member.ClientID != "user.config" || cfg.Member.KeyConnectorURL != "https://kc.example.com" || cfg.Member.MasterPassword != nil {
					t.Errorf("unexpected member config %+v", cfg.Member)
				}
			},
		},
		{
			name:       "member key connector from env",
			model:      nullModel,
			env:        withEnv(map[string]string{envClientID: "user.abc", envClientSecret: "secret", envKeyConnectorURL: "https://kc.example.com"}),
			wantMember: true,
			check: func(t *testing.T, cfg authConfig) {
				if cfg.Member.KeyConnectorURL != "https://kc.example.com" {
					t.Errorf("unexpected key connector URL %q", cfg.Member.KeyConnectorURL)
				}
			},
		},
		{
			name:       "member use key connector from env",
			model:      nullModel,
			env:        withEnv(map[string]string{envClientID: "user.abc", envClientSecret: "secret", envUseKeyConnector: "true"}),
			wantMember: true,
			check: func(t *testing.T, cfg authConfig) {
				if !cfg.Member.UseKeyConnector || cfg.Member.KeyConnectorURL != "" {
					t.Errorf("unexpected member config %+v", cfg.Member)
				}
			},
		},
		{
			name: "member use key connector from block with expected URL",
			model: func() BitwardenSecretsManagerProviderModel {
				m := nullModel()
				m.MemberSignIn = nullMember()
				m.MemberSignIn.ClientID = types.StringValue("user.config")
				m.MemberSignIn.ClientSecret = types.StringValue("secret")
				m.MemberSignIn.UseKeyConnector = types.BoolValue(true)
				m.MemberSignIn.KeyConnectorURL = types.StringValue("https://kc.example.com")
				return m
			},
			env:        withEnv(nil),
			wantMember: true,
			check: func(t *testing.T, cfg authConfig) {
				if !cfg.Member.UseKeyConnector || cfg.Member.KeyConnectorURL != "https://kc.example.com" {
					t.Errorf("unexpected member config %+v", cfg.Member)
				}
			},
		},
		{
			name:    "member invalid use key connector env",
			model:   nullModel,
			env:     withEnv(map[string]string{envClientID: "user.abc", envClientSecret: "secret", envUseKeyConnector: "maybe"}),
			wantErr: "Invalid BW_USE_KEY_CONNECTOR value",
		},
		{
			name:    "member without unlock option",
			model:   nullModel,
			env:     withEnv(map[string]string{envClientID: "user.abc", envClientSecret: "secret"}),
			wantErr: "Missing member unlock option",
		},
		{
			name:    "member with two unlock options",
			model:   nullModel,
			env:     withEnv(map[string]string{envClientID: "user.abc", envClientSecret: "secret", envMasterPassword: "pw", envKeyConnectorURL: "https://kc.example.com"}),
			wantErr: "Conflicting member unlock options",
		},
		{
			name:    "member client id must be a personal API key",
			model:   nullModel,
			env:     withEnv(map[string]string{envClientID: "organization.abc", envClientSecret: "secret", envMasterPassword: "pw"}),
			wantErr: "Invalid member client_id",
		},
		{
			name: "member block without client secret",
			model: func() BitwardenSecretsManagerProviderModel {
				m := nullModel()
				m.MemberSignIn = nullMember()
				m.MemberSignIn.ClientID = types.StringValue("user.abc")
				m.MemberSignIn.MasterPassword = types.StringValue("pw")
				return m
			},
			env:     withEnv(nil),
			wantErr: "Missing member client_secret",
		},
		{
			name: "member ignores state file with warning",
			model: func() BitwardenSecretsManagerProviderModel {
				m := nullModel()
				m.StateFile = types.StringValue("state")
				return m
			},
			env:        withEnv(memberEnv),
			wantMember: true,
			wantWarn:   "state_file is ignored for member sign-in",
		},
		{
			name:    "missing urls and organization",
			model:   nullModel,
			env:     map[string]string{envAccessToken: "token"},
			wantErr: "Missing URI for Bitwarden Secrets Manager API endpoint",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, orgID, diags := resolveProviderConfig(tt.model(), envFrom(tt.env))

			if tt.wantErr != "" {
				if !diags.HasError() || !diagsContain(diags.Errors(), tt.wantErr) {
					t.Fatalf("expected error %q, got %v", tt.wantErr, diags)
				}
				return
			}
			if diags.HasError() {
				t.Fatalf("unexpected errors: %v", diags)
			}
			if tt.wantWarn != "" && !diagsContain(diags.Warnings(), tt.wantWarn) {
				t.Errorf("expected warning %q, got %v", tt.wantWarn, diags)
			}
			if (cfg.Member != nil) != tt.wantMember {
				t.Fatalf("member mode = %v, want %v", cfg.Member != nil, tt.wantMember)
			}
			if orgID != validProjectUUID {
				t.Errorf("organization ID = %q", orgID)
			}
			if tt.check != nil {
				tt.check(t, cfg)
			}
		})
	}
}

func diagsContain(diags diag.Diagnostics, summary string) bool {
	for _, d := range diags {
		if strings.Contains(d.Summary(), summary) {
			return true
		}
	}
	return false
}

func configureWithMock(t *testing.T, attrs map[string]tftypes.Value, memberOrganizationIDs ...string) (*mockClient, *provider.ConfigureResponse) {
	t.Helper()
	ctx := context.Background()
	p := New("test")()

	var schemaResp provider.SchemaResponse
	p.Schema(ctx, provider.SchemaRequest{}, &schemaResp)
	objType := schemaResp.Schema.Type().TerraformType(ctx).(tftypes.Object)

	values := map[string]tftypes.Value{}
	for name, typ := range objType.AttributeTypes {
		values[name] = tftypes.NewValue(typ, nil)
	}
	for name, v := range attrs {
		values[name] = v
	}

	client := &mockClient{}
	useMockClient(t, client, memberOrganizationIDs...)

	resp := &provider.ConfigureResponse{}
	p.Configure(ctx, provider.ConfigureRequest{
		Config: tfsdk.Config{Schema: schemaResp.Schema, Raw: tftypes.NewValue(objType, values)},
	}, resp)
	return client, resp
}

func TestConfigureUnknownValue(t *testing.T) {
	for _, key := range []string{envAccessToken, envClientID, envClientSecret, envMasterPassword, envUseKeyConnector, envKeyConnectorURL,
		envStateFile} {
		t.Setenv(key, "")
	}

	_, resp := configureWithMock(t, map[string]tftypes.Value{
		"api_url":      tftypes.NewValue(tftypes.String, "http://localhost:4000"),
		"identity_url": tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
		"access_token": tftypes.NewValue(tftypes.String, "token"),
	})
	if !diagsContain(resp.Diagnostics.Errors(), "Unknown Bitwarden Secrets Manager provider configuration value") {
		t.Fatalf("expected unknown value error, got %v", resp.Diagnostics)
	}
}

func TestConfigureMemberSignIn(t *testing.T) {
	for _, key := range []string{envAccessToken, envClientID, envClientSecret, envMasterPassword, envUseKeyConnector, envKeyConnectorURL,
		envStateFile} {
		t.Setenv(key, "")
	}

	memberType := tftypes.Object{AttributeTypes: map[string]tftypes.Type{
		"client_id": tftypes.String, "client_secret": tftypes.String, "master_password": tftypes.String,
		"use_key_connector": tftypes.Bool, "key_connector_url": tftypes.String,
	}}
	member := tftypes.NewValue(memberType, map[string]tftypes.Value{
		"client_id":         tftypes.NewValue(tftypes.String, "user.abc"),
		"client_secret":     tftypes.NewValue(tftypes.String, "secret"),
		"master_password":   tftypes.NewValue(tftypes.String, "pw"),
		"use_key_connector": tftypes.NewValue(tftypes.Bool, nil),
		"key_connector_url": tftypes.NewValue(tftypes.String, nil),
	})
	attrs := map[string]tftypes.Value{
		"api_url":         tftypes.NewValue(tftypes.String, "http://localhost:4000"),
		"identity_url":    tftypes.NewValue(tftypes.String, "http://localhost:33656"),
		"organization_id": tftypes.NewValue(tftypes.String, testMemberOrganizationID),
		"member_sign_in":  member,
	}

	t.Run("organization the member belongs to", func(t *testing.T) {
		client, resp := configureWithMock(t, attrs, strings.ToUpper(testMemberOrganizationID))
		if resp.Diagnostics.HasError() {
			t.Fatalf("unexpected errors: %v", resp.Diagnostics)
		}
		for _, data := range []any{resp.ResourceData, resp.DataSourceData, resp.EphemeralResourceData} {
			got, ok := data.(BitwardenSecretsManagerProviderDataStruct)
			if !ok || got.bitwardenClient != client || got.organizationId != testMemberOrganizationID {
				t.Errorf("unexpected provider data %#v", data)
			}
		}
	})

	t.Run("organization the member does not belong to", func(t *testing.T) {
		_, resp := configureWithMock(t, attrs, validProjectUUID)
		if !diagsContain(resp.Diagnostics.Errors(), "Organization not available to the signed-in member") {
			t.Fatalf("expected organization error, got %v", resp.Diagnostics)
		}
	})
}
