package provider

import (
	"context"
	"os"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/ephemeral"
	"github.com/hashicorp/terraform-plugin-framework/function"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var (
	// Ensure BitwardenSecretsManagerProvider satisfies various provider interfaces.
	_ provider.Provider                       = &BitwardenSecretsManagerProvider{}
	_ provider.ProviderWithFunctions          = &BitwardenSecretsManagerProvider{}
	_ provider.ProviderWithEphemeralResources = &BitwardenSecretsManagerProvider{}
)

// BitwardenSecretsManagerProvider defines the provider implementation.
type BitwardenSecretsManagerProvider struct {
	// version is set to the provider version on release, "dev" when the
	// provider is built and ran locally, and "test" when running acceptance
	// testing.
	version string
}

// BitwardenSecretsManagerProviderModel describes the provider data model.
type BitwardenSecretsManagerProviderModel struct {
	ApiUrl         types.String       `tfsdk:"api_url"`
	IdentityUrl    types.String       `tfsdk:"identity_url"`
	AccessToken    types.String       `tfsdk:"access_token"`
	OrganizationId types.String       `tfsdk:"organization_id"`
	StateFile      types.String       `tfsdk:"state_file"`
	MemberSignIn   *memberSignInModel `tfsdk:"member_sign_in"`
}

func (p *BitwardenSecretsManagerProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "bitwarden-secrets"
	resp.Version = p.version
}

type BitwardenSecretsManagerProviderDataStruct struct {
	bitwardenClient smClient
	organizationId  string
}

type memberClientIDValidator struct{}

func (memberClientIDValidator) Description(context.Context) string {
	return "must be the client ID of a personal API key (user.<id>)"
}

func (v memberClientIDValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (memberClientIDValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	id := req.ConfigValue.ValueString()
	if strings.HasPrefix(id, memberClientIDPrefix) {
		return
	}
	resp.Diagnostics.AddAttributeError(req.Path, "Invalid member client_id", invalidClientIDDetail(id))
}

func (p *BitwardenSecretsManagerProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "This Terraform provider interacts with Bitwarden Secrets Manager to manage Secrets and Projects.",
		MarkdownDescription: "This Terraform provider interacts with [**Bitwarden Secrets Manager**](https://bitwarden.com/products/secrets-manager/) " +
			"to manage `Secrets` and `Projects`.",
		Attributes: map[string]schema.Attribute{
			"api_url": schema.StringAttribute{
				Description: "URI for the Bitwarden Secrets Manager API endpoint. " +
					"This configuration value is optional because it can also be provided via BW_API_URL environment variable. " +
					"However, it **must be provided** in one of these two ways. Must be an https:// URL.",
				MarkdownDescription: "URI for the **Bitwarden Secrets Manager** `API` endpoint. " +
					"This configuration value is _**optional**_ because it can also be provided via `BW_API_URL` environment variable.  " +
					"However, it **must be provided** in one of these two ways. Must be an `https://` URL.",
				Optional: true,
			},
			"identity_url": schema.StringAttribute{
				Description: "URI for the Bitwarden Secrets Manager IDENTITY endpoint. " +
					"This configuration value is optional because it can also be provided via BW_IDENTITY_API_URL environment variable. " +
					"However, it **must be provided** in one of these two ways. Must be an https:// URL.",
				MarkdownDescription: "URI for the **Bitwarden Secrets Manager** `IDENTITY` endpoint. " +
					"This configuration value is _**optional**_ because it can also be provided via `BW_IDENTITY_API_URL` environment variable. " +
					"However, it **must be provided** in one of these two ways. Must be an `https://` URL.",
				Optional: true,
			},
			"access_token": schema.StringAttribute{
				Description: "Access token of the machine account to sign in with. Can also be set with the BW_ACCESS_TOKEN environment variable. " +
					"Set either this or a member_sign_in block, not both.",
				MarkdownDescription: "Access token of the machine account to sign in with. Can also be set with the `BW_ACCESS_TOKEN` environment variable. " +
					"Set either this or a `member_sign_in` block, not both.",
				Optional:  true,
				Sensitive: true,
			},
			"state_file": schema.StringAttribute{
				Description: "Path of the file that caches the access token session. Can also be set with the BW_STATE_FILE environment variable. " +
					"Defaults to .bw-provider-state. Only used with access_token.",
				MarkdownDescription: "Path of the file that caches the access token session. Can also be set with the `BW_STATE_FILE` environment variable. " +
					"Defaults to `.bw-provider-state`. Only used with `access_token`.",
				Optional: true,
			},
			"organization_id": schema.StringAttribute{
				Description: "The ID of your Organization in Bitwarden Secrets Manager. " +
					"This configuration value is optional because it can also be provided via BW_ORGANIZATION_ID environment variable. " +
					"However, it **must be provided** in one of these two ways.",
				MarkdownDescription: "The `ID` of your Organization in Bitwarden Secrets Manager endpoints. " +
					"This configuration value is _**optional**_ because it can also be provided via `BW_ORGANIZATION_ID` environment variable. " +
					"However, it **must be provided** in one of these two ways.",
				Optional:  true,
				Sensitive: true,
				Validators: []validator.String{
					stringUUIDValidate(),
				},
			},
		},
		Blocks: map[string]schema.Block{
			"member_sign_in": schema.SingleNestedBlock{
				Description: "Sign in as an organization member with a personal API key instead of a machine account access token. " +
					"Each attribute can also be set with an environment variable. Set exactly one unlock option.",
				MarkdownDescription: "Sign in as an organization member with a personal API key instead of a machine account access token. " +
					"Each attribute can also be set with an environment variable. Set exactly one unlock option: " +
					"`master_password` or `use_key_connector`.",
				Attributes: map[string]schema.Attribute{
					"client_id": schema.StringAttribute{
						MarkdownDescription: "Client ID of the personal API key, `user.<id>`. Environment variable: `BW_CLIENT_ID`.",
						Optional:            true,
						Validators: []validator.String{
							memberClientIDValidator{},
						},
					},
					"client_secret": schema.StringAttribute{
						MarkdownDescription: "Client secret of the personal API key. Environment variable: `BW_CLIENT_SECRET`.",
						Optional:            true,
						Sensitive:           true,
					},
					"master_password": schema.StringAttribute{
						MarkdownDescription: "Master password that unlocks the member's vault. Environment variable: `BW_MASTER_PASSWORD`.",
						Optional:            true,
						Sensitive:           true,
					},
					"use_key_connector": schema.BoolAttribute{
						MarkdownDescription: "Unlock with the Key Connector of the member's organization, at the URL the server returns at sign-in. Environment variable: `BW_USE_KEY_CONNECTOR`.",
						Optional:            true,
					},
					"key_connector_url": schema.StringAttribute{
						MarkdownDescription: "Expected Key Connector URL. Sign-in fails if it differs from the URL the server returns, so the access token is never sent to another host. " +
							"Servers that don't return the URL for API key sign-ins need it, and setting it also selects Key Connector unlock. Environment variable: `BW_KEY_CONNECTOR_URL`.",
						Optional: true,
					},
				},
			},
		},
	}
}

func (p *BitwardenSecretsManagerProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	tflog.Info(ctx, "Configuring Bitwarden Secrets Manager")

	var config BitwardenSecretsManagerProviderModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	for _, p := range unknownConfigAttributes(config) {
		resp.Diagnostics.AddAttributeError(
			p,
			"Unknown Bitwarden Secrets Manager provider configuration value",
			"The provider cannot create the Bitwarden Secrets Manager client because the value of "+p.String()+" is unknown. "+
				"Either target apply the source of the value first, set the value statically in the configuration, or use the matching environment variable.",
		)
	}
	if resp.Diagnostics.HasError() {
		return
	}

	cfg, organizationId, diags := resolveProviderConfig(config, os.Getenv)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	mode := "access_token"
	if cfg.Member != nil {
		mode = "member_sign_in"
	}
	ctx = tflog.MaskAllFieldValuesStrings(ctx, cfg.secrets()...)
	ctx = tflog.MaskMessageStrings(ctx, cfg.secrets()...)
	ctx = tflog.SetField(ctx, "bitwarden_secrets_manager_api_url", redactURL(cfg.APIURL))
	ctx = tflog.SetField(ctx, "bitwarden_secrets_manager_identity_url", redactURL(cfg.IdentityURL))
	ctx = tflog.SetField(ctx, "bitwarden_secrets_manager_organization_id", organizationId)
	ctx = tflog.SetField(ctx, "bitwarden_secrets_manager_auth_mode", mode)
	ctx = tflog.MaskFieldValuesWithFieldKeys(ctx, "bitwarden_secrets_manager_organization_id")

	tflog.Debug(ctx, "Creating and authenticating Bitwarden Secrets Manager Client")

	bitwardenClient, memberOrganizationIds, err := authenticate(ctx, cfg)
	if err != nil {
		detail := "Bitwarden Secrets Manager Client Error: " + err.Error()
		if hint := signInHint(err, cfg); hint != "" {
			detail += "\n\n" + hint
		}
		resp.Diagnostics.AddError(
			"Unable to Authenticate Bitwarden Secrets Manager Client",
			"An unexpected error occurred when authenticating the Bitwarden Secrets Manager Client against the configured endpoint. "+
				"If the error is not clear, please contact the provider developers.\n\n"+detail,
		)
		return
	}

	if cfg.Member != nil && !memberHasOrganization(memberOrganizationIds, organizationId) {
		resp.Diagnostics.AddAttributeError(
			path.Root("organization_id"),
			"Organization not available to the signed-in member",
			"The member signed in with member_sign_in is not a confirmed member of the configured organization.",
		)
		return
	}

	tflog.Debug(ctx, "Bitwarden Secrets Manager Client authenticated")

	providerDataStruct := BitwardenSecretsManagerProviderDataStruct{
		bitwardenClient: bitwardenClient,
		organizationId:  organizationId,
	}

	resp.DataSourceData = providerDataStruct
	resp.ResourceData = providerDataStruct
	resp.EphemeralResourceData = providerDataStruct

	tflog.Info(ctx, "Configured Bitwarden Secrets Manager Client", map[string]any{"success": true})
}

func (p *BitwardenSecretsManagerProvider) Resources(_ context.Context) []func() resource.Resource {
	return append([]func() resource.Resource{
		NewSecretResource,
		NewProjectResource,
	}, append(machineAccountResources(), accessPolicyResources()...)...)
}

func (p *BitwardenSecretsManagerProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return append([]func() datasource.DataSource{
		NewProjectsDataSource,
		NewListSecretsDataSource,
		NewSecretDataSource,
	}, accessPolicyDataSources()...)
}

func (p *BitwardenSecretsManagerProvider) EphemeralResources(_ context.Context) []func() ephemeral.EphemeralResource {
	return machineAccountEphemeralResources()
}

func (p *BitwardenSecretsManagerProvider) Functions(_ context.Context) []func() function.Function {
	return []func() function.Function{}
}

func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &BitwardenSecretsManagerProvider{
			version: version,
		}
	}
}
