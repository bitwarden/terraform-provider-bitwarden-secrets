package provider

import (
	"context"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	sdk "github.com/bitwarden/sdk-go/v2"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const (
	envAPIURL          = "BW_API_URL"
	envIdentityURL     = "BW_IDENTITY_API_URL"
	envOrganizationID  = "BW_ORGANIZATION_ID"
	envAccessToken     = "BW_ACCESS_TOKEN"
	envStateFile       = "BW_STATE_FILE"
	envClientID        = "BW_CLIENT_ID"
	envClientSecret    = "BW_CLIENT_SECRET"
	envMasterPassword  = "BW_MASTER_PASSWORD"
	envUseKeyConnector = "BW_USE_KEY_CONNECTOR"
	envKeyConnectorURL = "BW_KEY_CONNECTOR_URL"

	defaultStateFile     = ".bw-provider-state"
	memberClientIDPrefix = "user."
)

type smClient interface {
	Projects() sdk.ProjectsInterface
	Secrets() sdk.SecretsInterface
	Generators() sdk.GeneratorsInterface
	MachineAccounts() sdk.MachineAccountsInterface
	AccessTokens() sdk.AccessTokensInterface
	AccessPolicies() sdk.AccessPoliciesInterface
}

type memberSignIn struct {
	ClientID, ClientSecret string
	MasterPassword         *string
	UseKeyConnector        bool
	KeyConnectorURL        string
}

type authConfig struct {
	APIURL, IdentityURL string
	AccessToken         string // access-token mode
	StateFile           string
	Member              *memberSignIn // member mode
}

// Assigned by sdk_client.go and replaced in tests. Returns the organization IDs
// of the signed-in member; nil in access-token mode.
var newAuthenticatedClient func(ctx context.Context, cfg authConfig) (smClient, []string, error)

type memberSignInModel struct {
	ClientID        types.String `tfsdk:"client_id"`
	ClientSecret    types.String `tfsdk:"client_secret"`
	MasterPassword  types.String `tfsdk:"master_password"`
	UseKeyConnector types.Bool   `tfsdk:"use_key_connector"`
	KeyConnectorURL types.String `tfsdk:"key_connector_url"`
}

var accessTokenShape = regexp.MustCompile(`^\d+\.`)

// invalidClientIDDetail explains a client_id that is not a personal API key
// client ID without echoing it, since it may be an access token.
func invalidClientIDDetail(clientID string) string {
	detail := "The client_id of a personal API key starts with \"" + memberClientIDPrefix + "\"."
	if accessTokenShape.MatchString(clientID) {
		detail += " The value looks like a machine account access token. Set it in " + envAccessToken + " or access_token instead."
	}
	return detail
}

// redactURL keeps scheme, host and path; userinfo, query and fragment can carry credentials.
func redactURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "<unparseable url>"
	}
	return u.Scheme + "://" + u.Host + u.Path
}

func requireHTTPS(diags *diag.Diagnostics, attr, env, raw string) {
	u, err := url.Parse(raw)
	if err == nil && strings.EqualFold(u.Scheme, "https") && u.Host != "" {
		return
	}
	scheme := "none"
	if err == nil && u.Scheme != "" {
		scheme = u.Scheme
	}
	diags.AddAttributeError(
		path.Root(attr),
		"Invalid "+attr,
		attr+" must be an https:// URL (the value has scheme "+scheme+"). Fix "+attr+" or the "+env+" environment variable.",
	)
}

func (c authConfig) secrets() []string {
	var out []string
	add := func(s string) {
		if s != "" {
			out = append(out, s)
		}
	}
	add(c.AccessToken)
	if m := c.Member; m != nil {
		add(m.ClientSecret)
		if m.MasterPassword != nil {
			add(*m.MasterPassword)
		}
	}
	return out
}

func stringOr(v types.String, fallback string) string {
	if v.IsNull() || v.IsUnknown() {
		return fallback
	}
	return v.ValueString()
}

func boolOr(v types.Bool, fallback string) (bool, error) {
	if !v.IsNull() && !v.IsUnknown() {
		return v.ValueBool(), nil
	}
	if fallback == "" {
		return false, nil
	}
	return strconv.ParseBool(fallback)
}

