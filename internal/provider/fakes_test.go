package provider

import (
	"errors"
	"time"

	"github.com/bitwarden/sdk-go/v2"
)

const (
	fakeOrganizationID = "6b1b2d2b-4d3a-4b55-9f3e-0a2b3c4d5e6f"
	fakeProjectID      = "0f5d1a9e-8a3c-4c3b-9d2a-1b2c3d4e5f60"
	fakeSecretID       = "9a8b7c6d-5e4f-4a3b-8c2d-1e0f9a8b7c6d"
)

var errFakeNotFound error = &sdk.APIError{Message: "404 Not Found", Code: sdk.NotFound}

type fakeBitwardenClient struct {
	projects *fakeProjects
	secrets  *fakeSecrets
}

func newFakeBitwardenClient() *fakeBitwardenClient {
	return &fakeBitwardenClient{projects: &fakeProjects{}, secrets: &fakeSecrets{}}
}

var _ smClient = (*fakeBitwardenClient)(nil)

func (c *fakeBitwardenClient) Projects() sdk.ProjectsInterface               { return c.projects }
func (c *fakeBitwardenClient) Secrets() sdk.SecretsInterface                 { return c.secrets }
func (c *fakeBitwardenClient) Generators() sdk.GeneratorsInterface           { return nil }
func (c *fakeBitwardenClient) MachineAccounts() sdk.MachineAccountsInterface { return nil }
func (c *fakeBitwardenClient) AccessTokens() sdk.AccessTokensInterface       { return nil }
func (c *fakeBitwardenClient) AccessPolicies() sdk.AccessPoliciesInterface   { return nil }

type fakeProjects struct {
	listResponse   *sdk.ProjectsResponse
	listErr        error
	getResponse    *sdk.ProjectResponse
	getErr         error
	deleteResponse *sdk.ProjectsDeleteResponse
	deleteErr      error
}

func (f *fakeProjects) Create(string, string) (*sdk.ProjectResponse, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeProjects) List(string) (*sdk.ProjectsResponse, error) {
	return f.listResponse, f.listErr
}

func (f *fakeProjects) Get(string) (*sdk.ProjectResponse, error) {
	return f.getResponse, f.getErr
}

func (f *fakeProjects) Update(string, string, string) (*sdk.ProjectResponse, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeProjects) Delete([]string) (*sdk.ProjectsDeleteResponse, error) {
	return f.deleteResponse, f.deleteErr
}

type fakeSecrets struct {
	listResponse   *sdk.SecretIdentifiersResponse
	listErr        error
	getResponse    *sdk.SecretResponse
	getErr         error
	deleteResponse *sdk.SecretsDeleteResponse
	deleteErr      error
}

func (f *fakeSecrets) Create(string, string, string, string, []string) (*sdk.SecretResponse, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeSecrets) List(string) (*sdk.SecretIdentifiersResponse, error) {
	return f.listResponse, f.listErr
}

func (f *fakeSecrets) Get(string) (*sdk.SecretResponse, error) {
	return f.getResponse, f.getErr
}

func (f *fakeSecrets) GetByIDS([]string) (*sdk.SecretsResponse, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeSecrets) Update(string, string, string, string, string, []string) (*sdk.SecretResponse, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeSecrets) Delete([]string) (*sdk.SecretsDeleteResponse, error) {
	return f.deleteResponse, f.deleteErr
}

func (f *fakeSecrets) Sync(string, *time.Time) (*sdk.SecretsSyncResponse, error) {
	return nil, errors.New("not implemented")
}
