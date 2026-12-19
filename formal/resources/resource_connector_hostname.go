package resource

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"connectrpc.com/connect"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/retry"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"

	"github.com/formalco/terraform-provider-formal/formal/clients"
	corev1 "github.com/formalco/go-sdk/v3/core/v1"
)

func ResourceConnectorHostname() *schema.Resource {
	const dnsLabel = `[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?`

	return &schema.Resource{
		Description:   "Register a Connector hostname. Set either `hostname` or `hostname_prefix`. Switching between them replaces the hostname.",
		CreateContext: resourceConnectorHostnameCreate,
		ReadContext:   resourceConnectorHostnameRead,
		UpdateContext: resourceConnectorHostnameUpdate,
		DeleteContext: resourceConnectorHostnameDelete,
		SchemaVersion: 1,
		Timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(25 * time.Minute),
		},
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},
		Schema: map[string]*schema.Schema{
			"id": {
				// This description is used by the documentation generator and the language server.
				Description: "The ID of this Connector Hostname.",
				Type:        schema.TypeString,
				Computed:    true,
			},
			"connector_id": {
				// This description is used by the documentation generator and the language server.
				Description: "The ID of the Connector this hostname is linked to.",
				Type:        schema.TypeString,
				Required:    true,
				ForceNew:    true,
			},
			"hostname": {
				Description:  "The full hostname. When you set `hostname_prefix`, this contains the resolved hostname after creation.",
				Type:         schema.TypeString,
				Optional:     true,
				Computed:     true,
				ForceNew:     true,
				ExactlyOneOf: []string{"hostname", "hostname_prefix"},
			},
			"hostname_prefix": {
				Description:   "For Formal-managed DNS, set a prefix such as `postgres` and provide `dns_record`. The provider needs permission to read your organization's DNS suffix with `GetConnectorHostnameSuffix` at creation. Later zone changes do not rename the hostname.",
				Type:          schema.TypeString,
				Optional:      true,
				ForceNew:      true,
				ExactlyOneOf:  []string{"hostname", "hostname_prefix"},
				RequiredWith:  []string{"dns_record"},
				ConflictsWith: []string{"certificate", "private_key"},
				ValidateFunc: validation.StringMatch(
					regexp.MustCompile(`^`+dnsLabel+`(\.`+dnsLabel+`)*$`),
					"must consist of lowercase DNS labels of up to 63 characters each",
				),
			},
			"managed_tls": {
				// This description is used by the documentation generator and the language server.
				Description: "Deprecated: If set to true, Formal will manage the TLS certificate for this hostname.",
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     false,
				Deprecated:  "This field is deprecated and has no effect. It will be removed in a future release.",
			},
			"termination_protection": {
				// This description is used by the documentation generator and the language server.
				Description: "If set to true, this connector hostname cannot be deleted.",
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     false,
			},
			"dns_record": {
				// This description is used by the documentation generator and the language server.
				Description: "The DNS record for this hostname.",
				Type:        schema.TypeString,
				Optional:    true,
			},
			"certificate": {
				Description: "The TLS certificate for this hostname. It should be in PEM format and only be set if the hostname is not managed by Formal.",
				Type:        schema.TypeString,
				Optional:    true,
				Sensitive:   true,
			},
			"private_key": {
				Description: "The TLS private key for this hostname. It should be in PEM format and only be set if the hostname is not managed by Formal.",
				Type:        schema.TypeString,
				Optional:    true,
				Sensitive:   true,
			},
			"tls_certificate_status": {
				// This description is used by the documentation generator and the language server.
				Description: "The status of the TLS certificate for this hostname. Accepted values are `none`, `issuing`, and `issued`.",
				Type:        schema.TypeString,
				Computed:    true,
			},
			"dns_record_status": {
				// This description is used by the documentation generator and the language server.
				Description: "The status of the DNS record for this hostname. Accepted values are `none`, `pending`, `success` and `failed`.",
				Type:        schema.TypeString,
				Computed:    true,
			},
		},
	}
}

