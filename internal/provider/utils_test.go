package provider

import (
	"context"
	"errors"
	"fmt"
	"testing"

	sdk "github.com/bitwarden/sdk-go/v2"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestIsNotFoundError(t *testing.T) {
	cases := map[string]struct {
		err  error
		want bool
	}{
		"nil":                         {nil, false},
		"sdk not found":               {errFakeNotFound, true},
		"wrapped not found":           {fmt.Errorf("reading: %w", errFakeNotFound), true},
		"sdk error, no code":          {&sdk.APIError{Message: "status code 404 Not Found"}, true},
		"404 text, untyped":           {errors.New("API error: error in response: status code 404 Not Found: "), true},
		"released sdk 404":            {errors.New("API error: Received error message from server: [404 Not Found] {\"object\":\"error\",\"message\":\"Resource not found.\"}"), true},
		"released sdk 404 empty body": {errors.New("API error: Received error message from server: [404 Not Found] "), true},
		"released sdk 404 wrapped":    {fmt.Errorf("reading: %w", errors.New("API error: Received error message from server: [404 Not Found] {}")), true},
		"bracketed, no prefix":        {errors.New("[404 Not Found]"), true},
		"500":                         {errors.New("API error: Received error message from server: [500 Internal Server Error] {}"), false},
		"unrelated":                   {errors.New("API error: unknown"), false},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := isNotFoundError(tc.err); got != tc.want {
				t.Errorf("isNotFoundError(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}

func TestStringUUIDValidateAcceptsOnlyHyphenatedForm(t *testing.T) {
	cases := map[string]bool{
		"123e4567-e89b-12d3-a456-426614174000":          true,
		"123E4567-E89B-12D3-A456-426614174000":          true,
		"{123e4567-e89b-12d3-a456-426614174000}":        false,
		"urn:uuid:123e4567-e89b-12d3-a456-426614174000": false,
		"123e4567e89b12d3a456426614174000":              false,
		"not-a-uuid":                                    false,
		"":                                              false,
	}
	for in, ok := range cases {
		resp := &validator.StringResponse{}
		stringUUIDValidate().ValidateString(context.Background(), validator.StringRequest{ConfigValue: types.StringValue(in)}, resp)
		if resp.Diagnostics.HasError() == ok {
			t.Errorf("%q: valid=%v, diagnostics error=%v", in, ok, resp.Diagnostics.HasError())
		}
	}
}
