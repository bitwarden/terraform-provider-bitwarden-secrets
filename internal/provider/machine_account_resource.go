package provider

import (
	"context"
	"fmt"
	"strings"

	sdk "github.com/bitwarden/sdk-go/v2"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = &machineAccountResource{}
	_ resource.ResourceWithConfigure   = &machineAccountResource{}
	_ resource.ResourceWithImportState = &machineAccountResource{}
	_ resource.ResourceWithModifyPlan  = &machineAccountResource{}
)

func NewMachineAccountResource() resource.Resource {
	return &machineAccountResource{}
}

type machineAccountResource struct {
	bitwardenClient smClient
	organizationId  string
}

type machineAccountResourceModel struct {
	ID             types.String `tfsdk:"id"`
	OrganizationID types.String `tfsdk:"organization_id"`
	Name           types.String `tfsdk:"name"`
}

// machineAccountProviderData unpacks the data the provider hands to resources and
// ephemeral resources. ok is false when the provider is not configured yet.
func machineAccountProviderData(providerData any, diags *diag.Diagnostics) (smClient, string, bool) {
	if providerData == nil {
		return nil, "", false
	}
	data, ok := providerData.(BitwardenSecretsManagerProviderDataStruct)
	if !ok {
		diags.AddError(
			"Unexpected Configure Type",
			fmt.Sprintf("Expected BitwardenSecretsManagerProviderDataStruct, got: %T. Please report this issue to the provider developers.", providerData),
		)
		return nil, "", false
	}
	if data.bitwardenClient == nil {
		diags.AddError("Client Not Initialized", "The Bitwarden client was not properly initialized.")
		return nil, "", false
	}
	return data.bitwardenClient, data.organizationId, true
}

func (r *machineAccountResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_machine_account"
}

func (r *machineAccountResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a machine account in Bitwarden Secrets Manager. Requires member sign-in. " +
			"Use the bitwarden-secrets_machine_account_access_token ephemeral resource to issue access tokens; token values never land in state.",
		MarkdownDescription: "Manages a machine account in Bitwarden Secrets Manager. Requires `member_sign_in` in the provider configuration. " +
			"Use the `bitwarden-secrets_machine_account_access_token` ephemeral resource to issue access tokens; token values never land in state.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "The `ID` of the machine account.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"organization_id": schema.StringAttribute{
				MarkdownDescription: "The `ID` of the organization that owns the machine account. Defaults to the provider's `organization_id`. Changing it replaces the machine account.",
				Optional:            true,
				Computed:            true,
				Validators:          []validator.String{stringUUIDValidate()},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "The name of the machine account. Can be changed in place.",
				Required:            true,
			},
		},
	}
}

func (r *machineAccountResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	client, organizationID, ok := machineAccountProviderData(req.ProviderData, &resp.Diagnostics)
	if !ok {
		return
	}
	r.bitwardenClient = client
	r.organizationId = organizationID
}

// ModifyPlan fills in the provider's organization and replaces the machine
// account when the effective organization changes. An attribute-level
// RequiresReplace can't see the provider default.
func (r *machineAccountResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}

	var configOrganization types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("organization_id"), &configOrganization)...)
	if resp.Diagnostics.HasError() {
		return
	}

	planned := configOrganization
	if configOrganization.IsNull() {
		if r.organizationId == "" {
			return
		}
		planned = types.StringValue(r.organizationId)
	}

	var stateOrganization types.String
	if !req.State.Raw.IsNull() {
		resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("organization_id"), &stateOrganization)...)
		if resp.Diagnostics.HasError() {
			return
		}
	}

	if !planned.IsUnknown() && !stateOrganization.IsNull() {
		if strings.EqualFold(stateOrganization.ValueString(), planned.ValueString()) {
			// Keep the server's casing so a case-only difference doesn't show as a change.
			planned = stateOrganization
		} else {
			resp.RequiresReplace = append(resp.RequiresReplace, path.Root("organization_id"))
		}
	}

	resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("organization_id"), planned)...)
}

func (r *machineAccountResource) requireClient(diags *diag.Diagnostics) bool {
	if r.bitwardenClient == nil {
		diags.AddError("Client Not Initialized", "The Bitwarden client was not properly initialized.")
		return false
	}
	return true
}

