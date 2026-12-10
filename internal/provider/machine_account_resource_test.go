package provider

import (
	"context"
	"strings"
	"testing"

	sdk "github.com/bitwarden/sdk-go/v2"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

const otherOrganizationID = "b4c9d0e1-2222-4a5f-a3dc-da28790657b5"

func newTestMachineAccountResource(t *testing.T) (*machineAccountResource, *fakeMachineAccounts, tfsdk.State) {
	t.Helper()
	fake := newFakeMachineAccounts()
	r := &machineAccountResource{}
	var diags resource.ConfigureResponse
	r.Configure(context.Background(), resource.ConfigureRequest{ProviderData: BitwardenSecretsManagerProviderDataStruct{
		bitwardenClient: &mockClient{machineAccounts: fake},
		organizationId:  testMemberOrganizationID,
	}}, &diags)
	if diags.Diagnostics.HasError() {
		t.Fatalf("configure: %v", diags.Diagnostics)
	}

	var schemaResp resource.SchemaResponse
	r.Schema(context.Background(), resource.SchemaRequest{}, &schemaResp)
	return r, fake, tfsdk.State{Schema: schemaResp.Schema}
}

// machineAccountValue builds a raw object; nil arguments become null, unknown becomes unknown.
func machineAccountValue(id, organizationID, name any) tftypes.Value {
	attr := func(v any) tftypes.Value {
		if v == nil {
			return tftypes.NewValue(tftypes.String, nil)
		}
		return tftypes.NewValue(tftypes.String, v)
	}
	return tftypes.NewValue(tftypes.Object{AttributeTypes: map[string]tftypes.Type{
		"id": tftypes.String, "organization_id": tftypes.String, "name": tftypes.String,
	}}, map[string]tftypes.Value{"id": attr(id), "organization_id": attr(organizationID), "name": attr(name)})
}

func TestMachineAccountResourceLifecycle(t *testing.T) {
	ctx := context.Background()
	r, fake, empty := newTestMachineAccountResource(t)
	s := empty.Schema

	createResp := resource.CreateResponse{State: tfsdk.State{Schema: s}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: s,
		Raw: machineAccountValue(tftypes.UnknownValue, testMemberOrganizationID, "ci")}}, &createResp)
	if createResp.Diagnostics.HasError() {
		t.Fatalf("create: %v", createResp.Diagnostics)
	}
	var created machineAccountResourceModel
	createResp.State.Get(ctx, &created)
	if created.ID.ValueString() == "" || created.OrganizationID.ValueString() != testMemberOrganizationID || created.Name.ValueString() != "ci" {
		t.Fatalf("unexpected state after create: %+v", created)
	}

	updateResp := resource.UpdateResponse{State: tfsdk.State{Schema: s}}
	r.Update(ctx, resource.UpdateRequest{
		Plan:  tfsdk.Plan{Schema: s, Raw: machineAccountValue(created.ID.ValueString(), testMemberOrganizationID, "ci-renamed")},
		State: createResp.State,
	}, &updateResp)
	if updateResp.Diagnostics.HasError() {
		t.Fatalf("update: %v", updateResp.Diagnostics)
	}
	var updated machineAccountResourceModel
	updateResp.State.Get(ctx, &updated)
	if updated.ID != created.ID || updated.Name.ValueString() != "ci-renamed" {
		t.Fatalf("update should rename in place, got %+v", updated)
	}

	readResp := resource.ReadResponse{State: updateResp.State}
	r.Read(ctx, resource.ReadRequest{State: updateResp.State}, &readResp)
	if readResp.Diagnostics.HasError() || readResp.State.Raw.IsNull() {
		t.Fatalf("read: %v", readResp.Diagnostics)
	}

	deleteResp := resource.DeleteResponse{State: updateResp.State}
	r.Delete(ctx, resource.DeleteRequest{State: updateResp.State}, &deleteResp)
	if deleteResp.Diagnostics.HasError() || len(fake.accounts) != 0 {
		t.Fatalf("delete: %v, remaining %v", deleteResp.Diagnostics, fake.accounts)
	}

	goneResp := resource.ReadResponse{State: updateResp.State}
	r.Read(ctx, resource.ReadRequest{State: updateResp.State}, &goneResp)
	if goneResp.Diagnostics.HasError() || !goneResp.State.Raw.IsNull() {
		t.Fatalf("read of deleted account should drop it from state: %v", goneResp.Diagnostics)
	}
}

