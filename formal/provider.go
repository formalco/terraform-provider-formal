package provider

import (
	"context"
	"fmt"
	"net/url"
	"regexp"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"

	"github.com/formalco/terraform-provider-formal/formal/api"
	"github.com/formalco/terraform-provider-formal/formal/clients"
	"github.com/formalco/terraform-provider-formal/formal/datasources"
	resource "github.com/formalco/terraform-provider-formal/formal/resources"
	formal "github.com/formalco/go-sdk/v3"
)

var oidcTokenSourceSchemaPaths = []string{"oidc.0.aws", "oidc.0.azure", "oidc.0.gcp", "oidc.0.env"}

func init() {
	// Set descriptions to support markdown syntax, this will be used in document generation
	// and the language server.
	schema.DescriptionKind = schema.StringMarkdown
}

func New(version string) func() *schema.Provider {
	return func() *schema.Provider {
		p := &schema.Provider{
			Schema: map[string]*schema.Schema{
				"api_key": {
					Description:   "Formal API key. May also be set with the `FORMAL_API_KEY` environment variable. Conflicts with `oidc`.",
					Type:          schema.TypeString,
					Optional:      true,
					Sensitive:     true,
					ConflictsWith: []string{"oidc"},
				},
				"oidc": {
					Description:   "OIDC authentication configuration. Conflicts with `api_key`.",
					Type:          schema.TypeList,
					Optional:      true,
					MaxItems:      1,
					ConflictsWith: []string{"api_key"},
					Elem: &schema.Resource{
						Schema: map[string]*schema.Schema{
							"integration_id": {
								Description:  "Formal OIDC integration ID. Required for `aws`, `azure`, and `gcp`; with `env`, selects the integration through `X-Formal-OIDC-Integration-Id`.",
								Type:         schema.TypeString,
								Optional:     true,
								ValidateFunc: validateOIDCIntegrationID,
							},
							"aws": {
								Description:  "Mint short-lived OIDC tokens using the AWS credential chain and STS.",
								Type:         schema.TypeList,
								Optional:     true,
								MaxItems:     1,
								ExactlyOneOf: oidcTokenSourceSchemaPaths,
								RequiredWith: []string{"oidc.0.integration_id"},
								Elem: &schema.Resource{
									Schema: map[string]*schema.Schema{},
								},
							},
							"azure": {
								Description:  "Mint Microsoft Entra access tokens for Azure Resource Manager using AKS Workload Identity or managed identity through IMDS.",
								Type:         schema.TypeList,
								Optional:     true,
								MaxItems:     1,
								ExactlyOneOf: oidcTokenSourceSchemaPaths,
								RequiredWith: []string{"oidc.0.integration_id"},
								Elem: &schema.Resource{
									Schema: map[string]*schema.Schema{},
								},
							},
							"gcp": {
								Description:  "Mint Google-signed ID tokens using the GCP metadata server or Application Default Credentials.",
								Type:         schema.TypeList,
								Optional:     true,
								MaxItems:     1,
								ExactlyOneOf: oidcTokenSourceSchemaPaths,
								RequiredWith: []string{"oidc.0.integration_id"},
								Elem: &schema.Resource{
									Schema: map[string]*schema.Schema{},
								},
							},
							"env": {
								Description:  "Name of an environment variable containing a pre-minted OIDC JWT.",
								Type:         schema.TypeString,
								Optional:     true,
								ExactlyOneOf: oidcTokenSourceSchemaPaths,
								ValidateFunc: validation.StringMatch(
									regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`),
									"environment variable name must match ^[A-Za-z_][A-Za-z0-9_]*$",
								),
							},
						},
					},
				},
				"retrieve_sensitive_values": {
					Type:     schema.TypeBool,
					Optional: true,
					Default:  true,
				},
				"url": {
					Description: "Formal control plane URL. Defaults to `" + formal.DefaultURL + "`.",
					Type:        schema.TypeString,
					Optional:    true,
				},
			},
			DataSourcesMap: map[string]*schema.Resource{
				"formal_connector": datasources.Connector(),
				"formal_group":     datasources.Group(),
				"formal_groups":    datasources.Groups(),
				"formal_resource":  datasources.Resource(),
				"formal_space":     datasources.Space(),
				"formal_user":      datasources.User(),
				"formal_users":     datasources.Users(),
			},
			ResourcesMap: map[string]*schema.Resource{
				"formal_connector":                          resource.ResourceConnector(),
				"formal_connector_ai_provider":              resource.ResourceConnectorAiProvider(),
				"formal_connector_configuration":            resource.ResourceConnectorConfiguration(),
				"formal_connector_token_encryption_key":     resource.ResourceConnectorTokenEncryptionKey(),
				"formal_connector_hostname":                 resource.ResourceConnectorHostname(),
				"formal_connector_listener":                 resource.ResourceConnectorListener(),
				"formal_connector_listener_rule":            resource.ResourceConnectorListenerRule(),
				"formal_connector_listener_link":            resource.ResourceConnectorListenerLink(),
				"formal_connector_satellite_link":           resource.ResourceConnectorSatelliteLink(),
				"formal_connector_vpn":                      resource.ResourceConnectorVpn(),
				"formal_permission":                         resource.ResourcePermission(),
				"formal_policy":                             resource.ResourcePolicy(),
				"formal_policy_data_loader":                 resource.ResourcePolicyDataLoader(),
				"formal_group":                              resource.ResourceGroup(),
				"formal_group_user_link":                    resource.ResourceGroupLinkUser(),
				"formal_form":                               resource.ResourceForm(),
				"formal_hook":                               resource.ResourceHook(),
				"formal_resource":                           resource.ResourceResource(),
				"formal_native_user":                        resource.ResourceNativeUser(),
				"formal_native_user_link":                   resource.ResourceNativeUserLink(),
				"formal_native_user_v3":                     resource.ResourceNativeUserV3(),
				"formal_network_rule":                       resource.ResourceNetworkRule(),
				"formal_oauth_client":                       resource.ResourceOAuthClient(),
				"formal_dashboard":                          resource.ResourceDashboard(),
				"formal_org_theme":                          resource.ResourceOrgTheme(),
				"formal_user":                               resource.ResourceUser(),
				"formal_integration_log":                    resource.ResourceIntegrationLogs(),
				"formal_integration_bi":                     resource.ResourceIntegrationBI(),
				"formal_integration_cloud":                  resource.ResourceIntegrationCloud(),
				"formal_integration_cloud_gcp_activation":   resource.ResourceIntegrationCloudGCPActivation(),
				"formal_integration_cloud_azure_activation": resource.ResourceIntegrationCloudAzureActivation(),
				"formal_integration_mdm":                    resource.ResourceIntegrationMDM(),
				"formal_integration_oidc":                   resource.ResourceIntegrationOIDC(),
				"formal_integration_oidc_binding":           resource.ResourceIntegrationOIDCBinding(),
				"formal_satellite":                          resource.ResourceSatellite(),
				"formal_satellite_hostname":                 resource.ResourceSatelliteHostname(),
				"formal_satellite_link":                     resource.ResourceSatelliteLink(),
				"formal_data_label":                         resource.ResourceDataLabel(),
				"formal_inventory_object":                   resource.ResourceInventoryObject(),
				"formal_inventory_object_data_label_link":   resource.ResourceInventoryObjectDataLabelLink(),
				"formal_data_discovery":                     resource.ResourceDataDiscovery(),
				"formal_resource_health_check":              resource.ResourceHealthCheck(),
				"formal_resource_hostname":                  resource.ResourceResourceHostname(),
				"formal_resource_tls_configuration":         resource.ResourceTlsConfiguration(),
				"formal_resource_ssh_host_key":              resource.ResourceSshHostKey(),
				"formal_resource_dial_configuration":        resource.ResourceDialConfiguration(),
				"formal_resource_native_user_selection":     resource.ResourceResourceNativeUserSelection(),
				"formal_resource_oauth_settings":            resource.ResourceResourceOAuthSettings(),
				"formal_skill":                              resource.ResourceSkill(),
				"formal_space":                              resource.ResourceSpace(),
				"formal_log_configuration":                  resource.ResourceLogConfiguration(),
				"formal_log_schema":                         resource.ResourceLogSchema(),
				"formal_encryption_key":                     resource.ResourceEncryptionKey(),
				"formal_resource_classifier_configuration":  resource.ResourceResourceClassifierConfiguration(),
				"formal_workflow":                           resource.ResourceWorkflow(),
				"formal_workflow_secret":                    resource.ResourceWorkflowSecret(),
			},
		}

		p.ConfigureContextFunc = configure(version, p)

		return p
	}
}

func configure(version string, p *schema.Provider) func(context.Context, *schema.ResourceData) (any, diag.Diagnostics) {
	return func(ctx context.Context, d *schema.ResourceData) (any, diag.Diagnostics) {
		authOptions, err := providerAuthOptions(ctx, d)
		if err != nil {
			return nil, diag.FromErr(err)
		}
		returnSensitiveValue := d.Get("retrieve_sensitive_values").(bool)

		baseURL, err := providerBaseURL(d)
		if err != nil {
			return nil, diag.FromErr(err)
		}
		if baseURL != "" {
			authOptions = append(authOptions, formal.WithBaseURL(baseURL))
		}

		grpc, err := api.NewClient(authOptions, p.UserAgent("terraform-provider-formal", version), returnSensitiveValue)
		if err != nil {
			return nil, diag.FromErr(err)
		}

		return &clients.Clients{Grpc: grpc}, nil
	}
}

// providerBaseURL validates the `url` argument. An empty result leaves the SDK on
// formal.DefaultURL.
func providerBaseURL(d *schema.ResourceData) (string, error) {
	rawURL := d.Get("url").(string)
	if rawURL == "" {
		return "", nil
	}

	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("url %q is not a valid URL: %w", rawURL, err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", fmt.Errorf("url %q must use the http or https scheme", rawURL)
	}
	if parsed.Host == "" {
		return "", fmt.Errorf("url %q must include a hostname", rawURL)
	}
	return rawURL, nil
}
