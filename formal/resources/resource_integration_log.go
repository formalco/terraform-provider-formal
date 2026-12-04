package resource

import (
	"context"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"

	corev1 "github.com/formalco/go-sdk/v3/core/v1"
	"github.com/formalco/terraform-provider-formal/formal/clients"
)

var logCompressions = []string{"none", "gzip", "zstd"}

var logCompressionValues = map[string]corev1.LogCompression{
	"none": corev1.LogCompression_LOG_COMPRESSION_NONE,
	"gzip": corev1.LogCompression_LOG_COMPRESSION_GZIP,
	"zstd": corev1.LogCompression_LOG_COMPRESSION_ZSTD,
}

var logCompressionNames = map[corev1.LogCompression]string{
	corev1.LogCompression_LOG_COMPRESSION_NONE: "none",
	corev1.LogCompression_LOG_COMPRESSION_GZIP: "gzip",
	corev1.LogCompression_LOG_COMPRESSION_ZSTD: "zstd",
}

func ResourceIntegrationLogs() *schema.Resource {
	return &schema.Resource{
		// This description is used by the documentation generator and the language server.
		Description:   "Registering a Integration Logs app.",
		CreateContext: resourceIntegrationLogsCreate,
		ReadContext:   resourceIntegrationLogsRead,
		DeleteContext: resourceIntegrationLogsDelete,

		Timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(25 * time.Minute),
		},
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},
		Schema: map[string]*schema.Schema{
			"id": {
				// This description is used by the documentation generator and the language server.
				Description: "The ID of the App.",
				Type:        schema.TypeString,
				Computed:    true,
			},
			"name": {
				// This description is used by the documentation generator and the language server.
				Description: "Friendly name for the Integration app.",
				Type:        schema.TypeString,
				Required:    true,
				ForceNew:    true,
			},
			"datadog": {
				Description:   "Configuration block for Datadog integration.",
				Type:          schema.TypeSet,
				Optional:      true,
				MaxItems:      1,
				ConflictsWith: []string{"splunk", "aws_s3", "gcs", "azure_blob", "gcp_pubsub"},
				ForceNew:      true,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"site": {
							Description: "URL of your Datadog app.",
							Type:        schema.TypeString,
							Required:    true,
							ForceNew:    true,
						},
						"api_key": {
							Description: "API Key of Datadog.",
							Type:        schema.TypeString,
							Required:    true,
							ForceNew:    true,
						},
						"account_id": {
							Description: "Account ID of Datadog.",
							Type:        schema.TypeString,
							Required:    true,
							ForceNew:    true,
						},
					},
				},
			},
			"splunk": {
				Description:   "Configuration block for Splunk integration.",
				Type:          schema.TypeSet,
				Optional:      true,
				MaxItems:      1,
				ConflictsWith: []string{"datadog", "aws_s3", "gcs", "azure_blob", "gcp_pubsub"},
				ForceNew:      true,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"host": {
							Description: "URL of your Splunk app.",
							Type:        schema.TypeString,
							Required:    true,
							ForceNew:    true,
						},
						"port": {
							Description: "Port of your Splunk app.",
							Type:        schema.TypeInt,
							Required:    true,
							ForceNew:    true,
						},
						"access_token": {
							Description: "Access Token of Splunk.",
							Type:        schema.TypeString,
							Required:    true,
							ForceNew:    true,
						},
					},
				},
			},
			"aws_s3": {
				Description:   "Configuration block for AWS S3 integration.",
				Type:          schema.TypeSet,
				Optional:      true,
				MaxItems:      1,
				ConflictsWith: []string{"splunk", "datadog", "gcs", "azure_blob", "gcp_pubsub"},
				ForceNew:      true,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"region": {
							Description: "AWS Region.",
							Type:        schema.TypeString,
							Computed:    true,
						},
						"s3_bucket_name": {
							Description: "AWS S3 Bucket Name.",
							Type:        schema.TypeString,
							Required:    true,
							ForceNew:    true,
						},
						"s3_bucket_prefix": {
							Description: "AWS S3 bucket prefix to write logs under. Defaults to the bucket root.",
							Type:        schema.TypeString,
							Optional:    true,
							Default:     "",
							ForceNew:    true,
						},
						"compression": {
							Description:  "Codec each log object is compressed with, which also sets its file extension: `none` (`.json`), `gzip` (`.json.gz`) or `zstd` (`.json.zst`).",
							Type:         schema.TypeString,
							Optional:     true,
							Default:      "none",
							ForceNew:     true,
							ValidateFunc: validation.StringInSlice(logCompressions, false),
						},
						"cloud_integration_id": {
							Description: "Cloud Integration ID.",
							Type:        schema.TypeString,
							Required:    true,
							ForceNew:    true,
						},
					},
				},
			},
			"gcs": {
				Description:   "Configuration block for Google Cloud Storage integration.",
				Type:          schema.TypeSet,
				Optional:      true,
				MaxItems:      1,
				ConflictsWith: []string{"splunk", "datadog", "aws_s3", "azure_blob", "gcp_pubsub"},
				ForceNew:      true,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"gcs_bucket_name": {
							Description: "GCS Bucket Name.",
							Type:        schema.TypeString,
							Required:    true,
							ForceNew:    true,
						},
						"gcs_bucket_prefix": {
							Description: "GCS bucket prefix to write logs under. Defaults to the bucket root.",
							Type:        schema.TypeString,
							Optional:    true,
							Default:     "",
							ForceNew:    true,
						},
						"compression": {
							Description:  "Codec each log object is compressed with, which also sets its file extension: `none` (`.json`), `gzip` (`.json.gz`) or `zstd` (`.json.zst`).",
							Type:         schema.TypeString,
							Optional:     true,
							Default:      "none",
							ForceNew:     true,
							ValidateFunc: validation.StringInSlice(logCompressions, false),
						},
						"cloud_integration_id": {
							Description: "Cloud Integration ID.",
							Type:        schema.TypeString,
							Required:    true,
							ForceNew:    true,
						},
					},
				},
			},
			"gcp_pubsub": {
				Description:   "Configuration block for Google Cloud Pub/Sub integration. Each log is published as one raw JSON message, e.g. for a BigQuery subscription.",
				Type:          schema.TypeSet,
				Optional:      true,
				MaxItems:      1,
				ConflictsWith: []string{"splunk", "datadog", "aws_s3", "gcs", "azure_blob"},
				ForceNew:      true,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"topic": {
							Description: "Full Pub/Sub topic name: projects/<project>/topics/<topic>.",
							Type:        schema.TypeString,
							Required:    true,
							ForceNew:    true,
						},
						"cloud_integration_id": {
							Description: "Cloud Integration ID.",
							Type:        schema.TypeString,
							Required:    true,
							ForceNew:    true,
						},
					},
				},
			},
			"azure_blob": {
				Description:   "Configuration block for Azure Blob Storage integration.",
				Type:          schema.TypeSet,
				Optional:      true,
				MaxItems:      1,
				ConflictsWith: []string{"splunk", "datadog", "aws_s3", "gcs", "gcp_pubsub"},
				ForceNew:      true,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"storage_account": {
							Description: "Azure storage account name.",
							Type:        schema.TypeString,
							Required:    true,
							ForceNew:    true,
						},
						"container_name": {
							Description: "Azure Blob Storage container name.",
							Type:        schema.TypeString,
							Required:    true,
							ForceNew:    true,
						},
						"blob_prefix": {
							Description: "Blob name prefix to write logs under. Defaults to the container root.",
							Type:        schema.TypeString,
							Optional:    true,
							Default:     "",
							ForceNew:    true,
						},
						"compression": {
							Description:  "Codec each log object is compressed with, which also sets its file extension: `none` (`.json`), `gzip` (`.json.gz`) or `zstd` (`.json.zst`).",
							Type:         schema.TypeString,
							Optional:     true,
							Default:      "none",
							ForceNew:     true,
							ValidateFunc: validation.StringInSlice(logCompressions, false),
						},
						"cloud_integration_id": {
							Description: "Cloud Integration ID.",
							Type:        schema.TypeString,
							Required:    true,
							ForceNew:    true,
						},
					},
				},
			},
		},
	}
}

