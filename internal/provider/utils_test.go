package provider

import (
	"errors"
	"fmt"
	"testing"

	sdk "github.com/bitwarden/sdk-go/v2"
)

func TestIsNotFoundError(t *testing.T) {
	cases := map[string]struct {
		err  error
		want bool
	}{
		"nil":                {nil, false},
		"sdk not found":      {errFakeNotFound, true},
		"wrapped not found":  {fmt.Errorf("reading: %w", errFakeNotFound), true},
		"sdk error, no code": {&sdk.APIError{Message: "status code 404 Not Found"}, false},
		"404 text, untyped":  {errors.New("API error: error in response: status code 404 Not Found: "), false},
		"unrelated":          {errors.New("API error: unknown"), false},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := isNotFoundError(tc.err); got != tc.want {
				t.Errorf("isNotFoundError(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}
