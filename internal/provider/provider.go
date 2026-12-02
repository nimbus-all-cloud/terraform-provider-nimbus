package provider

import (
	"context"
	"os"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/nimbus-all-cloud/provider/internal/client"
)

const (
	defaultEndpoint  = "http://localhost:1704"
	defaultWorkspace = "default"
)

// nimbusProvider is the provider implementation.
type nimbusProvider struct{}

// New returns a provider factory for providerserver.Serve.
func New() func() provider.Provider {
	return func() provider.Provider {
		return &nimbusProvider{}
	}
}

func (p *nimbusProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "nimbus"
}

func (p *nimbusProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Validate Terraform modules against the Nimbus cloud emulator Module Marketplace at plan time.",
		Attributes: map[string]schema.Attribute{
			"endpoint": schema.StringAttribute{
				Description: "Nimbus server URL. Defaults to NIMBUS_ENDPOINT or http://localhost:1704.",
				Optional:    true,
			},
			"token": schema.StringAttribute{
				Description: "Nimbus API token (nim_...) with the developer role. Defaults to NIMBUS_TOKEN.",
				Optional:    true,
				Sensitive:   true,
			},
			"workspace": schema.StringAttribute{
				Description: "Nimbus workspace sent as the X-Nimbus-Workspace header. Defaults to NIMBUS_WORKSPACE or \"default\".",
				Optional:    true,
			},
		},
	}
}

type providerConfig struct {
	Endpoint  types.String `tfsdk:"endpoint"`
	Token     types.String `tfsdk:"token"`
	Workspace types.String `tfsdk:"workspace"`
}

func (p *nimbusProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var config providerConfig
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	endpoint := config.Endpoint.ValueString()
	if endpoint == "" {
		endpoint = os.Getenv("NIMBUS_ENDPOINT")
	}
	if endpoint == "" {
		endpoint = defaultEndpoint
	}

	token := config.Token.ValueString()
	if token == "" {
		token = os.Getenv("NIMBUS_TOKEN")
	}

	workspace := config.Workspace.ValueString()
	if workspace == "" {
		workspace = os.Getenv("NIMBUS_WORKSPACE")
	}
	if workspace == "" {
		workspace = defaultWorkspace
	}

	c := client.NewClient(endpoint, token, workspace)
	resp.DataSourceData = c
}

func (p *nimbusProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		NewModuleValidationDataSource,
	}
}

func (p *nimbusProvider) Resources(_ context.Context) []func() resource.Resource {
	return nil
}
