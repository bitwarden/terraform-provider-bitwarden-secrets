package provider

import (
	"context"
	sdk "github.com/bitwarden/sdk-go/v2"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

const (
	accessTokenTypeName = "bitwarden-secrets_machine_account_access_token"
	testMachineAccount  = "00000000-0000-4000-8000-000000000001"
)

// accessTokenServer configures the provider over the protocol, which is the
// only way to exercise ephemeral private data outside a real Terraform run.
func accessTokenServer(t *testing.T) (tfprotov6.ProviderServer, *fakeAccessTokens, tftypes.Type) {
	t.Helper()
	ctx := context.Background()
	for _, key := range []string{envAPIURL, envIdentityURL, envOrganizationID, envAccessToken, envStateFile, envClientID,
		envClientSecret, envMasterPassword, envUseKeyConnector, envKeyConnectorURL} {
		t.Setenv(key, "")
	}

	tokens := newFakeAccessTokens()
	accounts := newFakeMachineAccounts()
	accounts.accounts[testMachineAccount] = sdk.MachineAccountResponse{ID: testMachineAccount, OrganizationID: testMemberOrganizationID}
	useMockClient(t, &mockClient{accessTokens: tokens, machineAccounts: accounts})

	server, err := providerserver.NewProtocol6WithError(New("test")())()
	if err != nil {
		t.Fatal(err)
	}
	schemas, err := server.GetProviderSchema(ctx, &tfprotov6.GetProviderSchemaRequest{})
	if err != nil || len(schemas.Diagnostics) > 0 {
		t.Fatalf("schema: %v %v", err, schemas.Diagnostics)
	}

	providerType := schemas.Provider.ValueType().(tftypes.Object)
	values := map[string]tftypes.Value{}
	for name, typ := range providerType.AttributeTypes {
		values[name] = tftypes.NewValue(typ, nil)
	}
	values["api_url"] = tftypes.NewValue(tftypes.String, "https://localhost:4000")
	values["identity_url"] = tftypes.NewValue(tftypes.String, "https://localhost:33656")
	values["organization_id"] = tftypes.NewValue(tftypes.String, testMemberOrganizationID)
	values["access_token"] = tftypes.NewValue(tftypes.String, "provider-token")
	config, _ := tfprotov6.NewDynamicValue(providerType, tftypes.NewValue(providerType, values))
	configured, err := server.ConfigureProvider(ctx, &tfprotov6.ConfigureProviderRequest{Config: &config})
	if err != nil || len(configured.Diagnostics) > 0 {
		t.Fatalf("configure provider: %v %v", err, configured.Diagnostics)
	}

	ephemeralSchema, ok := schemas.EphemeralResourceSchemas[accessTokenTypeName]
	if !ok {
		t.Fatalf("%s is not registered", accessTokenTypeName)
	}
	return server, tokens, ephemeralSchema.ValueType()
}

func openAccessToken(t *testing.T, server tfprotov6.ProviderServer, typ tftypes.Type, attrs map[string]tftypes.Value) *tfprotov6.OpenEphemeralResourceResponse {
	t.Helper()
	objectType := typ.(tftypes.Object)
	values := map[string]tftypes.Value{}
	for name, attrType := range objectType.AttributeTypes {
		values[name] = tftypes.NewValue(attrType, nil)
	}
	for name, v := range attrs {
		values[name] = v
	}
	config, _ := tfprotov6.NewDynamicValue(typ, tftypes.NewValue(typ, values))
	resp, err := server.OpenEphemeralResource(context.Background(), &tfprotov6.OpenEphemeralResourceRequest{
		TypeName: accessTokenTypeName,
		Config:   &config,
	})
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func resultAttributes(t *testing.T, typ tftypes.Type, result *tfprotov6.DynamicValue) map[string]tftypes.Value {
	t.Helper()
	raw, err := result.Unmarshal(typ)
	if err != nil {
		t.Fatal(err)
	}
	attrs := map[string]tftypes.Value{}
	if err := raw.As(&attrs); err != nil {
		t.Fatal(err)
	}
	return attrs
}

func TestMachineAccountAccessTokenOpenAndRevokeOnClose(t *testing.T) {
	server, tokens, typ := accessTokenServer(t)

	resp := openAccessToken(t, server, typ, map[string]tftypes.Value{
		"machine_account_id": tftypes.NewValue(tftypes.String, testMachineAccount),
		"name":               tftypes.NewValue(tftypes.String, "ci"),
		"expire_at":          tftypes.NewValue(tftypes.String, "2027-01-31T00:00:00Z"),
	})
	if len(resp.Diagnostics) > 0 {
		t.Fatalf("open: %v", resp.Diagnostics[0])
	}

	attrs := resultAttributes(t, typ, resp.Result)
	var id, token, organizationID string
	var revoke bool
	attrs["id"].As(&id)
	attrs["access_token"].As(&token)
	attrs["organization_id"].As(&organizationID)
	attrs["revoke_on_close"].As(&revoke)
	if token == "" || id == "" || organizationID != testMemberOrganizationID || !revoke {
		t.Fatalf("unexpected result id=%q organization_id=%q revoke_on_close=%v token set=%v", id, organizationID, revoke, token != "")
	}

	issued := tokens.tokens[id]
	if issued == nil || issued.machineAccountID != testMachineAccount || issued.name != "ci" ||
		issued.expireAt == nil || issued.expireAt.Format("2006-01-02") != "2027-01-31" {
		t.Fatalf("unexpected token request %+v", issued)
	}

	if strings.Contains(string(resp.Private), token) || strings.Contains(string(resp.Private), "fake-secret") {
		t.Fatal("private data must not contain the token value")
	}

	closeResp, err := server.CloseEphemeralResource(context.Background(), &tfprotov6.CloseEphemeralResourceRequest{
		TypeName: accessTokenTypeName,
		Private:  resp.Private,
	})
	if err != nil || len(closeResp.Diagnostics) > 0 {
		t.Fatalf("close: %v %v", err, closeResp.Diagnostics)
	}
	if !issued.revoked {
		t.Fatal("token should be revoked on close")
	}
}

func TestMachineAccountAccessTokenWarnsWhenRevokeIsIgnored(t *testing.T) {
	server, tokens, typ := accessTokenServer(t)
	tokens.revokeIgnored = true

	resp := openAccessToken(t, server, typ, map[string]tftypes.Value{
		"machine_account_id": tftypes.NewValue(tftypes.String, testMachineAccount),
		"name":               tftypes.NewValue(tftypes.String, "ci"),
	})
	if len(resp.Diagnostics) > 0 {
		t.Fatalf("open: %v", resp.Diagnostics[0])
	}

	closeResp, err := server.CloseEphemeralResource(context.Background(), &tfprotov6.CloseEphemeralResourceRequest{
		TypeName: accessTokenTypeName,
		Private:  resp.Private,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(closeResp.Diagnostics) != 1 || closeResp.Diagnostics[0].Severity != tfprotov6.DiagnosticSeverityWarning ||
		!strings.Contains(closeResp.Diagnostics[0].Summary, "Not Revoked") {
		t.Fatalf("expected one not-revoked warning, got %v", closeResp.Diagnostics)
	}
}

func TestMachineAccountAccessTokenWarnsWhenRevokeReturnsNotFound(t *testing.T) {
	server, tokens, typ := accessTokenServer(t)

	resp := openAccessToken(t, server, typ, map[string]tftypes.Value{
		"machine_account_id": tftypes.NewValue(tftypes.String, testMachineAccount),
		"name":               tftypes.NewValue(tftypes.String, "ci"),
	})
	if len(resp.Diagnostics) > 0 {
		t.Fatalf("open: %v", resp.Diagnostics[0])
	}
	clear(tokens.tokens)

	closeResp, err := server.CloseEphemeralResource(context.Background(), &tfprotov6.CloseEphemeralResourceRequest{
		TypeName: accessTokenTypeName,
		Private:  resp.Private,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(closeResp.Diagnostics) != 1 || closeResp.Diagnostics[0].Severity != tfprotov6.DiagnosticSeverityWarning {
		t.Fatalf("expected a single warning, got %v", closeResp.Diagnostics)
	}
}

func TestMachineAccountAccessTokenKeptWhenRevokeOnCloseFalse(t *testing.T) {
	server, tokens, typ := accessTokenServer(t)

	resp := openAccessToken(t, server, typ, map[string]tftypes.Value{
		"machine_account_id": tftypes.NewValue(tftypes.String, testMachineAccount),
		"organization_id":    tftypes.NewValue(tftypes.String, otherOrganizationID),
		"name":               tftypes.NewValue(tftypes.String, "deploy"),
		"revoke_on_close":    tftypes.NewValue(tftypes.Bool, false),
	})
	if len(resp.Diagnostics) > 0 {
		t.Fatalf("open: %v", resp.Diagnostics[0])
	}
	var id string
	resultAttributes(t, typ, resp.Result)["id"].As(&id)
	if tokens.tokens[id].organizationID != otherOrganizationID || tokens.tokens[id].expireAt != nil {
		t.Fatalf("unexpected token request %+v", tokens.tokens[id])
	}

	closeResp, err := server.CloseEphemeralResource(context.Background(), &tfprotov6.CloseEphemeralResourceRequest{
		TypeName: accessTokenTypeName,
		Private:  resp.Private,
	})
	if err != nil || len(closeResp.Diagnostics) > 0 {
		t.Fatalf("close: %v %v", err, closeResp.Diagnostics)
	}
	if tokens.tokens[id].revoked {
		t.Fatal("token must not be revoked when revoke_on_close = false")
	}
}

func TestMachineAccountAccessTokenRejectsInvalidExpireAt(t *testing.T) {
	server, tokens, typ := accessTokenServer(t)

	resp := openAccessToken(t, server, typ, map[string]tftypes.Value{
		"machine_account_id": tftypes.NewValue(tftypes.String, testMachineAccount),
		"name":               tftypes.NewValue(tftypes.String, "ci"),
		"expire_at":          tftypes.NewValue(tftypes.String, "tomorrow"),
	})
	if len(resp.Diagnostics) == 0 || !strings.Contains(resp.Diagnostics[0].Summary, "expire_at") {
		t.Fatalf("expected expire_at error, got %v", resp.Diagnostics)
	}
	if len(tokens.tokens) != 0 {
		t.Fatal("no token should be issued for invalid input")
	}
}
