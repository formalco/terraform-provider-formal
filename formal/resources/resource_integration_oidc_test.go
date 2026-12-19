package resource

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/timestamppb"

	corev1 "github.com/formalco/go-sdk/v3/core/v1"
)

func TestValidateOIDCIssuerURL(t *testing.T) {
	t.Parallel()
	_, errs := validateOIDCIssuerURL("https://token.actions.githubusercontent.com", "issuer")
	require.Empty(t, errs)

	_, errs = validateOIDCIssuerURL("https://issuer.example.com/path", "issuer")
	require.Empty(t, errs)

	_, errs = validateOIDCIssuerURL("https://issuer.example.com?x=1", "issuer")
	require.NotEmpty(t, errs)

	_, errs = validateOIDCIssuerURL("ftp://issuer.example.com", "issuer")
	require.NotEmpty(t, errs)
}

func TestFlattenIntegrationOIDC(t *testing.T) {
	t.Parallel()
	r := ResourceIntegrationOIDC()
	d := schema.TestResourceDataRaw(t, r.Schema, map[string]any{})
	d.SetId("integrationoidc_01h45ytscbebyvny4gc8cr8ma2")

	jwks := "https://issuer.example.com/keys"
	endUserExpr := "claims.owner_email"
	providerAudience := "myorg.app.spacelift.io"
	diags := flattenIntegrationOIDC(d, &corev1.IntegrationOIDC{
		Id:                     "integrationoidc_01h45ytscbebyvny4gc8cr8ma2",
		Name:                   "github-actions",
		Issuer:                 "https://token.actions.githubusercontent.com",
		JwksUri:                &jwks,
		MachineUserId:          "user_machine",
		ClaimCondition:         `claims.repository == "formalco/monorepo"`,
		EndUserEmailExpression: &endUserExpr,
		ProviderAudience:       &providerAudience,
		Status:                 "active",
		CreatedAt:              timestamppb.Now(),
		UpdatedAt:              timestamppb.Now(),
	})
	require.Empty(t, diags)
	require.Equal(t, "oidc.formal.ai/integrationoidc_01h45ytscbebyvny4gc8cr8ma2", d.Get("audience"))
	require.Equal(t, "github-actions", d.Get("name"))
	require.Equal(t, jwks, d.Get("jwks_uri"))
	require.Equal(t, endUserExpr, d.Get("end_user_email_expression"))
	require.Equal(t, providerAudience, d.Get("provider_audience"))
}

func TestFlattenIntegrationOIDCClearsJWKSWhenAbsent(t *testing.T) {
	t.Parallel()
	r := ResourceIntegrationOIDC()
	d := schema.TestResourceDataRaw(t, r.Schema, map[string]any{
		"jwks_uri":                  "https://old.example.com/keys",
		"end_user_email_expression": "claims.owner_email",
		"provider_audience":         "myorg.app.spacelift.io",
	})
	d.SetId("integrationoidc_01h45ytscbebyvny4gc8cr8ma2")

	diags := flattenIntegrationOIDC(d, &corev1.IntegrationOIDC{
		Id:             "integrationoidc_01h45ytscbebyvny4gc8cr8ma2",
		Name:           "example-oidc",
		Issuer:         "https://issuer.example.com",
		MachineUserId:  "user_machine",
		ClaimCondition: "true",
		Status:         "draft",
	})
	require.Empty(t, diags)
	require.Empty(t, d.Get("jwks_uri"))
	require.Empty(t, d.Get("end_user_email_expression"))
	require.Empty(t, d.Get("provider_audience"))
}

func TestValidateOIDCProviderAudience(t *testing.T) {
	t.Parallel()
	_, errs := validateOIDCProviderAudience("oidc.modal.com", "provider_audience")
	require.Empty(t, errs)

	for _, invalid := range []string{"", "my org", "oidc.formal.ai/integrationoidc_01h45ytscbebyvny4gc8cr8ma2"} {
		_, errs = validateOIDCProviderAudience(invalid, "provider_audience")
		require.NotEmpty(t, errs, invalid)
	}
}

func TestSubjectExpressionIgnoresSurroundingWhitespace(t *testing.T) {
	t.Parallel()
	field := ResourceIntegrationOIDC().Schema["subject_expression"]
	_, errs := field.ValidateFunc("claims.sub\n", "subject_expression")
	require.Empty(t, errs)
	require.True(t, field.DiffSuppressFunc("subject_expression", "claims.sub", "claims.sub\n", nil))
	require.False(t, field.DiffSuppressFunc("subject_expression", "claims.sub", "claims.email", nil))
}

func TestValidateOIDCTrimmedString(t *testing.T) {
	t.Parallel()
	for _, valid := range []string{"claims.sub", "system:serviceaccount:formal:ci", `claims.a + ":" + claims.b`} {
		_, errs := validateOIDCTrimmedString(valid, "subject")
		require.Empty(t, errs, valid)
	}
	for _, invalid := range []string{"", "   ", " claims.sub", "claims.sub ", "\tclaims.sub\n"} {
		_, errs := validateOIDCTrimmedString(invalid, "subject")
		require.NotEmpty(t, errs, invalid)
	}
}
