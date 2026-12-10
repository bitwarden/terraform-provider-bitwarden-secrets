package provider

import (
	"context"
	"fmt"
	"strings"

	sdk "github.com/bitwarden/sdk-go/v2"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = &accessPolicyResource{}
	_ resource.ResourceWithConfigure   = &accessPolicyResource{}
	_ resource.ResourceWithImportState = &accessPolicyResource{}
)

const (
	accessPolicyTargetProject        = "project"
	accessPolicyTargetMachineAccount = "machineAccount"
	accessPolicyTargetSecret         = "secret"

	accessPolicyGranteeUsers           = "users"
	accessPolicyGranteeGroups          = "groups"
	accessPolicyGranteeMachineAccounts = "machineAccounts"

	accessPolicyPermissionRead      = "read"
	accessPolicyPermissionReadWrite = "read_write"
)

// accessPolicyDescriptor describes one kind of grant: a grantee kind on a target type.
type accessPolicyDescriptor struct {
	typeSuffix   string
	targetType   string
	targetAttr   string
	targetLabel  string
	granteeKind  string
	granteeAttr  string
	granteeLabel string
}

var accessPolicyDescriptors = []accessPolicyDescriptor{
	{"project_user_access", accessPolicyTargetProject, "project_id", "project", accessPolicyGranteeUsers, "organization_user_id", "organization member"},
	{"project_group_access", accessPolicyTargetProject, "project_id", "project", accessPolicyGranteeGroups, "group_id", "group"},
	{"project_machine_account_access", accessPolicyTargetProject, "project_id", "project", accessPolicyGranteeMachineAccounts, "machine_account_id", "machine account"},
	{"machine_account_user_access", accessPolicyTargetMachineAccount, "machine_account_id", "machine account", accessPolicyGranteeUsers, "organization_user_id", "organization member"},
	{"machine_account_group_access", accessPolicyTargetMachineAccount, "machine_account_id", "machine account", accessPolicyGranteeGroups, "group_id", "group"},
	{"secret_user_access", accessPolicyTargetSecret, "secret_id", "secret", accessPolicyGranteeUsers, "organization_user_id", "organization member"},
	{"secret_group_access", accessPolicyTargetSecret, "secret_id", "secret", accessPolicyGranteeGroups, "group_id", "group"},
	{"secret_machine_account_access", accessPolicyTargetSecret, "secret_id", "secret", accessPolicyGranteeMachineAccounts, "machine_account_id", "machine account"},
}

func accessPolicyResourceFactory(d accessPolicyDescriptor) func() resource.Resource {
	return func() resource.Resource { return &accessPolicyResource{desc: d} }
}

type accessPolicyResource struct {
	desc           accessPolicyDescriptor
	client         smClient
	organizationID string
}

type accessPolicyGrant struct {
	id, targetID, granteeID, permission string
}

func (r *accessPolicyResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_" + r.desc.typeSuffix
}

func (r *accessPolicyResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	d := r.desc
	description := fmt.Sprintf(
		"Grants one %[1]s access to a %[2]s. Each grant is its own resource, so grants managed elsewhere on the same %[2]s are left alone. "+
			"Import with `<%[3]s>/<%[4]s>`.\n\n"+
			"The API replaces a %[2]s's whole access policy set, so the provider serializes changes to the same %[2]s within one run. "+
			"Separate runs (or other tools) changing the same %[2]s at the same time are not protected and can overwrite each other.",
		d.granteeLabel, d.targetLabel, d.targetAttr, d.granteeAttr)
	permissionDescription := "`read` or `read_write`. Updated in place."
	permissions := []string{accessPolicyPermissionRead, accessPolicyPermissionReadWrite}
	if d.targetType == accessPolicyTargetMachineAccount {
		// The server rejects read-only people access to a machine account.
		permissionDescription = "Must be `read_write`; the server does not accept read-only access to a machine account."
		permissions = []string{accessPolicyPermissionReadWrite}
	}
	resp.Schema = schema.Schema{
		MarkdownDescription: description,
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: fmt.Sprintf("`<%s>/<%s>`.", d.targetAttr, d.granteeAttr),
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			d.targetAttr: schema.StringAttribute{
				MarkdownDescription: fmt.Sprintf("ID of the %s to grant access to. Changing it replaces the grant.", d.targetLabel),
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Validators:          []validator.String{canonicalUUIDValidate()},
			},
			d.granteeAttr: schema.StringAttribute{
				MarkdownDescription: fmt.Sprintf("ID of the %s receiving access. Changing it replaces the grant.", d.granteeLabel),
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Validators:          []validator.String{canonicalUUIDValidate()},
			},
			"permission": schema.StringAttribute{
				MarkdownDescription: permissionDescription,
				Required:            true,
				Validators: []validator.String{
					stringvalidator.OneOf(permissions...),
				},
			},
		},
	}
}

