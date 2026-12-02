package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework-validators/datasourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/nimbus-all-cloud/provider/internal/client"
)

var (
	_ datasource.DataSource                     = (*moduleValidationDataSource)(nil)
	_ datasource.DataSourceWithConfigValidators = (*moduleValidationDataSource)(nil)
	_ datasource.DataSourceWithValidateConfig   = (*moduleValidationDataSource)(nil)
)

type moduleValidationDataSource struct {
	client *client.Client
}

// NewModuleValidationDataSource returns the nimbus_module_validation data source.
func NewModuleValidationDataSource() datasource.DataSource {
	return &moduleValidationDataSource{}
}

func (d *moduleValidationDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_module_validation"
}

func (d *moduleValidationDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Runs a synchronous Nimbus Module Marketplace validation for a registry module or a local module directory. The plan fails when the validation status is failed and warns when it is incompatible.",
		Attributes: map[string]schema.Attribute{
			"registry_url": schema.StringAttribute{
				Description: "Canonical Terraform Registry module URL (https://registry.terraform.io/modules/<namespace>/<name>/<system>[/<version>|latest]). Exactly one of registry_url, namespace/name/cloud_provider, or local_path must be set.",
				Optional:    true,
			},
			"namespace": schema.StringAttribute{
				Description: "Registry module namespace. Must be set together with name and cloud_provider.",
				Optional:    true,
			},
			"name": schema.StringAttribute{
				Description: "Registry module name. Must be set together with namespace and cloud_provider.",
				Optional:    true,
			},
			"cloud_provider": schema.StringAttribute{
				Description: "Module provider target (aws, azurerm, or google). Must be set together with namespace and name; required for local_path. Named cloud_provider because provider is a reserved Terraform meta-argument.",
				Optional:    true,
			},
			"version": schema.StringAttribute{
				Description: "Registry module version. Only valid with the namespace/name/cloud_provider selector.",
				Optional:    true,
			},
			"local_path": schema.StringAttribute{
				Description: "Path to a local module directory to upload and validate. Requires acknowledge_untrusted_code = true and cloud_provider.",
				Optional:    true,
			},
			"engine": schema.StringAttribute{
				Description: "Execution engine: opentofu or terraform. The server default is terraform.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.OneOf("opentofu", "terraform"),
				},
			},
			"variables_json": schema.StringAttribute{
				Description: "Module input variables as a JSON object string (maximum 256 entries).",
				Optional:    true,
			},
			"acknowledge_untrusted_code": schema.BoolAttribute{
				Description: "Acknowledges executing uncurated module code. Always required for local_path; for registry modules the server reports when it is required.",
				Optional:    true,
			},

			"id": schema.StringAttribute{
				Description: "Validation report ID.",
				Computed:    true,
			},
			"status": schema.StringAttribute{
				Description: "Validation status: passed, incompatible, or failed.",
				Computed:    true,
			},
			"execution_engine": schema.StringAttribute{
				Description: "Engine that executed the validation.",
				Computed:    true,
			},
			"execution_engine_version": schema.StringAttribute{
				Description: "Version of the engine that executed the validation.",
				Computed:    true,
			},
			"module_digest": schema.StringAttribute{
				Description: "Canonical sha256-tree-v1 digest of the validated module source tree.",
				Computed:    true,
			},
			"plan_resources": schema.Int64Attribute{
				Description: "Total planned resource count.",
				Computed:    true,
			},
			"plan_add": schema.Int64Attribute{
				Description: "Planned resources to add.",
				Computed:    true,
			},
			"plan_change": schema.Int64Attribute{
				Description: "Planned resources to change.",
				Computed:    true,
			},
			"plan_destroy": schema.Int64Attribute{
				Description: "Planned resources to destroy.",
				Computed:    true,
			},
			"compatibility_percentage": schema.Float64Attribute{
				Description: "Percentage of planned cloud resources with a Nimbus Terraform mapping.",
				Computed:    true,
			},
			"total_monthly_cost": schema.Float64Attribute{
				Description: "Predicted total monthly cost.",
				Computed:    true,
			},
			"currency": schema.StringAttribute{
				Description: "Currency of total_monthly_cost.",
				Computed:    true,
			},
			"warnings": schema.ListAttribute{
				Description: "Warnings returned by the validation.",
				Computed:    true,
				ElementType: types.StringType,
			},
			"report_json": schema.StringAttribute{
				Description: "Full validation report as JSON.",
				Computed:    true,
			},
		},
	}
}