func resourceIntegrationLogsCreate(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	c := m.(*clients.Clients)

	var diags diag.Diagnostics

	name := d.Get("name").(string)

	var res *corev1.CreateIntegrationLogResponse
	var err error

	// Check if Datadog is configured
	if v, ok := d.GetOk("datadog"); ok {
		ddConfigs := v.(*schema.Set).List()
		if len(ddConfigs) > 0 {
			ddConfig := ddConfigs[0].(map[string]any)

			integration := &corev1.CreateIntegrationLogRequest_Datadog_{
				Datadog: &corev1.CreateIntegrationLogRequest_Datadog{
					Site:      ddConfig["site"].(string),
					ApiKey:    ddConfig["api_key"].(string),
					AccountId: ddConfig["account_id"].(string),
				},
			}
			res, err = c.Grpc.Sdk.IntegrationsLogServiceClient.CreateIntegrationLog(ctx, &corev1.CreateIntegrationLogRequest{
				Name:        name,
				Integration: integration,
			})
		}
	}

	// Check if Splunk is configured
	if v, ok := d.GetOk("splunk"); ok {
		splunkConfigs := v.(*schema.Set).List()
		if len(splunkConfigs) > 0 {
			splunkConfig := splunkConfigs[0].(map[string]any)

			integration := &corev1.CreateIntegrationLogRequest_Splunk_{
				Splunk: &corev1.CreateIntegrationLogRequest_Splunk{
					Host:        splunkConfig["host"].(string),
					Port:        int32(splunkConfig["port"].(int)),
					AccessToken: splunkConfig["access_token"].(string),
				},
			}
			res, err = c.Grpc.Sdk.IntegrationsLogServiceClient.CreateIntegrationLog(ctx, &corev1.CreateIntegrationLogRequest{
				Name:        name,
				Integration: integration,
			})
		}
	}

	// Check if AWS S3 is configured
	if v, ok := d.GetOk("aws_s3"); ok {
		awsConfigs := v.(*schema.Set).List()
		if len(awsConfigs) > 0 {
			awsConfig := awsConfigs[0].(map[string]any)

			integration := &corev1.CreateIntegrationLogRequest_AwsS3_{
				AwsS3: &corev1.CreateIntegrationLogRequest_AwsS3{
					CloudIntegrationId: awsConfig["cloud_integration_id"].(string),
					BucketName:         awsConfig["s3_bucket_name"].(string),
					BucketPrefix:       awsConfig["s3_bucket_prefix"].(string),
					Compression:        logCompressionValues[awsConfig["compression"].(string)],
				},
			}
			res, err = c.Grpc.Sdk.IntegrationsLogServiceClient.CreateIntegrationLog(ctx, &corev1.CreateIntegrationLogRequest{
				Name:        name,
				Integration: integration,
			})
		}
	}

	if v, ok := d.GetOk("gcs"); ok {
		gcsConfigs := v.(*schema.Set).List()
		if len(gcsConfigs) > 0 {
			gcsConfig := gcsConfigs[0].(map[string]any)

			integration := &corev1.CreateIntegrationLogRequest_Gcs_{
				Gcs: &corev1.CreateIntegrationLogRequest_Gcs{
					CloudIntegrationId: gcsConfig["cloud_integration_id"].(string),
					BucketName:         gcsConfig["gcs_bucket_name"].(string),
					BucketPrefix:       gcsConfig["gcs_bucket_prefix"].(string),
					Compression:        logCompressionValues[gcsConfig["compression"].(string)],
				},
			}
			res, err = c.Grpc.Sdk.IntegrationsLogServiceClient.CreateIntegrationLog(ctx, &corev1.CreateIntegrationLogRequest{
				Name:        name,
				Integration: integration,
			})
		}
	}

	if v, ok := d.GetOk("gcp_pubsub"); ok {
		pubsubConfigs := v.(*schema.Set).List()
		if len(pubsubConfigs) > 0 {
			pubsubConfig := pubsubConfigs[0].(map[string]any)

			integration := &corev1.CreateIntegrationLogRequest_GcpPubsub_{
				GcpPubsub: &corev1.CreateIntegrationLogRequest_GcpPubsub{
					CloudIntegrationId: pubsubConfig["cloud_integration_id"].(string),
					Topic:              pubsubConfig["topic"].(string),
				},
			}
			res, err = c.Grpc.Sdk.IntegrationsLogServiceClient.CreateIntegrationLog(ctx, &corev1.CreateIntegrationLogRequest{
				Name:        name,
				Integration: integration,
			})
		}
	}

	if v, ok := d.GetOk("azure_blob"); ok {
		azureConfigs := v.(*schema.Set).List()
		if len(azureConfigs) > 0 {
			azureConfig := azureConfigs[0].(map[string]any)

			integration := &corev1.CreateIntegrationLogRequest_AzureBlob_{
				AzureBlob: &corev1.CreateIntegrationLogRequest_AzureBlob{
					CloudIntegrationId: azureConfig["cloud_integration_id"].(string),
					StorageAccount:     azureConfig["storage_account"].(string),
					ContainerName:      azureConfig["container_name"].(string),
					BlobPrefix:         azureConfig["blob_prefix"].(string),
					Compression:        logCompressionValues[azureConfig["compression"].(string)],
				},
			}
			res, err = c.Grpc.Sdk.IntegrationsLogServiceClient.CreateIntegrationLog(ctx, &corev1.CreateIntegrationLogRequest{
				Name:        name,
				Integration: integration,
			})
		}
	}

	// Handle error if any
	if err != nil {
		return diag.FromErr(err)
	}

	// Assuming you need to handle a situation where none are configured
	if res == nil {
		return diag.Errorf("No integration configuration found")
	}

	d.SetId(res.Integration.Id)

	resourceIntegrationLogsRead(ctx, d, m)
	return diags
}

