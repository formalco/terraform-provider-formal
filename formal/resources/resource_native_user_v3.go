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
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/samber/lo"

	corev1 "github.com/formalco/go-sdk/v3/core/v1"
	"github.com/formalco/terraform-provider-formal/formal/clients"
)

// nativeUserV3RedactedSecret is the placeholder the API returns in place of a
// literal secret. The API stores whatever literal it receives, this one
// included, so it must never be sent back.
const nativeUserV3RedactedSecret = "NOT_RETURNED"

// nativeUserV3CredentialBlocks lists every credential variant block, in proto
// field order. Exactly one must be set, and which one is set is immutable.
var nativeUserV3CredentialBlocks = []string{
	"basic",
	"aws_iam",
	"aws_iam_role",
	"gcp_iam",
	"azure_iam",
	"kubernetes_path",
	"kubernetes_inline",
	"ssh_key",
	"snowflake_key",
	"http_basic",
	"http_bearer",
	"http_api_key_header",
	"http_api_key_query",
	"hook",
	"linked_http_basic",
	"linked_http_bearer",
	"passthrough",
	"http",
	"aws_access_key",
}

var nativeUserV3TypeNames = []string{
	"basic",
	"aws_iam",
	"aws_iam_role",
	"gcp_iam",
	"azure_iam",
	"kubernetes_path",
	"kubernetes_inline",
	"ssh_key",
	"snowflake_key",
	"http_basic",
	"http_bearer",
	"http_api_key_header",
	"http_api_key_query",
	"http",
}

func ResourceNativeUserV3() *schema.Resource {
	return &schema.Resource{
		Description: "A Native User the Formal connector authenticates to a Resource as. The Resource decides which Native User a session uses through its `formal_resource_native_user_selection` expression.",

		CreateContext: resourceNativeUserV3Create,
		ReadContext:   resourceNativeUserV3Read,
		UpdateContext: resourceNativeUserV3Update,
		DeleteContext: resourceNativeUserV3Delete,
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},
		// The API rejects changing which credential variant a Native User uses, so a
		// variant swap has to be a replacement rather than an update.
		CustomizeDiff: resourceNativeUserV3ForceNewOnVariantChange,

		Schema: nativeUserV3Schema(),
	}
}

