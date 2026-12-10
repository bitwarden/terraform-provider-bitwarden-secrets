package provider

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/bitwarden/sdk-go/v2"
	"github.com/hashicorp/terraform-plugin-framework-validators/helpers/validatordiag"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

var (
	// Ensure provider defined types fully satisfy framework interfaces.
	_ resource.Resource                = &projectResource{}
	_ resource.ResourceWithConfigure   = &projectResource{}
	_ resource.ResourceWithImportState = &projectResource{}
)

// The SDK trims project names before encrypting them, so a name with surrounding whitespace
// would come back different from the configuration and fail with an inconsistent result.
var projectNameRegex = regexp.MustCompile(`\A[^\s\p{Z}]([\s\S]*[^\s\p{Z}])?\z`)

// The server limits the encrypted name to 1000 characters. An AES-CBC encrypted string is
// "2." + 24 (iv) + "|" + base64(padded ciphertext) + "|" + 44 (mac); at 43 cipher blocks the
// total is 992, and 44 blocks would be 1012. PKCS7 always pads, so 43 blocks hold 687 bytes.
const maxEncryptedNameBytes = 687

type utf8ByteLengthValidator struct {
	min, max int
}

func (v utf8ByteLengthValidator) Description(_ context.Context) string {
	return fmt.Sprintf("UTF-8 encoded length must be between %d and %d bytes", v.min, v.max)
}

func (v utf8ByteLengthValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v utf8ByteLengthValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if n := len(req.ConfigValue.ValueString()); n < v.min || n > v.max {
		resp.Diagnostics.Append(validatordiag.InvalidAttributeValueDiagnostic(
			req.Path, v.Description(ctx), fmt.Sprintf("%d", n),
		))
	}
}

// NewProjectResource is a helper function to simplify the provider implementation.
func NewProjectResource() resource.Resource {
	return &projectResource{}
}

// projectResource defines the resource implementation.
type projectResource struct {
	bitwardenClient smClient
	organizationId  string
}

type projectResourceModel struct {
	ID             types.String `tfsdk:"id"`
	Name           types.String `tfsdk:"name"`
	OrganizationID types.String `tfsdk:"organization_id"`
	CreationDate   types.String `tfsdk:"creation_date"`
	RevisionDate   types.String `tfsdk:"revision_date"`
}

func (p *projectResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_project"
}

func (p *projectResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description:         "The project resource manages projects in Bitwarden Secrets Manager.",
		MarkdownDescription: "The `project` resource manages projects in Bitwarden Secrets Manager.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description:         "String representation of the ID of the project inside Bitwarden Secrets Manager.",
				MarkdownDescription: "String representation of the `ID` of the project inside Bitwarden Secrets Manager.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Description:         "String representation of the name of the project inside Bitwarden Secrets Manager. Must be between 1 and 687 bytes long when UTF-8 encoded (the server limits the encrypted name) and must not start or end with whitespace.",
				MarkdownDescription: "String representation of the `name` of the project inside Bitwarden Secrets Manager. Must be between 1 and 687 bytes long when UTF-8 encoded (the server limits the encrypted name) and must not start or end with whitespace.",
				Required:            true,
				Validators: []validator.String{
					utf8ByteLengthValidator{min: 1, max: maxEncryptedNameBytes},
					stringvalidator.RegexMatches(projectNameRegex, "must not be empty or start or end with whitespace"),
				},
			},
			"organization_id": schema.StringAttribute{
				Description:         "String representation of the ID of the organization to which the project belongs. This is always the organization configured on the provider.",
				MarkdownDescription: "String representation of the `ID` of the organization to which the project belongs. This is always the `organization_id` configured on the provider.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"creation_date": schema.StringAttribute{
				Description:         "String representation of the creation date of the project.",
				MarkdownDescription: "String representation of the `creation_date` of the project.",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"revision_date": schema.StringAttribute{
				Description:         "String representation of the revision date of the project.",
				MarkdownDescription: "String representation of the `revision_date` of the project.",
				Computed:            true,
			},
		},
	}
}

func (p *projectResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	// Add a nil check when handling BitwardenSecretsManagerProviderDataStruct because Terraform
	// sets that data after it calls the ConfigureProvider RPC.
	tflog.Info(ctx, "Configuring Project Resource")
	if req.ProviderData == nil {
		tflog.Debug(ctx, "Skipping Resource Configuration because Provider has not been configured yet.")
		return
	}

	providerDataStruct, ok := req.ProviderData.(BitwardenSecretsManagerProviderDataStruct)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected BitwardenSecretsManagerProviderDataStruct, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)
		return
	}

	client := providerDataStruct.bitwardenClient
	organizationId := providerDataStruct.organizationId

	if client == nil {
		resp.Diagnostics.AddError(
			"Client Not Initialized",
			"The Bitwarden client was not properly initialized due to a missing Bitwarden API Client.",
		)
		return
	}

	if organizationId == "" {
		resp.Diagnostics.AddError(
			"Client Not Initialized",
			"The Bitwarden client was not properly initialized due to an empty Organization ID.",
		)
		return
	}

	p.bitwardenClient = client
	p.organizationId = organizationId

	tflog.Info(ctx, "Resource Configured")
}

