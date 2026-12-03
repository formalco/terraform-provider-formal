package resource

import (
	"context"
	"fmt"
	"strings"
	"time"

	"buf.build/go/protovalidate"
	"connectrpc.com/connect"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/samber/lo"

	corev1 "github.com/formalco/go-sdk/v3/core/v1"
	"github.com/formalco/terraform-provider-formal/formal/clients"
)

var resourceTechnologies = []string{
	"aws",
	"bigquery",
	"clickhouse",
	"dynamodb",
	"gcp",
	"grpc",
	"http",
	"kubernetes",
	"llm",
	"mariadb",
	"mcp",
	"mongodb",
	"mysql",
	"postgres",
	"rdp",
	"redis",
	"redshift",
	"s3",
	"snowflake",
	"ssh",
	"web",
}

func ResourceResource() *schema.Resource {
	return &schema.Resource{
		// This description is used by the documentation generator and the language server.
		Description:   "Registering a Resource with Formal.",
		CreateContext: resourceDatastoreCreate,
		ReadContext:   resourceDatastoreRead,
		UpdateContext: resourceDatastoreUpdate,
		DeleteContext: resourceDatastoreDelete,

		Timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(25 * time.Minute),
		},
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},
		Schema: map[string]*schema.Schema{
			"id": {
				// This description is used by the documentation generator and the language server.
				Description: "The ID of the Resource.",
				Type:        schema.TypeString,
				Computed:    true,
			},
			"name": {
				// This description is used by the documentation generator and the language server.
				Description: "Friendly name for the Resource.",
				Type:        schema.TypeString,
				Required:    true,
			},
			"hostname": {
				// This description is used by the documentation generator and the language server.
				Description: "Hostname of the Resource.",
				Type:        schema.TypeString,
				Required:    true,
			},
			"technology": {
				// This description is used by the documentation generator and the language server.
				Description:  fmt.Sprintf("Technology of the Resource: supported values are `%s`.", strings.Join(resourceTechnologies, "`, `")),
				Type:         schema.TypeString,
				Required:     true,
				ForceNew:     true,
				ValidateFunc: validation.StringInSlice(resourceTechnologies, false),
			},
			"technology_provider": {
				// This description is used by the documentation generator and the language server.
				Description: "For SSH resources, if the backend connection is SSM, supported values are `aws-ec2`, and `aws-ecs`",
				Type:        schema.TypeString,
				Optional:    true,
				Default:     "",
			},
			"port": {
				// This description is used by the documentation generator and the language server.
				Description: "The port your Resource is listening on.",
				Type:        schema.TypeInt,
				Required:    true,
			},
			"created_at": {
				// This description is used by the documentation generator and the language server.
				Description: "Creation time of the Resource.",
				Type:        schema.TypeInt,
				Computed:    true,
			},
			"environment": {
				// This description is used by the documentation generator and the language server.
				Description: "Environment for the Resource, options: DEV, TEST, QA, UAT, EI, PRE, STG, NON_PROD, PROD, CORP.",
				Type:        schema.TypeString,
				Optional:    true,
				Computed:    true,
				Deprecated:  "This field is deprecated and will be removed in a future release.",
			},
			"termination_protection": {
				// This description is used by the documentation generator and the language server.
				Description: "If set to true, the Resource cannot be deleted.",
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     false,
			},
			"space_id": {
				// This description is used by the documentation generator and the language server.
				Description: "The ID of the Space to create the Resource in.",
				Type:        schema.TypeString,
				Optional:    true,
				Default:     "",
			},
			"tags": {
				// This description is used by the documentation generator and the language server.
				Description: "Tags to apply to the Resource.",
				Type:        schema.TypeMap,
				Optional:    true,
				Elem: &schema.Schema{
					Type: schema.TypeString,
				},
			},
			"aliases": {
				// This description is used by the documentation generator and the language server.
				Description: "Aliases to apply to the Resource.",
				Type:        schema.TypeSet,
				Optional:    true,
				Elem: &schema.Schema{
					Type: schema.TypeString,
				},
			},
			"native_user_selection_cel": {
				// This description is used by the documentation generator and the language server.
				Description: "The CEL expression that selects which Native User V3 a session connects as.",
				Type:        schema.TypeString,
				Computed:    true,
			},
			"forward_client_ip_headers": {
				// This description is used by the documentation generator and the language server.
				Description: "Whether the Connector sends the client's IP address to the Resource in the X-Forwarded-For and X-Real-IP headers.",
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     true,
			},
			"forward_username_header": {
				// This description is used by the documentation generator and the language server.
				Description: "Whether the Connector sends the user's identity to the Resource: their username, usually their email address, in the X-Formal-User-Username header, and the email of the end user a machine user acts for in the X-Formal-End-User-Identity header.",
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     true,
			},
			"native_users_v3_enabled": {
				Description: "Whether the Resource uses Native Users V3. When omitted, new Resources enable V3 while existing Resources preserve their current mode. Only one Native User version can be enabled at a time.",
				Type:        schema.TypeBool,
				Optional:    true,
				Computed:    true,
			},
		},
	}
}

