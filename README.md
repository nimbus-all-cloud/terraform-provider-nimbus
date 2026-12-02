# terraform-provider-nimbus

A Terraform provider that validates Terraform modules against the
[Nimbus](https://github.com/nimbus-all-cloud/emulator) cloud emulator Module
Marketplace at plan time. It ships a single data source,
`nimbus_module_validation`, and no resources.

The provider runs the same synchronous plan-only validation as the Nimbus
dashboard: Nimbus downloads (or receives an upload of) the module, runs the
selected OpenTofu or Terraform engine through `init`, `validate`, and
`plan -refresh=false`, then returns compatibility and cost analysis. Nimbus
never runs `apply`.

> **Pre-registry address.** Until this provider is published to a Terraform
> registry, its source address is `github.com/nimbus-all-cloud/provider`
> and it must be installed with CLI dev overrides or a filesystem mirror (see
> below).

## Provider configuration

| Attribute | Environment variable | Default | Description |
|---|---|---|---|
| `endpoint` | `NIMBUS_ENDPOINT` | `http://localhost:1704` | Nimbus server URL |
| `token` | `NIMBUS_TOKEN` | unset | `nim_...` API token (sensitive) |
| `workspace` | `NIMBUS_WORKSPACE` | `default` | Workspace sent as `X-Nimbus-Workspace` |

```hcl
provider "nimbus" {
  # All attributes are optional; environment variables are the usual source.
  # endpoint  = "http://localhost:1704"
  # token     = "nim_..."
  # workspace = "default"
}
```

Source builds of Nimbus have authentication disabled by default; published
images enforce it. When auth is on, POST endpoints such as module validation
require a token with the **developer** role.

### Minting a token

Create a developer-role token against the Nimbus API (see the Nimbus API
reference for details):

```bash
curl -fsS -X POST \
  -H "Authorization: Bearer $NIMBUS_ADMIN_SESSION" \
  -H 'Content-Type: application/json' \
  -d '{"role":"developer","workspace":"default"}' \
  "$NIMBUS_URL/api/v1/tokens"
```

Export the returned token as `NIMBUS_TOKEN`.

## Installing with CLI dev overrides

Build and verify locally with `make verify`, or build into a directory of your choice:

```bash
make install   # builds and copies to ~/terraform-dev/terraform-provider-nimbus
```

Add a dev override to your Terraform CLI configuration (`~/.terraformrc`):

```hcl
provider_installation {
  dev_overrides {
    "github.com/nimbus-all-cloud/provider" = "/Users/you/terraform-dev"
  }
  direct {}
}
```

Then run `terraform plan` and `terraform apply` directly — **skip
`terraform init`** for the overridden provider (Terraform prints a reminder
that the override is active).

### Filesystem mirror alternative

Instead of dev overrides you can lay the binary out as a local filesystem
mirror and point `provider_installation` at it (`make mirror`):

```text
~/terraform-mirror/github.com/nimbus-all-cloud/provider/0.1.0/darwin_arm64/terraform-provider-nimbus
```

```hcl
provider_installation {
  filesystem_mirror {
    path = "/Users/you/terraform-mirror"
  }
  direct {}
}
```

With a mirror, `terraform init` works normally.

## Data source: `nimbus_module_validation`

Runs one synchronous validation and exposes the report. `status == "failed"`
fails the Terraform plan (naming the first failed stage); `status ==
"incompatible"` emits a warning with the compatibility percentage; `passed`
is clean.

Exactly one module selector must be set: `registry_url`, or
`namespace` + `name` + `cloud_provider` (+ optional `version`), or `local_path`.

### Example: registry address

```hcl
data "nimbus_module_validation" "label" {
  namespace      = "aws-ia"
  name           = "label"
  cloud_provider = "aws"
  version        = "0.0.6"
  engine         = "opentofu"

  variables_json = jsonencode({
    namespace = "example"
    stage     = "test"
  })
}

output "label_compatibility" {
  value = data.nimbus_module_validation.label.compatibility_percentage
}
```

### Example: registry URL (uncurated module)

```hcl
data "nimbus_module_validation" "vpc" {
  registry_url = "https://registry.terraform.io/modules/terraform-aws-modules/vpc/aws/6.5.1"

  # Required by the server for modules outside the curated catalog.
  acknowledge_untrusted_code = true

  variables_json = jsonencode({
    name = "nimbus-test"
    cidr = "10.0.0.0/16"
  })
}
```

### Example: local path

```hcl
data "nimbus_module_validation" "local_module" {
  local_path     = "${path.module}/modules/network"
  cloud_provider = "aws"

  # Always required for local modules: their code is uploaded to and
  # executed on the Nimbus server.
  acknowledge_untrusted_code = true

  variables_json = jsonencode({ az_count = 2 })
}
```

### Argument reference

| Argument | Type | Description |
|---|---|---|
| `registry_url` | string | Canonical `https://registry.terraform.io/modules/<ns>/<name>/<system>[/<version>\|latest]` URL |
| `namespace` | string | Registry namespace; requires `name` and `cloud_provider` |
| `name` | string | Registry module name; requires `namespace` and `cloud_provider` |
| `cloud_provider` | string | `aws`, `azurerm`, or `google`; required for `local_path` (named `cloud_provider` because `provider` is a reserved Terraform meta-argument) |
| `version` | string | Exact module version (registry address selector only) |
| `local_path` | string | Local module directory, uploaded as tar.gz |
| `engine` | string | `opentofu` or `terraform` (server default: `terraform`) |
| `variables_json` | string | Module inputs as a JSON object (max 256 entries) |
| `acknowledge_untrusted_code` | bool | Trust acknowledgement; always required for `local_path`, required by the server for uncurated registry modules |

### Attribute reference

| Attribute | Description |
|---|---|
| `id` | Validation report ID |
| `status` | `passed`, `incompatible`, or `failed` |
| `execution_engine` / `execution_engine_version` | Engine that ran the validation |
| `module_digest` | Canonical `sha256-tree-v1` digest of the module tree |
| `plan_resources`, `plan_add`, `plan_change`, `plan_destroy` | Planned counts |
| `compatibility_percentage` | Percentage of planned resources Nimbus emulates |
| `total_monthly_cost`, `currency` | Predicted monthly cost |
| `warnings` | Server warnings (list of strings) |
| `report_json` | Full validation report as JSON |

## Limitations

- Validation is **plan-only and synchronous**. The server can take up to 15
  minutes per validation (first runs download the module and provider
  plugins), so plans may take minutes. The provider HTTP client waits up to
  16 minutes.
- Local uploads are capped server-side at 8 MiB compressed, 512 files, and
  4 MiB per file. `.terraform/`, `.git/`, and `*.tfplan` leftovers are
  excluded from the upload automatically.

## Development

```bash
go build ./...
go test ./...
go vet ./...
```
