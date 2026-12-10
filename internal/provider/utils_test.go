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