func getAliasesFromResourceData(d *schema.ResourceData) ([]string, error) {
	aliasesSet, ok := d.Get("aliases").(*schema.Set)
	if !ok {
		return nil, fmt.Errorf("error reading aliases")
	}

	aliases := lo.Map(aliasesSet.List(), func(item any, _ int) string {
		return strings.TrimSpace(item.(string))
	})

	return aliases, nil
}

func resourceDatastoreCreate(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	// use the meta value to retrieve your client from the provider configure method
	c := meta.(*clients.Clients)

	// Warning or errors can be collected in a slice type
	var diags diag.Diagnostics

	portInt, ok := d.Get("port").(int)
	if !ok {
		return diag.FromErr(fmt.Errorf("error reading port"))
	}

	name := d.Get("name").(string)
	hostname := d.Get("hostname").(string)
	port := portInt
	technology := d.Get("technology").(string)
	environment := d.Get("environment").(string)
	terminationProtection := d.Get("termination_protection").(bool)
	forwardClientIPHeaders := d.Get("forward_client_ip_headers").(bool)
	forwardUsernameHeader := d.Get("forward_username_header").(bool)
	spaceId := d.Get("space_id").(string)
	tags := d.Get("tags").(map[string]any)
	aliases, err := getAliasesFromResourceData(d)
	if err != nil {
		return diag.FromErr(err)
	}

	msg := &corev1.CreateResourceRequest{
		Name:                   name,
		Hostname:               hostname,
		Port:                   int32(port),
		Technology:             technology,
		Environment:            environment,
		TerminationProtection:  terminationProtection,
		ForwardClientIpHeaders: &forwardClientIPHeaders,
		ForwardUsernameHeader:  &forwardUsernameHeader,
		Tags:                   make([]*corev1.ResourceTag, 0, len(tags)),
		Aliases:                aliases,
	}

	for key, value := range tags {
		valueString, ok := value.(string)
		if !ok {
			return diag.FromErr(fmt.Errorf("error reading tag value"))
		}

		msg.Tags = append(msg.Tags, &corev1.ResourceTag{
			Key:   key,
			Value: valueString,
		})
	}

	if spaceId != "" {
		msg.SpaceId = &spaceId
	}

	v, err := protovalidate.New()
	if err != nil {
		return diag.FromErr(err)
	}
	if err = v.Validate(msg); err != nil {
		return diag.FromErr(err)
	}

	res, err := c.Grpc.Sdk.ResourceServiceClient.CreateResource(ctx, msg)
	if err != nil {
		return diag.FromErr(err)
	}

	d.SetId(res.Resource.Id)

	nativeUsersV3Enabled, err := nativeUsersV3EnabledOnCreate(d)
	if err != nil {
		return diag.FromErr(err)
	}
	if nativeUsersV3Enabled {
		enabled := true
		if _, err := c.Grpc.Sdk.ResourceServiceClient.UpdateResourceNativeUsersV3Enabled(ctx, &corev1.UpdateResourceNativeUsersV3EnabledRequest{
			Id:      res.Resource.Id,
			Enabled: &enabled,
		}); err != nil {
			return diag.FromErr(err)
		}
	}

	resourceDatastoreRead(ctx, d, meta)

	return diags
}

func nativeUsersV3EnabledOnCreate(d *schema.ResourceData) (bool, error) {
	value, configured := d.GetOkExists("native_users_v3_enabled")
	if !configured {
		return true, nil
	}
	enabled, ok := value.(bool)
	if !ok {
		return false, fmt.Errorf("native_users_v3_enabled must be a boolean")
	}
	return enabled, nil
}

func resourceDatastoreRead(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	// use the meta value to retrieve your client from the provider configure method
	c := meta.(*clients.Clients)
	var diags diag.Diagnostics

	datastoreId := d.Id()

	res, err := c.Grpc.Sdk.ResourceServiceClient.GetResource(ctx, &corev1.GetResourceRequest{Id: datastoreId})
	if err != nil {
		if connect.CodeOf(err) == connect.CodeNotFound {
			// Datastore was deleted
			tflog.Warn(ctx, "The datastore was not found, which means it may have been deleted without using this Terraform config.", map[string]any{"err": err})
			d.SetId("")
			return diags
		}
		return diag.FromErr(err)
	}

	d.Set("id", res.Resource.Id)
	d.Set("name", res.Resource.Name)
	d.Set("hostname", res.Resource.Hostname)
	d.Set("port", res.Resource.Port)
	d.Set("technology", res.Resource.Technology)
	d.Set("technology_provider", res.Resource.Provider)
	d.Set("environment", res.Resource.Environment)
	d.Set("termination_protection", res.Resource.TerminationProtection)
	d.Set("forward_client_ip_headers", lo.FromPtrOr(res.Resource.ForwardClientIpHeaders, true))
	d.Set("forward_username_header", lo.FromPtrOr(res.Resource.ForwardUsernameHeader, true))
	if res.Resource.Space != nil {
		d.Set("space_id", res.Resource.Space.Id)
	}
	d.Set("aliases", res.Resource.Aliases)
	d.Set("native_user_selection_cel", res.Resource.GetNativeUserSelectionCel())
	d.Set("native_users_v3_enabled", res.Resource.NativeUsersV3EnabledAt != nil)
	d.SetId(res.Resource.Id)

	tags := make(map[string]string)
	for _, tag := range res.Resource.Tags {
		if tag == nil {
			continue
		}
		tags[tag.Key] = tag.Value
	}
	d.Set("tags", tags)

	return diags
}

