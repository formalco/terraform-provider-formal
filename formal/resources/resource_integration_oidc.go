package resource

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode"

	"connectrpc.com/connect"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"

	"github.com/formalco/terraform-provider-formal/formal/clients"
	corev1 "github.com/formalco/go-sdk/v3/core/v1"
)

const oidcAudiencePrefix = "oidc.formal.ai/"

func ResourceIntegrationOIDC() *schema.Resource {
	return &schema.Resource{
		Description: "Registers an OIDC trust configuration used to authenticate externally signed JWTs to the Formal control plane as a machine user. Set `machine_user_id` to map every accepted token to one machine user, or `subject_expression` to map subjects to machine users with `formal_integration_oidc_binding`.",

		CreateContext: resourceIntegrationOIDCCreate,
		ReadContext:   resourceIntegrationOIDCRead,
		UpdateContext: resourceIntegrationOIDCUpdate,
		DeleteContext: resourceIntegrationOIDCDelete,
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},
		Schema: map[string]*schema.Schema{
			"id": {
				Description: "The unique identifier of the OIDC integration.",
				Type:        schema.TypeString,
				Computed:    true,
			},
			"audience": {
				Description: "The Formal audience value that tokens may present: `oidc.formal.ai/{id}`. Providers that cannot set a custom audience (e.g. Spacelift) can instead send `X-Formal-OIDC-Integration-Id` with this resource's `id` and set `provider_audience`.",
				Type:        schema.TypeString,
				Computed:    true,
			},
			"name": {
				Description:  "Friendly name for the OIDC integration. Must be unique within the organization.",
				Type:         schema.TypeString,
				Required:     true,
				ValidateFunc: validation.StringLenBetween(1, 128),
			},
			"issuer": {
				Description:  "OIDC issuer URL. Must be absolute HTTPS (path preserved). In local `ENV=dev`, the configured fake OIDC provider origin may use HTTP.",
				Type:         schema.TypeString,
				Required:     true,
				ValidateFunc: validateOIDCIssuerURL,
			},
			"jwks_uri": {
				Description:  "Optional JWKS URI. When unset, Formal uses OIDC Discovery from the issuer. Must be absolute HTTPS when set.",
				Type:         schema.TypeString,
				Optional:     true,
				ValidateFunc: validateOIDCJWKSURI,
			},
			"machine_user_id": {
				Description:  "ID of the Formal machine user that every authenticated OIDC token maps to. Conflicts with `subject_expression`.",
				Type:         schema.TypeString,
				Optional:     true,
				ExactlyOneOf: []string{"machine_user_id", "subject_expression"},
			},
			"subject_expression": {
				Description:  "CEL expression over verified token claims that must evaluate to a string. Its result must exactly match the `subject` of a `formal_integration_oidc_binding`, which selects the machine user. Example: `claims.sub`. Conflicts with `machine_user_id`.",
				Type:         schema.TypeString,
				Optional:     true,
				ExactlyOneOf: []string{"machine_user_id", "subject_expression"},
				ValidateFunc: validation.StringIsNotWhiteSpace,
				// The API stores the expression trimmed, and heredocs end with a newline.
				DiffSuppressFunc: func(_, oldValue, newValue string, _ *schema.ResourceData) bool {
					return strings.TrimSpace(oldValue) == strings.TrimSpace(newValue)
				},
			},
			"claim_condition": {
				Description: "CEL expression evaluated against verified token claims. Must return a boolean. Defaults to `true`. When selecting the integration with `X-Formal-OIDC-Integration-Id`, this condition must validate the provider's identity claims (e.g. the Modal workspace or Spacelift stack), since provider audiences can be shared across that provider's customers; it must also validate the audience when `provider_audience` is unset.",
				Type:        schema.TypeString,
				Optional:    true,
				Default:     "true",
			},
			"end_user_email_expression": {
				Description:   "Optional CEL expression over verified token claims that must evaluate to a string email. When set, federation mint resolves a Formal human by case-insensitive email. Leave unset for machine-only trusts. Examples: `claims.owner_email` (Cursor); `claims.sub.split('/').last()` (AWSReservedSSO session name when the session name is an email). Conflicts with `subject_expression`: subject-mapped integrations set it on each `formal_integration_oidc_binding`.",
				Type:          schema.TypeString,
				Optional:      true,
				ConflictsWith: []string{"subject_expression"},
			},
			"provider_audience": {
				Description:  "Audience that the provider's tokens carry when they select this integration with the `X-Formal-OIDC-Integration-Id` header, for providers that cannot set the audience to `audience` (e.g. `oidc.modal.com`, or `<account>.app.spacelift.io` for Spacelift). When set, Formal rejects header-selected tokens whose `aud` does not match. Must not start with `oidc.formal.ai/`. When unset, Formal does not check the audience of header-selected tokens; a future release will require it for header selection. Removing it from the configuration clears it.",
				Type:         schema.TypeString,
				Optional:     true,
				ValidateFunc: validateOIDCProviderAudience,
			},
			"status": {
				Description: "Integration status. Accepted values are `active` and `draft`. Draft disables authentication.",
				Type:        schema.TypeString,
				Optional:    true,
				Default:     "active",
				ValidateFunc: validation.StringInSlice([]string{
					"active",
					"draft",
				}, false),
			},
			"created_at": {
				Description: "When the integration was created.",
				Type:        schema.TypeString,
				Computed:    true,
			},
			"updated_at": {
				Description: "When the integration was last updated.",
				Type:        schema.TypeString,
				Computed:    true,
			},
		},
	}
}