func TestMachineAccountResourceCreateUsesProviderOrganization(t *testing.T) {
	ctx := context.Background()
	r, fake, empty := newTestMachineAccountResource(t)
	resp := resource.CreateResponse{State: tfsdk.State{Schema: empty.Schema}}
	r.Create(ctx, resource.CreateRequest{Plan: tfsdk.Plan{Schema: empty.Schema,
		Raw: machineAccountValue(tftypes.UnknownValue, tftypes.UnknownValue, "ci")}}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("create: %v", resp.Diagnostics)
	}
	if got := fake.calls[0]; got != "create:"+testMemberOrganizationID+":ci" {
		t.Fatalf("unexpected call %q", got)
	}
}

func TestMachineAccountResourceModifyPlan(t *testing.T) {
	ctx := context.Background()
	r, _, empty := newTestMachineAccountResource(t)
	s := empty.Schema
	const id = "00000000-0000-4000-8000-000000000001"

	tests := []struct {
		name         string
		configOrg    any
		stateOrg     any
		wantPlanOrg  string
		wantReplace  bool
		noPriorState bool
	}{
		{name: "create defaults to provider organization", configOrg: nil, noPriorState: true, wantPlanOrg: testMemberOrganizationID},
		{name: "unchanged default", configOrg: nil, stateOrg: testMemberOrganizationID, wantPlanOrg: testMemberOrganizationID},
		{name: "explicit organization differs from state", configOrg: otherOrganizationID, stateOrg: testMemberOrganizationID, wantPlanOrg: otherOrganizationID, wantReplace: true},
		{name: "removing explicit organization falls back to provider default", configOrg: nil, stateOrg: otherOrganizationID, wantPlanOrg: testMemberOrganizationID, wantReplace: true},
		{name: "case-only difference is not a change", configOrg: nil, stateOrg: "A3B8C9D0-1111-4A5F-A3DC-DA28790657B5", wantPlanOrg: "A3B8C9D0-1111-4A5F-A3DC-DA28790657B5"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			planOrg := tt.configOrg
			if planOrg == nil {
				planOrg = tftypes.UnknownValue
			}
			state := tfsdk.State{Schema: s, Raw: machineAccountValue(id, tt.stateOrg, "ci")}
			planID := any(id)
			if tt.noPriorState {
				state.Raw = tftypes.NewValue(s.Type().TerraformType(ctx), nil)
				planID = tftypes.UnknownValue
			}
			plan := tfsdk.Plan{Schema: s, Raw: machineAccountValue(planID, planOrg, "ci")}
			resp := resource.ModifyPlanResponse{Plan: plan}
			r.ModifyPlan(ctx, resource.ModifyPlanRequest{
				Config: tfsdk.Config{Schema: s, Raw: machineAccountValue(nil, tt.configOrg, "ci")},
				Plan:   plan,
				State:  state,
			}, &resp)
			if resp.Diagnostics.HasError() {
				t.Fatalf("modify plan: %v", resp.Diagnostics)
			}
			var got machineAccountResourceModel
			resp.Plan.Get(ctx, &got)
			if got.OrganizationID.ValueString() != tt.wantPlanOrg {
				t.Errorf("planned organization_id = %q, want %q", got.OrganizationID.ValueString(), tt.wantPlanOrg)
			}
			replace := len(resp.RequiresReplace) == 1 && resp.RequiresReplace[0].Equal(path.Root("organization_id"))
			if replace != tt.wantReplace {
				t.Errorf("RequiresReplace = %v, want replace %v", resp.RequiresReplace, tt.wantReplace)
			}
		})
	}
}

func TestMachineAccountResourceImportUsesID(t *testing.T) {
	ctx := context.Background()
	r, _, empty := newTestMachineAccountResource(t)
	resp := resource.ImportStateResponse{State: tfsdk.State{Schema: empty.Schema,
		Raw: tftypes.NewValue(empty.Schema.Type().TerraformType(ctx), nil)}}
	r.ImportState(ctx, resource.ImportStateRequest{ID: "00000000-0000-4000-8000-000000000009"}, &resp)
	var got machineAccountResourceModel
	resp.State.Get(ctx, &got)
	if resp.Diagnostics.HasError() || got.ID.ValueString() != "00000000-0000-4000-8000-000000000009" {
		t.Fatalf("import: %v %+v", resp.Diagnostics, got)
	}
}

