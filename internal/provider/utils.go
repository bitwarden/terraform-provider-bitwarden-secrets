package provider

import (
	"context"
	"errors"
	"fmt"
	"strings"

	sdk "github.com/bitwarden/sdk-go/v2"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

var _ validator.String = &stringUUIDValidator{}

type stringUUIDValidator struct{}

func (v stringUUIDValidator) Description(_ context.Context) string {
	return "the string parameter must be a UUID in the hyphenated 8-4-4-4-12 form"
}

func (v stringUUIDValidator) MarkdownDescription(_ context.Context) string {
	return "the string parameter must be a UUID in the hyphenated 8-4-4-4-12 form"
}

func (v stringUUIDValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	// If the value is unknown or null, there is nothing to validate.
	if req.ConfigValue.IsUnknown() || req.ConfigValue.IsNull() {
		return
	}

	if !isHyphenatedUUID(req.ConfigValue.ValueString()) {
		resp.Diagnostics.AddAttributeError(
			req.Path,
			"string attribute not a valid UUID",
			fmt.Sprintf("the provided string: %s is not a valid UUID", req.ConfigValue.ValueString()),
		)
	}
}

func isHyphenatedUUID(s string) bool {
	return len(s) == 36 && uuid.Validate(s) == nil
}

func stringUUIDValidate() stringUUIDValidator {
	return stringUUIDValidator{}
}

// The released SDK does not type every 404 and reports it as text, either as
// "Received error message from server: [404 Not Found] ..." or "status code 404 Not Found",
// so both forms are matched. The server also answers 404 for a disabled organization, a member
// without Secrets Manager access and an api_url that points at Identity, so a 404 alone does not
// prove the object is gone: use confirmGone before dropping anything from state.
func isNotFoundError(err error) bool {
	if err == nil {
		return false
	}
	return errors.Is(err, sdk.ErrNotFound) || strings.Contains(err.Error(), "404 Not Found")
}

// confirmGone is called after a 404 on an object. It trusts the 404 only when the
// object's collection can be listed and the id is absent from it. It returns an error
// when the listing fails, in which case the caller must keep the object in state.
func confirmGone(kind, id string, listIDs func() ([]string, error)) (bool, error) {
	ids, err := listIDs()
	if err != nil {
		return false, fmt.Errorf("the %s was not found and the organization's %ss could not be listed to confirm it was deleted. "+
			"Check that the organization is enabled, that the signed-in member has Secrets Manager access and that api_url points at the API server, not the Identity server: %w", kind, kind, err)
	}
	for _, listed := range ids {
		if strings.EqualFold(listed, id) {
			return false, nil
		}
	}
	return true, nil
}
