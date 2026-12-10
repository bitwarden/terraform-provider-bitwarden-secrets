package provider

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/bitwarden/sdk-go/v2"
	"github.com/hashicorp/terraform-plugin-framework/path"
	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func buildProjectResourceConfig(name string) string {
	return fmt.Sprintf(`

	resource "bitwarden-secrets_project" "test" {
		name = %q
	}`, name)
}

func TestAccResourceProjectExpectErrorOnMissingName(t *testing.T) {
	testAccPreCheck(t)
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: buildProviderConfigFromEnvFile(t) + `
                       resource "bitwarden-secrets_project" "test" {}`,
				ExpectError: regexp.MustCompile("The argument \"name\" is required, but no definition was found."),
			},
		},
	})
}

func TestAccResourceProjectExpectErrorOnInvalidName(t *testing.T) {
	testAccPreCheck(t)
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      buildProviderConfigFromEnvFile(t) + buildProjectResourceConfig(" leading-whitespace"),
				ExpectError: regexp.MustCompile("must not be empty or start or end with whitespace"),
			},
			{
				Config:      buildProviderConfigFromEnvFile(t) + buildProjectResourceConfig(strings.Repeat("a", 688)),
				ExpectError: regexp.MustCompile("UTF-8 encoded length must be between 1 and 687 bytes"),
			},
		},
	})
}

func TestAccResourceProjectCreateUpdateImport(t *testing.T) {
	testAccPreCheck(t)
	projectName := "Test-Project-" + generateRandomString()
	updatedProjectName := "Test-Project-" + generateRandomString()

	bitwardenClient, organizationId, err := newBitwardenClient()
	if err != nil {
		t.Fatalf("Error creating bitwardenClient: %s", err)
	}

	var projectID string

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: buildProviderConfigFromEnvFile(t) + buildProjectResourceConfig(projectName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("bitwarden-secrets_project.test", "name", projectName),
					resource.TestCheckResourceAttr("bitwarden-secrets_project.test", "organization_id", organizationId),
					resource.TestCheckResourceAttrSet("bitwarden-secrets_project.test", "id"),
					resource.TestCheckResourceAttrSet("bitwarden-secrets_project.test", "creation_date"),
					resource.TestCheckResourceAttrSet("bitwarden-secrets_project.test", "revision_date"),
					func(s *terraform.State) error {
						rs, ok := s.RootModule().Resources["bitwarden-secrets_project.test"]
						if !ok {
							return fmt.Errorf("not found: %s", "bitwarden-secrets_project.test")
						}
						projectID = rs.Primary.ID

						project, getErr := bitwardenClient.Projects().Get(projectID)
						if getErr != nil {
							return fmt.Errorf("error reading project from Bitwarden: %s", getErr)
						}
						if project.Name != projectName {
							return fmt.Errorf("expected project name %q, got %q", projectName, project.Name)
						}
						return nil
					},
				),
			},
			{
				Config: buildProviderConfigFromEnvFile(t) + buildProjectResourceConfig(updatedProjectName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("bitwarden-secrets_project.test", "name", updatedProjectName),
					resource.TestCheckResourceAttr("bitwarden-secrets_project.test", "organization_id", organizationId),
					func(s *terraform.State) error {
						rs := s.RootModule().Resources["bitwarden-secrets_project.test"]
						if rs.Primary.ID != projectID {
							return fmt.Errorf("expected in-place update of project %s, got new id %s", projectID, rs.Primary.ID)
						}
						return nil
					},
				),
			},
			{
				ResourceName:      "bitwarden-secrets_project.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				ResourceName:  "bitwarden-secrets_project.test",
				ImportState:   true,
				ImportStateId: "not-a-uuid",
				ExpectError:   regexp.MustCompile("The import ID must be the UUID of a project"),
			},
		},
		CheckDestroy: func(state *terraform.State) error {
			_, getErr := bitwardenClient.Projects().Get(projectID)
			if getErr == nil {
				return fmt.Errorf("project still exists: %s", projectID)
			}
			if !isNotFoundError(getErr) {
				return fmt.Errorf("expected a not found error, got: %s", getErr)
			}
			return nil
		},
	})
}

