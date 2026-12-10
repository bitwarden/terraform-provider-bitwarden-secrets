package provider

import (
	"fmt"
	"log"
	"math/rand"
	"os"
	"testing"
	"time"

	"github.com/bitwarden/sdk-go/v2"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/joho/godotenv"
)

var (
	// testAccProtoV6ProviderFactories are used to instantiate a provider during
	// acceptance testing. The factory function will be invoked for every Terraform
	// CLI command executed to create a provider server to which the CLI can
	// reattach.
	testAccProtoV6ProviderFactories = map[string]func() (tfprotov6.ProviderServer, error){
		"bitwarden-secrets": providerserver.NewProtocol6WithError(New("test")()),
	}

	seededRand = rand.New(rand.NewSource(time.Now().UnixNano()))
)

const (
	charset           = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	envFileAccTests   = "../../.env.local.test"
	envFileNoAccess   = "../../.env.local.no.access"
	apiUrlKey         = "BW_API_URL"
	identityUrlKey    = "BW_IDENTITY_API_URL"
	accessTokenKey    = "BW_ACCESS_TOKEN"
	organizationIDKey = "BW_ORGANIZATION_ID"
	stateFileKey      = "BW_STATE_FILE"
)

func generateRandomString() string {
	b := make([]byte, 8)
	for i := range b {
		b[i] = charset[seededRand.Intn(len(charset))]
	}

	return string(b)
}

// testAccPreCheck skips the test unless TF_ACC is set and every env file it needs exists, so
// `go test ./...` passes without a Bitwarden server. With no files given it checks the default
// access-token env file.
func testAccPreCheck(t *testing.T, envFiles ...string) {
	t.Helper()
	if os.Getenv(resource.EnvTfAcc) == "" {
		t.Skipf("acceptance tests skipped unless env '%s' set", resource.EnvTfAcc)
	}
	if len(envFiles) == 0 {
		envFiles = []string{envFileAccTests}
	}
	for _, f := range envFiles {
		if _, err := os.Stat(f); err != nil {
			t.Skipf("acceptance test env file %s not found", f)
		}
	}
}

func resolveFilePath(filePath []string) string {
	if len(filePath) == 0 {
		return envFileAccTests
	}
	if len(filePath) > 1 {
		log.Println("The calling test function passed more than 1 filePath to .env files. Only the first was used.")
	}
	return filePath[0]
}

func readEnvFile(envFile string) (map[string]string, error) {
	envMap, err := godotenv.Read(envFile)
	if err != nil {
		return nil, fmt.Errorf("error loading %s file: %w", envFile, err)
	}

	mandatoryKeys := map[string]string{
		apiUrlKey:         "apiUrl is missing or empty",
		identityUrlKey:    "identityUrl is missing or empty",
		accessTokenKey:    "accessToken is missing or empty",
		organizationIDKey: "organizationId is missing or empty",
		stateFileKey:      "stateFile is missing or empty",
	}

	for key, errMsg := range mandatoryKeys {
		if value, exists := envMap[key]; !exists || value == "" {
			return nil, fmt.Errorf("%s. Please verify .env file: %s", errMsg, envFile)
		}
	}

	return envMap, nil
}

// readEnvFileKeys reads an env file and fails if any of the given keys is missing or empty.
func readEnvFileKeys(envFile string, keys ...string) (map[string]string, error) {
	envMap, err := godotenv.Read(envFile)
	if err != nil {
		return nil, fmt.Errorf("error loading %s file: %w", envFile, err)
	}
	for _, key := range keys {
		if envMap[key] == "" {
			return nil, fmt.Errorf("%s is missing or empty. Please verify .env file: %s", key, envFile)
		}
	}
	return envMap, nil
}

func newBitwardenClient() (sdk.BitwardenClientInterface, string, error) {
	envFilePath := resolveFilePath(nil)
	envMap, err := readEnvFile(envFilePath)
	if err != nil {
		return nil, "", err
	}

	apiUrl := envMap[apiUrlKey]
	identityUrl := envMap[identityUrlKey]
	accessToken := envMap[accessTokenKey]
	organizationId := envMap[organizationIDKey]
	stateFile := envMap[stateFileKey]

	bitwardenClient, err := sdk.NewBitwardenClient(&apiUrl, &identityUrl)
	if err != nil {
		return nil, "", err
	}

	err = bitwardenClient.AccessTokenLogin(accessToken, &stateFile)
	if err != nil {
		return nil, "", err
	}

	return bitwardenClient, organizationId, nil
}

func preCheckUnsetAllEnvVars() {
	err := unsetAllEnvVars()
	if err != nil {
		log.Fatalf("Error unsetting environment variables: %v\n", err)
	}
}

func checkDestroyUnsetAllEnvVars(_ *terraform.State) error {
	return unsetAllEnvVars()
}

func unsetAllEnvVars() error {
	keys := []string{apiUrlKey,
		identityUrlKey,
		accessTokenKey,
		organizationIDKey,
		stateFileKey,
		envClientID,
		envClientSecret,
		envMasterPassword,
		envUseKeyConnector,
		envKeyConnectorURL}

	for _, key := range keys {
		err := os.Unsetenv(key)
		if err != nil {
			return err
		}
	}

	return nil
}

func buildProviderConfigFromEnvFile(t *testing.T, filePath ...string) string {
	envFilePath := resolveFilePath(filePath)
	envMap, err := readEnvFile(envFilePath)
	if err != nil {
		t.Fatalf("Error during provider configuration build: %s", err.Error())
	}

	apiUrl := envMap[apiUrlKey]
	identityUrl := envMap[identityUrlKey]
	accessToken := envMap[accessTokenKey]
	organizationId := envMap[organizationIDKey]

	providerConfig := fmt.Sprintf(`
        provider "bitwarden-secrets" {
            api_url = "%s"
            identity_url = "%s"
            access_token = "%s"
            organization_id = "%s"
        }`, apiUrl, identityUrl, accessToken, organizationId)

	return providerConfig
}

type SecretResourceConfig struct {
	key          types.String
	value        types.String
	note         types.String
	projectId    types.String
	length       types.Int64
	minLowercase types.Int64
	minNumber    types.Int64
	minUppercase types.Int64
}

func buildSecretResourceConfig(config SecretResourceConfig) string {
	configString := `

	resource "bitwarden-secrets_secret" "test" {`
	if config.key.ValueString() != "" {
		configString += fmt.Sprintf(`
			key = "%s"`, config.key.ValueString())
	}
	if config.value.ValueString() != "" {
		configString += fmt.Sprintf(`
			value = "%s"`, config.value.ValueString())
	}
	if config.note.ValueString() != "" {
		configString += fmt.Sprintf(`
			note = "%s"`, config.note.ValueString())
	}
	if config.projectId.ValueString() != "" {
		configString += fmt.Sprintf(`
			project_id = "%s"`, config.projectId.ValueString())
	}
	if config.length.ValueInt64() > 0 {
		configString += fmt.Sprintf(`
			length = %d`, config.length.ValueInt64())
	}
	if config.minLowercase.ValueInt64() > 0 {
		configString += fmt.Sprintf(`
			min_lowercase = %d`, config.minLowercase.ValueInt64())
	}
	if config.minNumber.ValueInt64() > 0 {
		configString += fmt.Sprintf(`
			min_number = %d`, config.minNumber.ValueInt64())
	}
	if config.minUppercase.ValueInt64() > 0 {
		configString += fmt.Sprintf(`
			min_uppercase = %d`, config.minUppercase.ValueInt64())
	}

	configString += `
	}`
	return configString
}
