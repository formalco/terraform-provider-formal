package resource

import (
	"context"
	"strings"
	"time"

	"connectrpc.com/connect"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/samber/lo"

	"github.com/formalco/terraform-provider-formal/formal/clients"
	corev1 "github.com/formalco/go-sdk/v3/core/v1"
)

var bindingPrincipalKeys = []string{"machine_user_id", "connector_id", "satellite_id"}

func ResourceIntegrationOIDCBinding() *schema.Resource {
	return &schema.Resource{
		Description: "Binds a subject of a `formal_integration_oidc` that sets `subject_expression` to a Formal machine user, connector or satellite. A token authenticates as the bound principal when the integration's `subject_expression` evaluates exactly to `subject`.",

		CreateContext: resourceIntegrationOIDCBindingCreate,
		ReadContext:   resourceIntegrationOIDCBindingRead,
		UpdateContext: resourceIntegrationOIDCBindingUpdate,
		DeleteContext: resourceIntegrationOIDCBindingDelete,
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},
		Schema: map[string]*schema.Schema{
			"id": {
				Description: "The unique identifier of the binding.",
				Type:        schema.TypeString,
				Computed:    true,
			},
			"integration_oidc_id": {
				Description: "ID of the `formal_integration_oidc` the binding belongs to.",
				Type:        schema.TypeString,
				Required:    true,
				ForceNew:    true,
			},
			"subject": {
				Description:  "Exact value the integration's `subject_expression` must produce, e.g. `system:serviceaccount:formal:ci`. Unique per integration.",
				Type:         schema.TypeString,
				Required:     true,
				ValidateFunc: validateOIDCTrimmedString,
			},
			"machine_user_id": {
				Description:  "ID of the Formal machine user that matching tokens authenticate as.",
				Type:         schema.TypeString,
				Optional:     true,
				ExactlyOneOf: bindingPrincipalKeys,
			},
			"connector_id": {
				Description:  "ID of the Formal connector that matching tokens authenticate as.",
				Type:         schema.TypeString,
				Optional:     true,
				ExactlyOneOf: bindingPrincipalKeys,
			},
			"satellite_id": {
				Description:  "ID of the Formal satellite that matching tokens authenticate as.",
				Type:         schema.TypeString,
				Optional:     true,
				ExactlyOneOf: bindingPrincipalKeys,
			},
			"end_user_email_expression": {
				Description:   "Optional CEL expression over verified token claims that must evaluate to a string email. When set, federation mint resolves a Formal human by case-insensitive email and fails if the claims don't produce one. Leave unset for machine-only workloads. Only valid with `machine_user_id`. Example: `claims.requesting_user_email` (Devin interactive sessions).",
				Type:          schema.TypeString,
				Optional:      true,
				ConflictsWith: []string{"connector_id", "satellite_id"},
				ValidateFunc:  validation.StringIsNotWhiteSpace,
				// The API stores the expression trimmed, and heredocs end with a newline.
				DiffSuppressFunc: func(_, oldValue, newValue string, _ *schema.ResourceData) bool {
					return strings.TrimSpace(oldValue) == strings.TrimSpace(newValue)
				},
			},
			"created_at": {
				Description: "When the binding was created.",
				Type:        schema.TypeString,
				Computed:    true,
			},
			"updated_at": {
				Description: "When the binding was last updated.",
				Type:        schema.TypeString,
				Computed:    true,
			},
		},
	}
}

func resourceIntegrationOIDCBindingCreate(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	c := meta.(*clients.Clients)

	res, err := c.Grpc.Sdk.IntegrationOIDCServiceClient.CreateIntegrationOIDCBinding(ctx, &corev1.CreateIntegrationOIDCBindingRequest{
		IntegrationOidcId:      d.Get("integration_oidc_id").(string),
		Subject:                d.Get("subject").(string),
		MachineUserId:          d.Get("machine_user_id").(string),
		ConnectorId:            d.Get("connector_id").(string),
		SatelliteId:            d.Get("satellite_id").(string),
		EndUserEmailExpression: lo.EmptyableToPtr(d.Get("end_user_email_expression").(string)),
	})
	if err != nil {
		return diag.FromErr(err)
	}

	d.SetId(res.Binding.Id)
	return resourceIntegrationOIDCBindingRead(ctx, d, meta)
}

func resourceIntegrationOIDCBindingRead(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	c := meta.(*clients.Clients)

	id := d.Id()
	res, err := c.Grpc.Sdk.IntegrationOIDCServiceClient.GetIntegrationOIDCBinding(ctx, &corev1.GetIntegrationOIDCBindingRequest{Id: id})
	if err != nil {
		if connect.CodeOf(err) == connect.CodeNotFound {
			tflog.Warn(ctx, "The OIDC integration binding with ID "+id+" was not found, which means it may have been deleted without using this Terraform config.", map[string]any{"err": err})
			d.SetId("")
			return nil
		}
		return diag.FromErr(err)
	}

	binding := res.Binding
	d.Set("id", binding.Id)
	d.Set("integration_oidc_id", binding.IntegrationOidcId)
	d.Set("subject", binding.Subject)
	d.Set("machine_user_id", binding.MachineUserId)
	d.Set("connector_id", binding.ConnectorId)
	d.Set("satellite_id", binding.SatelliteId)
	d.Set("end_user_email_expression", binding.GetEndUserEmailExpression())
	if binding.CreatedAt != nil {
		d.Set("created_at", binding.CreatedAt.AsTime().UTC().Format(time.RFC3339))
	}
	if binding.UpdatedAt != nil {
		d.Set("updated_at", binding.UpdatedAt.AsTime().UTC().Format(time.RFC3339))
	}
	return nil
}

func resourceIntegrationOIDCBindingUpdate(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	c := meta.(*clients.Clients)

	_, err := c.Grpc.Sdk.IntegrationOIDCServiceClient.UpdateIntegrationOIDCBinding(ctx, &corev1.UpdateIntegrationOIDCBindingRequest{
		Binding: &corev1.IntegrationOIDCBinding{
			Id:                     d.Id(),
			IntegrationOidcId:      d.Get("integration_oidc_id").(string),
			Subject:                d.Get("subject").(string),
			MachineUserId:          d.Get("machine_user_id").(string),
			ConnectorId:            d.Get("connector_id").(string),
			SatelliteId:            d.Get("satellite_id").(string),
			EndUserEmailExpression: lo.EmptyableToPtr(d.Get("end_user_email_expression").(string)),
		},
	})
	if err != nil {
		return diag.FromErr(err)
	}

	return resourceIntegrationOIDCBindingRead(ctx, d, meta)
}

func resourceIntegrationOIDCBindingDelete(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	c := meta.(*clients.Clients)

	_, err := c.Grpc.Sdk.IntegrationOIDCServiceClient.DeleteIntegrationOIDCBinding(ctx, &corev1.DeleteIntegrationOIDCBindingRequest{Id: d.Id()})
	if err != nil && connect.CodeOf(err) != connect.CodeNotFound {
		return diag.FromErr(err)
	}
	d.SetId("")
	return nil
}
