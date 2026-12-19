package resource

import (
	"context"
	"errors"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"connectrpc.com/connect"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/stretchr/testify/require"

	"github.com/formalco/terraform-provider-formal/formal/api"
	"github.com/formalco/terraform-provider-formal/formal/clients"
	formal "github.com/formalco/go-sdk/v3"
	corev1 "github.com/formalco/go-sdk/v3/core/v1"
	"github.com/formalco/go-sdk/v3/core/v1/corev1connect"
)

type connectorHostnameServer struct {
	corev1connect.UnimplementedConnectorServiceHandler
	suffix    string
	lookupErr error
	readErr   error
	lookups   atomic.Int32
	created   atomic.Pointer[corev1.ConnectorHostname]
}

func (s *connectorHostnameServer) GetConnectorHostnameSuffix(context.Context, *connect.Request[corev1.GetConnectorHostnameSuffixRequest]) (*connect.Response[corev1.GetConnectorHostnameSuffixResponse], error) {
	s.lookups.Add(1)
	if s.lookupErr != nil {
		return nil, s.lookupErr
	}
	return connect.NewResponse(&corev1.GetConnectorHostnameSuffixResponse{Suffix: s.suffix}), nil
}

func (s *connectorHostnameServer) CreateConnectorHostname(_ context.Context, req *connect.Request[corev1.CreateConnectorHostnameRequest]) (*connect.Response[corev1.CreateConnectorHostnameResponse], error) {
	hostname := &corev1.ConnectorHostname{
		Id:         "hostname_1",
		Connector:  &corev1.Connector{Id: req.Msg.ConnectorId},
		Hostname:   req.Msg.Hostname,
		DnsRecord:  req.Msg.DnsRecord,
		ManagedTls: req.Msg.ManagedTls,
	}
	s.created.Store(hostname)
	return connect.NewResponse(&corev1.CreateConnectorHostnameResponse{ConnectorHostname: hostname}), nil
}

func (s *connectorHostnameServer) GetConnectorHostname(context.Context, *connect.Request[corev1.GetConnectorHostnameRequest]) (*connect.Response[corev1.GetConnectorHostnameResponse], error) {
	if s.readErr != nil {
		return nil, s.readErr
	}
	return connect.NewResponse(&corev1.GetConnectorHostnameResponse{ConnectorHostname: s.created.Load()}), nil
}

func (s *connectorHostnameServer) clients(t *testing.T) *clients.Clients {
	t.Helper()
	_, handler := corev1connect.NewConnectorServiceHandler(s)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	sdk, err := formal.New(formal.WithAPIKey("test-api-key"), formal.WithBaseURL(server.URL))
	require.NoError(t, err)
	return &clients.Clients{Grpc: &api.GrpcClient{Sdk: sdk}}
}

func TestConnectorHostnameLifecycle(t *testing.T) {
	for _, tc := range []struct {
		field, value, want string
		lookups            int32
	}{
		{"hostname", "postgres.acme.connectors.example", "postgres.acme.connectors.example", 0},
		{"hostname_prefix", "postgres", "postgres.acme.connectors.eu.example", 1},
	} {
		t.Run(tc.field, func(t *testing.T) {
			server := &connectorHostnameServer{suffix: "acme.connectors.eu.example"}
			meta := server.clients(t)
			r := ResourceConnectorHostname()
			config := map[string]any{"connector_id": "connector_1", "dns_record": "lb.example", tc.field: tc.value}
			cfg := terraform.NewResourceConfigRaw(config)
			require.Empty(t, r.Validate(cfg))
			diff, err := r.Diff(t.Context(), nil, cfg, meta)
			require.NoError(t, err)
			state, diags := r.Apply(t.Context(), nil, diff, meta)
			require.Empty(t, diags)
			require.Equal(t, tc.want, state.Attributes["hostname"])
			require.Equal(t, "connector_1", server.created.Load().Connector.Id)
			require.Equal(t, tc.field == "hostname_prefix", server.created.Load().ManagedTls)

			state, diags = r.RefreshWithoutUpgrade(t.Context(), state, meta)
			require.Empty(t, diags)
			diff, err = r.Diff(t.Context(), state, cfg, meta)
			require.NoError(t, err)
			require.Nil(t, diff)
			require.Equal(t, tc.lookups, server.lookups.Load())

			config["dns_record"] = "new-lb.example"
			diff, err = r.Diff(t.Context(), state, terraform.NewResourceConfigRaw(config), meta)
			require.NoError(t, err)
			require.NotNil(t, diff)
			require.False(t, diff.RequiresNew())

			config["dns_record"] = "lb.example"
			config[tc.field] = "new-" + tc.value
			diff, err = r.Diff(t.Context(), state, terraform.NewResourceConfigRaw(config), meta)
			require.NoError(t, err)
			require.NotNil(t, diff)
			require.True(t, diff.RequiresNew())
		})
	}
}

func TestConnectorHostnamePrefixFailures(t *testing.T) {
	for _, tc := range []struct {
		name, suffix, wantError string
		lookupErr, readErr      error
	}{
		{name: "managed DNS disabled", wantError: "Managed DNS is disabled"},
		{name: "older API", lookupErr: connect.NewError(connect.CodeUnimplemented, errors.New("unknown method")), wantError: "Upgrade the control plane"},
		{name: "lookup denied", lookupErr: connect.NewError(connect.CodePermissionDenied, errors.New("lookup denied")), wantError: "lookup denied"},
		{name: "read after create", suffix: "acme.connectors.example", readErr: errors.New("read failed"), wantError: "read failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := &connectorHostnameServer{suffix: tc.suffix, lookupErr: tc.lookupErr, readErr: tc.readErr}
			meta := server.clients(t)
			r := ResourceConnectorHostname()
			cfg := terraform.NewResourceConfigRaw(map[string]any{"connector_id": "connector_1", "hostname_prefix": "postgres", "dns_record": "lb.example"})
			diff, err := r.Diff(t.Context(), nil, cfg, meta)
			require.NoError(t, err)
			_, diags := r.Apply(t.Context(), nil, diff, meta)
			require.True(t, diags.HasError())
			require.Contains(t, diags[0].Summary, tc.wantError)
			if tc.readErr == nil {
				require.Nil(t, server.created.Load())
			}
		})
	}
}

func TestConnectorHostnameConfig(t *testing.T) {
	r := ResourceConnectorHostname()
	require.Empty(t, r.Validate(terraform.NewResourceConfigRaw(map[string]any{
		"connector_id": "connector_1", "hostname": "postgres.example", "certificate": "cert", "private_key": "key",
	})))
	for _, config := range []map[string]any{
		{},
		{"hostname_prefix": "postgres"},
		{"hostname_prefix": "postgres", "dns_record": "lb.example", "hostname": "postgres.example"},
		{"hostname_prefix": "postgres", "dns_record": "lb.example", "certificate": "cert", "private_key": "key"},
		{"hostname_prefix": "postgres.", "dns_record": "lb.example"},
	} {
		config["connector_id"] = "connector_1"
		require.True(t, r.Validate(terraform.NewResourceConfigRaw(config)).HasError(), "accepted %v", config)
	}
}
