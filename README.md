# Terraform Provider -  Bitwarden Secrets Manager

_This Terraform provider is built with the [Terraform Plugin Framework](https://github.com/hashicorp/terraform-plugin-framework)._

The purpose of this Terraform Provider is to streamline the process of using Bitwarden Secrets Manager within Terraform and OpenTofu, making it more secure and efficient.

## Requirements

- [Terraform](https://developer.hashicorp.com/terraform/downloads) >= 1.10 or [OpenTofu](https://opentofu.org/docs/intro/install/) >= 1.11, for ephemeral resources. Configurations without ephemeral resources still work with Terraform 1.5+.
- [Go](https://golang.org/doc/install) >= 1.25.8

## Signing in

The provider signs in in one of two ways:

- **Machine account:** set `access_token` (or `BW_ACCESS_TOKEN`). This reads and manages secrets and projects the machine account can access.
- **Organization member:** add a `member_sign_in` block with a personal API key and one unlock option. This also manages machine accounts, their access tokens and access policies. See the [provider documentation](./docs/index.md#member-sign-in).

`api_url` and `identity_url` must be `https://` URLs. The SDK only connects over HTTPS, so sign-in fails against an `http://` endpoint.

## Developing the provider

If you wish to work on the provider, you'll first need [Go](http://www.golang.org) installed on your machine (see [Requirements](#requirements) above).

### Building the provider

#### Local development

1. Clone the repository
2. Enter the repository directory
3. Execute `go mod tidy` to install all dependencies
4. Build the provider using the Go `install` command:
    ```shell
    go install .
    ```

This will build a dynamically linked binary for the provider and puts it in the `$GOPATH/bin` directory.

#### CGO and statically linked binaries

This provider is using the official [`sdk-go`](https://github.com/bitwarden/sdk-go) from [Bitwarden](https://github.com/bitwarden).
This dependency utilizes `CGO`.
In order to build a statically linked binary for linux, the following build configuration is necessary:

1. The library `musl-tools` needs to be available on the system
2. The following environment variables need to be set:
    ```bash
    go env -w CGO_ENABLED="1"
    go env -w CC="musl-gcc"
    go env -w CGO_LDFLAGS="-static -Wl,-unresolved-symbols=ignore-all"
    ```
   
Using this configuration, `go install .` and `go build` should generate statically linked binaries.

### Development overrides

In order to tell `terraform` to use the local build of the provider, add a `dev_override`.
Therefore, create or open the file `~/.terraformrc` and add an entry for the `bitwarden-secrets` provider:

```text
provider_installation {
  dev_overrides {
      "registry.terraform.io/bitwarden/bitwarden-secrets" = "/Users/user-name/go/bin"
      "registry.opentofu.org/bitwarden/bitwarden-secrets" = "/Users/user-name/go/bin"
  }

  # For all other providers, install them directly from their origin provider
  # registries as normal. If you omit this, Terraform will _only_ use
  # the dev_overrides block, and so no other providers will be available.
  direct {}
}
```

### Creating documentation

The usage documentation of the provider can be found inside the [`/docs`](./docs) folder.
This documentation is partly generated automatically from the source code and partly written by hand.
It uses the [`tfplugindocs`](https://github.com/hashicorp/terraform-plugin-docs) and Hashicorp's official guides on how to write good [provider documentation](https://developer.hashicorp.com/terraform/registry/providers/docs).

To generate or update documentation, run `go generate`. The page layouts live in [`/templates`](./templates), one per object type (`resources`, `data-sources`, `ephemeral-resources`) plus `index.md.tmpl` for the provider page. Edit the templates or the schema descriptions in the code, never the generated files in `/docs`.

```
// Run "go generate" to format example terraform files and generate the docs for the registry/website

// If you do not have terraform installed, you can remove the formatting command, but it is suggested to
// ensure the documentation is formatted properly.
//go:generate terraform fmt -recursive ./examples/

// Run the docs generation tool, check its repository for more information on how it works and how docs
// can be customized.
//go:generate go run github.com/hashicorp/terraform-plugin-docs/cmd/tfplugindocs generate
```

### Adding dependencies

This provider uses [Go modules](https://github.com/golang/go/wiki/Modules).
Please see the Go documentation for the most up-to-date information about using Go modules.

To add a new dependency `github.com/author/dependency` to your Terraform provider:

```shell
go get github.com/author/dependency
go mod tidy
```

Then commit the changes to `go.mod` and `go.sum`.

### Acceptance Tests

In order to run the full suite of Acceptance tests, you need to provide the following 2 `.env` files:

1. `.env.local.test`
2. `.env.local.no.access`

Both files should contain the following configuration values:

```text
BW_API_URL="https://your-api-test-endpoint.example.com"
BW_IDENTITY_API_URL="https://your-identity-test-endpoint.example.com"
BW_ACCESS_TOKEN="<your machine account access token >"
BW_ORGANIZATION_ID="< organization id  >"
BW_STATE_FILE=".bw-state-test"
```

*Important:* The second file `.env.local.no.access` needs to be configured with an access token belonging to a machine account with no project access.

The member sign-in acceptance tests also need a third file, `.env.local.member`. They are skipped when it is missing:

```text
BW_API_URL="https://your-api-test-endpoint.example.com"
BW_IDENTITY_API_URL="https://your-identity-test-endpoint.example.com"
BW_ORGANIZATION_ID="< organization id >"
BW_CLIENT_ID="user.< personal API key client id >"
BW_CLIENT_SECRET="< personal API key client secret >"
BW_MASTER_PASSWORD="< master password of that member >"
BW_TEST_GRANTEE_ORGANIZATION_USER_ID="< organization user id of a different member >"
```

The member needs Secrets Manager access in the organization and permission to create projects and machine accounts. The machine account access token test needs Terraform 1.10+ or OpenTofu 1.11+.
All acceptance tests are skipped unless `TF_ACC` is set, so `go test ./...` runs only the unit tests.
The file [`test_utils.go`](./internal/provider/test_utils.go) uses this file to create the necessary provider configuration.

*Note:* Acceptance tests create real resources, and often cost money to run.

If everything is provided, one can execute all acceptance tests with `make`:

#### Testing with `terraform` CLI

```shell
make testacc
```

#### Testing with `tofu` CLI

In order to run acceptance tests using the [OpenTofu](https://opentofu.org/) engine instead of Terraform, one needs to install the CLI first:
https://opentofu.org/.

Thereafter, the [`GNUmakefile`](./GNUmakefile) contains a specific command to run the acceptance test suite using the `tofu` CLI:

```shell
make testacc_tofu
```
