# clickops_s3_bucket (Resource)

An S3 bucket, created by clicking "Create bucket" in the AWS console with a
real browser. Any change forces replacement: the browser clicks "Delete" and
then "Create bucket" again.

## Example Usage

```hcl
resource "clickops_s3_bucket" "demo" {
  name   = "my-totally-normal-terraform-bucket-8675309"
  region = "us-east-1"
}
```

## Schema

### Required

- `name` (String, Forces replacement) — Bucket name, typed into the console's
  "Bucket name" field.

### Optional

- `region` (String, Forces replacement) — AWS region. Defaults to the
  provider's region.

### Read-Only

- `id` (String) — The bucket name.
- `arn` (String) — Bucket ARN, scraped off the console's bucket properties page.

## Import

```sh
terraform import clickops_s3_bucket.demo my-totally-normal-terraform-bucket-8675309
```

Import drives the browser to the bucket list and scrapes the DOM to confirm
the bucket exists, which is the most expensive possible way to check.