func resourceIntegrationLogsRead(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	c := m.(*clients.Clients)

	var diags diag.Diagnostics

	id := d.Id()

	res, err := c.Grpc.Sdk.IntegrationsLogServiceClient.GetIntegrationLog(ctx, &corev1.GetIntegrationLogRequest{
		Id: id,
	})
	if err != nil {
		return diag.FromErr(err)
	}

	d.Set("name", res.Integration.Name)
	d.Set("integration", res.Integration.Integration)
	d.Set("termination_protection", res.Integration.TerminationProtection)
	d.Set("created_at", res.Integration.CreatedAt.AsTime().Unix())
	if awsS3 := res.Integration.GetAwsS3(); awsS3 != nil {
		d.Set("aws_s3", []map[string]any{
			{
				"cloud_integration_id": awsS3.CloudIntegrationId,
				"s3_bucket_name":       awsS3.BucketName,
				"s3_bucket_prefix":     awsS3.BucketPrefix,
				"region":               awsS3.Region,
				"compression":          logCompressionNames[awsS3.Compression],
			},
		})
	}
	if gcs := res.Integration.GetGcs(); gcs != nil {
		d.Set("gcs", []map[string]any{
			{
				"cloud_integration_id": gcs.CloudIntegrationId,
				"gcs_bucket_name":      gcs.BucketName,
				"gcs_bucket_prefix":    gcs.BucketPrefix,
				"compression":          logCompressionNames[gcs.Compression],
			},
		})
	}
	if pubsub := res.Integration.GetGcpPubsub(); pubsub != nil {
		d.Set("gcp_pubsub", []map[string]any{
			{
				"cloud_integration_id": pubsub.CloudIntegrationId,
				"topic":                pubsub.Topic,
			},
		})
	}
	if azureBlob := res.Integration.GetAzureBlob(); azureBlob != nil {
		d.Set("azure_blob", []map[string]any{
			{
				"cloud_integration_id": azureBlob.CloudIntegrationId,
				"storage_account":      azureBlob.StorageAccount,
				"container_name":       azureBlob.ContainerName,
				"blob_prefix":          azureBlob.BlobPrefix,
				"compression":          logCompressionNames[azureBlob.Compression],
			},
		})
	}

	d.SetId(res.Integration.Id)

	return diags
}

func resourceIntegrationLogsDelete(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	c := m.(*clients.Clients)

	var diags diag.Diagnostics

	id := d.Id()

	_, err := c.Grpc.Sdk.IntegrationsLogServiceClient.DeleteIntegrationLog(ctx, &corev1.DeleteIntegrationLogRequest{
		Id: id,
	})
	if err != nil {
		return diag.FromErr(err)
	}

	d.SetId("")

	return diags
}