func (r *accessPolicyResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	data, ok := req.ProviderData.(BitwardenSecretsManagerProviderDataStruct)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Resource Configure Type",
			fmt.Sprintf("Expected BitwardenSecretsManagerProviderDataStruct, got: %T. Please report this issue to the provider developers.", req.ProviderData))
		return
	}
	if data.bitwardenClient == nil {
		resp.Diagnostics.AddError("Client Not Initialized", "The Bitwarden client was not properly initialized.")
		return
	}
	r.client = data.bitwardenClient
	r.organizationID = data.organizationId
}

func (r *accessPolicyResource) readGrant(ctx context.Context, getAttr func(context.Context, path.Path, any) diag.Diagnostics) (accessPolicyGrant, diag.Diagnostics) {
	var diags diag.Diagnostics
	var id, target, grantee, permission types.String
	diags.Append(getAttr(ctx, path.Root("id"), &id)...)
	diags.Append(getAttr(ctx, path.Root(r.desc.targetAttr), &target)...)
	diags.Append(getAttr(ctx, path.Root(r.desc.granteeAttr), &grantee)...)
	diags.Append(getAttr(ctx, path.Root("permission"), &permission)...)
	return accessPolicyGrant{
		id:         id.ValueString(),
		targetID:   target.ValueString(),
		granteeID:  grantee.ValueString(),
		permission: permission.ValueString(),
	}, diags
}

func (r *accessPolicyResource) writeGrant(ctx context.Context, state *tfsdk.State, g accessPolicyGrant) diag.Diagnostics {
	var diags diag.Diagnostics
	diags.Append(state.SetAttribute(ctx, path.Root("id"), g.targetID+"/"+g.granteeID)...)
	diags.Append(state.SetAttribute(ctx, path.Root(r.desc.targetAttr), g.targetID)...)
	diags.Append(state.SetAttribute(ctx, path.Root(r.desc.granteeAttr), g.granteeID)...)
	diags.Append(state.SetAttribute(ctx, path.Root("permission"), g.permission)...)
	return diags
}

func (r *accessPolicyResource) lock(targetID string) func() {
	return lockAccessPolicyTarget(r.desc.targetType, targetID)
}

func (r *accessPolicyResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	g, diags := r.readGrant(ctx, req.Plan.GetAttribute)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	unlock := r.lock(g.targetID)
	defer unlock()

	policies, err := r.getPolicies(g.targetID)
	if err != nil {
		resp.Diagnostics.AddError("Error reading access policies", r.errorDetail(g, err))
		return
	}
	entries := r.desc.entries(policies)
	if i := findAccessPolicyEntry(entries, g.granteeID); i >= 0 {
		resp.Diagnostics.AddError("Grant already exists", fmt.Sprintf(
			"The %s %s already has access to %s %s. Import it with ID %q instead of creating it.",
			r.desc.granteeLabel, g.granteeID, r.desc.targetLabel, g.targetID, g.targetID+"/"+g.granteeID))
		return
	}
	entry, _ := accessPolicyEntryFor(g.granteeID, g.permission)
	r.desc.setEntries(policies, append(entries, entry))

	if !r.put(g, policies, &resp.Diagnostics, true) {
		return
	}
	resp.Diagnostics.Append(r.writeGrant(ctx, &resp.State, g)...)
}