func optionalString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// unknownConfigAttributes lists attributes whose values are not yet known, so
// the provider cannot authenticate during this plan.
func unknownConfigAttributes(config BitwardenSecretsManagerProviderModel) []path.Path {
	var unknown []path.Path
	check := func(p path.Path, isUnknown bool) {
		if isUnknown {
			unknown = append(unknown, p)
		}
	}
	check(path.Root("api_url"), config.ApiUrl.IsUnknown())
	check(path.Root("identity_url"), config.IdentityUrl.IsUnknown())
	check(path.Root("access_token"), config.AccessToken.IsUnknown())
	check(path.Root("organization_id"), config.OrganizationId.IsUnknown())
	check(path.Root("state_file"), config.StateFile.IsUnknown())
	if m := config.MemberSignIn; m != nil {
		block := path.Root("member_sign_in")
		check(block.AtName("client_id"), m.ClientID.IsUnknown())
		check(block.AtName("client_secret"), m.ClientSecret.IsUnknown())
		check(block.AtName("master_password"), m.MasterPassword.IsUnknown())
		check(block.AtName("use_key_connector"), m.UseKeyConnector.IsUnknown())
		check(block.AtName("key_connector_url"), m.KeyConnectorURL.IsUnknown())
	}
	return unknown
}

// resolveProviderConfig merges configuration with environment variables
// (configuration wins per field) and picks exactly one authentication mode.
func resolveProviderConfig(config BitwardenSecretsManagerProviderModel, getenv func(string) string) (authConfig, string, diag.Diagnostics) {
	var diags diag.Diagnostics

	cfg := authConfig{
		APIURL:      stringOr(config.ApiUrl, getenv(envAPIURL)),
		IdentityURL: stringOr(config.IdentityUrl, getenv(envIdentityURL)),
	}
	organizationID := stringOr(config.OrganizationId, getenv(envOrganizationID))

	if cfg.APIURL == "" {
		diags.AddAttributeError(
			path.Root("api_url"),
			"Missing URI for Bitwarden Secrets Manager API endpoint",
			"Set the api_url value in the configuration or use the "+envAPIURL+" environment variable. "+
				"If either is already set, ensure the value is not empty.",
		)
	}
	if cfg.APIURL != "" {
		requireHTTPS(&diags, "api_url", envAPIURL, cfg.APIURL)
	}
	if cfg.IdentityURL == "" {
		diags.AddAttributeError(
			path.Root("identity_url"),
			"Missing URI for Bitwarden Secrets Manager IDENTITY endpoint",
			"Set the identity_url value in the configuration or use the "+envIdentityURL+" environment variable. "+
				"If either is already set, ensure the value is not empty.",
		)
	}
	if cfg.IdentityURL != "" {
		requireHTTPS(&diags, "identity_url", envIdentityURL, cfg.IdentityURL)
	}
	if organizationID == "" {
		diags.AddAttributeError(
			path.Root("organization_id"),
			"Missing Bitwarden Secrets Manager Organization ID",
			"Set the organization_id value in the configuration or use the "+envOrganizationID+" environment variable. "+
				"If either is already set, ensure the value is not empty.",
		)
	}

	var memberMode bool
	configToken := !config.AccessToken.IsNull()
	configMember := config.MemberSignIn != nil
	switch {
	case configToken && configMember:
		diags.AddAttributeError(
			path.Root("member_sign_in"),
			"Conflicting Bitwarden Secrets Manager authentication",
			"Configure either access_token or a member_sign_in block, not both.",
		)
		return cfg, organizationID, diags
	case configToken:
	case configMember:
		memberMode = true
	default:
		envToken := getenv(envAccessToken) != ""
		envMember := getenv(envClientID) != ""
		switch {
		case envToken && envMember:
			diags.AddError(
				"Conflicting Bitwarden Secrets Manager authentication",
				"Both "+envAccessToken+" and "+envClientID+" are set. Unset one of them, "+
					"or choose a mode in the configuration with access_token or a member_sign_in block.",
			)
			return cfg, organizationID, diags
		case !envToken && !envMember:
			diags.AddAttributeError(
				path.Root("access_token"),
				"Missing Bitwarden Secrets Manager Access Token or member sign-in",
				"Set access_token (or "+envAccessToken+") to sign in as a machine account, "+
					"or configure a member_sign_in block (or "+envClientID+") to sign in as an organization member.",
			)
			return cfg, organizationID, diags
		}
		memberMode = envMember
	}

	if memberMode {
		if !config.StateFile.IsNull() {
			diags.AddAttributeWarning(
				path.Root("state_file"),
				"state_file is ignored for member sign-in",
				"Member sign-in does not write a state file.",
			)
		}
		member, memberDiags := resolveMemberSignIn(config.MemberSignIn, getenv)
		diags.Append(memberDiags...)
		cfg.Member = member
		return cfg, organizationID, diags
	}

	cfg.AccessToken = stringOr(config.AccessToken, getenv(envAccessToken))
	if cfg.AccessToken == "" {
		diags.AddAttributeError(
			path.Root("access_token"),
			"Missing Bitwarden Secrets Manager Access Token",
			"Set the access_token value in the configuration or use the "+envAccessToken+" environment variable. "+
				"If either is already set, ensure the value is not empty.",
		)
	}
	cfg.StateFile = stringOr(config.StateFile, getenv(envStateFile))
	if cfg.StateFile == "" {
		cfg.StateFile = defaultStateFile
	}
	return cfg, organizationID, diags
}

