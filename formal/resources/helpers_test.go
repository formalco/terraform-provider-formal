package resource

import (
	"maps"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/stretchr/testify/require"

	formal "github.com/formalco/go-sdk/v3"
	"github.com/formalco/terraform-provider-formal/formal/api"
	"github.com/formalco/terraform-provider-formal/formal/clients"
)

// newTestClients returns provider clients that send every API call to handler,
// such as one from corev1connect.NewConnectorServiceHandler.
func newTestClients(t *testing.T, handler http.Handler) *clients.Clients {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	sdk, err := formal.New(formal.WithAPIKey("test-api-key"), formal.WithBaseURL(server.URL))
	require.NoError(t, err)
	return &clients.Clients{Grpc: &api.GrpcClient{Sdk: sdk}}
}

// rawConfig builds what GetRawConfig returns: every attribute of r, null unless
// set in config or writeOnly. Only string, int and bool values are copied from
// config.
func rawConfig(r *schema.Resource, config map[string]any, writeOnly map[string]cty.Value) cty.Value {
	attrs := map[string]cty.Value{}
	for name, attrType := range r.CoreConfigSchema().ImpliedType().AttributeTypes() {
		attrs[name] = cty.NullVal(attrType)
	}
	for name, value := range config {
		switch v := value.(type) {
		case string:
			attrs[name] = cty.StringVal(v)
		case int:
			attrs[name] = cty.NumberIntVal(int64(v))
		case bool:
			attrs[name] = cty.BoolVal(v)
		}
	}
	maps.Copy(attrs, writeOnly)
	return cty.ObjectVal(attrs)
}
