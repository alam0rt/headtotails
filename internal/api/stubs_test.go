package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/alam0rt/headtotails/internal/headscale"
	"github.com/alam0rt/headtotails/internal/model"
)

// Reasons shared by whole endpoint groups, so a route registered at the wrong
// path shows up as a mismatch here rather than silently falling through to the
// catch-all (or, worse, to a 405).
const (
	webhooksReason         = "webhooks are a Tailscale SaaS feature; headscale has no event bus"
	loggingReason          = "log streaming is a Tailscale SaaS feature; headscale logs to stdout"
	contactsReason         = "contacts are a Tailscale SaaS feature; headscale has no contact management"
	postureReason          = "posture integrations are a Tailscale SaaS feature; headscale has no posture API"
	postureDeviceReason    = "device posture is a Tailscale SaaS feature; headscale has no posture API"
	servicesReason         = "services are a Tailscale SaaS feature; headscale has no equivalent"
	oauthAppsReason        = "OAuth apps are a Tailscale SaaS feature; headtotails issues its own client credentials"
	settingsReason         = "tailnet settings (auto-updates, billing, HTTPS) are Tailscale SaaS features"
	tailnetLifecycleReason = "tailnet creation and deletion are Tailscale SaaS features; a headscale server is a single tailnet"
	deviceInvitesReason    = "device invites are a Tailscale SaaS feature; headscale has no invite concept"
	userInvitesReason      = "user invites are a Tailscale SaaS feature; headscale creates users directly"
	userSaaSReason         = "user approval/suspension/roles are Tailscale SaaS features; headscale manages users directly"
)