func nativeUserV3Schema() map[string]*schema.Schema {
	s := map[string]*schema.Schema{
		"id": {
			Description: "The ID of the Native User.",
			Type:        schema.TypeString,
			Computed:    true,
		},
		"resource_id": {
			Description: "The ID of the Resource this Native User authenticates to.",
			Type:        schema.TypeString,
			Required:    true,
			ForceNew:    true,
		},
		"label": {
			Description: "A name for this Native User, unique within the Resource. Selection expressions reference the Native User by ID, so the label is safe to rename.",
			Type:        schema.TypeString,
			Required:    true,
		},
		"termination_protection": {
			Description: "If set to true, this Native User cannot be deleted.",
			Type:        schema.TypeBool,
			Optional:    true,
			Default:     false,
		},
		"created_at": {
			Description: "Creation time of the Native User.",
			Type:        schema.TypeString,
			Computed:    true,
		},
		"updated_at": {
			Description: "Last update time of the Native User.",
			Type:        schema.TypeString,
			Computed:    true,
		},

		"basic": credentialBlock(
			"Username and password authentication, for example Postgres or MySQL.",
			map[string]*schema.Schema{
				"username": requiredString("The username to authenticate as."),
				"password": secretBlock("The password to authenticate with."),
			},
		),
		"aws_iam": credentialBlock(
			"AWS IAM authentication.",
			map[string]*schema.Schema{
				"username": requiredString("The database username mapped to the IAM identity."),
			},
		),
		"aws_iam_role": credentialBlock(
			"AWS IAM authentication using an assumed role.",
			map[string]*schema.Schema{
				"username": requiredString("The database username mapped to the IAM identity."),
				"role":     requiredString("The ARN of the role to assume."),
			},
		),
		"aws_access_key": credentialBlock(
			"Static AWS-style access keys for S3 authentication.",
			map[string]*schema.Schema{
				"access_key_id":     requiredString("The access key ID."),
				"secret_access_key": secretBlock("The secret access key."),
			},
		),
		"gcp_iam": credentialBlock(
			"GCP IAM authentication.",
			map[string]*schema.Schema{
				"username": requiredString("The database username mapped to the GCP identity."),
			},
		),
		"azure_iam": credentialBlock(
			"Azure IAM authentication.",
			map[string]*schema.Schema{
				"username": requiredString("The database username mapped to the Azure identity."),
			},
		),
		"kubernetes_path": credentialBlock(
			"Kubernetes authentication using a kubeconfig file path on the connector.",
			map[string]*schema.Schema{
				"kubeconfig_path": secretBlock("Path to the kubeconfig file on the connector."),
			},
		),
		"kubernetes_inline": credentialBlock(
			"Kubernetes authentication using an inline kubeconfig document.",
			map[string]*schema.Schema{
				"kubeconfig": secretBlock("The kubeconfig YAML document."),
			},
		),
		"ssh_key": credentialBlock(
			"SSH private key authentication.",
			map[string]*schema.Schema{
				"username":    requiredString("The username to authenticate as."),
				"key":         secretBlock("The SSH private key."),
				"certificate": optionalSecretBlock("The optional SSH certificate paired with the private key."),
			},
		),
		"snowflake_key": credentialBlock(
			"Snowflake key-pair authentication.",
			map[string]*schema.Schema{
				"username": requiredString("The Snowflake username to authenticate as."),
				"key":      secretBlock("The private key."),
			},
		),
		"http_basic": credentialBlock(
			"HTTP Basic authentication, injected on a named header.",
			map[string]*schema.Schema{
				"header":   requiredString("The header to inject the credentials on, for example `Authorization`."),
				"username": requiredString("The username to authenticate as."),
				"password": secretBlock("The password to authenticate with."),
			},
		),
		"http_bearer": credentialBlock(
			"HTTP Bearer token authentication, injected on a named header.",
			map[string]*schema.Schema{
				"header": requiredString("The header to inject the token on, for example `Authorization`."),
				"token":  secretBlock("The bearer token."),
			},
		),
		"http_api_key_header": credentialBlock(
			"HTTP API key authentication, sent as a header.",
			map[string]*schema.Schema{
				"key":   requiredString("The name of the header carrying the API key."),
				"value": secretBlock("The API key."),
			},
		),
		"http_api_key_query": credentialBlock(
			"HTTP API key authentication, sent as a query parameter.",
			map[string]*schema.Schema{
				"key":   requiredString("The name of the query parameter carrying the API key."),
				"value": secretBlock("The API key."),
			},
		),
		"hook": credentialBlock(
			"Credentials resolved on the connector by running a hook.",
			map[string]*schema.Schema{
				"code": {
					Description: "The TypeScript or JavaScript source of the hook, in the same form as `formal_hook.code`.",
					Type:        schema.TypeString,
					Required:    true,
				},
				"output_type": {
					Description: fmt.Sprintf(
						"The credential shape the hook must return, so the connector can validate its result. One of: `%s`.",
						strings.Join(nativeUserV3TypeNames, "`, `"),
					),
					Type:     schema.TypeString,
					Required: true,
					// Part of the Native User's credential type, which the API treats as immutable.
					ForceNew:     true,
					ValidateFunc: validation.StringInSlice(nativeUserV3TypeNames, false),
				},
				"allowlisted_env_variables": {
					Description: "Environment variables the hook may read.",
					Type:        schema.TypeList,
					Optional:    true,
					Elem: &schema.Schema{
						Type: schema.TypeString,
						ValidateFunc: validation.StringMatch(
							regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`),
							"environment variable name must match ^[A-Za-z_][A-Za-z0-9_]*$",
						),
					},
				},
				"allowlisted_network_hosts": {
					Description: "Network hosts the hook may access.",
					Type:        schema.TypeList,
					Optional:    true,
					Elem: &schema.Schema{
						Type:         schema.TypeString,
						ValidateFunc: validation.StringIsNotEmpty,
					},
				},
				"secret": {
					Description: "A secret manager reference the connector resolves and passes to the hook as its fourth argument, `secrets`, keyed by `name`.",
					Type:        schema.TypeSet,
					Optional:    true,
					Elem: &schema.Resource{
						Schema: lo.Assign(
							map[string]*schema.Schema{
								"name": {
									Description: "The key the resolved value has in the hook's `secrets` argument.",
									Type:        schema.TypeString,
									Required:    true,
									ValidateFunc: validation.StringMatch(
										regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`),
										"secret name must match ^[A-Za-z_][A-Za-z0-9_]*$",
									),
								},
							},
							secretManagerReferenceFields(),
						),
					},
				},
			},
		),
		"linked_http_basic": credentialBlock(
			"HTTP Basic authentication using the requesting user's linked upstream account token as the password, injected on a named header. The Resource must have linked accounts enabled through `formal_resource_oauth_settings`.",
			map[string]*schema.Schema{
				"header":   requiredString("The header to inject the credentials on, for example `Authorization`."),
				"username": requiredString("The username to authenticate as."),
			},
		),
		"linked_http_bearer": credentialBlock(
			"HTTP Bearer authentication using the requesting user's linked upstream account token, injected on a named header. The Resource must have linked accounts enabled through `formal_resource_oauth_settings`.",
			map[string]*schema.Schema{
				"header": requiredString("The header to inject the token on, for example `Authorization`."),
			},
		),
		"passthrough": credentialBlock(
			"Sends the credentials the client sent to the Resource, instead of credentials held by the connector.",
			map[string]*schema.Schema{},
		),
		"http": credentialBlock(
			"HTTP authentication injecting one or more headers, query parameters, JSON body paths, form-encoded body fields, or URL path placeholders. Body targets overwrite only values the client already sent.",
			map[string]*schema.Schema{
				"field": {
					Description: "A credential field to inject. Set exactly one of `header`, `query_param`, `json_path`, `form_field`, or `path`.",
					Type:        schema.TypeList,
					Optional:    true,
					Elem: &schema.Resource{
						Schema: httpCredentialFieldSchema(),
					},
				},
			},
		),
	}

	return s
}

func httpCredentialFieldSchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"header": httpCredentialTargetBlock(
			"Inject the secret as an HTTP request header.",
			"The name of the header.",
			"The header value.",
		),
		"query_param": httpCredentialTargetBlock(
			"Inject the secret as an HTTP query parameter.",
			"The name of the query parameter.",
			"The query parameter value.",
		),
		"json_path": httpCredentialTargetBlock(
			"Overwrite every match of an RFC 9535 JSONPath in a JSON request body. Leaves the body unchanged when nothing matches.",
			"The RFC 9535 JSONPath, for example `$.auth.client_secret`.",
			"The value to write at matching JSONPath locations.",
		),
		"form_field": httpCredentialTargetBlock(
			"Overwrite a field in an `application/x-www-form-urlencoded` request body when the client already sent that field.",
			"The form field name, for example `client_secret`.",
			"The value to write for the form field.",
		),
		"path": httpPathTargetBlock(
			"Replace URL path segments that exactly match `segment`. Audit logs keep the client's original URL.",
			"The exact URL path segment to replace, for example `{bot_token}`.",
			"Request paths that must match exactly for `value` to be injected, such as `/{bot_token}/sendMessage`. Each route starts with `/` and contains `segment` exactly once as a whole path segment.",
			"The replacement value to write for matching path segments.",
		),
	}
}

func httpCredentialTargetBlock(description, keyDescription, valueDescription string) *schema.Schema {
	return &schema.Schema{
		Description: description + " Set exactly one of `header`, `query_param`, `json_path`, `form_field`, or `path`.",
		Type:        schema.TypeList,
		Optional:    true,
		MaxItems:    1,
		Elem: &schema.Resource{
			Schema: map[string]*schema.Schema{
				"key":   requiredString(keyDescription),
				"value": secretBlock(valueDescription),
			},
		},
	}
}

func httpPathTargetBlock(description, segmentDescription, routesDescription, valueDescription string) *schema.Schema {
	return &schema.Schema{
		Description: description + " Set exactly one of `header`, `query_param`, `json_path`, `form_field`, or `path`.",
		Type:        schema.TypeList,
		Optional:    true,
		MaxItems:    1,
		Elem: &schema.Resource{
			Schema: map[string]*schema.Schema{
				"segment": requiredString(segmentDescription),
				"routes": {
					Description: routesDescription,
					Type:        schema.TypeList,
					Required:    true,
					MinItems:    1,
					Elem:        &schema.Schema{Type: schema.TypeString},
				},
				"value": secretBlock(valueDescription),
			},
		},
	}
}

