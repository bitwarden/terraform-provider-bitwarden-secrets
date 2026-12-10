package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource              = &potentialGranteesDataSource{}
	_ datasource.DataSourceWithConfigure = &potentialGranteesDataSource{}
)

var potentialGranteeTypes = map[string]string{
	"people":           "people",
	"machine_accounts": "machineAccounts",
	"projects":         "projects",
}

func NewPotentialGranteesDataSource() datasource.DataSource {
	return &potentialGranteesDataSource{}
}

type potentialGranteesDataSource struct {
	client         smClient
	organizationID string
}

type potentialGranteesModel struct {
	OrganizationID types.String            `tfsdk:"organization_id"`
	Type           types.String            `tfsdk:"type"`
	Grantees       []potentialGranteeModel `tfsdk:"grantees"`
}

type potentialGranteeModel struct {
	ID    types.String `tfsdk:"id"`
	Type  types.String `tfsdk:"type"`
	Name  types.String `tfsdk:"name"`
	Email types.String `tfsdk:"email"`
}

func (d *potentialGranteesDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_potential_grantees"
}

func (d *potentialGranteesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Lists who can be granted access in an organization: `people` (organization members and groups) " +
			"for project, machine account and secret grants, `machine_accounts` for project and secret grants, and `projects` " +
			"for granting a machine account access to projects.",
		Attributes: map[string]schema.Attribute{
			"organization_id": schema.StringAttribute{
				MarkdownDescription: "Organization to list. Defaults to the provider's `organization_id`.",
				Optional:            true,
				Validators:          []validator.String{stringUUIDValidate()},
			},
			"type": schema.StringAttribute{
				MarkdownDescription: "`people`, `machine_accounts` or `projects`.",
				Required:            true,
				Validators:          []validator.String{stringvalidator.OneOf("people", "machine_accounts", "projects")},
			},
			"grantees": schema.ListNestedAttribute{
				MarkdownDescription: "The potential grantees.",
				Computed:            true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id":    schema.StringAttribute{Computed: true, MarkdownDescription: "Organization user, group, machine account or project ID."},
						"type":  schema.StringAttribute{Computed: true, MarkdownDescription: "Grantee type as reported by the server, such as `user` or `group`."},
						"name":  schema.StringAttribute{Computed: true, MarkdownDescription: "Name, when there is one."},
						"email": schema.StringAttribute{Computed: true, MarkdownDescription: "Email address, for organization members."},
					},
				},
			},
		},
	}
}

func (d *potentialGranteesDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	data, ok := req.ProviderData.(BitwardenSecretsManagerProviderDataStruct)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Data Source Configure Type",
			fmt.Sprintf("Expected BitwardenSecretsManagerProviderDataStruct, got: %T. Please report this issue to the provider developers.", req.ProviderData))
		return
	}
	if data.bitwardenClient == nil {
		resp.Diagnostics.AddError("Client Not Initialized", "The Bitwarden client was not properly initialized.")
		return
	}
	d.client = data.bitwardenClient
	d.organizationID = data.organizationId
}

func (d *potentialGranteesDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var model potentialGranteesModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &model)...)
	if resp.Diagnostics.HasError() {
		return
	}

	organizationID := model.OrganizationID.ValueString()
	if organizationID == "" {
		organizationID = d.organizationID
	}
	if organizationID == "" {
		resp.Diagnostics.AddError("Missing organization ID", "Set organization_id here or in the provider configuration.")
		return
	}

	result, err := d.client.AccessPolicies().PotentialGrantees(organizationID, potentialGranteeTypes[model.Type.ValueString()])
	if err != nil {
		resp.Diagnostics.AddError("Error listing potential grantees", err.Error())
		return
	}

	model.OrganizationID = types.StringValue(organizationID)
	model.Grantees = []potentialGranteeModel{}
	if result != nil {
		for _, g := range result.Data {
			model.Grantees = append(model.Grantees, potentialGranteeModel{
				ID:    types.StringValue(g.ID),
				Type:  types.StringValue(g.Type),
				Name:  types.StringPointerValue(g.Name),
				Email: types.StringPointerValue(g.Email),
			})
		}
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &model)...)
}