func TestMachineAccountResourceImportCanonicalizesID(t *testing.T) {
	ctx := context.Background()
	r, _, empty := newTestMachineAccountResource(t)
	resp := resource.ImportStateResponse{State: tfsdk.State{Schema: empty.Schema,
		Raw: tftypes.NewValue(empty.Schema.Type().TerraformType(ctx), nil)}}
	r.ImportState(ctx, resource.ImportStateRequest{ID: " 00000000-0000-4000-8000-00000000ABCD\n"}, &resp)
	var got machineAccountResourceModel
	resp.State.Get(ctx, &got)
	if resp.Diagnostics.HasError() || got.ID.ValueString() != "00000000-0000-4000-8000-00000000abcd" {
		t.Fatalf("import: %v %+v", resp.Diagnostics, got)
	}
}

func TestMachineAccountResourceReadRejectsImportFromOtherOrganization(t *testing.T) {
	ctx := context.Background()
	r, fake, empty := newTestMachineAccountResource(t)
	s := empty.Schema
	const id = "00000000-0000-4000-8000-000000000001"
	fake.accounts[id] = sdk.MachineAccountResponse{ID: id, OrganizationID: otherOrganizationID, Name: "foreign"}

	imported := tfsdk.State{Schema: s, Raw: machineAccountValue(id, nil, nil)}
	resp := resource.ReadResponse{State: imported}
	r.Read(ctx, resource.ReadRequest{State: imported}, &resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("importing an account from another organization must fail")
	}

	fake.accounts[id] = sdk.MachineAccountResponse{ID: id, OrganizationID: strings.ToUpper(testMemberOrganizationID), Name: "own"}
	resp = resource.ReadResponse{State: imported}
	r.Read(ctx, resource.ReadRequest{State: imported}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("import with a case-different organization must succeed: %v", resp.Diagnostics)
	}
}

func TestMachineAccountResourceDeleteHandlesEmptyAndPerItemErrors(t *testing.T) {
	ctx := context.Background()
	const id = "00000000-0000-4000-8000-000000000001"
	itemErr := "access denied"
	cases := map[string]*sdk.MachineAccountsDeleteResponse{
		"empty response": {Data: []sdk.MachineAccountDeleteResponse{}},
		"item error":     {Data: []sdk.MachineAccountDeleteResponse{{ID: id, Error: &itemErr}}},
	}
	for name, response := range cases {
		t.Run(name, func(t *testing.T) {
			r, fake, empty := newTestMachineAccountResource(t)
			fake.accounts[id] = sdk.MachineAccountResponse{ID: id, OrganizationID: testMemberOrganizationID, Name: "ci"}
			fake.deleteResponse = response
			state := tfsdk.State{Schema: empty.Schema, Raw: machineAccountValue(id, testMemberOrganizationID, "ci")}
			resp := resource.DeleteResponse{State: state}
			r.Delete(ctx, resource.DeleteRequest{State: state}, &resp)
			if !resp.Diagnostics.HasError() || resp.State.Raw.IsNull() {
				t.Fatalf("delete must fail and keep state, errors=%v", resp.Diagnostics)
			}
		})
	}
}

func TestMachineAccountResourceUnreachableOrganizationKeepsState(t *testing.T) {
	ctx := context.Background()
	r, fake, empty := newTestMachineAccountResource(t)
	s := empty.Schema
	const id = "00000000-0000-4000-8000-000000000001"
	state := tfsdk.State{Schema: s, Raw: machineAccountValue(id, testMemberOrganizationID, "ci")}

	// A disabled organization, a member without Secrets Manager access and an
	// api_url that points at Identity all answer 404 for every request.
	fake.listErr = errFakeNotFound

	readResp := resource.ReadResponse{State: state}
	r.Read(ctx, resource.ReadRequest{State: state}, &readResp)
	if !readResp.Diagnostics.HasError() || readResp.State.Raw.IsNull() {
		t.Fatalf("read must fail and keep state, errors=%v null=%v", readResp.Diagnostics, readResp.State.Raw.IsNull())
	}

	deleteResp := resource.DeleteResponse{State: state}
	r.Delete(ctx, resource.DeleteRequest{State: state}, &deleteResp)
	if !deleteResp.Diagnostics.HasError() || deleteResp.State.Raw.IsNull() {
		t.Fatalf("delete must fail and keep state, errors=%v", deleteResp.Diagnostics)
	}

	fake.listErr = nil
	readResp = resource.ReadResponse{State: state}
	r.Read(ctx, resource.ReadRequest{State: state}, &readResp)
	if readResp.Diagnostics.HasError() || !readResp.State.Raw.IsNull() {
		t.Fatalf("read of a deleted account in a reachable organization should drop it: %v", readResp.Diagnostics)
	}
}
