package provider

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	sdk "github.com/bitwarden/sdk-go/v2"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

const (
	apProjectID = "7f2c9a1e-4b3d-4c5e-9f60-1a2b3c4d5e6f"
	apUserID    = "0b6e2d8a-1c3f-4e5a-8b7c-9d0e1f2a3b4c"
	apGroupID   = "5d4c3b2a-1f0e-4d9c-8b7a-6f5e4d3c2b1a"
)

type apHarness struct {
	t    *testing.T
	r    *accessPolicyResource
	fake *fakeAccessPolicies
}

func newAPHarness(t *testing.T, typeSuffix string, fake *fakeAccessPolicies) *apHarness {
	t.Helper()
	for _, d := range accessPolicyDescriptors {
		if d.typeSuffix != typeSuffix {
			continue
		}
		r := &accessPolicyResource{desc: d}
		var resp resource.ConfigureResponse
		r.Configure(context.Background(), resource.ConfigureRequest{ProviderData: BitwardenSecretsManagerProviderDataStruct{
			bitwardenClient: &mockClient{accessPolicies: fake},
			organizationId:  testMemberOrganizationID,
		}}, &resp)
		if resp.Diagnostics.HasError() {
			t.Fatalf("configure: %v", resp.Diagnostics)
		}
		return &apHarness{t: t, r: r, fake: fake}
	}
	t.Fatalf("unknown access policy resource %s", typeSuffix)
	return nil
}

func (h *apHarness) value(id any, targetID, granteeID, permission string) (tfsdk.Plan, tfsdk.State) {
	ctx := context.Background()
	var schemaResp resource.SchemaResponse
	h.r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
	objType := schemaResp.Schema.Type().TerraformType(ctx).(tftypes.Object)
	str := func(v any) tftypes.Value {
		switch v := v.(type) {
		case nil:
			return tftypes.NewValue(tftypes.String, tftypes.UnknownValue)
		default:
			return tftypes.NewValue(tftypes.String, v)
		}
	}
	raw := tftypes.NewValue(objType, map[string]tftypes.Value{
		"id":                 str(id),
		h.r.desc.targetAttr:  str(targetID),
		h.r.desc.granteeAttr: str(granteeID),
		"permission":         str(permission),
	})
	return tfsdk.Plan{Schema: schemaResp.Schema, Raw: raw}, tfsdk.State{Schema: schemaResp.Schema, Raw: raw}
}

func (h *apHarness) emptyState() tfsdk.State {
	_, s := h.value("", "", "", "")
	s.Raw = tftypes.NewValue(s.Schema.Type().TerraformType(context.Background()), nil)
	return s
}

func (h *apHarness) create(targetID, granteeID, permission string) (tfsdk.State, diag.Diagnostics) {
	plan, _ := h.value(nil, targetID, granteeID, permission)
	resp := resource.CreateResponse{State: h.emptyState()}
	h.r.Create(context.Background(), resource.CreateRequest{Plan: plan}, &resp)
	return resp.State, resp.Diagnostics
}

func (h *apHarness) read(state tfsdk.State) (tfsdk.State, diag.Diagnostics) {
	resp := resource.ReadResponse{State: state}
	h.r.Read(context.Background(), resource.ReadRequest{State: state}, &resp)
	return resp.State, resp.Diagnostics
}

func (h *apHarness) update(state tfsdk.State, permission string) (tfsdk.State, diag.Diagnostics) {
	var id, target, grantee types.String
	state.GetAttribute(context.Background(), path.Root("id"), &id)
	state.GetAttribute(context.Background(), path.Root(h.r.desc.targetAttr), &target)
	state.GetAttribute(context.Background(), path.Root(h.r.desc.granteeAttr), &grantee)
	plan, _ := h.value(id.ValueString(), target.ValueString(), grantee.ValueString(), permission)
	resp := resource.UpdateResponse{State: state}
	h.r.Update(context.Background(), resource.UpdateRequest{Plan: plan, State: state}, &resp)
	return resp.State, resp.Diagnostics
}

func (h *apHarness) delete(state tfsdk.State) diag.Diagnostics {
	resp := resource.DeleteResponse{State: state}
	h.r.Delete(context.Background(), resource.DeleteRequest{State: state}, &resp)
	return resp.Diagnostics
}

func attr(t *testing.T, s tfsdk.State, name string) string {
	t.Helper()
	var v types.String
	if d := s.GetAttribute(context.Background(), path.Root(name), &v); d.HasError() {
		t.Fatalf("get %s: %v", name, d)
	}
	return v.ValueString()
}

