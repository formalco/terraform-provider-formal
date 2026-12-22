package resource

import (
	"context"
	"errors"
	"sync"
	"testing"

	"connectrpc.com/connect"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	corev1 "github.com/formalco/go-sdk/v3/core/v1"
	"github.com/formalco/go-sdk/v3/core/v1/corev1connect"
	"github.com/formalco/terraform-provider-formal/formal/clients"
)

type connectorVpnServer struct {
	corev1connect.UnimplementedConnectorServiceHandler

	mu        sync.Mutex
	deleted   bool
	vpn       *corev1.ConnectorVpn
	lastWrite *corev1.UpdateConnectorVpnRequest
}

func (s *connectorVpnServer) GetConnector(_ context.Context, req *connect.Request[corev1.GetConnectorRequest]) (*connect.Response[corev1.GetConnectorResponse], error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.deleted {
		return nil, connect.NewError(connect.CodeNotFound, errors.New("connector not found"))
	}
	return connect.NewResponse(&corev1.GetConnectorResponse{Connector: &corev1.Connector{Id: req.Msg.Id}}), nil
}

func (s *connectorVpnServer) GetConnectorVpn(context.Context, *connect.Request[corev1.GetConnectorVpnRequest]) (*connect.Response[corev1.GetConnectorVpnResponse], error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return connect.NewResponse(&corev1.GetConnectorVpnResponse{ConnectorVpn: proto.CloneOf(s.vpn)}), nil
}

func (s *connectorVpnServer) UpdateConnectorVpn(_ context.Context, req *connect.Request[corev1.UpdateConnectorVpnRequest]) (*connect.Response[corev1.UpdateConnectorVpnResponse], error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.deleted {
		return nil, connect.NewError(connect.CodeNotFound, errors.New("connector not found"))
	}
	s.lastWrite = req.Msg
	s.vpn.Enabled = req.Msg.Enabled
	if req.Msg.AllowedRegions != nil {
		s.vpn.AllowedRegions = req.Msg.GetAllowedRegions()
	}
	return connect.NewResponse(&corev1.UpdateConnectorVpnResponse{ConnectorVpn: proto.CloneOf(s.vpn)}), nil
}

// LastWrite returns the last UpdateConnectorVpn request the server received.
func (s *connectorVpnServer) LastWrite() *corev1.UpdateConnectorVpnRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lastWrite
}

// SetVpn replaces the Connector's VPN settings, as a change outside Terraform would.
func (s *connectorVpnServer) SetVpn(vpn *corev1.ConnectorVpn) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.vpn = vpn
}

// Delete deletes the Connector, as a change outside Terraform would.
func (s *connectorVpnServer) Delete() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deleted = true
}

func newConnectorVpnServer(t *testing.T, vpn *corev1.ConnectorVpn) (*connectorVpnServer, *clients.Clients) {
	t.Helper()
	s := &connectorVpnServer{vpn: vpn}
	_, handler := corev1connect.NewConnectorServiceHandler(s)
	return s, newTestClients(t, handler)
}

