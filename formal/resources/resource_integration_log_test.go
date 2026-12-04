package resource

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/stretchr/testify/require"
)

func TestIntegrationLogDestinationChangeRequiresReplacement(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		block   string
		applied map[string]any
		changed map[string]any
	}{
		"datadog": {
			block:   "datadog",
			applied: map[string]any{"site": "datadoghq.com", "api_key": "key", "account_id": "1"},
			changed: map[string]any{"site": "datadoghq.eu", "api_key": "key", "account_id": "1"},
		},
		"splunk": {
			block:   "splunk",
			applied: map[string]any{"host": "splunk.example.com", "port": 8088, "access_token": "token"},
			changed: map[string]any{"host": "splunk.example.com", "port": 8089, "access_token": "token"},
		},
		"aws_s3": {
			block:   "aws_s3",
			applied: map[string]any{"s3_bucket_name": "logs", "s3_bucket_prefix": "", "compression": "none", "cloud_integration_id": "integrationcloud_a"},
			changed: map[string]any{"s3_bucket_name": "other-logs", "s3_bucket_prefix": "", "compression": "none", "cloud_integration_id": "integrationcloud_a"},
		},
		"gcs": {
			block:   "gcs",
			applied: map[string]any{"gcs_bucket_name": "logs", "gcs_bucket_prefix": "", "compression": "none", "cloud_integration_id": "integrationcloud_a"},
			changed: map[string]any{"gcs_bucket_name": "logs", "gcs_bucket_prefix": "", "compression": "none", "cloud_integration_id": "integrationcloud_b"},
		},
		"gcp_pubsub topic": {
			block:   "gcp_pubsub",
			applied: map[string]any{"topic": "projects/p/topics/a", "cloud_integration_id": "integrationcloud_a"},
			changed: map[string]any{"topic": "projects/p/topics/b", "cloud_integration_id": "integrationcloud_a"},
		},
		"gcp_pubsub cloud_integration_id": {
			block:   "gcp_pubsub",
			applied: map[string]any{"topic": "projects/p/topics/a", "cloud_integration_id": "integrationcloud_a"},
			changed: map[string]any{"topic": "projects/p/topics/a", "cloud_integration_id": "integrationcloud_b"},
		},
		"azure_blob": {
			block:   "azure_blob",
			applied: map[string]any{"storage_account": "acct", "container_name": "logs", "blob_prefix": "", "compression": "none", "cloud_integration_id": "integrationcloud_a"},
			changed: map[string]any{"storage_account": "acct", "container_name": "other-logs", "blob_prefix": "", "compression": "none", "cloud_integration_id": "integrationcloud_a"},
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := ResourceIntegrationLogs()
			applied := r.Data(nil)
			applied.SetId("integrationlog_1")
			require.NoError(t, applied.Set("name", "logs"))
			require.NoError(t, applied.Set(tc.block, []any{tc.applied}))

			config := terraform.NewResourceConfigRaw(map[string]any{
				"name":   "logs",
				tc.block: []any{tc.changed},
			})
			diff, err := r.SimpleDiff(t.Context(), applied.State(), config, nil)
			require.NoError(t, err)
			require.True(t, diff.RequiresNew())
		})
	}
}
