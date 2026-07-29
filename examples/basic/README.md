# Basic example

Creates one S3 bucket by clicking through the AWS console. On a laptop. On purpose.

## Setup

1. Build and install the provider locally:

   ```sh
   go build -o terraform-provider-clickops ..
   ```

2. Point Terraform at the local build with a dev override. Put this in
   `~/.terraformrc` (adjust the path):

   ```hcl
   provider_installation {
     dev_overrides {
       "local/example/clickops" = "/path/to/terraform-provider-clickops"
     }
     direct {}
   }
   ```

3. Create a dedicated Chrome profile and log into the AWS console in it once,
   by hand (savor it — it's the last manual click you'll ever make):

   ```sh
   open -na "Google Chrome" --args \
     --user-data-dir="$HOME/Library/Application Support/Google/Chrome/ClickOpsProfile"
   ```

   Then **quit that Chrome instance** — the provider needs exclusive use of
   the profile.

4. Pick a globally unique bucket name in `main.tf`, then:

   ```sh
   terraform plan   # skip `terraform init` — dev_overrides doesn't need it
   terraform apply  # a Chrome window opens; do not touch the mouse, it's taken
   ```

Use a sandbox account. Read the [Non-goals](../../README.md#non-goals) first.
