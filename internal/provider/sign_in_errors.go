package provider

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// The SDK call blocks without a deadline when the server accepts the
// connection and never answers, and Terraform waits on ConfigureProvider.
var signInTimeout = 2 * time.Minute

var requestURLPattern = regexp.MustCompile(`error sending request for url \(([^)\s]+)\)`)

type signInResult struct {
	client          smClient
	organizationIDs []string
	err             error
}

// authenticate runs newAuthenticatedClient and gives up after signInTimeout.
// The SDK call can't be cancelled, so a late client is closed when it arrives.
func authenticate(ctx context.Context, cfg authConfig) (smClient, []string, error) {
	done := make(chan signInResult, 1)
	go func() {
		c, ids, err := newAuthenticatedClient(ctx, cfg)
		done <- signInResult{c, ids, err}
	}()

	timer := time.NewTimer(signInTimeout)
	defer timer.Stop()
	select {
	case r := <-done:
		return r.client, r.organizationIDs, r.err
	case <-timer.C:
		go func() {
			if r := <-done; r.err == nil {
				if closer, ok := r.client.(interface{ Close() }); ok {
					closer.Close()
				}
			}
		}()
		return nil, nil, fmt.Errorf("sign-in timed out after %s. The server accepted the connection but did not answer. Check api_url and identity_url", signInTimeout)
	}
}

// signInHint returns a short hint for known sign-in failures, or "".
func signInHint(err error, cfg authConfig) string {
	msg := err.Error()
	lower := strings.ToLower(msg)

	if m := requestURLPattern.FindStringSubmatch(msg); m != nil {
		host := m[1]
		if u, perr := url.Parse(m[1]); perr == nil && u.Host != "" {
			host = u.Host
		}
		return "The request to " + host + " failed. If the server uses a certificate that is self-signed or not trusted by this machine, " +
			"certificate verification fails and the provider can't turn it off. Also check the URL and the network connection."
	}

	member := cfg.Member
	if member != nil && member.MasterPassword != nil &&
		(strings.Contains(lower, "decryption operation failed") || strings.Contains(lower, "cryptography error")) {
		return "The master password is probably wrong. Check master_password in member_sign_in or the " + envMasterPassword + " environment variable."
	}

	if member != nil && (member.UseKeyConnector || member.KeyConnectorURL != "") {
		switch {
		case strings.Contains(lower, "key connector url doesn't match"):
			hint := "The Key Connector URL the organization returned differs from key_connector_url"
			if member.KeyConnectorURL != "" {
				hint += " (" + member.KeyConnectorURL + ")"
			}
			return hint + ". Fix key_connector_url, or remove it to use the organization's URL."
		case strings.Contains(lower, "key connector retrieval failed"):
			return "The Key Connector could not return the key. Check that the Key Connector is running and reachable from this machine."
		case strings.Contains(lower, "decryption operation failed") || strings.Contains(lower, "cryptography error"):
			return "The key from the Key Connector could not unlock this account. Check that the account uses this organization's Key Connector."
		}
	}
	return ""
}