func TestAccResourceProjectRecreatedWhenDeletedOutsideTerraform(t *testing.T) {
	testAccPreCheck(t)
	projectName := "Test-Project-" + generateRandomString()

	bitwardenClient, _, err := newBitwardenClient()
	if err != nil {
		t.Fatalf("Error creating bitwardenClient: %s", err)
	}

	var projectID string

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: buildProviderConfigFromEnvFile(t) + buildProjectResourceConfig(projectName),
				Check: func(s *terraform.State) error {
					projectID = s.RootModule().Resources["bitwarden-secrets_project.test"].Primary.ID
					return nil
				},
			},
			{
				PreConfig: func() {
					if _, deleteErr := bitwardenClient.Projects().Delete([]string{projectID}); deleteErr != nil {
						t.Fatalf("Error deleting project outside of terraform: %s", deleteErr)
					}
				},
				Config:             buildProviderConfigFromEnvFile(t) + buildProjectResourceConfig(projectName),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

func newTestProjectResource(client *fakeBitwardenClient) *projectResource {
	return &projectResource{bitwardenClient: client, organizationId: fakeOrganizationID}
}

func newTestProjectState(t *testing.T, r *projectResource) tfsdk.State {
	t.Helper()
	ctx := context.Background()

	schemaResp := &fwresource.SchemaResponse{}
	r.Schema(ctx, fwresource.SchemaRequest{}, schemaResp)
	if schemaResp.Diagnostics.HasError() {
		t.Fatalf("unexpected schema diagnostics: %v", schemaResp.Diagnostics)
	}

	state := tfsdk.State{Schema: schemaResp.Schema}
	diags := state.Set(ctx, projectResourceModel{
		ID:             types.StringValue(fakeProjectID),
		Name:           types.StringValue("old-name"),
		OrganizationID: types.StringValue(fakeOrganizationID),
		CreationDate:   types.StringValue("2026-01-01 00:00:00 +0000 UTC"),
		RevisionDate:   types.StringValue("2026-01-01 00:00:00 +0000 UTC"),
	})
	if diags.HasError() {
		t.Fatalf("unexpected state diagnostics: %v", diags)
	}
	return state
}

func TestProjectResourceSchemaIsValid(t *testing.T) {
	ctx := context.Background()
	schemaResp := &fwresource.SchemaResponse{}
	NewProjectResource().Schema(ctx, fwresource.SchemaRequest{}, schemaResp)
	if schemaResp.Diagnostics.HasError() {
		t.Fatalf("unexpected schema diagnostics: %v", schemaResp.Diagnostics)
	}
	if diags := schemaResp.Schema.ValidateImplementation(ctx); diags.HasError() {
		t.Fatalf("schema validation failed: %v", diags)
	}
}

func TestProjectNameRegex(t *testing.T) {
	valid := []string{"a", "my project", "prod/api", "名前", "line\nbreak"}
	invalid := []string{"", " ", " leading", "trailing ", "\ttab", "nbsp "}

	for _, name := range valid {
		if !projectNameRegex.MatchString(name) {
			t.Errorf("expected %q to be a valid project name", name)
		}
	}
	for _, name := range invalid {
		if projectNameRegex.MatchString(name) {
			t.Errorf("expected %q to be an invalid project name", name)
		}
	}
}

func TestProjectResourceReadUpdatesState(t *testing.T) {
	ctx := context.Background()
	client := newFakeBitwardenClient()
	revisionDate := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	client.projects.getResponse = &sdk.ProjectResponse{
		ID:             fakeProjectID,
		Name:           "new-name",
		OrganizationID: fakeOrganizationID,
		CreationDate:   time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		RevisionDate:   revisionDate,
	}
	r := newTestProjectResource(client)
	state := newTestProjectState(t, r)

	resp := &fwresource.ReadResponse{State: state}
	r.Read(ctx, fwresource.ReadRequest{State: state}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}

	var got projectResourceModel
	resp.State.Get(ctx, &got)
	if got.Name.ValueString() != "new-name" {
		t.Errorf("expected name to be refreshed, got %q", got.Name.ValueString())
	}
	if got.RevisionDate.ValueString() != revisionDate.String() {
		t.Errorf("expected revision date %q, got %q", revisionDate.String(), got.RevisionDate.ValueString())
	}
}

func TestProjectResourceReadRemovesResourceWhenNotFound(t *testing.T) {
	ctx := context.Background()
	client := newFakeBitwardenClient()
	client.projects.getErr = errFakeNotFound
	client.projects.listResponse = &sdk.ProjectsResponse{}
	r := newTestProjectResource(client)
	state := newTestProjectState(t, r)

	resp := &fwresource.ReadResponse{State: state}
	r.Read(ctx, fwresource.ReadRequest{State: state}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	if !resp.State.Raw.IsNull() {
		t.Fatal("expected the project to be removed from state")
	}
}

func TestProjectResourceReadKeepsStateWhenOrganizationUnreachable(t *testing.T) {
	ctx := context.Background()
	for name, tc := range map[string]struct {
		listResponse *sdk.ProjectsResponse
		listErr      error
	}{
		"listing forbidden": {listErr: errors.New("API error: Received error message from server: [404 Not Found] ")},
		"listing text 404":  {listErr: errors.New("API error: error in response: status code 404 Not Found: ")},
		"still listed":      {listResponse: &sdk.ProjectsResponse{Data: []sdk.ProjectResponse{{ID: fakeProjectID}}}},
	} {
		t.Run(name, func(t *testing.T) {
			client := newFakeBitwardenClient()
			client.projects.getErr = errFakeNotFound
			client.projects.listResponse = tc.listResponse
			client.projects.listErr = tc.listErr
			r := newTestProjectResource(client)
			state := newTestProjectState(t, r)

			resp := &fwresource.ReadResponse{State: state}
			r.Read(ctx, fwresource.ReadRequest{State: state}, resp)
			if !resp.Diagnostics.HasError() {
				t.Fatal("expected an error diagnostic")
			}
			if resp.State.Raw.IsNull() {
				t.Fatal("expected the project to stay in state")
			}
		})
	}
}

func TestProjectResourceReadReportsOtherErrors(t *testing.T) {
	ctx := context.Background()
	client := newFakeBitwardenClient()
	client.projects.getErr = fmt.Errorf("API error: error in response: status code 500 Internal Server Error: boom")
	r := newTestProjectResource(client)
	state := newTestProjectState(t, r)

	resp := &fwresource.ReadResponse{State: state}
	r.Read(ctx, fwresource.ReadRequest{State: state}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected an error diagnostic")
	}
	if resp.State.Raw.IsNull() {
		t.Fatal("expected the project to stay in state")
	}
}

func TestProjectResourceImportRejectsOtherOrganization(t *testing.T) {
	ctx := context.Background()
	client := newFakeBitwardenClient()
	client.projects.getResponse = &sdk.ProjectResponse{
		ID:             fakeProjectID,
		Name:           "other-org-project",
		OrganizationID: "11111111-2222-4333-8444-555555555555",
	}
	r := newTestProjectResource(client)
	state := newTestProjectState(t, r)
	if diags := state.SetAttribute(ctx, path.Root("organization_id"), types.StringNull()); diags.HasError() {
		t.Fatalf("unexpected state diagnostics: %v", diags)
	}

	resp := &fwresource.ReadResponse{State: state}
	r.Read(ctx, fwresource.ReadRequest{State: state}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected an error diagnostic for a project in another organization")
	}
}

func TestProjectResourceReadIgnoresOrganizationIDCase(t *testing.T) {
	ctx := context.Background()
	client := newFakeBitwardenClient()
	client.projects.getResponse = &sdk.ProjectResponse{
		ID:             fakeProjectID,
		Name:           "project",
		OrganizationID: fakeOrganizationID,
	}
	r := &projectResource{bitwardenClient: client, organizationId: strings.ToUpper(fakeOrganizationID)}
	state := newTestProjectState(t, r)
	if diags := state.SetAttribute(ctx, path.Root("organization_id"), types.StringNull()); diags.HasError() {
		t.Fatalf("unexpected state diagnostics: %v", diags)
	}

	resp := &fwresource.ReadResponse{State: state}
	r.Read(ctx, fwresource.ReadRequest{State: state}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
}

func TestProjectResourceDeleteIgnoresNotFound(t *testing.T) {
	ctx := context.Background()
	client := newFakeBitwardenClient()
	client.projects.deleteErr = errFakeNotFound
	client.projects.listResponse = &sdk.ProjectsResponse{}
	r := newTestProjectResource(client)
	state := newTestProjectState(t, r)

	resp := &fwresource.DeleteResponse{State: state}
	r.Delete(ctx, fwresource.DeleteRequest{State: state}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
}

func TestProjectResourceDeleteKeepsErrorWhenNotFoundIsUnverified(t *testing.T) {
	ctx := context.Background()
	for name, tc := range map[string]struct {
		listResponse *sdk.ProjectsResponse
		listErr      error
	}{
		"listing forbidden": {listErr: errors.New("API error: Received error message from server: [404 Not Found] ")},
		"still listed":      {listResponse: &sdk.ProjectsResponse{Data: []sdk.ProjectResponse{{ID: fakeProjectID}}}},
	} {
		t.Run(name, func(t *testing.T) {
			client := newFakeBitwardenClient()
			client.projects.deleteErr = errFakeNotFound
			client.projects.listResponse = tc.listResponse
			client.projects.listErr = tc.listErr
			r := newTestProjectResource(client)
			state := newTestProjectState(t, r)

			resp := &fwresource.DeleteResponse{State: state}
			r.Delete(ctx, fwresource.DeleteRequest{State: state}, resp)
			if !resp.Diagnostics.HasError() {
				t.Fatal("expected an error diagnostic")
			}
		})
	}
}

func TestProjectResourceDeleteHandlesEmptyAndPerItemErrors(t *testing.T) {
	ctx := context.Background()
	itemErr := "access denied"
	cases := map[string]*sdk.ProjectsDeleteResponse{
		"nil response":   nil,
		"empty response": {Data: []sdk.ProjectDeleteResponse{}},
		"item error":     {Data: []sdk.ProjectDeleteResponse{{ID: fakeProjectID, Error: &itemErr}}},
	}

	for name, deleteResponse := range cases {
		t.Run(name, func(t *testing.T) {
			client := newFakeBitwardenClient()
			client.projects.deleteResponse = deleteResponse
			r := newTestProjectResource(client)
			state := newTestProjectState(t, r)

			resp := &fwresource.DeleteResponse{State: state}
			r.Delete(ctx, fwresource.DeleteRequest{State: state}, resp)
			if !resp.Diagnostics.HasError() {
				t.Fatal("expected an error diagnostic")
			}
		})
	}
}

func TestProjectResourceImportRejectsInvalidID(t *testing.T) {
	ctx := context.Background()
	r := newTestProjectResource(newFakeBitwardenClient())
	state := newTestProjectState(t, r)

	resp := &fwresource.ImportStateResponse{State: state}
	r.ImportState(ctx, fwresource.ImportStateRequest{ID: "not-a-uuid"}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected an error diagnostic for an invalid import id")
	}
}

func TestUTF8ByteLengthValidatorUsesBytes(t *testing.T) {
	v := utf8ByteLengthValidator{min: 1, max: maxEncryptedNameBytes}
	cases := []struct {
		name    string
		value   string
		wantErr bool
	}{
		{"500 ascii", strings.Repeat("a", 500), false},
		{"max ascii", strings.Repeat("a", maxEncryptedNameBytes), false},
		{"max ascii plus one", strings.Repeat("a", maxEncryptedNameBytes+1), true},
		{"343 two-byte characters", strings.Repeat("é", 343), false},
		{"344 two-byte characters", strings.Repeat("é", 344), true},
		{"500 two-byte characters", strings.Repeat("é", 500), true},
		{"500 four-byte characters", strings.Repeat("🚀", 500), true},
		{"empty", "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp := &validator.StringResponse{}
			v.ValidateString(context.Background(), validator.StringRequest{
				Path: path.Root("name"), ConfigValue: types.StringValue(tc.value),
			}, resp)
			if resp.Diagnostics.HasError() != tc.wantErr {
				t.Fatalf("wantErr=%v, diagnostics: %v", tc.wantErr, resp.Diagnostics)
			}
		})
	}
}
