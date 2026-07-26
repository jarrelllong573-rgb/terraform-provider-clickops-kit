# terraform-provider-clickops-kit

> "Infrastructure as Code" but the code drives a browser.

A fully functional (and fully unhinged) Terraform provider that manages AWS
resources by **clicking around the AWS Management Console with WebDriver**,
instead of calling the AWS API. `terraform plan` / `terraform apply` work
normally — under the hood, a headless Chrome session logs into the console,
navigates to the S3 service, clicks "Create bucket", types the name, and
clicks "Create bucket" again.

This is a joke about ClickOps (manually clicking through cloud consoles
instead of using IaC) taken to its most absurd, technically-correct
conclusion: **IaC that performs ClickOps on your behalf.** It is also a real,
working proof of concept — `terraform apply` really will create a real S3
bucket, by really driving a real browser.

## Why does this exist

Every infra team has the same argument: "just click it in the console" vs.
"everything must be Terraform." This provider resolves the debate by doing
both at the same time. You get a `.tf` file, a state file, and `plan`/`apply`
— and every single change is executed as mouse clicks and keystrokes against
`console.aws.amazon.com`, screenshotted along the way for your amusement.

Do not use this for anything real. See [Non-goals](#non-goals).

## How it works

Terraform providers speak a gRPC plugin protocol to `terraform-plugin-sdk` /
`terraform-plugin-framework`. Nothing about that protocol requires the
provider to call an HTTP API on the backend — it just requires `Create`,
`Read`, `Update`, `Delete` functions that eventually converge state. This
provider's `Create` function happens to be implemented as a Selenium
WebDriver script instead of an `aws-sdk-go` call.

```
terraform apply
      │
      ▼
terraform-provider-clickops (Go, terraform-plugin-framework)
      │
      ▼
Selenium WebDriver (chromedriver)
      │
      ▼
real Chrome browser
      │
      ▼
console.aws.amazon.com  →  clicks "Create bucket" →  real S3 bucket exists
```

`Read` (for drift detection / import) reverses the trip: it drives the
browser to the S3 console's bucket list and scrapes the DOM to confirm the
bucket still exists, rather than calling `s3:ListBuckets`.

## Resource scope (POC)

Just one resource, because that's all a joke needs:

- `clickops_s3_bucket` — creates an S3 bucket via the console UI.
  - `name` (required, forces replacement) — bucket name typed into the
    console's "Bucket name" field.
  - `region` (optional) — selected from the console's region dropdown before
    navigating to S3.
  - `id` / `arn` (computed) — scraped from the console's bucket detail page
    after creation.

No `Update` support is planned — any diff just destroys and recreates the
bucket by clicking "Delete" and then "Create bucket" again, because that is
funnier and also genuinely simpler than teaching a browser script to do a
partial in-place PATCH.

## Example usage

```hcl
terraform {
  required_providers {
    clickops = {
      source = "local/example/clickops"
    }
  }
}

provider "clickops" {
  aws_console_username = var.aws_console_username
  aws_console_password = var.aws_console_password
  # or, more realistically, drive an already-authenticated
  # --user-data-dir Chrome profile so we don't fight MFA.
  chrome_user_data_dir  = "~/Library/Application Support/Google/Chrome/ClickOpsProfile"
  headless              = false # watch it happen, that's the whole point
}

resource "clickops_s3_bucket" "demo" {
  name   = "my-totally-normal-terraform-bucket-8675309"
  region = "us-east-1"
}
```

Running `terraform apply` pops open a real Chrome window, logs into the AWS
console (or reuses an already-logged-in profile — see
[Auth](#auth-the-only-hard-part)), and you get to watch your "infrastructure
as code" tool use a mouse.

## Repo layout (proposed)

```
.
├── main.go                     # provider entrypoint / plugin registration
├── internal/
│   ├── provider/
│   │   └── provider.go         # provider schema + client (WebDriver session) setup
│   └── resource_s3_bucket/
│       ├── resource.go         # Create/Read/Update/Delete, schema
│       └── console_actions.go  # the actual WebDriver clicking logic
├── examples/
│   └── basic/main.tf
├── docs/                        # generated via tfplugindocs
└── README.md
```

## Tech stack

- [`terraform-plugin-framework`](https://github.com/hashicorp/terraform-plugin-framework) —
  standard modern Terraform provider SDK.
- [`tebeka/selenium`](https://github.com/tebeka/selenium) or
  [`go-rod/rod`](https://github.com/go-rod/rod) — WebDriver/CDP client from Go.
  (Rod talks CDP directly and skips the separate chromedriver binary, which
  is one less moving part for a POC.)
- `chromedriver` (if using Selenium) matching the local Chrome version.
- Real AWS account + real AWS console credentials. Yes, really.

## Auth: the only hard part

The AWS console is not designed to be automated — that's rather the point of
this joke — so logging in is the one piece of real engineering here:

- **Easiest for a POC:** point WebDriver at an existing Chrome profile
  (`--user-data-dir`) where you're already logged into the AWS console. No
  credential handling in the provider at all.
- **Scriptable but fragile:** drive the actual IAM/root sign-in form. Breaks
  the moment AWS changes a `data-testid`, and falls over completely if MFA is
  enabled (which it always should be — see below).
- **Do not** hardcode long-lived root credentials into a `.tf` file to make
  login easier. If you need credentials in provider config for the login
  form, source them from environment variables the same way the official AWS
  provider does, and prefer an IAM Identity Center / SSO session over IAM
  user passwords.

## Non-goals

This is not, and will never be, something to actually run in CI or against a
production account:

- **No idempotency guarantees.** DOM structure, button text, and console
  routes change without notice; AWS console UI has no SemVer.
  - Confirm behavior manually before trusting `plan` output.
- **No secrets in state.** If auth ever needs a password, it must not end up
  in `.tf`/`.tfstate` in plaintext — treat this exactly like any other
  provider credential and pull it from env vars / a secrets manager.
- **No CI usage.** No headless AWS console session survives a locked-down CI
  runner, MFA, or a WAF challenge. This runs on a laptop, on purpose, while
  someone watches.
- **No production accounts.** Sandbox/dev only, with resources tagged and
  budgets alarmed, exactly like you'd want for any joke that can still run
  up an AWS bill.
- **Not a replacement for the AWS provider.** The real `hashicorp/aws`
  provider exists, is good, and should be what you actually use. This
  project's entire purpose is to be a funnier, worse version of it that
  happens to still technically work.

## Status

Proof of concept / talk prop. Point of the repo is "yes, this is technically
possible" — PRs that make it *more* production-ready are missing the joke;
PRs that make the WebDriver flow more robust (better selectors, retries,
screenshot-on-failure for debugging) are welcome.

## License

MIT — do whatever you want with this, but maybe don't put it near prod.
