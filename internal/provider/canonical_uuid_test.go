package provider

import (
	"context"
	"strings"
	"testing"

	sdk "github.com/bitwarden/sdk-go/v2"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

const canonicalTestID = "c757671f-1b2c-4d3e-8f90-123456789abc"

var nonCanonicalTestIDs = map[string]string{
	"uppercase": strings.ToUpper(canonicalTestID),
	"braced":    "{" + canonicalTestID + "}",
	"urn":       "urn:uuid:" + canonicalTestID,
	"hex32":     strings.ReplaceAll(canonicalTestID, "-", ""),
}

func TestCanonicalUUID(t *testing.T) {
	for name, in := range nonCanonicalTestIDs {
		got, err := canonicalUUID(in)
		if err != nil || got != canonicalTestID {
			t.Errorf("%s: got %q, %v", name, got, err)
		}
	}
	if _, err := canonicalUUID("not-a-uuid"); err == nil {
		t.Error("expected error for invalid uuid")
	}
}

func TestCanonicalUUIDValidator(t *testing.T) {
	run := func(v types.String) bool {
		resp := &validator.StringResponse{}
		canonicalUUIDValidate().ValidateString(context.Background(), validator.StringRequest{ConfigValue: v}, resp)
		return resp.Diagnostics.HasError()
	}
	if run(types.StringValue(canonicalTestID)) || run(types.StringNull()) || run(types.StringUnknown()) {
		t.Error("canonical, null and unknown values must pass")
	}
	for name, in := range nonCanonicalTestIDs {
		if !run(types.StringValue(in)) {
			t.Errorf("%s: expected error", name)
		}
	}
	if !run(types.StringValue("nope")) {
		t.Error("expected error for invalid uuid")
	}
}

func importedID(t *testing.T, importFn func(context.Context, resource.ImportStateRequest, *resource.ImportStateResponse), schema tfsdk.State, in string) (string, bool) {
	t.Helper()
	ctx := context.Background()
	resp := resource.ImportStateResponse{State: tfsdk.State{Schema: schema.Schema,
		Raw: tftypes.NewValue(schema.Schema.Type().TerraformType(ctx), nil)}}
	importFn(ctx, resource.ImportStateRequest{ID: in}, &resp)
	if resp.Diagnostics.HasError() {
		return "", true
	}
	var id types.String
	resp.State.GetAttribute(ctx, path.Root("id"), &id)
	return id.ValueString(), false
}

func TestImportStateCanonicalisesIDs(t *testing.T) {
	ma, _, maState := newTestMachineAccountResource(t)
	secret := &secretResource{}
	secretState := newTestSecretState(t, secret)
	project := &projectResource{}
	projectState := newTestProjectState(t, project)

	cases := map[string]struct {
		fn    func(context.Context, resource.ImportStateRequest, *resource.ImportStateResponse)
		state tfsdk.State
	}{
		"machine account": {ma.ImportState, maState},
		"secret":          {secret.ImportState, secretState},
		"project":         {project.ImportState, projectState},
	}
	for rname, c := range cases {
		for name, in := range nonCanonicalTestIDs {
			got, failed := importedID(t, c.fn, c.state, in)
			if failed || got != canonicalTestID {
				t.Errorf("%s/%s: got %q failed=%v", rname, name, got, failed)
			}
		}
		if _, failed := importedID(t, c.fn, c.state, "nope"); !failed {
			t.Errorf("%s: expected error for invalid id", rname)
		}
	}
}

func TestSecretResourceImportRejectsOtherOrganization(t *testing.T) {
	ctx := context.Background()
	client := newFakeBitwardenClient()
	client.secrets.getResponse = &sdk.SecretResponse{
		ID: fakeSecretID, Key: "k", Value: "v", OrganizationID: "7b0b187e-0000-4000-8000-000000000001",
	}
	r := &secretResource{bitwardenClient: client, organizationId: fakeOrganizationID}
	state := newTestSecretState(t, r)
	if diags := state.SetAttribute(ctx, path.Root("organization_id"), types.StringNull()); diags.HasError() {
		t.Fatal(diags)
	}

	resp := &resource.ReadResponse{State: state}
	r.Read(ctx, resource.ReadRequest{State: state}, resp)
	if !resp.Diagnostics.HasError() || !strings.Contains(resp.Diagnostics[0].Detail(), fakeOrganizationID) {
		t.Fatalf("expected organization mismatch error, got %v", resp.Diagnostics)
	}

	client.secrets.getResponse.OrganizationID = strings.ToUpper(fakeOrganizationID)
	resp = &resource.ReadResponse{State: state}
	r.Read(ctx, resource.ReadRequest{State: state}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("same organization must import: %v", resp.Diagnostics)
	}
}