func mustOK(t *testing.T, d diag.Diagnostics) {
	t.Helper()
	if d.HasError() {
		t.Fatalf("unexpected errors: %v", d)
	}
}

func TestAccessPolicyResourceLifecycle(t *testing.T) {
	fake := newFakeAccessPolicies()
	other := sdk.AccessPolicyEntry{GranteeID: apGroupID, Read: true}
	fake.set("project", apProjectID, sdk.AccessPolicies{Groups: []sdk.AccessPolicyEntry{other}})
	h := newAPHarness(t, "project_user_access", fake)

	state, d := h.create(apProjectID, apUserID, "read_write")
	mustOK(t, d)
	if got, want := attr(t, state, "id"), apProjectID+"/"+apUserID; got != want {
		t.Fatalf("id = %q, want %q", got, want)
	}
	stored := fake.get("project", apProjectID)
	if len(stored.Users) != 1 || !stored.Users[0].Read || !stored.Users[0].Write {
		t.Fatalf("users after create = %+v", stored.Users)
	}
	if len(stored.Groups) != 1 || stored.Groups[0] != other {
		t.Fatalf("other grant changed: %+v", stored.Groups)
	}
	if last := fake.puts[len(fake.puts)-1]; last.MachineAccounts == nil {
		t.Fatalf("put must send every applicable field, got %+v", last)
	}

	state, d = h.update(state, "read")
	mustOK(t, d)
	if stored := fake.get("project", apProjectID); stored.Users[0].Write {
		t.Fatalf("write still set after update: %+v", stored.Users)
	}

	// Drift made outside Terraform is picked up on refresh.
	fake.set("project", apProjectID, sdk.AccessPolicies{Users: []sdk.AccessPolicyEntry{{GranteeID: apUserID, Read: true, Write: true}}, Groups: []sdk.AccessPolicyEntry{other}})
	state, d = h.read(state)
	mustOK(t, d)
	if got := attr(t, state, "permission"); got != "read_write" {
		t.Fatalf("permission after refresh = %q", got)
	}

	mustOK(t, h.delete(state))
	stored = fake.get("project", apProjectID)
	if len(stored.Users) != 0 || len(stored.Groups) != 1 {
		t.Fatalf("after delete = %+v", stored)
	}
}

func TestAccessPolicyResourceCreateFailsWhenGrantExists(t *testing.T) {
	fake := newFakeAccessPolicies()
	fake.set("project", apProjectID, sdk.AccessPolicies{Users: []sdk.AccessPolicyEntry{{GranteeID: apUserID, Read: true}}})
	h := newAPHarness(t, "project_user_access", fake)

	_, d := h.create(apProjectID, apUserID, "read")
	if !diagsContain(d, "Grant already exists") {
		t.Fatalf("expected already-exists error, got %v", d)
	}
	if len(fake.puts) != 0 {
		t.Fatalf("nothing should be written, got %d puts", len(fake.puts))
	}
}

func TestAccessPolicyResourceReadRemovesMissingGrant(t *testing.T) {
	fake := newFakeAccessPolicies()
	h := newAPHarness(t, "project_user_access", fake)
	_, state := h.value(apProjectID+"/"+apUserID, apProjectID, apUserID, "read")

	t.Run("grantee removed", func(t *testing.T) {
		got, d := h.read(state)
		mustOK(t, d)
		if !got.Raw.IsNull() {
			t.Fatalf("expected resource removed from state")
		}
	})
	t.Run("target deleted", func(t *testing.T) {
		h.r.client = &mockClient{accessPolicies: fake, projects: &fakeProjects{listResponse: &sdk.ProjectsResponse{}}}
		fake.missing[fakeKey("project", apProjectID)] = true
		got, d := h.read(state)
		mustOK(t, d)
		if !got.Raw.IsNull() {
			t.Fatalf("expected resource removed from state")
		}
		mustOK(t, h.delete(state))
	})
}

