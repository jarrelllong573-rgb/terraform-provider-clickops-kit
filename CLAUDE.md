# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## What this is

`terraform-provider-clickops` is a Terraform provider whose `Create`/`Read`/`Update`/`Delete`
implementation drives a real headless/visible Chrome browser via WebDriver/CDP to click through
the **AWS Management Console UI**, instead of calling the AWS API. `terraform apply` really
creates a real S3 bucket, but by typing into console form fields and clicking buttons, not by
calling `s3:CreateBucket`.

This is an intentional joke about ClickOps taken to its logical extreme — see the "Why does
this exist" and "Non-goals" sections of `README.md` for the full framing. Treat that framing as
a real constraint on scope, not just flavor text:

- **Do not** make this more production-ready (add CI, add idempotency guarantees, harden it for
  real accounts). Per the README, that "misses the joke."
- **Do** feel free to make the WebDriver flow itself more robust (better selectors, retries,
  screenshot-on-failure) — that's explicitly welcome.
- **Never** put credentials in `.tf`/`.tfstate`. If console login needs credentials, source them
  from environment variables the same way the official AWS provider does, and prefer an IAM
  Identity Center / SSO session over long-lived IAM user passwords.

## Current repo state

This repo is **pre-implementation** — as of now it contains only `README.md` (which documents a
*proposed* layout) plus a `.claude/` agent-tooling scaffold. There is no `go.mod`, no Go source,
and no Terraform code yet, and the directory is not yet a git repository. There is consequently
no build/lint/test command to run today. When implementing, follow the tech stack and proposed
layout below rather than inventing a different structure.

## Intended architecture (per README)

```
terraform apply
      │
      ▼
terraform-provider-clickops (Go, terraform-plugin-framework)
      │
      ▼
Selenium WebDriver (chromedriver) — or go-rod/rod over CDP
      │
      ▼
real Chrome browser
      │
      ▼
console.aws.amazon.com  →  clicks "Create bucket"  →  real S3 bucket exists
```

- `Create` types the bucket name into the console's "Create bucket" form and submits it.
- `Read` (drift detection / import) drives to the S3 console's bucket list and scrapes the DOM
  to confirm the bucket still exists — no `s3:ListBuckets` call.
- `Update` is intentionally unsupported: any diff destroys and recreates the bucket by clicking
  "Delete" then "Create bucket" again, since a partial in-place console PATCH isn't worth
  building for a POC.

Proposed layout:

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

- `terraform-plugin-framework` for the provider SDK.
- `go-rod/rod` (talks CDP directly, no separate chromedriver binary) preferred over
  `tebeka/selenium`; the README calls out Rod as the simpler choice for this POC.
- `chromedriver` only needed if the Selenium path is used instead of Rod.
- A real AWS account with real console credentials — there is no mocked/sandboxed console to
  test against.

## Resource scope

Only one resource is in scope: `clickops_s3_bucket`.

- `name` (required, forces replacement) — typed into the console's "Bucket name" field.
- `region` (optional) — selected from the console's region dropdown before navigating to S3.
- `id` / `arn` (computed) — scraped from the console's bucket detail page after creation.

## Auth

Logging into the AWS console is the one piece of real engineering here (the console isn't
designed to be automated):

- Preferred approach: point WebDriver at an existing Chrome profile (`--user-data-dir`) that's
  already logged into the console, avoiding in-provider credential handling and MFA entirely.
- Driving the actual sign-in form directly is more scriptable but fragile — it breaks on any
  console DOM/selector change and can't get past MFA.

## Non-goals

This is a laptop-only talk prop, never CI or production:

- No idempotency guarantees — AWS console DOM/routes/button text have no SemVer; confirm
  `plan` output manually rather than trusting it blindly.
- No CI usage — a locked-down CI runner can't survive a headless console session, MFA, or a WAF
  challenge.
- No production accounts — sandbox/dev only, resources tagged and budgets alarmed.
- Not a replacement for `hashicorp/aws` — that's the provider to actually use for real work.
