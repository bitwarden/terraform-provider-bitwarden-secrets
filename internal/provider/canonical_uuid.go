package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// uuid.Parse also accepts {braced}, urn:uuid: and 32-hex forms, which the server never returns,
// so a value kept verbatim would differ from the one read back after apply.
func canonicalUUID(s string) (string, error) {
	parsed, err := uuid.Parse(strings.TrimSpace(s))
	if err != nil {
		return "", err
	}
	return parsed.String(), nil
}

var _ validator.String = &canonicalUUIDValidator{}

type canonicalUUIDValidator struct{}

func (canonicalUUIDValidator) Description(_ context.Context) string {
	return "the string must be a UUID in lowercase hyphenated form"
}

func (v canonicalUUIDValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (canonicalUUIDValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsUnknown() || req.ConfigValue.IsNull() {
		return
	}
	value := req.ConfigValue.ValueString()
	canonical, err := canonicalUUID(value)
	if err != nil {
		resp.Diagnostics.AddAttributeError(req.Path, "string attribute not a valid UUID",
			fmt.Sprintf("the provided string: %s is not a valid UUID", value))
		return
	}
	if canonical != value {
		resp.Diagnostics.AddAttributeError(req.Path, "UUID is not in canonical form",
			fmt.Sprintf("the UUID %q must be written in lowercase hyphenated form: %s", value, canonical))
	}
}

func canonicalUUIDValidate() canonicalUUIDValidator {
	return canonicalUUIDValidator{}
}
