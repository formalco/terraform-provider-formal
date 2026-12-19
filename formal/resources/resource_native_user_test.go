package resource

import (
	"context"
	"maps"
	"testing"

	"connectrpc.com/connect"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/stretchr/testify/require"

	"github.com/formalco/terraform-provider-formal/formal/clients"
	corev1 "github.com/formalco/go-sdk/v3/core/v1"
	"github.com/formalco/go-sdk/v3/core/v1/corev1connect"
)

type nativeUserTestServer struct {
	corev1connect.UnimplementedResourceServiceHandler
	created []*corev1.CreateNativeUserRequest
	updates []*corev1.UpdateNativeUserRequest
}

func (s *nativeUserTestServer) CreateNativeUser(_ context.Context, req *connect.Request[corev1.CreateNativeUserRequest]) (*connect.Response[corev1.CreateNativeUserResponse], error) {
	s.created = append(s.created, req.Msg)
	return connect.NewResponse(&corev1.CreateNativeUserResponse{NativeUser: &corev1.NativeUser{
		Id:         "nativeuser_1",
		ResourceId: req.Msg.ResourceId,
		Username:   req.Msg.Username,
	}}), nil
}

func (s *nativeUserTestServer) GetNativeUser(_ context.Context, req *connect.Request[corev1.GetNativeUserRequest]) (*connect.Response[corev1.GetNativeUserResponse], error) {
	return connect.NewResponse(&corev1.GetNativeUserResponse{NativeUser: &corev1.NativeUser{
		Id:         req.Msg.Id,
		ResourceId: "resource_1",
		Username:   "postgres",
	}}), nil
}

func (s *nativeUserTestServer) UpdateNativeUser(_ context.Context, req *connect.Request[corev1.UpdateNativeUserRequest]) (*connect.Response[corev1.UpdateNativeUserResponse], error) {
	s.updates = append(s.updates, req.Msg)
	return connect.NewResponse(&corev1.UpdateNativeUserResponse{Id: req.Msg.Id}), nil
}

// applyNativeUser plans next against prior (nil to create), with secretWO as
// the write-only secret Terraform keeps out of next (null when unset). An empty
// plan is a no-op.
func applyNativeUser(t *testing.T, meta *clients.Clients, prior *terraform.InstanceState, next map[string]any, secretWO cty.Value) (*terraform.InstanceState, diag.Diagnostics) {
	t.Helper()
	r := ResourceNativeUser()
	diff, err := r.Diff(t.Context(), prior, terraform.NewResourceConfigRaw(next), meta)
	require.NoError(t, err)
	if diff == nil {
		return prior, nil
	}
	diff.RawConfig = rawConfig(r, next, map[string]cty.Value{"native_user_secret_wo": secretWO})
	return r.Apply(t.Context(), prior, diff, meta)
}

func newNativeUserTestClients(t *testing.T, server *nativeUserTestServer) *clients.Clients {
	t.Helper()
	_, handler := corev1connect.NewResourceServiceHandler(server)
	return newTestClients(t, handler)
}

func TestNativeUserSchema(t *testing.T) {
	t.Parallel()
	r := ResourceNativeUser()
	require.NoError(t, r.InternalValidate(r.Schema, true))
	diags := r.Validate(terraform.NewResourceConfigRaw(map[string]any{
		"resource_id":                   "resource_1",
		"native_user_id":                "postgres",
		"native_user_secret_wo_version": 1,
	}))
	require.False(t, diags.HasError(), "unexpected diagnostics: %v", diags)
}

func TestNativeUserWriteOnlySecret(t *testing.T) {
	t.Parallel()

	server := &nativeUserTestServer{}
	meta := newNativeUserTestClients(t, server)
	config := map[string]any{"resource_id": "resource_1", "native_user_id": "postgres", "native_user_secret_wo_version": 1}
	unset := cty.NullVal(cty.String)

	for _, version := range []int{0, 1} {
		withVersion := maps.Clone(config)
		withVersion["native_user_secret_wo_version"] = version
		_, diags := applyNativeUser(t, meta, nil, withVersion, unset)
		require.True(t, diags.HasError(), "a new native user with version %d needs a secret", version)
		require.Empty(t, server.created)
	}

	state, diags := applyNativeUser(t, meta, nil, config, cty.StringVal("s3cret"))
	require.False(t, diags.HasError(), "unexpected diagnostics: %v", diags)
	require.Len(t, server.created, 1)
	require.Equal(t, "s3cret", server.created[0].Secret)
	require.NotContains(t, state.Attributes, "native_user_secret_wo")

	state, diags = applyNativeUser(t, meta, state, config, unset)
	require.False(t, diags.HasError(), "unexpected diagnostics: %v", diags)
	require.Empty(t, server.updates, "an unchanged native_user_secret_wo_version needs no native_user_secret_wo")

	bumped := maps.Clone(config)
	bumped["native_user_secret_wo_version"] = 2
	state, diags = applyNativeUser(t, meta, state, bumped, cty.StringVal("rotated"))
	require.False(t, diags.HasError(), "unexpected diagnostics: %v", diags)
	require.Len(t, server.updates, 1)
	require.Equal(t, "rotated", server.updates[0].GetSecret())

	bumped["native_user_secret_wo_version"] = 3
	_, diags = applyNativeUser(t, meta, state, bumped, unset)
	require.True(t, diags.HasError(), "a new native_user_secret_wo_version needs native_user_secret_wo")
	require.Len(t, server.updates, 1)
}

func TestNativeUserMovesBetweenSecretAndWriteOnlySecret(t *testing.T) {
	t.Parallel()

	server := &nativeUserTestServer{}
	meta := newNativeUserTestClients(t, server)
	writeOnly := map[string]any{"resource_id": "resource_1", "native_user_id": "postgres", "native_user_secret_wo_version": 1}
	plain := map[string]any{"resource_id": "resource_1", "native_user_id": "postgres", "native_user_secret": "plain"}

	state, diags := applyNativeUser(t, meta, nil, writeOnly, cty.StringVal("s3cret"))
	require.False(t, diags.HasError(), "unexpected diagnostics: %v", diags)

	state, diags = applyNativeUser(t, meta, state, plain, cty.NullVal(cty.String))
	require.False(t, diags.HasError(), "unexpected diagnostics: %v", diags)
	require.Len(t, server.updates, 1)
	require.Equal(t, "plain", server.updates[0].GetSecret(), "moving to native_user_secret sends it")

	writeOnly["native_user_secret_wo_version"] = 0
	_, diags = applyNativeUser(t, meta, state, writeOnly, cty.StringVal("rotated"))
	require.False(t, diags.HasError(), "unexpected diagnostics: %v", diags)
	require.Len(t, server.updates, 2)
	require.Equal(t, "rotated", server.updates[1].GetSecret(), "moving to native_user_secret_wo sends it, even when version 0 reads as unchanged")
}