func resourceConnectorHostnameCreate(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	c := meta.(*clients.Clients)

	certificate := d.Get("certificate").(string)
	privateKey := d.Get("private_key").(string)

	req := &corev1.CreateConnectorHostnameRequest{
		ConnectorId:           d.Get("connector_id").(string),
		Hostname:              d.Get("hostname").(string),
		TerminationProtection: d.Get("termination_protection").(bool),
		DnsRecord:             d.Get("dns_record").(string),
	}

	if prefix, ok := d.GetOk("hostname_prefix"); ok {
		resp, err := c.Grpc.Sdk.ConnectorServiceClient.GetConnectorHostnameSuffix(ctx, &corev1.GetConnectorHostnameSuffixRequest{})
		if connect.CodeOf(err) == connect.CodeUnimplemented {
			return diag.Errorf("This control plane does not support GetConnectorHostnameSuffix. Upgrade the control plane or specify a full hostname instead of hostname_prefix.")
		}
		if err != nil {
			return diag.FromErr(err)
		}
		if resp.Suffix == "" {
			return diag.Errorf("Managed DNS is disabled on this control plane. Specify a full hostname instead of hostname_prefix.")
		}
		req.Hostname = prefix.(string) + "." + resp.Suffix
		if len(req.Hostname) > 253 {
			return diag.Errorf("The resolved hostname exceeds 253 characters. Use a shorter hostname_prefix.")
		}
		req.ManagedTls = true
	}

	if certificate != "" && privateKey != "" {
		req.Certificate = []byte(certificate)
		req.PrivateKey = []byte(privateKey)
	}

	res, err := c.Grpc.Sdk.ConnectorServiceClient.CreateConnectorHostname(ctx, req)
	if err != nil {
		return diag.FromErr(err)
	}

	d.SetId(res.ConnectorHostname.Id)
	diags := resourceConnectorHostnameRead(ctx, d, meta)

	if certificate != "" && privateKey != "" {
		d.Set("certificate", certificate)
		d.Set("private_key", privateKey)
	}

	return diags
}

func resourceConnectorHostnameRead(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	// use the meta value to retrieve your client from the provider configure method
	c := meta.(*clients.Clients)

	var diags diag.Diagnostics

	connectorHostnameId := d.Id()

	stateConf := &retry.StateChangeConf{
		Pending: []string{"tls_issuing", "dns_record_pending"}, // States we wait on
		Target:  []string{"ready"},                             // Custom target state
		Refresh: func() (any, string, error) {
			req := &corev1.GetConnectorHostnameRequest{
				Id: &corev1.GetConnectorHostnameRequest_HostnameId{
					HostnameId: connectorHostnameId,
				},
			}

			res, err := c.Grpc.Sdk.ConnectorServiceClient.GetConnectorHostname(ctx, req)
			if err != nil {
				if connect.CodeOf(err) == connect.CodeNotFound {
					tflog.Warn(ctx, "The Connector Hostname was not found, which means it may have been deleted without using this Terraform config.", map[string]any{"err": err})
					d.SetId("")
					return nil, "", fmt.Errorf("resource not found")
				}
				return nil, "", err
			}

			// Check TlsCertificateStatus and DnsRecordStatus
			tlsStatus := res.ConnectorHostname.TlsCertificateStatus
			dnsStatus := res.ConnectorHostname.DnsRecordStatus

			tflog.Info(ctx, "Polling for TLS and DNS readiness", map[string]any{
				"tls_certificate_status": tlsStatus,
				"dns_record_status":      dnsStatus,
			})

			if tlsStatus == "issuing" {
				return res, "tls_issuing", nil
			}
			if dnsStatus == "pending" {
				return res, "dns_record_pending", nil
			}

			// Both statuses are ready
			return res, "ready", nil
		},
		Timeout:                   10 * time.Minute, // Set a timeout for the wait
		MinTimeout:                5 * time.Second,
		ContinuousTargetOccurence: 1,
	}

	_, err := stateConf.WaitForStateContext(ctx)
	if err != nil {
		return diag.Errorf("Error waiting for TLS certificate and DNS record to become active: %s", err)
	}

	req := &corev1.GetConnectorHostnameRequest{
		Id: &corev1.GetConnectorHostnameRequest_HostnameId{
			HostnameId: connectorHostnameId,
		},
	}

	res, err := c.Grpc.Sdk.ConnectorServiceClient.GetConnectorHostname(ctx, req)
	if err != nil {
		if connect.CodeOf(err) == connect.CodeNotFound {
			tflog.Warn(ctx, "The Connector Hostname was not found, which means it may have been deleted without using this Terraform config.", map[string]any{"err": err})
			d.SetId("")
			return diags
		}
		return diag.FromErr(err)
	}

	d.Set("id", res.ConnectorHostname.Id)
	d.Set("connector_id", res.ConnectorHostname.Connector.Id)
	d.Set("hostname", res.ConnectorHostname.Hostname)
	d.Set("termination_protection", res.ConnectorHostname.TerminationProtection)
	d.Set("tls_certificate_status", res.ConnectorHostname.TlsCertificateStatus)
	d.Set("dns_record", res.ConnectorHostname.DnsRecord)
	d.Set("dns_record_status", res.ConnectorHostname.DnsRecordStatus)
	d.SetId(res.ConnectorHostname.Id)

	return diags
}