func TestAccessPolicyResourceReadKeepsStateWhenTargetUnreachable(t *testing.T) {
	cases := map[string]struct {
		suffix string
		client func(listErr error, listed bool) *mockClient
	}{
		"project": {"project_user_access", func(listErr error, listed bool) *mockClient {
			f := &fakeProjects{listErr: listErr, listResponse: &sdk.ProjectsResponse{}}
			if listed {
				f.listResponse.Data = []sdk.ProjectResponse{{ID: apProjectID}}
			}
			return &mockClient{projects: f}
		}},
		"secret": {"secret_user_access", func(listErr error, listed bool) *mockClient {
			f := &fakeSecrets{listErr: listErr, listResponse: &sdk.SecretIdentifiersResponse{}}
			if listed {
				f.listResponse.Data = []sdk.SecretIdentifierResponse{{ID: apProjectID}}
			}
			return &mockClient{secrets: f}
		}},
		"machine account": {"machine_account_user_access", func(listErr error, listed bool) *mockClient {
			f := newFakeMachineAccounts()
			f.listErr = listErr
			if listed {
				f.accounts[apProjectID] = sdk.MachineAccountResponse{ID: apProjectID, OrganizationID: testMemberOrganizationID}
			}
			return &mockClient{machineAccounts: f}
		}},
	}
	for name, tc := range cases {
		for _, scenario := range []string{"gone", "forbidden", "listed"} {
			t.Run(name+"/"+scenario, func(t *testing.T) {
				fake := newFakeAccessPolicies()
				var listErr error
				if scenario == "forbidden" {
					listErr = errors.New("API error: Received error message from server: [404 Not Found] ")
				}
				client := tc.client(listErr, scenario == "listed")
				client.accessPolicies = fake
				h := newAPHarness(t, tc.suffix, fake)
				h.r.client = client
				fake.missing[fakeKey(h.r.desc.targetType, apProjectID)] = true
				_, state := h.value(apProjectID+"/"+apUserID, apProjectID, apUserID, "read")

				got, d := h.read(state)
				if scenario == "gone" {
					mustOK(t, d)
					if !got.Raw.IsNull() {
						t.Fatal("expected resource removed from state")
					}
					return
				}
				if !d.HasError() {
					t.Fatal("expected an error")
				}
				if got.Raw.IsNull() {
					t.Fatal("expected resource to stay in state")
				}
			})
		}
	}
}

func TestAccessPolicyResourceRejectsUnsupportedPermission(t *testing.T) {
	fake := newFakeAccessPolicies()
	fake.set("secret", apProjectID, sdk.AccessPolicies{Users: []sdk.AccessPolicyEntry{{GranteeID: apUserID, Write: true}}})
	h := newAPHarness(t, "secret_user_access", fake)
	_, state := h.value(apProjectID+"/"+apUserID, apProjectID, apUserID, "read")
	if _, d := h.read(state); !diagsContain(d, "Unsupported access policy") {
		t.Fatalf("expected unsupported policy error, got %v", d)
	}
}

func TestAccessPolicyResourceMachineAccountTargetFields(t *testing.T) {
	fake := newFakeAccessPolicies()
	h := newAPHarness(t, "machine_account_group_access", fake)
	_, d := h.create(apProjectID, apGroupID, "read_write")
	mustOK(t, d)
	last := fake.puts[len(fake.puts)-1]
	if last.Users == nil || len(last.Groups) != 1 || len(last.MachineAccounts) != 0 {
		t.Fatalf("machine account targets take users and groups only, got %+v", last)
	}
}

func TestAccessPolicyResourceConcurrentGrantsToSameTarget(t *testing.T) {
	fake := newFakeAccessPolicies()
	fake.getDelay = 2 * time.Millisecond
	users := newAPHarness(t, "project_user_access", fake)
	groups := newAPHarness(t, "project_group_access", fake)

	const n = 20
	var wg sync.WaitGroup
	errs := make(chan diag.Diagnostics, 2*n)
	for i := 0; i < n; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			_, d := users.create(apProjectID, uuid.NewString(), "read")
			errs <- d
		}()
		go func() {
			defer wg.Done()
			_, d := groups.create(apProjectID, uuid.NewString(), "read_write")
			errs <- d
		}()
	}
	wg.Wait()
	close(errs)
	for d := range errs {
		mustOK(t, d)
	}
	stored := fake.get("project", apProjectID)
	if len(stored.Users) != n || len(stored.Groups) != n {
		t.Fatalf("lost updates: %d users, %d groups, want %d each", len(stored.Users), len(stored.Groups), n)
	}
}

