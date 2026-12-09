package provider

import (
	"context"
	"fmt"

	sdk "github.com/bitwarden/sdk-go/v2"
)

func init() {
	newAuthenticatedClient = newSDKClient
}

func newSDKClient(_ context.Context, cfg authConfig) (smClient, []string, error) {
	base, err := sdk.NewBitwardenClient(&cfg.APIURL, &cfg.IdentityURL)
	if err != nil {
		return nil, nil, fmt.Errorf("creating client: %w", err)
	}
	client, ok := base.(sdk.MemberClientInterface)
	if !ok {
		base.Close()
		return nil, nil, fmt.Errorf("creating client: the SDK client doesn't support member features")
	}

	if cfg.Member == nil {
		stateFile := cfg.StateFile
		if err := client.AccessTokenLogin(cfg.AccessToken, &stateFile); err != nil {
			client.Close()
			return nil, nil, fmt.Errorf("access token sign-in: %w", err)
		}
		return client, nil, nil
	}

	m := cfg.Member
	resp, err := client.MemberLogin(m.ClientID, m.ClientSecret, sdk.MemberUnlockOptions{
		MasterPassword:  m.MasterPassword,
		UseKeyConnector: m.UseKeyConnector,
		KeyConnectorURL: m.KeyConnectorURL,
	})
	if err != nil {
		client.Close()
		return nil, nil, fmt.Errorf("member sign-in: %w", err)
	}
	return client, resp.OrganizationIDS, nil
}
