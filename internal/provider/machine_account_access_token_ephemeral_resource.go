package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/ephemeral"
	"github.com/hashicorp/terraform-plugin-framework/ephemeral/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ ephemeral.EphemeralResource              = &machineAccountAccessTokenEphemeralResource{}
	_ ephemeral.EphemeralResourceWithConfigure = &machineAccountAccessTokenEphemeralResource{}
	_ ephemeral.EphemeralResourceWithClose     = &machineAccountAccessTokenEphemeralResource{}
)

const machineAccountAccessTokenPrivateKey = "access_token"

func NewMachineAccountAccessTokenEphemeralResource() ephemeral.EphemeralResource {
	return &machineAccountAccessTokenEphemeralResource{}
}

type machineAccountAccessTokenEphemeralResource struct {
	bitwardenClient smClient
}

type machineAccountAccessTokenModel struct {
	MachineAccountID types.String `tfsdk:"machine_account_id"`
	OrganizationID   types.String `tfsdk:"organization_id"`
	Name             types.String `tfsdk:"name"`
	ExpireAt         types.String `tfsdk:"expire_at"`
	RevokeOnClose    types.Bool   `tfsdk:"revoke_on_close"`
	ID               types.String `tfsdk:"id"`
	AccessToken      types.String `tfsdk:"access_token"`
}

// machineAccountAccessTokenPrivate is what Close needs to revoke the token.
// It carries the token ID only, never the token value.
type machineAccountAccessTokenPrivate struct {
	MachineAccountID string `json:"machine_account_id"`
	OrganizationID   string `json:"organization_id,omitempty"`
	ID               string `json:"id"`
}

func (e *machineAccountAccessTokenEphemeralResource) Metadata(_ context.Context, req ephemeral.MetadataRequest, resp *ephemeral.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_machine_account_access_token"
}

func (e *machineAccountAccessTokenEphemeralResource) Schema(_ context.Context, _ ephemeral.SchemaRequest, resp *ephemeral.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Issues an access token for a machine account. Requires member sign-in and Terraform 1.10+ or OpenTofu 1.11+. " +
			"The token value is never stored in state or plan files. A new token is issued on every plan and apply.",
		MarkdownDescription: "Issues an access token for a machine account. Requires `member_sign_in` in the provider configuration and Terraform 1.10+ or OpenTofu 1.11+.\n\n" +
			"The token value is never stored in state or plan files. A new token is issued on every plan and apply. " +
			"With `revoke_on_close = true` (the default) the token is revoked when the run finishes, so it only works for the duration of the run. " +
			"To hand the token to something that keeps it, such as a write-only attribute of another resource, set `revoke_on_close = false` and set `expire_at`.\n\n" +
			"~> With `revoke_on_close = false`, every plan and apply leaves another unrevoked token on the machine account. " +
			"Always set `expire_at`, and remove old tokens in the Bitwarden web app.",
		Attributes: map[string]schema.Attribute{
			"machine_account_id": schema.StringAttribute{
				MarkdownDescription: "The `ID` of the machine account the token is issued for.",
				Required:            true,
				Validators:          []validator.String{stringUUIDValidate()},
			},
			"organization_id": schema.StringAttribute{
				MarkdownDescription: "The `ID` of the organization that owns the machine account. Defaults to the machine account's organization; if set, it must match it.",
				Optional:            true,
				Computed:            true,
				Validators:          []validator.String{stringUUIDValidate()},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "The name of the access token.",
				Required:            true,
			},
			"expire_at": schema.StringAttribute{
				MarkdownDescription: "When the token expires, as an RFC 3339 timestamp, for example `2027-01-31T00:00:00Z`. Leave unset for a token that doesn't expire.",
				Optional:            true,
			},
			"revoke_on_close": schema.BoolAttribute{
				MarkdownDescription: "Revoke the token when the run finishes. Defaults to `true`. Set to `false` only when the token is delivered somewhere that keeps it, and set `expire_at` too.",
				Optional:            true,
				Computed:            true,
			},
			"id": schema.StringAttribute{
				MarkdownDescription: "The `ID` of the access token.",
				Computed:            true,
			},
			"access_token": schema.StringAttribute{
				MarkdownDescription: "The access token value. Never stored in state.",
				Computed:            true,
				Sensitive:           true,
			},
		},
	}
}

func (e *machineAccountAccessTokenEphemeralResource) Configure(_ context.Context, req ephemeral.ConfigureRequest, resp *ephemeral.ConfigureResponse) {
	client, _, ok := machineAccountProviderData(req.ProviderData, &resp.Diagnostics)
	if !ok {
		return
	}
	e.bitwardenClient = client
}