func TestConnectorVpnLifecycle(t *testing.T) {
	ctx := context.Background()
	server, meta := newConnectorVpnServer(t, &corev1.ConnectorVpn{
		ConnectorId:    "connector_1",
		CloudProvider:  "aws",
		Region:         "eu-west-1",
		AllowedRegions: corev1.ConnectorVpnAllowedRegions_CONNECTOR_VPN_ALLOWED_REGIONS_EU_ONLY,
	})
	r := ResourceConnectorVpn()

	config := map[string]any{"connector_id": "connector_1", "enabled": true}
	require.Empty(t, r.Validate(terraform.NewResourceConfigRaw(config)))
	diff, err := r.Diff(ctx, nil, terraform.NewResourceConfigRaw(config), meta)
	require.NoError(t, err)
	state, diags := r.Apply(ctx, nil, diff, meta)
	require.Empty(t, diags)
	require.Equal(t, "connector_1", state.ID)
	require.Equal(t, "eu_only", state.Attributes["allowed_regions"])
	write := server.LastWrite()
	require.True(t, write.Enabled)
	require.Nil(t, write.AllowedRegions, "an unset allowed_regions must not lift the stored restriction")
	require.Empty(t, write.CloudProvider)
	require.Empty(t, write.Region)

	state, diags = r.RefreshWithoutUpgrade(ctx, state, meta)
	require.Empty(t, diags)
	diff, err = r.Diff(ctx, state, terraform.NewResourceConfigRaw(config), meta)
	require.NoError(t, err)
	require.Nil(t, diff)

	config["allowed_regions"] = "any"
	diff, err = r.Diff(ctx, state, terraform.NewResourceConfigRaw(config), meta)
	require.NoError(t, err)
	require.False(t, diff.RequiresNew())
	state, diags = r.Apply(ctx, state, diff, meta)
	require.Empty(t, diags)
	require.Equal(t, corev1.ConnectorVpnAllowedRegions_CONNECTOR_VPN_ALLOWED_REGIONS_UNSPECIFIED, server.LastWrite().GetAllowedRegions())
	require.NotNil(t, server.LastWrite().AllowedRegions)
	require.Equal(t, "any", state.Attributes["allowed_regions"])

	config["enabled"] = false
	delete(config, "allowed_regions")
	diff, err = r.Diff(ctx, state, terraform.NewResourceConfigRaw(config), meta)
	require.NoError(t, err)
	state, diags = r.Apply(ctx, state, diff, meta)
	require.Empty(t, diags)
	require.False(t, server.LastWrite().Enabled)
	require.Nil(t, server.LastWrite().AllowedRegions)

	config["enabled"] = true
	diff, err = r.Diff(ctx, state, terraform.NewResourceConfigRaw(config), meta)
	require.NoError(t, err)
	state, diags = r.Apply(ctx, state, diff, meta)
	require.Empty(t, diags)
	state, diags = r.Apply(ctx, state, &terraform.InstanceDiff{Destroy: true}, meta)
	require.Empty(t, diags)
	require.Nil(t, state)
	write = server.LastWrite()
	require.False(t, write.Enabled)
	require.Nil(t, write.AllowedRegions)
	require.Empty(t, write.Region)
}

func TestConnectorVpnRead(t *testing.T) {
	ctx := context.Background()
	server, meta := newConnectorVpnServer(t, &corev1.ConnectorVpn{
		ConnectorId:    "connector_1",
		Enabled:        true,
		AllowedRegions: corev1.ConnectorVpnAllowedRegions_CONNECTOR_VPN_ALLOWED_REGIONS_US_ONLY,
	})
	r := ResourceConnectorVpn()

	// terraform import passes only the ID.
	state, diags := r.RefreshWithoutUpgrade(ctx, &terraform.InstanceState{ID: "connector_1"}, meta)
	require.Empty(t, diags)
	require.Equal(t, "connector_1", state.Attributes["connector_id"])
	require.Equal(t, "true", state.Attributes["enabled"])
	require.Equal(t, "us_only", state.Attributes["allowed_regions"])
	config := terraform.NewResourceConfigRaw(map[string]any{"connector_id": "connector_1", "enabled": true, "allowed_regions": "us_only"})
	diff, err := r.Diff(ctx, state, config, meta)
	require.NoError(t, err)
	require.Nil(t, diff)

	server.SetVpn(&corev1.ConnectorVpn{
		ConnectorId:    "connector_1",
		AllowedRegions: corev1.ConnectorVpnAllowedRegions_CONNECTOR_VPN_ALLOWED_REGIONS_EU_ONLY,
	})
	state, diags = r.RefreshWithoutUpgrade(ctx, state, meta)
	require.Empty(t, diags)
	require.Equal(t, "false", state.Attributes["enabled"])
	require.Equal(t, "eu_only", state.Attributes["allowed_regions"])
	diff, err = r.Diff(ctx, state, config, meta)
	require.NoError(t, err)
	require.NotNil(t, diff)
	require.False(t, diff.RequiresNew())

	server.Delete()
	state, diags = r.RefreshWithoutUpgrade(ctx, state, meta)
	require.Empty(t, diags)
	require.Nil(t, state)
}