func (r *accessPolicyResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	g, diags := r.readGrant(ctx, req.State.GetAttribute)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	policies, err := r.getPolicies(g.targetID)
	if err != nil {
		if isNotFoundError(err) {
			gone, verifyErr := r.targetGone(g.targetID)
			if verifyErr != nil {
				resp.Diagnostics.AddError("Error reading access policies", r.errorDetail(g, verifyErr))
				return
			}
			if gone {
				resp.State.RemoveResource(ctx)
				return
			}
		}
		resp.Diagnostics.AddError("Error reading access policies", r.errorDetail(g, err))
		return
	}
	entries := r.desc.entries(policies)
	i := findAccessPolicyEntry(entries, g.granteeID)
	if i < 0 {
		resp.State.RemoveResource(ctx)
		return
	}
	permission, err := accessPolicyPermission(entries[i])
	if err != nil {
		resp.Diagnostics.AddError("Unsupported access policy", r.errorDetail(g, err))
		return
	}
	g.permission = permission
	resp.Diagnostics.Append(r.writeGrant(ctx, &resp.State, g)...)
}

func (r *accessPolicyResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	g, diags := r.readGrant(ctx, req.Plan.GetAttribute)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	unlock := r.lock(g.targetID)
	defer unlock()

	policies, err := r.getPolicies(g.targetID)
	if err != nil {
		resp.Diagnostics.AddError("Error reading access policies", r.errorDetail(g, err))
		return
	}
	entries := r.desc.entries(policies)
	i := findAccessPolicyEntry(entries, g.granteeID)
	if i < 0 {
		resp.Diagnostics.AddError("Grant no longer exists", fmt.Sprintf(
			"The %s %s no longer has access to %s %s. Refresh and apply again to recreate it.",
			r.desc.granteeLabel, g.granteeID, r.desc.targetLabel, g.targetID))
		return
	}
	entry, _ := accessPolicyEntryFor(entries[i].GranteeID, g.permission)
	entries[i] = entry
	r.desc.setEntries(policies, entries)

	if !r.put(g, policies, &resp.Diagnostics, true) {
		return
	}
	resp.Diagnostics.Append(r.writeGrant(ctx, &resp.State, g)...)
}

func (r *accessPolicyResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	g, diags := r.readGrant(ctx, req.State.GetAttribute)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	unlock := r.lock(g.targetID)
	defer unlock()

	policies, err := r.getPolicies(g.targetID)
	if err != nil {
		if isNotFoundError(err) {
			gone, verifyErr := r.targetGone(g.targetID)
			if verifyErr != nil {
				resp.Diagnostics.AddError("Error reading access policies", r.errorDetail(g, verifyErr))
				return
			}
			if gone {
				return
			}
		}
		resp.Diagnostics.AddError("Error reading access policies", r.errorDetail(g, err))
		return
	}
	entries := r.desc.entries(policies)
	i := findAccessPolicyEntry(entries, g.granteeID)
	if i < 0 {
		return
	}
	r.desc.setEntries(policies, append(entries[:i:i], entries[i+1:]...))
	r.put(g, policies, &resp.Diagnostics, false)
}

// put writes the full policy set and checks the returned set reflects the change, so a
// server that ignores a field fails loudly instead of leaving state out of sync.
func (r *accessPolicyResource) put(g accessPolicyGrant, policies *sdk.AccessPolicies, diags *diag.Diagnostics, wantPresent bool) bool {
	r.desc.fillApplicable(policies)
	result, err := r.client.AccessPolicies().Put(r.desc.targetType, g.targetID, *policies)
	if err != nil {
		diags.AddError("Error updating access policies", r.errorDetail(g, err))
		return false
	}
	if result == nil {
		diags.AddError("Error updating access policies", r.errorDetail(g, fmt.Errorf("empty response")))
		return false
	}
	entries := r.desc.entries(result)
	i := findAccessPolicyEntry(entries, g.granteeID)
	switch {
	case !wantPresent && i >= 0:
		diags.AddError("Access policy not removed", r.errorDetail(g, fmt.Errorf("the grant is still present after the update")))
		return false
	case wantPresent && i < 0:
		diags.AddError("Access policy not saved", r.errorDetail(g, fmt.Errorf("the grant is missing after the update")))
		return false
	case wantPresent:
		permission, err := accessPolicyPermission(entries[i])
		if err != nil || permission != g.permission {
			diags.AddError("Access policy not saved", r.errorDetail(g,
				fmt.Errorf("the server returned permission %q, expected %q", permission, g.permission)))
			return false
		}
	}
	return true
}

