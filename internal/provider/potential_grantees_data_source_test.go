package provider

import (
	"context"
	"testing"

	sdk "github.com/bitwarden/sdk-go/v2"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func TestPotentialGranteesDataSource(t *testing.T) {
	ctx := context.Background()
	fake := newFakeAccessPolicies()
	email := "jane.doe@example.com"
	name := "Jane Doe"
	fake.grantees = map[string][]sdk.PotentialGranteeResponse{
		"machineAccounts": {{ID: apUserID, Type: "serviceAccount", Name: &name}},
		"people":          {{ID: apUserID, Type: "user", Name: &name, Email: &email}},
	}

	d := NewPotentialGranteesDataSource()
	var cfgResp datasource.ConfigureResponse
	d.(datasource.DataSourceWithConfigure).Configure(ctx, datasource.ConfigureRequest{ProviderData: BitwardenSecretsManagerProviderDataStruct{
		bitwardenClient: &mockClient{accessPolicies: fake},
		organizationId:  testMemberOrganizationID,
	}}, &cfgResp)
	mustOK(t, cfgResp.Diagnostics)

	var schemaResp datasource.SchemaResponse
	d.Schema(ctx, datasource.SchemaRequest{}, &schemaResp)
	objType := schemaResp.Schema.Type().TerraformType(ctx).(tftypes.Object)
	config := tftypes.NewValue(objType, map[string]tftypes.Value{
		"organization_id": tftypes.NewValue(tftypes.String, nil),
		"type":            tftypes.NewValue(tftypes.String, "machine_accounts"),
		"grantees":        tftypes.NewValue(objType.AttributeTypes["grantees"], nil),
	})
	resp := datasource.ReadResponse{State: tfsdk.State{Schema: schemaResp.Schema, Raw: tftypes.NewValue(objType, nil)}}
	d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config{Schema: schemaResp.Schema, Raw: config}}, &resp)
	mustOK(t, resp.Diagnostics)

	if fake.lastQuery != [2]string{testMemberOrganizationID, "machineAccounts"} {
		t.Fatalf("query = %v", fake.lastQuery)
	}
	var model potentialGranteesModel
	mustOK(t, resp.State.Get(ctx, &model))
	if len(model.Grantees) != 1 || model.Grantees[0].Name.ValueString() != name || !model.Grantees[0].Email.IsNull() {
		t.Fatalf("grantees = %+v", model.Grantees)
	}
	if model.OrganizationID.ValueString() != testMemberOrganizationID {
		t.Fatalf("organization_id = %q", model.OrganizationID.ValueString())
	}
}
