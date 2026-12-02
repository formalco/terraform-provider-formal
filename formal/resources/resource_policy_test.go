package resource

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestResourcePolicyStateUpgradeV1RemovesDeprecatedFields(t *testing.T) {
	rawState := map[string]any{
		"id":           "policy_123",
		"name":         "test-policy",
		"owner":        "john@company.com",
		"notification": "all",
	}

	upgraded, err := resourcePolicyStateUpgradeV1(t.Context(), rawState, nil)
	require.NoError(t, err)
	require.NotContains(t, upgraded, "owner")
	require.NotContains(t, upgraded, "notification")
	require.Equal(t, "test-policy", upgraded["name"])
}

func TestResourcePolicyStateUpgradeV1RejectsNilState(t *testing.T) {
	_, err := resourcePolicyStateUpgradeV1(t.Context(), nil, nil)
	require.Error(t, err)
}