func (r *machineAccountResource) confirmGone(id, organizationID string) (bool, error) {
	if organizationID == "" {
		organizationID = r.organizationId
	}
	return confirmGone("machine account", id, func() ([]string, error) {
		list, err := r.bitwardenClient.MachineAccounts().List(organizationID)
		if err != nil || list == nil {
			return nil, err
		}
		ids := make([]string, 0, len(list.Data))
		for _, account := range list.Data {
			ids = append(ids, account.ID)
		}
		return ids, nil
	})
}

func machineAccountToModel(machineAccount *sdk.MachineAccountResponse) machineAccountResourceModel {
	return machineAccountResourceModel{
		ID:             types.StringValue(machineAccount.ID),
		OrganizationID: types.StringValue(machineAccount.OrganizationID),
		Name:           types.StringValue(machineAccount.Name),
	}
}

func (r *machineAccountResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan machineAccountResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() || !r.requireClient(&resp.Diagnostics) {
		return
	}

	organizationID := plan.OrganizationID.ValueString()
	if plan.OrganizationID.IsNull() || plan.OrganizationID.IsUnknown() {
		organizationID = r.organizationId
	}

	machineAccount, err := r.bitwardenClient.MachineAccounts().Create(organizationID, plan.Name.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to Create Machine Account", err.Error())
		return
	}

	state := machineAccountToModel(machineAccount)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *machineAccountResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state machineAccountResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() || !r.requireClient(&resp.Diagnostics) {
		return
	}

	machineAccount, err := r.bitwardenClient.MachineAccounts().Get(state.ID.ValueString())
	if err != nil {
		if isNotFoundError(err) {
			gone, verifyErr := r.confirmGone(state.ID.ValueString(), state.OrganizationID.ValueString())
			if verifyErr != nil {
				resp.Diagnostics.AddError("Unable to Read Machine Account with id: "+state.ID.ValueString(), verifyErr.Error())
				return
			}
			if gone {
				resp.State.RemoveResource(ctx)
				return
			}
		}
		resp.Diagnostics.AddError("Unable to Read Machine Account with id: "+state.ID.ValueString(), err.Error())
		return
	}

	// Only an import (no organization in state yet) is checked, so existing accounts keep
	// refreshing whatever organization the provider is configured with.
	if state.OrganizationID.IsNull() && !strings.EqualFold(machineAccount.OrganizationID, r.organizationId) {
		resp.Diagnostics.AddError(
			"Machine Account Belongs to a Different Organization",
			fmt.Sprintf("The machine account with id %s belongs to organization %s, but the provider is configured for organization %s.", machineAccount.ID, machineAccount.OrganizationID, r.organizationId),
		)
		return
	}

	state = machineAccountToModel(machineAccount)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *machineAccountResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state machineAccountResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() || !r.requireClient(&resp.Diagnostics) {
		return
	}

	machineAccount, err := r.bitwardenClient.MachineAccounts().Update(
		state.ID.ValueString(), state.OrganizationID.ValueString(), plan.Name.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to Update Machine Account", err.Error())
		return
	}

	updated := machineAccountToModel(machineAccount)
	resp.Diagnostics.Append(resp.State.Set(ctx, &updated)...)
}

func (r *machineAccountResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state machineAccountResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() || !r.requireClient(&resp.Diagnostics) {
		return
	}

	deleteResponse, err := r.bitwardenClient.MachineAccounts().Delete([]string{state.ID.ValueString()})
	if err != nil {
		if isNotFoundError(err) {
			gone, verifyErr := r.confirmGone(state.ID.ValueString(), state.OrganizationID.ValueString())
			if verifyErr != nil {
				resp.Diagnostics.AddError("Unable to Delete Machine Account", verifyErr.Error())
				return
			}
			if gone {
				return
			}
		}
		resp.Diagnostics.AddError("Unable to Delete Machine Account", err.Error())
		return
	}
	if deleteResponse == nil || len(deleteResponse.Data) == 0 {
		resp.Diagnostics.AddError("Unable to Delete Machine Account", "The server returned an empty delete response.")
		return
	}
	if deleteResponse.Data[0].Error != nil {
		resp.Diagnostics.AddError("Unable to Delete Machine Account", *deleteResponse.Data[0].Error)
	}
}

func (r *machineAccountResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	id, err := canonicalUUID(req.ID)
	if err != nil {
		resp.Diagnostics.AddError(
			"Invalid Import ID",
			fmt.Sprintf("The import ID must be the UUID of a machine account, got: %q", req.ID),
		)
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), id)...)
}