func validateOIDCIssuerURL(v any, key string) (warns []string, errs []error) {
	raw, ok := v.(string)
	if !ok || strings.TrimSpace(raw) == "" {
		errs = append(errs, fmt.Errorf("%q must be a non-empty string", key))
		return warns, errs
	}
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		errs = append(errs, fmt.Errorf("%q must be a valid absolute URL", key))
		return warns, errs
	}
	if parsed.Scheme != "https" && parsed.Scheme != "http" {
		errs = append(errs, fmt.Errorf("%q scheme must be https (http only for local fake OIDC provider)", key))
		return warns, errs
	}
	if parsed.User != nil {
		errs = append(errs, fmt.Errorf("%q must not include user credentials", key))
		return warns, errs
	}
	if parsed.Fragment != "" {
		errs = append(errs, fmt.Errorf("%q must not include a fragment", key))
		return warns, errs
	}
	if parsed.RawQuery != "" {
		errs = append(errs, fmt.Errorf("%q must not include a query", key))
		return warns, errs
	}
	return warns, errs
}

func validateOIDCJWKSURI(v any, key string) (warns []string, errs []error) {
	raw, ok := v.(string)
	if !ok {
		errs = append(errs, fmt.Errorf("%q must be a string", key))
		return warns, errs
	}
	if strings.TrimSpace(raw) == "" {
		return warns, errs
	}
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		errs = append(errs, fmt.Errorf("%q must be a valid absolute URL", key))
		return warns, errs
	}
	if parsed.Scheme != "https" && parsed.Scheme != "http" {
		errs = append(errs, fmt.Errorf("%q scheme must be https (http only for local fake OIDC provider)", key))
		return warns, errs
	}
	if parsed.User != nil {
		errs = append(errs, fmt.Errorf("%q must not include user credentials", key))
		return warns, errs
	}
	if parsed.Fragment != "" {
		errs = append(errs, fmt.Errorf("%q must not include a fragment", key))
		return warns, errs
	}
	return warns, errs
}