func (p *projectResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan projectResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if p.bitwardenClient == nil {
		resp.Diagnostics.AddError(
			"Client Not Initialized",
			"The Bitwarden client was not properly initialized.",
		)
		return
	}

	project, err := p.bitwardenClient.Projects().Create(
		p.organizationId,
		plan.Name.ValueString(),
	)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to Create Project",
			err.Error(),
		)
		return
	}

	var state projectResourceModel
	state.ID = types.StringValue(project.ID)
	setProjectState(&state, project)

	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func (p *projectResource) confirmGone(id, organizationID string) (bool, error) {
	if organizationID == "" {
		organizationID = p.organizationId
	}
	return confirmGone("project", id, func() ([]string, error) {
		list, err := p.bitwardenClient.Projects().List(organizationID)
		if err != nil || list == nil {
			return nil, err
		}
		ids := make([]string, 0, len(list.Data))
		for _, project := range list.Data {
			ids = append(ids, project.ID)
		}
		return ids, nil
	})
}

func (p *projectResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	tflog.Info(ctx, "Reading Project Resource")

	var state projectResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if p.bitwardenClient == nil {
		resp.Diagnostics.AddError(
			"Client Not Initialized",
			"The Bitwarden client was not properly initialized.",
		)
		return
	}

	project, err := p.bitwardenClient.Projects().Get(state.ID.ValueString())
	if err != nil {
		if isNotFoundError(err) {
			gone, verifyErr := p.confirmGone(state.ID.ValueString(), state.OrganizationID.ValueString())
			if verifyErr != nil {
				resp.Diagnostics.AddError("Unable to Read Project with id: "+state.ID.ValueString(), verifyErr.Error())
				return
			}
			if gone {
				tflog.Warn(ctx, "Project no longer exists, removing it from state", map[string]interface{}{
					"id": state.ID.ValueString(),
				})
				resp.State.RemoveResource(ctx)
				return
			}
		}
		resp.Diagnostics.AddError(
			"Unable to Read Project with id: "+state.ID.ValueString(),
			err.Error(),
		)
		return
	}

	// Only an import (no organization in state yet) is checked, so existing projects keep
	// refreshing whatever organization the provider is configured with.
	if state.OrganizationID.IsNull() && !strings.EqualFold(project.OrganizationID, p.organizationId) {
		resp.Diagnostics.AddError(
			"Project Belongs to a Different Organization",
			fmt.Sprintf("The project with id %s belongs to organization %s, but the provider is configured for organization %s.", project.ID, project.OrganizationID, p.organizationId),
		)
		return
	}

	setProjectState(&state, project)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (p *projectResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan projectResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var state projectResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if p.bitwardenClient == nil {
		resp.Diagnostics.AddError(
			"Client Not Initialized",
			"The Bitwarden client was not properly initialized.",
		)
		return
	}

	project, err := p.bitwardenClient.Projects().Update(
		state.ID.ValueString(),
		state.OrganizationID.ValueString(),
		plan.Name.ValueString(),
	)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to Update Project with id: "+state.ID.ValueString(),
			err.Error(),
		)
		return
	}

	setProjectState(&state, project)

	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func (p *projectResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state projectResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if p.bitwardenClient == nil {
		resp.Diagnostics.AddError(
			"Client Not Initialized",
			"The Bitwarden client was not properly initialized.",
		)
		return
	}

	projectDeleteResponse, err := p.bitwardenClient.Projects().Delete([]string{state.ID.ValueString()})
	if err != nil {
		if isNotFoundError(err) {
			gone, verifyErr := p.confirmGone(state.ID.ValueString(), state.OrganizationID.ValueString())
			if verifyErr != nil {
				resp.Diagnostics.AddError("Unable to Delete Project with id: "+state.ID.ValueString(), verifyErr.Error())
				return
			}
			if gone {
				return
			}
		}
		resp.Diagnostics.AddError(
			"Unable to Delete Project with id: "+state.ID.ValueString(),
			err.Error(),
		)
		return
	}
	if projectDeleteResponse == nil || len(projectDeleteResponse.Data) == 0 {
		resp.Diagnostics.AddError(
			"Unable to Delete Project with id: "+state.ID.ValueString(),
			"The server returned an empty delete response.",
		)
		return
	}
	if projectDeleteResponse.Data[0].Error != nil {
		resp.Diagnostics.AddError(
			"Unable to Delete Project with id: "+state.ID.ValueString(),
			*projectDeleteResponse.Data[0].Error,
		)
	}
}

func (p *projectResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	id, err := canonicalUUID(req.ID)
	if err != nil {
		resp.Diagnostics.AddError(
			"Invalid Import ID",
			fmt.Sprintf("The import ID must be the UUID of a project, got: %q", req.ID),
		)
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), id)...)
}

func setProjectState(state *projectResourceModel, project *sdk.ProjectResponse) {
	state.Name = types.StringValue(project.Name)
	state.OrganizationID = types.StringValue(project.OrganizationID)
	state.CreationDate = types.StringValue(project.CreationDate.String())
	state.RevisionDate = types.StringValue(project.RevisionDate.String())
}