var resourceFieldsThatCanChange = []string{"name", "hostname", "port", "termination_protection", "forward_client_ip_headers", "forward_username_header", "space_id", "tags", "aliases", "native_users_v3_enabled"}

func resourceDatastoreUpdate(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	c := meta.(*clients.Clients)
	datastoreId := d.Id()

	fieldsThatCanChange := resourceFieldsThatCanChange
	if d.HasChangesExcept(fieldsThatCanChange...) {
		return diag.Errorf("At the moment you can only update the following fields: %s. If you'd like to update other fields, please message the Formal team and we're happy to help.", strings.Join(fieldsThatCanChange, ", "))
	}

	req := &corev1.UpdateResourceRequest{Id: datastoreId}

	if d.HasChange("name") {
		name := d.Get("name").(string)
		req.Name = &name
	}

	if d.HasChange("termination_protection") {
		terminationProtection := d.Get("termination_protection").(bool)
		req.TerminationProtection = &terminationProtection
	}

	if d.HasChange("forward_client_ip_headers") {
		forwardClientIPHeaders := d.Get("forward_client_ip_headers").(bool)
		req.ForwardClientIpHeaders = &forwardClientIPHeaders
	}

	if d.HasChange("forward_username_header") {
		forwardUsernameHeader := d.Get("forward_username_header").(bool)
		req.ForwardUsernameHeader = &forwardUsernameHeader
	}

	if d.HasChange("space_id") {
		spaceId := d.Get("space_id").(string)
		req.SpaceId = &spaceId
	}

	if d.HasChange("hostname") {
		hostname := d.Get("hostname").(string)
		req.Hostname = &hostname
	}

	if d.HasChange("port") {
		port := int32(d.Get("port").(int))
		req.Port = &port
	}

	if d.HasChange("tags") {
		tags := d.Get("tags").(map[string]any)
		req.Tags = &corev1.UpdateResourceRequest_UpdateResourceTag{Tags: make([]*corev1.ResourceTag, 0, len(tags))}
		for key, value := range tags {
			valueString, ok := value.(string)
			if !ok {
				return diag.FromErr(fmt.Errorf("error reading tag value"))
			}
			req.Tags.Tags = append(req.Tags.Tags, &corev1.ResourceTag{
				Key:   key,
				Value: valueString,
			})
		}
	}

	if d.HasChange("aliases") {
		aliases, err := getAliasesFromResourceData(d)
		if err != nil {
			return diag.FromErr(err)
		}
		req.Aliases = &corev1.UpdateResourceRequest_UpdateResourceAlias{Aliases: aliases}
	}

	if d.HasChange("native_users_v3_enabled") {
		enabled := d.Get("native_users_v3_enabled").(bool)
		if _, err := c.Grpc.Sdk.ResourceServiceClient.UpdateResourceNativeUsersV3Enabled(ctx, &corev1.UpdateResourceNativeUsersV3EnabledRequest{
			Id:      datastoreId,
			Enabled: &enabled,
		}); err != nil {
			return diag.FromErr(err)
		}
	}

	_, err := c.Grpc.Sdk.ResourceServiceClient.UpdateResource(ctx, req)
	if err != nil {
		return diag.FromErr(err)
	}

	return resourceDatastoreRead(ctx, d, meta)
}

func resourceDatastoreDelete(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	// use the meta value to retrieve your client from the provider configure method
	c := meta.(*clients.Clients)
	// Warning or errors can be collected in a slice type
	var diags diag.Diagnostics

	dsId := d.Id()
	terminationProtection := d.Get("termination_protection").(bool)

	if terminationProtection {
		return diag.Errorf("Datastore cannot be deleted because termination_protection is set to true")
	}

	_, err := c.Grpc.Sdk.ResourceServiceClient.DeleteResource(ctx, &corev1.DeleteResourceRequest{Id: dsId})
	if err != nil {
		return diag.FromErr(err)
	}

	d.SetId("")
	return diags
}
