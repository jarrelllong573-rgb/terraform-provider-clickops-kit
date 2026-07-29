# clickops Provider

Manages AWS resources by driving a real Chrome browser through the AWS
Management Console. See the [repository README](https://github.com/barleyj/terraform-provider-clickops)
for why this exists and, more importantly, why you shouldn't use it.

## Example Usage

```hcl
provider "clickops" {
  chrome_user_data_dir = "~/Library/Application Support/Google/Chrome/ClickOpsProfile"
  headless             = false
}
```

## Schema

### Optional

- `chrome_user_data_dir` (String) — Path to a Chrome `--user-data-dir` profile
  already logged into the AWS console. Recommended auth path: no credentials
  touch the provider. Chrome must not already be running with this profile.
  Env fallback: `CLICKOPS_CHROME_USER_DATA_DIR`.
- `headless` (Boolean) — Run Chrome headless. Defaults to `false`.
- `aws_console_username` (String) — IAM user name for the fragile
  sign-in-form fallback. Env fallback: `CLICKOPS_AWS_CONSOLE_USERNAME`.
- `aws_console_password` (String, Sensitive) — IAM user password for the
  sign-in-form fallback. Source from `CLICKOPS_AWS_CONSOLE_PASSWORD`, never a
  literal in `.tf`.
- `region` (String) — Default region. Env fallback: `AWS_REGION` /
  `AWS_DEFAULT_REGION`, then `us-east-1`.
- `screenshot_dir` (String) — Where failure screenshots are written.
  Defaults to `./clickops-screenshots`.
