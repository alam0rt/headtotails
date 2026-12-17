package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	tailscale "tailscale.com/client/tailscale/v2"

	"github.com/alam0rt/headtotails/internal/headscale"
	"github.com/alam0rt/headtotails/internal/model"
)

// headscale has no Tailscale Services, so listing returns an empty list on
// both the current and the legacy path.
func TestListServicesEmpty(t *testing.T) {
	router, tok := setupTestRouter(&headscale.MockHeadscaleClient{})

	for _, path := range []string{
		"/api/v2/tailnet/-/services",
		"/api/v2/tailnet/-/vip-services",
	} {
		t.Run(path, func(t *testing.T) {
			w := doRequest(router, http.MethodGet, path, tok)
			require.Equal(t, http.StatusOK, w.Code)

			var resp map[string]json.RawMessage
			require.NoError(t, json.NewDecoder(w.Body).Decode(&resp))
			assert.JSONEq(t, `[]`, string(resp["vipServices"]),
				"the list must be an empty array, not null")
		})
	}
}

// A named service never exists. Reads and deletes say so with 404, which the
// Kubernetes operator treats as "absent" during cleanup.
func TestNamedServiceNotFound(t *testing.T) {
	router, tok := setupTestRouter(&headscale.MockHeadscaleClient{})

	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/api/v2/tailnet/-/services/svc:web"},
		{http.MethodDelete, "/api/v2/tailnet/-/services/svc:web"},
		{http.MethodGet, "/api/v2/tailnet/-/services/svc:web/devices"},
		{http.MethodGet, "/api/v2/tailnet/-/services/svc:web/device/1/approved"},
		{http.MethodGet, "/api/v2/tailnet/-/vip-services/svc:web"},
		{http.MethodDelete, "/api/v2/tailnet/-/vip-services/svc:web"},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			w := doRequest(router, tc.method, tc.path, tok)
			require.Equal(t, http.StatusNotFound, w.Code)

			var errResp model.Error
			require.NoError(t, json.NewDecoder(w.Body).Decode(&errResp))
			assert.Contains(t, errResp.Message, `"svc:web"`)
			assert.Contains(t, errResp.Message, "headscale does not implement Tailscale Services")
		})
	}
}

// TestServicesWithTailscaleClient checks the calls the Kubernetes operator
// makes, through the official client: the Tailnet readiness check lists
// services, and ProxyGroup cleanup gets and deletes them.
func TestServicesWithTailscaleClient(t *testing.T) {
	router, tok := setupTestRouter(&headscale.MockHeadscaleClient{})
	srv := httptest.NewServer(router)
	defer srv.Close()

	client := newTestTailscaleClient(t, srv.URL, tok)
	ctx := context.Background()

	list, err := client.VIPServices().List(ctx)
	require.NoError(t, err)
	assert.Empty(t, list)

	_, err = client.VIPServices().Get(ctx, "svc:web")
	require.Error(t, err)
	assert.True(t, tailscale.IsNotFound(err), "get of a missing service must be a not-found error: %v", err)

	// The operator ignores a not-found error when deleting.
	err = client.VIPServices().Delete(ctx, "svc:web")
	require.Error(t, err)
	assert.True(t, tailscale.IsNotFound(err), "delete of a missing service must be a not-found error: %v", err)

	err = client.VIPServices().CreateOrUpdate(ctx, tailscale.VIPService{Name: "svc:web"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "501")
}