// TestStubEndpoints verifies that all stub (501) endpoints return the correct
// status code and a reason-specific error message.
func TestStubEndpoints(t *testing.T) {
	stubs := []struct {
		method string
		path   string
		reason string
	}{
		// DNS
		{http.MethodGet, "/api/v2/tailnet/-/dns/nameservers", "headscale manages DNS via its config file; no gRPC API for runtime DNS changes"},
		{http.MethodPost, "/api/v2/tailnet/-/dns/nameservers", "headscale manages DNS via its config file; no gRPC API for runtime DNS changes"},
		{http.MethodGet, "/api/v2/tailnet/-/dns/preferences", "headscale manages DNS via its config file; no gRPC API for runtime DNS changes"},
		{http.MethodPost, "/api/v2/tailnet/-/dns/preferences", "headscale manages DNS via its config file; no gRPC API for runtime DNS changes"},
		{http.MethodGet, "/api/v2/tailnet/-/dns/searchpaths", "headscale manages DNS via its config file; no gRPC API for runtime DNS changes"},
		{http.MethodPost, "/api/v2/tailnet/-/dns/searchpaths", "headscale manages DNS via its config file; no gRPC API for runtime DNS changes"},
		{http.MethodGet, "/api/v2/tailnet/-/dns/configuration", "headscale manages DNS via its config file; no gRPC API for runtime DNS changes"},
		{http.MethodPost, "/api/v2/tailnet/-/dns/configuration", "headscale manages DNS via its config file; no gRPC API for runtime DNS changes"},
		{http.MethodGet, "/api/v2/tailnet/-/dns/split-dns", "headscale manages DNS via its config file; no gRPC API for runtime DNS changes"},
		{http.MethodPatch, "/api/v2/tailnet/-/dns/split-dns", "headscale manages DNS via its config file; no gRPC API for runtime DNS changes"},
		{http.MethodPut, "/api/v2/tailnet/-/dns/split-dns", "headscale manages DNS via its config file; no gRPC API for runtime DNS changes"},
		// Webhooks — individual endpoints are addressed at the top level.
		{http.MethodGet, "/api/v2/tailnet/-/webhooks", webhooksReason},
		{http.MethodPost, "/api/v2/tailnet/-/webhooks", webhooksReason},
		{http.MethodGet, "/api/v2/webhooks/wh1", webhooksReason},
		{http.MethodPatch, "/api/v2/webhooks/wh1", webhooksReason},
		{http.MethodDelete, "/api/v2/webhooks/wh1", webhooksReason},
		{http.MethodPost, "/api/v2/webhooks/wh1/rotate", webhooksReason},
		{http.MethodPost, "/api/v2/webhooks/wh1/test", webhooksReason},
		// Logging
		{http.MethodGet, "/api/v2/tailnet/-/logging/configuration", loggingReason},
		{http.MethodGet, "/api/v2/tailnet/-/logging/network", loggingReason},
		{http.MethodGet, "/api/v2/tailnet/-/logging/network/stream", loggingReason},
		{http.MethodPut, "/api/v2/tailnet/-/logging/network/stream", loggingReason},
		{http.MethodDelete, "/api/v2/tailnet/-/logging/network/stream", loggingReason},
		{http.MethodGet, "/api/v2/tailnet/-/logging/network/stream/status", loggingReason},
		{http.MethodPost, "/api/v2/tailnet/-/aws-external-id", loggingReason},
		{http.MethodPost, "/api/v2/tailnet/-/aws-external-id/ext1/validate-aws-trust-policy", loggingReason},
		// Contacts
		{http.MethodGet, "/api/v2/tailnet/-/contacts", contactsReason},
		{http.MethodPatch, "/api/v2/tailnet/-/contacts/account", contactsReason},
		{http.MethodPost, "/api/v2/tailnet/-/contacts/account/resend-verification-email", contactsReason},
		// Posture — individual integrations are addressed at the top level.
		{http.MethodGet, "/api/v2/tailnet/-/posture/integrations", postureReason},
		{http.MethodPost, "/api/v2/tailnet/-/posture/integrations", postureReason},
		{http.MethodGet, "/api/v2/posture/integrations/int1", postureReason},
		{http.MethodPatch, "/api/v2/posture/integrations/int1", postureReason},
		{http.MethodDelete, "/api/v2/posture/integrations/int1", postureReason},
		// Services, plus the legacy vip-services paths the tailscale client still uses.
		{http.MethodGet, "/api/v2/tailnet/-/services", servicesReason},
		{http.MethodGet, "/api/v2/tailnet/-/services/svc1", servicesReason},
		{http.MethodPut, "/api/v2/tailnet/-/services/svc1", servicesReason},
		{http.MethodDelete, "/api/v2/tailnet/-/services/svc1", servicesReason},
		{http.MethodGet, "/api/v2/tailnet/-/services/svc1/devices", servicesReason},
		{http.MethodGet, "/api/v2/tailnet/-/services/svc1/device/1/approved", servicesReason},
		{http.MethodPost, "/api/v2/tailnet/-/services/svc1/device/1/approved", servicesReason},
		{http.MethodGet, "/api/v2/tailnet/-/vip-services", servicesReason},
		{http.MethodGet, "/api/v2/tailnet/-/vip-services/svc1", servicesReason},
		{http.MethodPut, "/api/v2/tailnet/-/vip-services/svc1", servicesReason},
		{http.MethodDelete, "/api/v2/tailnet/-/vip-services/svc1", servicesReason},
		// OAuth apps
		{http.MethodGet, "/api/v2/tailnet/-/oauth-apps", oauthAppsReason},
		{http.MethodPost, "/api/v2/tailnet/-/oauth-apps", oauthAppsReason},
		{http.MethodGet, "/api/v2/tailnet/-/oauth-apps/app1", oauthAppsReason},
		{http.MethodPut, "/api/v2/tailnet/-/oauth-apps/app1", oauthAppsReason},
		{http.MethodDelete, "/api/v2/tailnet/-/oauth-apps/app1", oauthAppsReason},
		// Tailnet settings
		{http.MethodGet, "/api/v2/tailnet/-/settings", settingsReason},
		{http.MethodPatch, "/api/v2/tailnet/-/settings", settingsReason},
		// Tailnet lifecycle
		{http.MethodDelete, "/api/v2/tailnet/-", tailnetLifecycleReason},
		{http.MethodGet, "/api/v2/organizations/org1/tailnets", tailnetLifecycleReason},
		{http.MethodPost, "/api/v2/organizations/org1/tailnets", tailnetLifecycleReason},
		// Device stubs
		{http.MethodPost, "/api/v2/device/1/ip", "headscale assigns IPs at registration; no runtime IP assignment API"},
		{http.MethodPost, "/api/v2/device/1/key", "device key expiry management is a Tailscale SaaS feature"},
		{http.MethodGet, "/api/v2/device/1/attributes", postureDeviceReason},
		{http.MethodPost, "/api/v2/device/1/attributes/custom:foo", postureDeviceReason},
		{http.MethodDelete, "/api/v2/device/1/attributes/custom:foo", postureDeviceReason},
		{http.MethodPatch, "/api/v2/tailnet/-/device-attributes", postureDeviceReason},
		// Device invites — individual invites are addressed at the top level.
		{http.MethodGet, "/api/v2/device/1/device-invites", deviceInvitesReason},
		{http.MethodPost, "/api/v2/device/1/device-invites", deviceInvitesReason},
		{http.MethodPost, "/api/v2/device-invites/-/accept", deviceInvitesReason},
		{http.MethodGet, "/api/v2/device-invites/inv1", deviceInvitesReason},
		{http.MethodDelete, "/api/v2/device-invites/inv1", deviceInvitesReason},
		{http.MethodPost, "/api/v2/device-invites/inv1/resend", deviceInvitesReason},
		// User invites — individual invites are addressed at the top level.
		{http.MethodGet, "/api/v2/tailnet/-/user-invites", userInvitesReason},
		{http.MethodPost, "/api/v2/tailnet/-/user-invites", userInvitesReason},
		{http.MethodGet, "/api/v2/user-invites/inv1", userInvitesReason},
		{http.MethodDelete, "/api/v2/user-invites/inv1", userInvitesReason},
		{http.MethodPost, "/api/v2/user-invites/inv1/resend", userInvitesReason},
		// User SaaS operations
		{http.MethodPost, "/api/v2/users/1/approve", userSaaSReason},
		{http.MethodPost, "/api/v2/users/1/suspend", userSaaSReason},
		{http.MethodPost, "/api/v2/users/1/restore", userSaaSReason},
		{http.MethodPost, "/api/v2/users/1/role", userSaaSReason},
		// Keys
		{http.MethodPut, "/api/v2/tailnet/-/keys/k1", "OAuth client and federated identity keys are Tailscale SaaS features"},
		// ACL preview (validate is implemented against headscale CheckPolicy)
		{http.MethodPost, "/api/v2/tailnet/-/acl/preview", "headscale has no policy preview gRPC endpoint; use /acl/validate to check a policy"},
	}

	m := &headscale.MockHeadscaleClient{}
	router, tok := setupTestRouter(m)

	for _, s := range stubs {
		t.Run(s.method+" "+s.path, func(t *testing.T) {
			req := httptest.NewRequest(s.method, s.path, nil)
			req.Header.Set("Authorization", "Bearer "+tok)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)

			assert.Equal(t, http.StatusNotImplemented, w.Code,
				"expected 501 for %s %s", s.method, s.path)
			var errResp model.Error
			require.NoError(t, json.NewDecoder(w.Body).Decode(&errResp))
			assert.Equal(t, s.reason, errResp.Message)
		})
	}
}

// TestCatchAllReturns501 verifies that unknown /api/v2 paths return 501
// instead of 404, so clients get a clear "not supported" signal.
func TestCatchAllReturns501(t *testing.T) {
	m := &headscale.MockHeadscaleClient{}
	router, tok := setupTestRouter(m)

	req := httptest.NewRequest(http.MethodGet, "/api/v2/tailnet/-/some-future-endpoint", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusNotImplemented, w.Code)
	var errResp model.Error
	require.NoError(t, json.NewDecoder(w.Body).Decode(&errResp))
	assert.Contains(t, errResp.Message, "not supported by headtotails")
}

func TestHealthz(t *testing.T) {
	m := &headscale.MockHeadscaleClient{}
	router, _ := setupTestRouter(m)

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	var resp map[string]string
	require.NoError(t, json.NewDecoder(w.Body).Decode(&resp))
	assert.Equal(t, "ok", resp["status"])
}
