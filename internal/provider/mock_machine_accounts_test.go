package provider

import (
	"fmt"
	"strings"
	"time"

	sdk "github.com/bitwarden/sdk-go/v2"
)

type fakeMachineAccounts struct {
	accounts map[string]sdk.MachineAccountResponse
	nextID   int
	calls    []string
	listErr  error
	// deleteResponse replaces the per-item response when set.
	deleteResponse *sdk.MachineAccountsDeleteResponse
}

var _ sdk.MachineAccountsInterface = (*fakeMachineAccounts)(nil)

func newFakeMachineAccounts() *fakeMachineAccounts {
	return &fakeMachineAccounts{accounts: map[string]sdk.MachineAccountResponse{}}
}

func (f *fakeMachineAccounts) Create(organizationID, name string) (*sdk.MachineAccountResponse, error) {
	f.nextID++
	account := sdk.MachineAccountResponse{
		ID:             fmt.Sprintf("00000000-0000-4000-8000-%012d", f.nextID),
		OrganizationID: organizationID,
		Name:           name,
	}
	f.accounts[account.ID] = account
	f.calls = append(f.calls, "create:"+organizationID+":"+name)
	return &account, nil
}

func (f *fakeMachineAccounts) Get(id string) (*sdk.MachineAccountResponse, error) {
	account, ok := f.accounts[id]
	if !ok {
		return nil, errFakeNotFound
	}
	return &account, nil
}

func (f *fakeMachineAccounts) List(organizationID string) (*sdk.MachineAccountsResponse, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	resp := &sdk.MachineAccountsResponse{}
	for _, account := range f.accounts {
		if strings.EqualFold(account.OrganizationID, organizationID) {
			resp.Data = append(resp.Data, account)
		}
	}
	return resp, nil
}

func (f *fakeMachineAccounts) Update(id, organizationID, name string) (*sdk.MachineAccountResponse, error) {
	account, ok := f.accounts[id]
	if !ok || !strings.EqualFold(account.OrganizationID, organizationID) {
		return nil, errFakeNotFound
	}
	account.Name = name
	f.accounts[id] = account
	f.calls = append(f.calls, "update:"+id+":"+name)
	return &account, nil
}

func (f *fakeMachineAccounts) Delete(ids []string) (*sdk.MachineAccountsDeleteResponse, error) {
	response := &sdk.MachineAccountsDeleteResponse{}
	for _, id := range ids {
		if _, ok := f.accounts[id]; !ok {
			return nil, errFakeNotFound
		}
		delete(f.accounts, id)
		f.calls = append(f.calls, "delete:"+id)
		response.Data = append(response.Data, sdk.MachineAccountDeleteResponse{ID: id})
	}
	if f.deleteResponse != nil {
		return f.deleteResponse, nil
	}
	return response, nil
}

type fakeAccessToken struct {
	organizationID, machineAccountID, name string
	expireAt                               *time.Time
	revoked                                bool
}

type fakeAccessTokens struct {
	tokens map[string]*fakeAccessToken
	nextID int
	// revokeIgnored makes Revoke succeed without removing anything, like a server that skips tokens it will not delete.
	revokeIgnored bool
}

var _ sdk.AccessTokensInterface = (*fakeAccessTokens)(nil)

func newFakeAccessTokens() *fakeAccessTokens {
	return &fakeAccessTokens{tokens: map[string]*fakeAccessToken{}}
}

func (f *fakeAccessTokens) Create(organizationID, machineAccountID, name string, expireAt *time.Time) (*sdk.AccessTokenCreateResponse, error) {
	f.nextID++
	id := fmt.Sprintf("10000000-0000-4000-8000-%012d", f.nextID)
	f.tokens[id] = &fakeAccessToken{organizationID: organizationID, machineAccountID: machineAccountID, name: name, expireAt: expireAt}
	return &sdk.AccessTokenCreateResponse{ID: id, AccessToken: "0." + id + ".fake-secret:fake-key"}, nil
}

func (f *fakeAccessTokens) List(_, machineAccountID string) (*sdk.AccessTokensResponse, error) {
	response := &sdk.AccessTokensResponse{}
	for id, token := range f.tokens {
		if token.machineAccountID == machineAccountID && !token.revoked {
			response.Data = append(response.Data, sdk.AccessTokenResponse{ID: id, Name: token.name})
		}
	}
	return response, nil
}

func (f *fakeAccessTokens) Revoke(machineAccountID string, ids []string) error {
	for _, id := range ids {
		token, ok := f.tokens[id]
		if !ok || token.machineAccountID != machineAccountID {
			return errFakeNotFound
		}
		token.revoked = !f.revokeIgnored
	}
	return nil
}