func validateOIDCProviderAudience(v any, key string) (warns []string, errs []error) {
	raw, ok := v.(string)
	switch {
	case !ok || raw == "":
		errs = append(errs, fmt.Errorf("%q must be a non-empty string", key))
	case len(raw) > 512:
		errs = append(errs, fmt.Errorf("%q must be at most 512 characters", key))
	case strings.IndexFunc(raw, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0:
		errs = append(errs, fmt.Errorf("%q must not contain whitespace or control characters", key))
	case strings.HasPrefix(raw, oidcAudiencePrefix):
		errs = append(errs, fmt.Errorf("%q must not be a Formal audience (%s...)", key, oidcAudiencePrefix))
	}
	return warns, errs
}

func validateOIDCTrimmedString(v any, key string) (warns []string, errs []error) {
	raw, ok := v.(string)
	if !ok || strings.TrimSpace(raw) == "" {
		errs = append(errs, fmt.Errorf("%q must be a non-empty string", key))
		return warns, errs
	}
	if strings.TrimSpace(raw) != raw {
		errs = append(errs, fmt.Errorf("%q must not have leading or trailing whitespace", key))
	}
	return warns, errs
}

func oidcAudience(id string) string {
	return oidcAudiencePrefix + id
}

func resourceIntegrationOIDCCreate(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	c := meta.(*clients.Clients)

	req := &corev1.CreateIntegrationOIDCRequest{
		Name:           d.Get("name").(string),
		Issuer:         d.Get("issuer").(string),
		MachineUserId:  d.Get("machine_user_id").(string),
		ClaimCondition: d.Get("claim_condition").(string),
		Status:         d.Get("status").(string),
	}
	if v, ok := d.GetOk("jwks_uri"); ok {
		jwksURI := v.(string)
		req.JwksUri = &jwksURI
	}
	if v, ok := d.GetOk("end_user_email_expression"); ok {
		expr := v.(string)
		req.EndUserEmailExpression = &expr
	}
	if v, ok := d.GetOk("provider_audience"); ok {
		providerAudience := v.(string)
		req.ProviderAudience = &providerAudience
	}
	if v, ok := d.GetOk("subject_expression"); ok {
		expr := v.(string)
		req.SubjectExpression = &expr
	}

	res, err := c.Grpc.Sdk.IntegrationOIDCServiceClient.CreateIntegrationOIDC(ctx, req)
	if err != nil {
		return diag.FromErr(err)
	}

	d.SetId(res.Integration.Id)
	return resourceIntegrationOIDCRead(ctx, d, meta)
}

func resourceIntegrationOIDCRead(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	c := meta.(*clients.Clients)

	id := d.Id()
	res, err := c.Grpc.Sdk.IntegrationOIDCServiceClient.GetIntegrationOIDC(ctx, &corev1.GetIntegrationOIDCRequest{Id: id})
	if err != nil {
		if connect.CodeOf(err) == connect.CodeNotFound {
			tflog.Warn(ctx, "The OIDC integration with ID "+id+" was not found, which means it may have been deleted without using this Terraform config.", map[string]any{"err": err})
			d.SetId("")
			return nil
		}
		return diag.FromErr(err)
	}

	return flattenIntegrationOIDC(d, res.Integration)
}

func resourceIntegrationOIDCUpdate(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	c := meta.(*clients.Clients)

	integration := &corev1.IntegrationOIDC{
		Id:             d.Id(),
		Name:           d.Get("name").(string),
		Issuer:         d.Get("issuer").(string),
		MachineUserId:  d.Get("machine_user_id").(string),
		ClaimCondition: d.Get("claim_condition").(string),
		Status:         d.Get("status").(string),
	}
	if v, ok := d.GetOk("jwks_uri"); ok {
		jwksURI := v.(string)
		integration.JwksUri = &jwksURI
	}
	if v, ok := d.GetOk("end_user_email_expression"); ok {
		expr := v.(string)
		integration.EndUserEmailExpression = &expr
	}
	// The API keeps the stored provider audience when the field is omitted and clears it on an empty string.
	if d.HasChange("provider_audience") {
		providerAudience := d.Get("provider_audience").(string)
		integration.ProviderAudience = &providerAudience
	}
	if v, ok := d.GetOk("subject_expression"); ok {
		expr := v.(string)
		integration.SubjectExpression = &expr
	}

	_, err := c.Grpc.Sdk.IntegrationOIDCServiceClient.UpdateIntegrationOIDC(ctx, &corev1.UpdateIntegrationOIDCRequest{
		Integration: integration,
	})
	if err != nil {
		return diag.FromErr(err)
	}

	return resourceIntegrationOIDCRead(ctx, d, meta)
}

func resourceIntegrationOIDCDelete(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	c := meta.(*clients.Clients)

	_, err := c.Grpc.Sdk.IntegrationOIDCServiceClient.DeleteIntegrationOIDC(ctx, &corev1.DeleteIntegrationOIDCRequest{Id: d.Id()})
	if err != nil {
		return diag.FromErr(err)
	}
	d.SetId("")
	return nil
}

func flattenIntegrationOIDC(d *schema.ResourceData, integration *corev1.IntegrationOIDC) diag.Diagnostics {
	d.Set("id", integration.Id)
	d.Set("audience", oidcAudience(integration.Id))
	d.Set("name", integration.Name)
	d.Set("issuer", integration.Issuer)
	d.Set("machine_user_id", integration.MachineUserId)
	d.Set("claim_condition", integration.ClaimCondition)
	d.Set("status", integration.Status)
	if integration.JwksUri != nil {
		d.Set("jwks_uri", *integration.JwksUri)
	} else {
		d.Set("jwks_uri", nil)
	}
	if integration.EndUserEmailExpression != nil {
		d.Set("end_user_email_expression", *integration.EndUserEmailExpression)
	} else {
		d.Set("end_user_email_expression", nil)
	}
	d.Set("provider_audience", integration.GetProviderAudience())
	d.Set("subject_expression", integration.GetSubjectExpression())
	if integration.CreatedAt != nil {
		d.Set("created_at", integration.CreatedAt.AsTime().UTC().Format(time.RFC3339))
	}
	if integration.UpdatedAt != nil {
		d.Set("updated_at", integration.UpdatedAt.AsTime().UTC().Format(time.RFC3339))
	}
	return nil
}
