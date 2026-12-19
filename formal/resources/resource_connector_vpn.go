package resource

import (
	"context"
	"maps"
	"slices"

	"connectrpc.com/connect"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"

	"github.com/formalco/terraform-provider-formal/formal/clients"
	corev1 "github.com/formalco/go-sdk/v3/core/v1"
)

var connectorVpnAllowedRegionsValues = map[string]corev1.ConnectorVpnAllowedRegions{
	"any":     corev1.ConnectorVpnAllowedRegions_CONNECTOR_VPN_ALLOWED_REGIONS_UNSPECIFIED,
	"us_only": corev1.ConnectorVpnAllowedRegions_CONNECTOR_VPN_ALLOWED_REGIONS_US_ONLY,
	"eu_only": corev1.ConnectorVpnAllowedRegions_CONNECTOR_VPN_ALLOWED_REGIONS_EU_ONLY,
}

var connectorVpnAllowedRegionsNames = map[corev1.ConnectorVpnAllowedRegions]string{
	corev1.ConnectorVpnAllowedRegions_CONNECTOR_VPN_ALLOWED_REGIONS_UNSPECIFIED: "any",
	corev1.ConnectorVpnAllowedRegions_CONNECTOR_VPN_ALLOWED_REGIONS_US_ONLY:     "us_only",
	corev1.ConnectorVpnAllowedRegions_CONNECTOR_VPN_ALLOWED_REGIONS_EU_ONLY:     "eu_only",
}

func ResourceConnectorVpn() *schema.Resource {
	return &schema.Resource{
		Description: "Turns the Formal VPN on or off for a Connector. Formal detects the Connector's location when it connects. " +
			"A Connector that reaches Formal over AWS PrivateLink or another private network can't be located this way, so set its location once in the Formal console. " +
			"Destroying this resource turns the VPN off.",

		CreateContext: resourceConnectorVpnCreate,
		ReadContext:   resourceConnectorVpnRead,
		UpdateContext: resourceConnectorVpnUpdate,
		DeleteContext: resourceConnectorVpnDelete,
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},

		Schema: map[string]*schema.Schema{
			"id": {
				Description: "The ID of the Connector.",
				Type:        schema.TypeString,
				Computed:    true,
			},
			"connector_id": {
				Description: "The ID of the Connector.",
				Type:        schema.TypeString,
				Required:    true,
				ForceNew:    true,
			},
			"enabled": {
				Description: "Whether the Connector is reachable over the Formal VPN.",
				Type:        schema.TypeBool,
				Required:    true,
			},
			"allowed_regions": {
				Description: "Where the Formal infrastructure carrying the Connector's VPN traffic may be hosted: `any`, `us_only` or `eu_only`. " +
					"If unset, the Connector keeps its current setting, which is `any` unless it was changed.",
				Type:         schema.TypeString,
				Optional:     true,
				Computed:     true,
				ValidateFunc: validation.StringInSlice(slices.Sorted(maps.Keys(connectorVpnAllowedRegionsValues)), false),
			},
		},
	}
}

func resourceConnectorVpnCreate(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	c := meta.(*clients.Clients)

	connectorID := d.Get("connector_id").(string)

	// Nothing is created server-side: this writes the VPN settings onto the Connector.
	err := updateConnectorVpn(ctx, c, connectorID, d.Get("enabled").(bool), d.Get("allowed_regions").(string))
	if err != nil {
		return diag.FromErr(err)
	}

	d.SetId(connectorID)

	return resourceConnectorVpnRead(ctx, d, meta)
}

func resourceConnectorVpnRead(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	c := meta.(*clients.Clients)
	var diags diag.Diagnostics

	connectorID := d.Id()

	// GetConnectorVpn reports defaults for any Connector ID, so only GetConnector
	// notices a Connector that was deleted.
	_, err := c.Grpc.Sdk.ConnectorServiceClient.GetConnector(ctx, &corev1.GetConnectorRequest{Id: connectorID})
	if err != nil {
		if connect.CodeOf(err) == connect.CodeNotFound {
			tflog.Warn(ctx, "The Connector "+connectorID+" was not found, which means it may have been deleted without using this Terraform config.", map[string]any{"err": err})
			d.SetId("")
			return diags
		}
		return diag.FromErr(err)
	}

	res, err := c.Grpc.Sdk.ConnectorServiceClient.GetConnectorVpn(ctx, &corev1.GetConnectorVpnRequest{ConnectorId: connectorID})
	if err != nil {
		return diag.FromErr(err)
	}
	vpn := res.GetConnectorVpn()
	allowedRegions, ok := connectorVpnAllowedRegionsNames[vpn.GetAllowedRegions()]
	if !ok {
		return diag.Errorf("The Connector %s allows VPN regions %s, which this provider version does not support. Upgrade the provider.", connectorID, vpn.GetAllowedRegions())
	}

	d.Set("connector_id", connectorID)
	d.Set("enabled", vpn.GetEnabled())
	d.Set("allowed_regions", allowedRegions)

	return diags
}

func resourceConnectorVpnUpdate(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	c := meta.(*clients.Clients)

	var allowedRegions string
	if d.HasChange("allowed_regions") {
		allowedRegions = d.Get("allowed_regions").(string)
	}
	err := updateConnectorVpn(ctx, c, d.Id(), d.Get("enabled").(bool), allowedRegions)
	if err != nil {
		return diag.FromErr(err)
	}

	return resourceConnectorVpnRead(ctx, d, meta)
}

func resourceConnectorVpnDelete(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	c := meta.(*clients.Clients)
	var diags diag.Diagnostics

	// There is nothing to delete server-side, so this turns the VPN off and
	// leaves allowed_regions as it is.
	err := updateConnectorVpn(ctx, c, d.Id(), false, "")
	if err != nil && connect.CodeOf(err) != connect.CodeNotFound {
		return diag.FromErr(err)
	}

	d.SetId("")
	return diags
}

// updateConnectorVpn never sends a location, so the Connector keeps the one it
// has or Formal detects it. An empty allowedRegions keeps the current setting.
func updateConnectorVpn(ctx context.Context, c *clients.Clients, connectorID string, enabled bool, allowedRegions string) error {
	req := &corev1.UpdateConnectorVpnRequest{
		ConnectorId: connectorID,
		Enabled:     enabled,
	}
	if allowedRegions != "" {
		req.AllowedRegions = new(connectorVpnAllowedRegionsValues[allowedRegions])
	}
	_, err := c.Grpc.Sdk.ConnectorServiceClient.UpdateConnectorVpn(ctx, req)
	return err
}
