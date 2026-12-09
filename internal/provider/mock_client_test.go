package provider

import (
	"context"
	"testing"

	sdk "github.com/bitwarden/sdk-go/v2"
)

type mockClient struct {
	projects        sdk.ProjectsInterface
	secrets         sdk.SecretsInterface
	machineAccounts sdk.MachineAccountsInterface
	accessTokens    sdk.AccessTokensInterface
	accessPolicies  sdk.AccessPoliciesInterface
}

var _ smClient = (*mockClient)(nil)

func (m *mockClient) Projects() sdk.ProjectsInterface               { return m.projects }
func (m *mockClient) Secrets() sdk.SecretsInterface                 { return m.secrets }
func (m *mockClient) Generators() sdk.GeneratorsInterface           { return nil }
func (m *mockClient) MachineAccounts() sdk.MachineAccountsInterface { return m.machineAccounts }
func (m *mockClient) AccessTokens() sdk.AccessTokensInterface       { return m.accessTokens }
func (m *mockClient) AccessPolicies() sdk.AccessPoliciesInterface   { return m.accessPolicies }

// useMockClient makes provider Configure return client instead of signing in.
// memberOrganizationIDs is what a member sign-in reports.
func useMockClient(t *testing.T, client *mockClient, memberOrganizationIDs ...string) {
	t.Helper()
	previous := newAuthenticatedClient
	newAuthenticatedClient = func(context.Context, authConfig) (smClient, []string, error) {
		return client, memberOrganizationIDs, nil
	}
	t.Cleanup(func() { newAuthenticatedClient = previous })
}
