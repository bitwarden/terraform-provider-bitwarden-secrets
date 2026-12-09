package provider

import (
	"errors"
	"testing"
)

func TestIsNotFoundError(t *testing.T) {
	cases := map[string]struct {
		err  error
		want bool
	}{
		"nil":             {nil, false},
		"sdk 404":         {errFakeNotFound, true},
		"sdk 404 no body": {errors.New("API error: error in response: status code 404 Not Found: "), true},
		"sdk 400":         {errors.New("API error: error in response: status code 400 Bad Request: {}"), false},
		"sdk 500":         {errors.New("API error: error in response: status code 500 Internal Server Error: 404"), false},
		"4040 is not 404": {errors.New("status code 4040"), false},
		"unrelated":       {errors.New("API error: unknown"), false},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := isNotFoundError(tc.err); got != tc.want {
				t.Errorf("isNotFoundError(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}
