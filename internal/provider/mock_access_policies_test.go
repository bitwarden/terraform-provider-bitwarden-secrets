package provider

import (
	"strings"
	"sync"
	"time"

	sdk "github.com/bitwarden/sdk-go/v2"
)

// fakeAccessPolicies stores whole policy sets per target, like the server's PUT.
type fakeAccessPolicies struct {
	mu        sync.Mutex
	sets      map[string]sdk.AccessPolicies
	missing   map[string]bool
	getDelay  time.Duration
	puts      []sdk.AccessPolicies
	grantees  map[string][]sdk.PotentialGranteeResponse
	lastQuery [2]string
}

var _ sdk.AccessPoliciesInterface = (*fakeAccessPolicies)(nil)

func newFakeAccessPolicies() *fakeAccessPolicies {
	return &fakeAccessPolicies{sets: map[string]sdk.AccessPolicies{}, missing: map[string]bool{}}
}

func fakeKey(targetType, targetID string) string {
	return targetType + ":" + strings.ToLower(targetID)
}

func copyEntries(e []sdk.AccessPolicyEntry) []sdk.AccessPolicyEntry {
	if e == nil {
		return nil
	}
	return append([]sdk.AccessPolicyEntry{}, e...)
}

func copyPolicies(p sdk.AccessPolicies) sdk.AccessPolicies {
	return sdk.AccessPolicies{Users: copyEntries(p.Users), Groups: copyEntries(p.Groups), MachineAccounts: copyEntries(p.MachineAccounts)}
}

func (f *fakeAccessPolicies) set(targetType, targetID string, p sdk.AccessPolicies) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sets[fakeKey(targetType, targetID)] = copyPolicies(p)
}

func (f *fakeAccessPolicies) get(targetType, targetID string) sdk.AccessPolicies {
	f.mu.Lock()
	defer f.mu.Unlock()
	return copyPolicies(f.sets[fakeKey(targetType, targetID)])
}

func (f *fakeAccessPolicies) Get(targetType, targetID string) (*sdk.AccessPolicies, error) {
	f.mu.Lock()
	if f.missing[fakeKey(targetType, targetID)] {
		f.mu.Unlock()
		return nil, errFakeNotFound
	}
	p := copyPolicies(f.sets[fakeKey(targetType, targetID)])
	delay := f.getDelay
	f.mu.Unlock()
	// Widens the gap between read and write so unserialized callers lose updates.
	time.Sleep(delay)
	return &p, nil
}

func (f *fakeAccessPolicies) Put(targetType, targetID string, policies sdk.AccessPolicies) (*sdk.AccessPolicies, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	stored := copyPolicies(policies)
	f.sets[fakeKey(targetType, targetID)] = stored
	f.puts = append(f.puts, copyPolicies(policies))
	result := copyPolicies(stored)
	return &result, nil
}

func (f *fakeAccessPolicies) PotentialGrantees(organizationID, granteeType string) (*sdk.PotentialGranteesResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lastQuery = [2]string{organizationID, granteeType}
	return &sdk.PotentialGranteesResponse{Data: f.grantees[granteeType]}, nil
}