func resolveMemberSignIn(block *memberSignInModel, getenv func(string) string) (*memberSignIn, diag.Diagnostics) {
	var diags diag.Diagnostics
	if block == nil {
		block = &memberSignInModel{}
	}
	blockPath := path.Root("member_sign_in")

	m := &memberSignIn{
		ClientID:        stringOr(block.ClientID, getenv(envClientID)),
		ClientSecret:    stringOr(block.ClientSecret, getenv(envClientSecret)),
		MasterPassword:  optionalString(stringOr(block.MasterPassword, getenv(envMasterPassword))),
		KeyConnectorURL: stringOr(block.KeyConnectorURL, getenv(envKeyConnectorURL)),
	}

	useKeyConnector, err := boolOr(block.UseKeyConnector, getenv(envUseKeyConnector))
	if err != nil {
		diags.AddAttributeError(
			blockPath.AtName("use_key_connector"),
			"Invalid "+envUseKeyConnector+" value",
			envUseKeyConnector+" must be true or false: "+err.Error(),
		)
	}
	m.UseKeyConnector = useKeyConnector

	switch {
	case m.ClientID == "":
		diags.AddAttributeError(
			blockPath.AtName("client_id"),
			"Missing member client_id",
			"Set member_sign_in.client_id or the "+envClientID+" environment variable to the client ID of your personal API key.",
		)
	case !strings.HasPrefix(m.ClientID, memberClientIDPrefix):
		diags.AddAttributeError(
			blockPath.AtName("client_id"),
			"Invalid member client_id",
			invalidClientIDDetail(m.ClientID),
		)
	}
	if m.ClientSecret == "" {
		diags.AddAttributeError(
			blockPath.AtName("client_secret"),
			"Missing member client_secret",
			"Set member_sign_in.client_secret or the "+envClientSecret+" environment variable.",
		)
	}

	hasPassword := m.MasterPassword != nil
	hasKeyConnector := m.UseKeyConnector || m.KeyConnectorURL != ""
	switch {
	case !hasPassword && !hasKeyConnector:
		diags.AddAttributeError(
			blockPath,
			"Missing member unlock option",
			"Set one of master_password or use_key_connector.",
		)
	case hasPassword && hasKeyConnector:
		diags.AddAttributeError(
			blockPath,
			"Conflicting member unlock options",
			"Set only one of master_password ("+envMasterPassword+") or use_key_connector / key_connector_url ("+
				envUseKeyConnector+", "+envKeyConnectorURL+"). Currently set: "+
				strings.Join(unlockSources(block, getenv), ", ")+".",
		)
	}

	return m, diags
}

func memberHasOrganization(organizationIDs []string, organizationID string) bool {
	for _, id := range organizationIDs {
		if strings.EqualFold(id, organizationID) {
			return true
		}
	}
	return false
}

// unlockSources names each unlock option that is set and where it comes from,
// so a stray environment variable is easy to spot.
func unlockSources(block *memberSignInModel, getenv func(string) string) []string {
	var sources []string
	add := func(name, env string, inConfig, inEnv bool) {
		switch {
		case inConfig:
			sources = append(sources, name+" (configuration)")
		case inEnv:
			sources = append(sources, name+" ("+env+" environment variable)")
		}
	}
	add("master_password", envMasterPassword, !block.MasterPassword.IsNull() && block.MasterPassword.ValueString() != "", getenv(envMasterPassword) != "")
	envKC, _ := strconv.ParseBool(getenv(envUseKeyConnector))
	add("use_key_connector", envUseKeyConnector, block.UseKeyConnector.ValueBool(), block.UseKeyConnector.IsNull() && envKC)
	add("key_connector_url", envKeyConnectorURL, block.KeyConnectorURL.ValueString() != "", getenv(envKeyConnectorURL) != "")
	return sources
}