func (d *moduleValidationDataSource) ConfigValidators(_ context.Context) []datasource.ConfigValidator {
	return []datasource.ConfigValidator{
		datasourcevalidator.ExactlyOneOf(
			path.MatchRoot("registry_url"),
			path.MatchRoot("local_path"),
			path.MatchRoot("namespace"),
		),
	}
}

type moduleValidationModel struct {
	RegistryURL              types.String `tfsdk:"registry_url"`
	Namespace                types.String `tfsdk:"namespace"`
	Name                     types.String `tfsdk:"name"`
	Provider                 types.String `tfsdk:"cloud_provider"`
	Version                  types.String `tfsdk:"version"`
	LocalPath                types.String `tfsdk:"local_path"`
	Engine                   types.String `tfsdk:"engine"`
	VariablesJSON            types.String `tfsdk:"variables_json"`
	AcknowledgeUntrustedCode types.Bool   `tfsdk:"acknowledge_untrusted_code"`

	ID                     types.String  `tfsdk:"id"`
	Status                 types.String  `tfsdk:"status"`
	ExecutionEngine        types.String  `tfsdk:"execution_engine"`
	ExecutionEngineVersion types.String  `tfsdk:"execution_engine_version"`
	ModuleDigest           types.String  `tfsdk:"module_digest"`
	PlanResources          types.Int64   `tfsdk:"plan_resources"`
	PlanAdd                types.Int64   `tfsdk:"plan_add"`
	PlanChange             types.Int64   `tfsdk:"plan_change"`
	PlanDestroy            types.Int64   `tfsdk:"plan_destroy"`
	CompatibilityPercent   types.Float64 `tfsdk:"compatibility_percentage"`
	TotalMonthlyCost       types.Float64 `tfsdk:"total_monthly_cost"`
	Currency               types.String  `tfsdk:"currency"`
	Warnings               types.List    `tfsdk:"warnings"`
	ReportJSON             types.String  `tfsdk:"report_json"`
}

func (d *moduleValidationDataSource) ValidateConfig(ctx context.Context, req datasource.ValidateConfigRequest, resp *datasource.ValidateConfigResponse) {
	var config moduleValidationModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(validateModelConfig(&config)...)
}

// validateModelConfig enforces selector grouping, variables_json shape, and
// the local acknowledgement. Attributes that are null or unknown are skipped
// so unknown values can be resolved during apply.
func validateModelConfig(config *moduleValidationModel) diag.Diagnostics {
	var diags diag.Diagnostics

	namespaceSet := !config.Namespace.IsNull() && !config.Namespace.IsUnknown()
	nameSet := !config.Name.IsNull() && !config.Name.IsUnknown()
	providerSet := !config.Provider.IsNull() && !config.Provider.IsUnknown()
	localSet := !config.LocalPath.IsNull() && !config.LocalPath.IsUnknown()
	versionSet := !config.Version.IsNull() && !config.Version.IsUnknown()

	if namespaceSet {
		if !nameSet || !providerSet {
			diags.AddAttributeError(
				path.Root("namespace"),
				"Incomplete Module Selector",
				"The namespace, name, and cloud_provider attributes must be set together to select a registry module.",
			)
		}
	} else if nameSet && !localSet {
		diags.AddAttributeError(
			path.Root("name"),
			"Incomplete Module Selector",
			"The name attribute requires namespace and cloud_provider for a registry module selector, or local_path for a local module.",
		)
	}
	if versionSet && !namespaceSet {
		diags.AddAttributeError(
			path.Root("version"),
			"Invalid Module Selector",
			"The version attribute is only valid together with namespace, name, and cloud_provider.",
		)
	}
	if localSet && !providerSet {
		diags.AddAttributeError(
			path.Root("cloud_provider"),
			"Missing Local Module Provider",
			"The cloud_provider attribute (aws, azurerm, or google) is required when local_path is set.",
		)
	}
	if localSet &&
		(config.AcknowledgeUntrustedCode.IsNull() ||
			(!config.AcknowledgeUntrustedCode.IsUnknown() && !config.AcknowledgeUntrustedCode.ValueBool())) {
		diags.AddAttributeError(
			path.Root("acknowledge_untrusted_code"),
			"Local Module Requires Acknowledgement",
			"Validating a local module uploads and executes its code on the Nimbus server; set acknowledge_untrusted_code = true to confirm you trust it.",
		)
	}

	if !config.VariablesJSON.IsNull() && !config.VariablesJSON.IsUnknown() {
		if _, err := parseVariablesJSON(config.VariablesJSON.ValueString()); err != nil {
			diags.AddAttributeError(
				path.Root("variables_json"),
				"Invalid Variables JSON",
				err.Error(),
			)
		}
	}

	return diags
}