func (r *accessPolicyResource) targetGone(targetID string) (bool, error) {
	return confirmGone(r.desc.targetLabel, targetID, func() ([]string, error) {
		var ids []string
		switch r.desc.targetType {
		case accessPolicyTargetProject:
			list, err := r.client.Projects().List(r.organizationID)
			if err != nil || list == nil {
				return nil, err
			}
			for _, v := range list.Data {
				ids = append(ids, v.ID)
			}
		case accessPolicyTargetSecret:
			list, err := r.client.Secrets().List(r.organizationID)
			if err != nil || list == nil {
				return nil, err
			}
			for _, v := range list.Data {
				ids = append(ids, v.ID)
			}
		case accessPolicyTargetMachineAccount:
			list, err := r.client.MachineAccounts().List(r.organizationID)
			if err != nil || list == nil {
				return nil, err
			}
			for _, v := range list.Data {
				ids = append(ids, v.ID)
			}
		default:
			return nil, fmt.Errorf("unknown target type %q", r.desc.targetType)
		}
		return ids, nil
	})
}

func (r *accessPolicyResource) getPolicies(targetID string) (*sdk.AccessPolicies, error) {
	policies, err := r.client.AccessPolicies().Get(r.desc.targetType, targetID)
	if err == nil && policies == nil {
		policies = &sdk.AccessPolicies{}
	}
	return policies, err
}

func (r *accessPolicyResource) errorDetail(g accessPolicyGrant, err error) string {
	return fmt.Sprintf("%s %s, %s %s: %s", r.desc.targetLabel, g.targetID, r.desc.granteeLabel, g.granteeID, err)
}

func (r *accessPolicyResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	rawTarget, rawGrantee, ok := strings.Cut(req.ID, "/")
	targetID, targetErr := canonicalUUID(rawTarget)
	granteeID, granteeErr := canonicalUUID(rawGrantee)
	if !ok || targetErr != nil || granteeErr != nil {
		resp.Diagnostics.AddError("Invalid import ID", fmt.Sprintf(
			"Expected <%s>/<%s> with both parts UUIDs, got %q.", r.desc.targetAttr, r.desc.granteeAttr, req.ID))
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), targetID+"/"+granteeID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(r.desc.targetAttr), targetID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(r.desc.granteeAttr), granteeID)...)
}

func (d accessPolicyDescriptor) field(p *sdk.AccessPolicies, kind string) *[]sdk.AccessPolicyEntry {
	switch kind {
	case accessPolicyGranteeUsers:
		return &p.Users
	case accessPolicyGranteeGroups:
		return &p.Groups
	default:
		return &p.MachineAccounts
	}
}

func (d accessPolicyDescriptor) entries(p *sdk.AccessPolicies) []sdk.AccessPolicyEntry {
	if p == nil {
		return nil
	}
	return *d.field(p, d.granteeKind)
}

func (d accessPolicyDescriptor) setEntries(p *sdk.AccessPolicies, entries []sdk.AccessPolicyEntry) {
	*d.field(p, d.granteeKind) = entries
}

// fillApplicable turns nil lists into empty ones because the SDK requires every list and a nil
// slice is sent as null.
func (d accessPolicyDescriptor) fillApplicable(p *sdk.AccessPolicies) {
	for _, kind := range []string{accessPolicyGranteeUsers, accessPolicyGranteeGroups, accessPolicyGranteeMachineAccounts} {
		if f := d.field(p, kind); *f == nil {
			*f = []sdk.AccessPolicyEntry{}
		}
	}
}

func findAccessPolicyEntry(entries []sdk.AccessPolicyEntry, granteeID string) int {
	for i, e := range entries {
		if strings.EqualFold(e.GranteeID, granteeID) {
			return i
		}
	}
	return -1
}

func accessPolicyEntryFor(granteeID, permission string) (sdk.AccessPolicyEntry, error) {
	switch permission {
	case accessPolicyPermissionRead:
		return sdk.AccessPolicyEntry{GranteeID: granteeID, Read: true}, nil
	case accessPolicyPermissionReadWrite:
		return sdk.AccessPolicyEntry{GranteeID: granteeID, Read: true, Write: true}, nil
	}
	return sdk.AccessPolicyEntry{}, fmt.Errorf("unsupported permission %q", permission)
}

func accessPolicyPermission(e sdk.AccessPolicyEntry) (string, error) {
	switch {
	case e.Read && e.Write:
		return accessPolicyPermissionReadWrite, nil
	case e.Read:
		return accessPolicyPermissionRead, nil
	}
	return "", fmt.Errorf("unsupported access policy read=%t write=%t", e.Read, e.Write)
}
