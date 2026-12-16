package resource

import (
	"net/http"
	"net/http/httptest"
	"testing"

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
