package provider

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestSignInHint(t *testing.T) {
	pw := "pw"
	memberPW := authConfig{Member: &memberSignIn{MasterPassword: &pw}}
	memberKC := authConfig{Member: &memberSignIn{UseKeyConnector: true, KeyConnectorURL: "https://kc.example.com"}}

	tests := []struct {
		name string
		err  string
		cfg  authConfig
		want []string
		deny []string
	}{
		{
			name: "tls failure names host, not path",
			err:  "member sign-in: API error: error in reqwest-middleware: error sending request for url (https://localhost:18101/identity/connect/token?x=secret)",
			cfg:  memberPW,
			want: []string{"localhost:18101", "certificate"},
			deny: []string{"/identity", "secret"},
		},
		{
			name: "wrong master password",
			err:  "member sign-in: API error: Cryptography error, The decryption operation failed",
			cfg:  memberPW,
			want: []string{"master password is probably wrong", envMasterPassword},
		},
		{
			name: "decryption failure with key connector is not a password hint",
			err:  "member sign-in: API error: Cryptography error, The decryption operation failed",
			cfg:  memberKC,
			want: []string{"Key Connector"},
			deny: []string{"master password"},
		},
		{
			name: "key connector url mismatch",
			err:  "member sign-in: API error: The Key Connector URL doesn't match the organization's Key Connector URL",
			cfg:  memberKC,
			want: []string{"https://kc.example.com", "key_connector_url"},
		},
		{
			name: "key connector retrieval failed",
			err:  "member sign-in: API error: Key connector retrieval failed",
			cfg:  memberKC,
			want: []string{"Key Connector is running"},
		},
		{
			name: "unrelated error has no hint",
			err:  "member sign-in: API error: something else",
			cfg:  memberPW,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := signInHint(errors.New(tt.err), tt.cfg)
			for _, w := range tt.want {
				if !strings.Contains(got, w) {
					t.Errorf("hint %q does not contain %q", got, w)
				}
			}
			for _, d := range tt.deny {
				if strings.Contains(got, d) {
					t.Errorf("hint %q contains %q", got, d)
				}
			}
			if len(tt.want) == 0 && got != "" {
				t.Errorf("want no hint, got %q", got)
			}
		})
	}
}

func TestAuthenticateTimesOut(t *testing.T) {
	previousTimeout, previousNew := signInTimeout, newAuthenticatedClient
	t.Cleanup(func() { signInTimeout, newAuthenticatedClient = previousTimeout, previousNew })
	signInTimeout = 20 * time.Millisecond
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	newAuthenticatedClient = func(context.Context, authConfig) (smClient, []string, error) {
		<-release
		return nil, nil, nil
	}

	start := time.Now()
	_, _, err := authenticate(context.Background(), authConfig{})
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("want timeout error, got %v", err)
	}
	if time.Since(start) > 5*time.Second {
		t.Fatalf("authenticate took too long: %s", time.Since(start))
	}
}

func TestAuthenticatePassesResultThrough(t *testing.T) {
	previous := newAuthenticatedClient
	t.Cleanup(func() { newAuthenticatedClient = previous })
	want := &mockClient{}
	newAuthenticatedClient = func(context.Context, authConfig) (smClient, []string, error) {
		return want, []string{"org-1"}, nil
	}
	got, ids, err := authenticate(context.Background(), authConfig{})
	if err != nil || got != smClient(want) || len(ids) != 1 {
		t.Fatalf("got %v %v %v", got, ids, err)
	}
}

func TestConflictingUnlockOptionsNamesSources(t *testing.T) {
	block := &memberSignInModel{
		ClientID:        types.StringValue("user.abc"),
		ClientSecret:    types.StringValue("s"),
		MasterPassword:  types.StringValue("pw"),
		UseKeyConnector: types.BoolNull(),
		KeyConnectorURL: types.StringNull(),
	}
	env := map[string]string{envKeyConnectorURL: "https://kc.example.com"}
	_, diags := resolveMemberSignIn(block, func(k string) string { return env[k] })
	if !diags.HasError() {
		t.Fatal("want error")
	}
	detail := diags.Errors()[0].Detail()
	for _, w := range []string{"master_password (configuration)", "key_connector_url (" + envKeyConnectorURL + " environment variable)"} {
		if !strings.Contains(detail, w) {
			t.Errorf("detail %q does not contain %q", detail, w)
		}
	}
	if strings.Contains(detail, "pw") && strings.Contains(detail, "=pw") {
		t.Errorf("detail leaks the password: %q", detail)
	}
}
