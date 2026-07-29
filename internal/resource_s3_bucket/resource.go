package resource_s3_bucket

import (
	"context"
	"fmt"
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	frameworkvalidator "github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
)

var (
	_ resource.Resource                = (*s3BucketResource)(nil)
	_ resource.ResourceWithConfigure   = (*s3BucketResource)(nil)
	_ resource.ResourceWithImportState = (*s3BucketResource)(nil)
)

// New returns the clickops_s3_bucket resource.
func New() resource.Resource {
	return &s3BucketResource{}
}

type s3BucketResource struct {
	client *Client
}

type s3BucketModel struct {
	ID     types.String `tfsdk:"id"`
	ARN    types.String `tfsdk:"arn"`
	Name   types.String `tfsdk:"name"`
	Region types.String `tfsdk:"region"`
}

func (r *s3BucketResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_s3_bucket"
}

func (r *s3BucketResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "An S3 bucket, created by clicking 'Create bucket' in the AWS console " +
			"with a real browser. Any change forces replacement: the browser clicks 'Delete' " +
			"and then 'Create bucket' again, because teaching it a partial in-place PATCH " +
			"isn't worth it.",
		Attributes: map[string]schema.Attribute{
			"name": schema.StringAttribute{
				Required: true,
				Description: "Bucket name. Typed, character by character, into the console's " +
					"'Bucket name' field.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					frameworkvalidator.LengthBetween(3, 63),
					frameworkvalidator.RegexMatches(
						regexp.MustCompile(`^[a-z0-9][a-z0-9.-]*[a-z0-9]$`),
						"must be a valid S3 bucket name (lowercase letters, numbers, dots, hyphens)",
					),
				},
			},
			"region": schema.StringAttribute{
				Optional: true,
				Description: "AWS region. Used to open the region-scoped console before " +
					"navigating to S3. Defaults to the provider's region.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "The bucket name (S3 bucket names are globally unique, which is convenient).",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"arn": schema.StringAttribute{
				Computed:    true,
				Description: "Bucket ARN, scraped off the console's bucket properties page.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

func (r *s3BucketResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	client, ok := req.ProviderData.(*Client)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected provider data",
			fmt.Sprintf("Expected *resource_s3_bucket.Client, got %T", req.ProviderData),
		)
		return
	}
	r.client = client
}

func (r *s3BucketResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan s3BucketModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	name := plan.Name.ValueString()
	region := r.region(plan)

	arn, err := r.client.CreateBucket(ctx, name, region)
	if err != nil {
		resp.Diagnostics.AddError(
			"Failed to click 'Create bucket'",
			fmt.Sprintf("The browser could not create bucket %q via the console: %s", name, err),
		)
		return
	}

	plan.ID = types.StringValue(name)
	plan.ARN = types.StringValue(arn)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *s3BucketResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state s3BucketModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	name := state.Name.ValueString()
	if name == "" {
		name = state.ID.ValueString()
		state.Name = types.StringValue(name)
	}
	region := r.region(state)

	exists, err := r.client.BucketExists(ctx, name, region)
	if err != nil {
		resp.Diagnostics.AddError(
			"Failed to scrape the bucket list",
			fmt.Sprintf("The browser could not confirm whether bucket %q exists: %s", name, err),
		)
		return
	}
	if !exists {
		// Someone deleted it — probably by clicking, the traditional way.
		resp.State.RemoveResource(ctx)
		return
	}

	state.ID = types.StringValue(name)
	if state.ARN.IsNull() || state.ARN.IsUnknown() {
		state.ARN = types.StringValue("arn:aws:s3:::" + name)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *s3BucketResource) Update(_ context.Context, _ resource.UpdateRequest, resp *resource.UpdateResponse) {
	// Every attribute forces replacement, so Terraform never calls this.
	resp.Diagnostics.AddError(
		"In-place update is not supported",
		"clickops_s3_bucket only knows two clicks: 'Create bucket' and 'Delete'. "+
			"All changes destroy and recreate.",
	)
}

func (r *s3BucketResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state s3BucketModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	name := state.Name.ValueString()
	region := r.region(state)

	if err := r.client.DeleteBucket(ctx, name, region); err != nil {
		resp.Diagnostics.AddError(
			"Failed to click 'Delete bucket'",
			fmt.Sprintf("The browser could not delete bucket %q via the console: %s", name, err),
		)
	}
}

func (r *s3BucketResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("name"), req.ID)...)
}

func (r *s3BucketResource) region(m s3BucketModel) string {
	if !m.Region.IsNull() && m.Region.ValueString() != "" {
		return m.Region.ValueString()
	}
	return r.client.DefaultRegion()
}