// parseVariablesJSON decodes a JSON object string into module input values.
func parseVariablesJSON(raw string) (map[string]any, error) {
	var variables map[string]any
	if err := json.Unmarshal([]byte(raw), &variables); err != nil {
		return nil, fmt.Errorf("variables_json must be a JSON object: %s", err)
	}
	if variables == nil {
		return nil, fmt.Errorf("variables_json must be a JSON object, not %s", raw)
	}
	return variables, nil
}

func (d *moduleValidationDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*client.Client)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Provider Data",
			fmt.Sprintf("Expected *client.Client, got %T.", req.ProviderData),
		)
		return
	}
	d.client = c
}

func (d *moduleValidationDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state moduleValidationModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(validateModelConfig(&state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	request := client.ValidateRequest{
		Namespace:                state.Namespace.ValueString(),
		Name:                     state.Name.ValueString(),
		Provider:                 state.Provider.ValueString(),
		Version:                  state.Version.ValueString(),
		RegistryURL:              state.RegistryURL.ValueString(),
		Engine:                   state.Engine.ValueString(),
		AcknowledgeUntrustedCode: state.AcknowledgeUntrustedCode.ValueBool(),
	}
	if !state.VariablesJSON.IsNull() {
		variables, err := parseVariablesJSON(state.VariablesJSON.ValueString())
		if err != nil {
			resp.Diagnostics.AddAttributeError(path.Root("variables_json"), "Invalid Variables JSON", err.Error())
			return
		}
		request.Variables = variables
	}

	var (
		report    *client.ValidationReport
		reportRaw []byte
		err       error
	)
	if !state.LocalPath.IsNull() {
		report, reportRaw, err = d.client.ValidateLocal(ctx, state.LocalPath.ValueString(), request)
	} else {
		report, reportRaw, err = d.client.ValidateRegistry(ctx, request)
	}
	if err != nil {
		resp.Diagnostics.AddError("Module Validation Request Failed", err.Error())
		return
	}

	state.ID = types.StringValue(report.ID)
	state.Status = types.StringValue(report.Status)
	state.ExecutionEngine = types.StringValue(report.ExecutionEngine)
	state.ExecutionEngineVersion = types.StringValue(report.ExecutionEngineVersion)
	state.ModuleDigest = types.StringValue(report.ModuleDigest)
	state.PlanResources = types.Int64Value(report.Plan.Resources)
	state.PlanAdd = types.Int64Value(report.Plan.Add)
	state.PlanChange = types.Int64Value(report.Plan.Change)
	state.PlanDestroy = types.Int64Value(report.Plan.Destroy)
	state.CompatibilityPercent = types.Float64Value(report.Compatibility.Percentage)
	state.TotalMonthlyCost = types.Float64Value(report.Cost.TotalMonthly)
	state.Currency = types.StringValue(report.Cost.Currency)

	warningValues := make([]attr.Value, 0, len(report.Warnings))
	for _, w := range report.Warnings {
		warningValues = append(warningValues, types.StringValue(w))
	}
	state.Warnings = types.ListValueMust(types.StringType, warningValues)

	var compact bytes.Buffer
	if err := json.Compact(&compact, reportRaw); err != nil {
		resp.Diagnostics.AddError("Invalid Validation Report", fmt.Sprintf("The server returned a report that is not valid JSON: %s", err))
		return
	}
	state.ReportJSON = types.StringValue(compact.String())

	switch report.Status {
	case "failed":
		resp.Diagnostics.AddError(
			"Module Validation Failed",
			fmt.Sprintf("Nimbus validation %s failed. %s", report.ID, firstFailureDetail(report)),
		)
	case "incompatible":
		resp.Diagnostics.AddWarning(
			"Module Partially Incompatible",
			fmt.Sprintf("Nimbus validation %s is incompatible: %.1f%% of planned resources have a Nimbus mapping. See report_json for details.", report.ID, report.Compatibility.Percentage),
		)
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// firstFailureDetail names the first failed stage and its message, falling
// back to the last log line when no stage failed.
func firstFailureDetail(report *client.ValidationReport) string {
	for _, stage := range report.Stages {
		if stage.Status == "failed" {
			if stage.Output != "" {
				return fmt.Sprintf("First failed stage %q: %s", stage.Name, stage.Output)
			}
			return fmt.Sprintf("First failed stage: %q.", stage.Name)
		}
	}
	if len(report.Logs) > 0 {
		return fmt.Sprintf("Last log line: %s", report.Logs[len(report.Logs)-1].Message)
	}
	return "No stage or log detail was returned; inspect report_json on the server."
}