func TestAccessPolicyResourceImportState(t *testing.T) {
	h := newAPHarness(t, "project_machine_account_access", newFakeAccessPolicies())
	importState := func(id string) (tfsdk.State, diag.Diagnostics) {
		resp := resource.ImportStateResponse{State: h.emptyState()}
		h.r.ImportState(context.Background(), resource.ImportStateRequest{ID: id}, &resp)
		return resp.State, resp.Diagnostics
	}

	state, d := importState(apProjectID + "/" + apUserID)
	mustOK(t, d)
	if attr(t, state, "project_id") != apProjectID || attr(t, state, "machine_account_id") != apUserID {
		t.Fatalf("import did not split the ID")
	}
	for name, in := range nonCanonicalTestIDs {
		state, d := importState(in + "/" + strings.ToUpper(apUserID))
		mustOK(t, d)
		if got := attr(t, state, "id"); got != canonicalTestID+"/"+apUserID {
			t.Errorf("%s: imported id %q", name, got)
		}
		if attr(t, state, "project_id") != canonicalTestID || attr(t, state, "machine_account_id") != apUserID {
			t.Errorf("%s: attributes not canonicalised", name)
		}
	}
	for _, bad := range []string{apProjectID, apProjectID + "/", "x/" + apUserID, apProjectID + "/" + apUserID + "/x"} {
		if _, d := importState(bad); !diagsContain(d, "Invalid import ID") {
			t.Errorf("%q: expected invalid import ID, got %v", bad, d)
		}
	}
}

func TestAccessPolicyResourceSchemaRejectsNonCanonicalIDs(t *testing.T) {
	for _, d := range accessPolicyDescriptors {
		r := &accessPolicyResource{desc: d}
		var resp resource.SchemaResponse
		r.Schema(context.Background(), resource.SchemaRequest{}, &resp)
		for _, attrName := range []string{d.targetAttr, d.granteeAttr} {
			a := resp.Schema.Attributes[attrName].(schemaStringAttribute)
			for name, in := range nonCanonicalTestIDs {
				vr := &validator.StringResponse{}
				for _, v := range a.StringValidators() {
					v.ValidateString(context.Background(), validator.StringRequest{Path: path.Root(attrName), ConfigValue: types.StringValue(in)}, vr)
				}
				if !vr.Diagnostics.HasError() {
					t.Errorf("%s.%s: %s form accepted", d.typeSuffix, attrName, name)
				}
			}
		}
	}
}

type schemaStringAttribute interface {
	StringValidators() []validator.String
}

func TestAccessPolicyResourcesRegistered(t *testing.T) {
	names := map[string]bool{}
	for _, f := range accessPolicyResources() {
		var resp resource.MetadataResponse
		f().Metadata(context.Background(), resource.MetadataRequest{ProviderTypeName: "bitwarden-secrets"}, &resp)
		names[resp.TypeName] = true
	}
	for _, target := range []string{"project", "machine_account", "secret"} {
		for _, grantee := range []string{"user", "group", "machine_account"} {
			name := fmt.Sprintf("bitwarden-secrets_%s_%s_access", target, grantee)
			want := !(target == "machine_account" && grantee == "machine_account")
			if names[name] != want {
				t.Errorf("%s registered = %t, want %t", name, names[name], want)
			}
		}
	}
}

func TestKeyedMutex(t *testing.T) {
	k := newKeyedMutex()
	unlockA := k.Lock("a")
	done := make(chan struct{})
	go func() {
		k.Lock("b")()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("a different key must not block")
	}

	acquired := make(chan struct{})
	go func() {
		k.Lock("a")()
		close(acquired)
	}()
	select {
	case <-acquired:
		t.Fatal("same key acquired while held")
	case <-time.After(20 * time.Millisecond):
	}
	unlockA()
	<-acquired
	if len(k.locks) != 0 {
		t.Fatalf("locks not cleaned up: %d", len(k.locks))
	}
}

func TestAccessPolicyResourceDeleteVerifiesNotFound(t *testing.T) {
	for _, scenario := range []string{"gone", "forbidden", "listed"} {
		t.Run(scenario, func(t *testing.T) {
			fake := newFakeAccessPolicies()
			projects := &fakeProjects{listResponse: &sdk.ProjectsResponse{}}
			switch scenario {
			case "forbidden":
				projects.listErr = errors.New("API error: Received error message from server: [404 Not Found] ")
			case "listed":
				projects.listResponse.Data = []sdk.ProjectResponse{{ID: apProjectID}}
			}
			h := newAPHarness(t, "project_user_access", fake)
			h.r.client = &mockClient{projects: projects, accessPolicies: fake}
			fake.missing[fakeKey(h.r.desc.targetType, apProjectID)] = true
			_, state := h.value(apProjectID+"/"+apUserID, apProjectID, apUserID, "read")

			d := h.delete(state)
			if scenario == "gone" {
				mustOK(t, d)
				return
			}
			if !d.HasError() {
				t.Fatal("expected an error so the grant stays in state")
			}
		})
	}
}