// credentialBlock wraps a credential variant's fields in a single-item block that
// is mutually exclusive with every other variant.
func credentialBlock(description string, fields map[string]*schema.Schema) *schema.Schema {
	return &schema.Schema{
		Description:  description,
		Type:         schema.TypeList,
		Optional:     true,
		MaxItems:     1,
		ExactlyOneOf: nativeUserV3CredentialBlocks,
		Elem:         &schema.Resource{Schema: fields},
	}
}

func requiredString(description string) *schema.Schema {
	return &schema.Schema{
		Description: description,
		Type:        schema.TypeString,
		Required:    true,
	}
}

// secretBlock describes a secret sourced from a literal value, a write-only
// literal, or an environment variable read on the connector. Exactly one source
// must be set; that is enforced when the block is expanded because Terraform
// cannot express mutual exclusion inside a nested block.
func secretBlock(description string) *schema.Schema {
	return secretBlockSchema(description, true)
}

func optionalSecretBlock(description string) *schema.Schema {
	return secretBlockSchema(description, false)
}

func secretBlockSchema(description string, required bool) *schema.Schema {
	return &schema.Schema{
		Description: description + " Set exactly one of `literal`, `literal_wo`, `environment_variable` or `secret_manager`.",
		Type:        schema.TypeList,
		Required:    required,
		Optional:    !required,
		MaxItems:    1,
		Elem: &schema.Resource{
			Schema: map[string]*schema.Schema{
				"literal": {
					Description: "The secret value itself. Stored in Terraform state; prefer `literal_wo` or `environment_variable` where possible.",
					Type:        schema.TypeString,
					Optional:    true,
					Sensitive:   true,
				},
				"literal_wo": {
					Description: "Write-only secret value. This value is not stored in Terraform state, so it must stay in the configuration: any later change to this credential resends it. Requires Terraform 1.11+ and `literal_wo_version`.",
					Type:        schema.TypeString,
					Optional:    true,
					Sensitive:   true,
					WriteOnly:   true,
				},
				"literal_wo_version": {
					Description: "Version trigger for `literal_wo`. Increment this value to update the secret.",
					Type:        schema.TypeInt,
					Optional:    true,
				},
				"environment_variable": {
					Description: "The name of an environment variable the connector reads the secret from.",
					Type:        schema.TypeString,
					Optional:    true,
				},
				"secret_manager": {
					Description: "A secret held in a cloud secret manager, fetched by the connector using its own cloud identity.",
					Type:        schema.TypeList,
					Optional:    true,
					MaxItems:    1,
					Elem:        &schema.Resource{Schema: secretManagerReferenceFields()},
				},
			},
		},
	}
}

// secretManagerReferenceFields mirrors the SecretManagerReference oneof.
// Exactly one block must be set; that is enforced when the block is expanded.
func secretManagerReferenceFields() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"aws_secret": secretManagerProviderBlock(
			"An AWS Secrets Manager secret.",
			"arn",
			"The ARN of the secret. Use the extended form `<arn>:<json-key>:<version-stage>:<version-id>`, as in ECS task definitions, to select a JSON key or a version.",
		),
		"gcp_secret": secretManagerProviderBlock(
			"A GCP Secret Manager secret version.",
			"name",
			"The resource name of the secret version, as `projects/*/secrets/*/versions/*` or `projects/*/locations/*/secrets/*/versions/*`.",
		),
		"azure_secret": secretManagerProviderBlock(
			"An Azure Key Vault secret.",
			"url",
			"The secret identifier, as `https://<vault-name>.vault.azure.net/secrets/<name>[/<version>]`. Omitting the version reads the latest version.",
		),
	}
}

func secretManagerProviderBlock(description, field, fieldDescription string) *schema.Schema {
	return &schema.Schema{
		Description: description + " Set exactly one of `aws_secret`, `gcp_secret` or `azure_secret`.",
		Type:        schema.TypeList,
		Optional:    true,
		MaxItems:    1,
		Elem: &schema.Resource{Schema: map[string]*schema.Schema{
			field: {
				Description:  fieldDescription,
				Type:         schema.TypeString,
				Required:     true,
				ValidateFunc: validation.StringIsNotEmpty,
			},
		}},
	}
}