var connectorHostnameFieldsThatCanChange = []string{"termination_protection", "dns_record", "certificate", "private_key"}

func resourceConnectorHostnameUpdate(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	// use the meta value to retrieve your client from the provider configure method
	c := meta.(*clients.Clients)

	// Warning or errors can be collected in a slice type
	var diags diag.Diagnostics

	connectorHostnameId := d.Id()

	fieldsThatCanChange := connectorHostnameFieldsThatCanChange
	if d.HasChangesExcept(fieldsThatCanChange...) {
		return diag.Errorf("At the moment you can only update the following fields: %s. If you'd like to update other fields, please message the Formal team and we're happy to help.", strings.Join(fieldsThatCanChange, ", "))
	}

	terminationProtection := d.Get("termination_protection").(bool)
	dnsRecord := d.Get("dns_record").(string)
	certificate := d.Get("certificate").(string)
	privateKey := d.Get("private_key").(string)
	req := &corev1.UpdateConnectorHostnameRequest{
		Id:                    connectorHostnameId,
		TerminationProtection: &terminationProtection,
		DnsRecord:             &dnsRecord,
		Certificate:           []byte(certificate),
		PrivateKey:            []byte(privateKey),
	}

	_, err := c.Grpc.Sdk.ConnectorServiceClient.UpdateConnectorHostname(ctx, req)
	if err != nil {
		return diag.FromErr(err)
	}

	if certificate != "" && privateKey != "" {
		d.Set("certificate", certificate)
		d.Set("private_key", privateKey)
	}

	resourceConnectorHostnameRead(ctx, d, meta)
	return diags
}

func resourceConnectorHostnameDelete(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	// use the meta value to retrieve your client from the provider configure method
	c := meta.(*clients.Clients)

	// Warning or errors can be collected in a slice type
	var diags diag.Diagnostics

	connectorHostnameId := d.Id()

	terminationProtection := d.Get("termination_protection").(bool)
	if terminationProtection {
		return diag.Errorf("Connector Hostname cannot be deleted because termination_protection is set to true")
	}

	req := &corev1.DeleteConnectorHostnameRequest{
		Id: connectorHostnameId,
	}

	_, err := c.Grpc.Sdk.ConnectorServiceClient.DeleteConnectorHostname(ctx, req)
	if err != nil {
		return diag.FromErr(err)
	}
	d.SetId("")
	return diags
}
