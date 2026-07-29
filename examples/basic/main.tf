terraform {
  required_providers {
    clickops = {
      source = "local/example/clickops"
    }
  }
}

provider "clickops" {
  # Recommended: a Chrome profile that's already logged into the AWS console.
  # Log in once by hand (fitting, for this provider), then let the robot drive.
  # Chrome must NOT already be running with this profile.
  chrome_user_data_dir = "~/Library/Application Support/Google/Chrome/ClickOpsProfile"

  headless = false # watch it happen, that's the whole point

  # Failure screenshots land here.
  screenshot_dir = "clickops-screenshots"
}

resource "clickops_s3_bucket" "demo" {
  name   = "my-totally-normal-terraform-bucket-8675309"
  region = "us-east-1"
}

output "bucket_arn" {
  value = clickops_s3_bucket.demo.arn
}
