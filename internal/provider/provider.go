package provider

import (
	"context"
	"os"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/barleyj/terraform-provider-clickops/internal/resource_s3_bucket"
)

var _ provider.Provider = (*clickopsProvider)(nil)

// New returns the clickops provider, which manages AWS resources the way
// nature intended: by clicking on them.
func New() provider.Provider {
	return &clickopsProvider{}
}

type clickopsProvider struct{}

type providerModel struct {
	ChromeUserDataDir  types.String `tfsdk:"chrome_user_data_dir"`
	Headless           types.Bool   `tfsdk:"headless"`
	AWSConsoleUsername types.String `tfsdk:"aws_console_username"`
	AWSConsolePassword types.String `tfsdk:"aws_console_password"`
	Region             types.String `tfsdk:"region"`
	ScreenshotDir      types.String `tfsdk:"screenshot_dir"`
}

func (p *clickopsProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "clickops"
}

func (p *clickopsProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages AWS resources by driving a real Chrome browser through the " +
			"AWS Management Console. ClickOps as a Service, for your Infrastructure as Code.",
		Attributes: map[string]schema.Attribute{
			"chrome_user_data_dir": schema.StringAttribute{
				Optional: true,
				Description: "Path to a Chrome --user-data-dir profile that is already logged " +
					"into the AWS console. This is the recommended auth path: no credentials " +
					"touch the provider at all. Chrome must not already be running with this " +
					"profile. Falls back to the CLICKOPS_CHROME_USER_DATA_DIR environment variable.",
			},
			"headless": schema.BoolAttribute{
				Optional: true,
				Description: "Run Chrome headless. Defaults to false, because watching your " +
					"IaC tool use a mouse is the entire point.",
			},
			"aws_console_username": schema.StringAttribute{
				Optional: true,
				Description: "IAM user name for the fragile sign-in-form fallback. Prefer " +
					"chrome_user_data_dir. Falls back to CLICKOPS_AWS_CONSOLE_USERNAME. " +
					"Breaks on any console DOM change and cannot get past MFA.",
			},
			"aws_console_password": schema.StringAttribute{
				Optional:  true,
				Sensitive: true,
				Description: "IAM user password for the fragile sign-in-form fallback. " +
					"Source this from an environment variable (CLICKOPS_AWS_CONSOLE_PASSWORD), " +
					"never a literal in .tf — it would land in plan output and logs.",
			},
			"region": schema.StringAttribute{
				Optional: true,
				Description: "Default AWS region for resources that don't set one. Falls back " +
					"to AWS_REGION / AWS_DEFAULT_REGION, then us-east-1.",
			},
			"screenshot_dir": schema.StringAttribute{
				Optional: true,
				Description: "Directory to write screenshots into when a console interaction " +
					"fails (and it will). Defaults to ./clickops-screenshots.",
			},
		},
	}
}

func (p *clickopsProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var config providerModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	cfg := resource_s3_bucket.Config{
		UserDataDir:   stringOr(config.ChromeUserDataDir, os.Getenv("CLICKOPS_CHROME_USER_DATA_DIR")),
		Headless:      config.Headless.ValueBool(),
		Username:      stringOr(config.AWSConsoleUsername, os.Getenv("CLICKOPS_AWS_CONSOLE_USERNAME")),
		Password:      stringOr(config.AWSConsolePassword, os.Getenv("CLICKOPS_AWS_CONSOLE_PASSWORD")),
		DefaultRegion: stringOr(config.Region, firstNonEmpty(os.Getenv("AWS_REGION"), os.Getenv("AWS_DEFAULT_REGION"), "us-east-1")),
		ScreenshotDir: stringOr(config.ScreenshotDir, "clickops-screenshots"),
	}

	// The browser is launched lazily on first console interaction, so a plan
	// that touches no clickops resources doesn't pop a Chrome window.
	client := resource_s3_bucket.NewClient(cfg)
	resp.ResourceData = client
	resp.DataSourceData = client
}

func (p *clickopsProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		resource_s3_bucket.New,
	}
}

func (p *clickopsProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return nil
}

func stringOr(v types.String, fallback string) string {
	if !v.IsNull() && v.ValueString() != "" {
		return v.ValueString()
	}
	return fallback
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