func (e *machineAccountAccessTokenEphemeralResource) Open(ctx context.Context, req ephemeral.OpenRequest, resp *ephemeral.OpenResponse) {
	var data machineAccountAccessTokenModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if e.bitwardenClient == nil {
		resp.Diagnostics.AddError("Client Not Initialized", "The Bitwarden client was not properly initialized.")
		return
	}

	var expireAt *time.Time
	if !data.ExpireAt.IsNull() {
		parsed, err := time.Parse(time.RFC3339, data.ExpireAt.ValueString())
		if err != nil {
			resp.Diagnostics.AddAttributeError(path.Root("expire_at"), "Invalid expire_at",
				fmt.Sprintf("expire_at must be an RFC 3339 timestamp such as 2027-01-31T00:00:00Z: %s", err))
			return
		}
		expireAt = &parsed
	}

	if data.OrganizationID.IsNull() {
		machineAccount, err := e.bitwardenClient.MachineAccounts().Get(data.MachineAccountID.ValueString())
		if err != nil {
			resp.Diagnostics.AddError("Unable to Read Machine Account", err.Error())
			return
		}
		data.OrganizationID = types.StringValue(machineAccount.OrganizationID)
	}
	if data.RevokeOnClose.IsNull() {
		data.RevokeOnClose = types.BoolValue(true)
	}

	token, err := e.bitwardenClient.AccessTokens().Create(
		data.OrganizationID.ValueString(), data.MachineAccountID.ValueString(), data.Name.ValueString(), expireAt)
	if err != nil {
		resp.Diagnostics.AddError("Unable to Create Machine Account Access Token", err.Error())
		return
	}

	data.ID = types.StringValue(token.ID)
	data.AccessToken = types.StringValue(token.AccessToken)
	resp.Diagnostics.Append(resp.Result.Set(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if data.RevokeOnClose.ValueBool() {
		private, err := json.Marshal(machineAccountAccessTokenPrivate{
			MachineAccountID: data.MachineAccountID.ValueString(),
			OrganizationID:   data.OrganizationID.ValueString(),
			ID:               token.ID,
		})
		if err != nil {
			resp.Diagnostics.AddError("Unable to Save Access Token ID", err.Error())
			return
		}
		resp.Diagnostics.Append(resp.Private.SetKey(ctx, machineAccountAccessTokenPrivateKey, private)...)
	}
}

func (e *machineAccountAccessTokenEphemeralResource) Close(ctx context.Context, req ephemeral.CloseRequest, resp *ephemeral.CloseResponse) {
	raw, diags := req.Private.GetKey(ctx, machineAccountAccessTokenPrivateKey)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() || len(raw) == 0 {
		return
	}

	var private machineAccountAccessTokenPrivate
	if err := json.Unmarshal(raw, &private); err != nil {
		resp.Diagnostics.AddError("Unable to Read Access Token ID", err.Error())
		return
	}
	if e.bitwardenClient == nil {
		resp.Diagnostics.AddError("Client Not Initialized", "The Bitwarden client was not properly initialized.")
		return
	}

	if err := e.bitwardenClient.AccessTokens().Revoke(private.MachineAccountID, []string{private.ID}); err != nil {
		if isNotFoundError(err) {
			resp.Diagnostics.AddWarning("Machine Account Access Token Not Found",
				fmt.Sprintf("Access token %s for machine account %s could not be revoked because the server reported it as not found. "+
					"It may already have been revoked or deleted.", private.ID, private.MachineAccountID))
			return
		}
		resp.Diagnostics.AddError("Unable to Revoke Machine Account Access Token",
			fmt.Sprintf("Access token %s for machine account %s was not revoked: %s", private.ID, private.MachineAccountID, err))
		return
	}

	// The server can answer a revoke with success and still keep the token, for example when
	// the caller has no explicit grant on a machine account another member created.
	if private.OrganizationID == "" {
		return
	}
	remaining, err := e.bitwardenClient.AccessTokens().List(private.OrganizationID, private.MachineAccountID)
	if err != nil || remaining == nil {
		return
	}
	for _, token := range remaining.Data {
		if token.ID == private.ID {
			resp.Diagnostics.AddWarning("Machine Account Access Token Not Revoked",
				fmt.Sprintf("The server accepted the revoke request, but access token %s is still active on machine account %s. "+
					"Revoke it in the Bitwarden web app, or grant this user write access to the machine account.", private.ID, private.MachineAccountID))
			return
		}
	}
}