// resourceNativeUserV3ForceNewOnVariantChange replaces the Native User when the
// configuration moves to a different credential variant.
func resourceNativeUserV3ForceNewOnVariantChange(ctx context.Context, d *schema.ResourceDiff, meta any) error {
	if d.Id() == "" {
		return nil
	}

	var before, after string
	for _, name := range nativeUserV3CredentialBlocks {
		oldValue, newValue := d.GetChange(name)
		if _, ok := singleBlock(oldValue); ok {
			before = name
		}
		if _, ok := singleBlock(newValue); ok {
			after = name
		}
	}

	if before != "" && after != "" && before != after {
		return d.ForceNew(after)
	}
	return nil
}

func resourceNativeUserV3Create(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	c := meta.(*clients.Clients)

	credentials, err := expandNativeUserV3Credentials(d)
	if err != nil {
		return diag.FromErr(err)
	}

	res, err := c.Grpc.Sdk.NativeUserServiceClient.CreateNativeUserV3(ctx, &corev1.CreateNativeUserV3Request{
		ResourceId:            d.Get("resource_id").(string),
		Label:                 d.Get("label").(string),
		TerminationProtection: d.Get("termination_protection").(bool),
		Credentials:           credentials,
	})
	if err != nil {
		return diag.FromErr(err)
	}

	d.SetId(res.NativeUser.Id)

	return resourceNativeUserV3Read(ctx, d, meta)
}

func resourceNativeUserV3Read(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	c := meta.(*clients.Clients)
	var diags diag.Diagnostics

	id := d.Id()

	res, err := c.Grpc.Sdk.NativeUserServiceClient.GetNativeUserV3(ctx, &corev1.GetNativeUserV3Request{Id: id})
	if err != nil {
		if connect.CodeOf(err) == connect.CodeNotFound {
			tflog.Warn(ctx, "The Native User "+id+" was not found, which means it may have been deleted without using this Terraform config.", map[string]any{"err": err})
			d.SetId("")
			return diags
		}
		return diag.FromErr(err)
	}

	nativeUser := res.NativeUser

	d.Set("resource_id", nativeUser.ResourceId)
	d.Set("label", nativeUser.Label)
	d.Set("termination_protection", nativeUser.TerminationProtection)
	if nativeUser.CreatedAt != nil {
		d.Set("created_at", nativeUser.CreatedAt.AsTime().Format(time.RFC3339))
	}
	if nativeUser.UpdatedAt != nil {
		d.Set("updated_at", nativeUser.UpdatedAt.AsTime().Format(time.RFC3339))
	}

	if err := flattenNativeUserV3Credentials(d, nativeUser.Credentials); err != nil {
		return diag.FromErr(err)
	}

	d.SetId(nativeUser.Id)

	return diags
}

func resourceNativeUserV3Update(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	c := meta.(*clients.Clients)

	req := &corev1.UpdateNativeUserV3Request{Id: d.Id()}

	if d.HasChange("label") {
		label := d.Get("label").(string)
		req.Label = &label
	}

	if d.HasChange("termination_protection") {
		terminationProtection := d.Get("termination_protection").(bool)
		req.TerminationProtection = &terminationProtection
	}

	// Credentials are replaced wholesale, so they are only sent when something in
	// the active variant changed. flattenSecretValue keeps the prior literal in
	// state so a redacted one never round-trips back and overwrites the secret.
	if d.HasChanges(nativeUserV3CredentialBlocks...) {
		credentials, err := expandNativeUserV3Credentials(d)
		if err != nil {
			return diag.FromErr(err)
		}
		req.Credentials = credentials
	}

	if _, err := c.Grpc.Sdk.NativeUserServiceClient.UpdateNativeUserV3(ctx, req); err != nil {
		return diag.FromErr(err)
	}

	return resourceNativeUserV3Read(ctx, d, meta)
}

func resourceNativeUserV3Delete(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	c := meta.(*clients.Clients)
	var diags diag.Diagnostics

	if d.Get("termination_protection").(bool) {
		return diag.Errorf("Native User cannot be deleted because termination_protection is set to true")
	}

	_, err := c.Grpc.Sdk.NativeUserServiceClient.DeleteNativeUserV3(ctx, &corev1.DeleteNativeUserV3Request{Id: d.Id()})
	if err != nil {
		return diag.FromErr(err)
	}

	d.SetId("")
	return diags
}
