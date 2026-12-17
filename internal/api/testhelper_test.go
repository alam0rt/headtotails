package api

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	tailscale "tailscale.com/client/tailscale/v2"

	"github.com/alam0rt/headtotails/internal/headscale"
)

const (
	testClientID     = "test-client"
	testClientSecret = "test-secret"
	testHMACSecret   = "test-hmac-secret-32chars-padded!"
	testHeadscaleKey = "test-headscale-api-key"
	testTailnet      = "-"
)

func init() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(io.Discard, &slog.HandlerOptions{
		Level: slog.LevelError,
	})))
}

// setupTestRouter creates a chi router with the given HeadscaleClient mock,
// using a pre-seeded token store so tests can use testBearerToken directly.
func setupTestRouter(hs headscale.HeadscaleClient) (http.Handler, string) {
	store := newTokenStore()
	tok := "test-valid-token"
	store.store(tok, tokenEntry{expiry: time.Now().Add(time.Hour)})

	ro := &Router{
		hs:              hs,
		tailnetName:     testTailnet,
		headscaleAPIKey: testHeadscaleKey,
		tokenStore:      store,
		clientID:        testClientID,
		clientSecret:    testClientSecret,
		hmacSecret:      testHMACSecret,
	}
	return ro.Build(), tok
}

// doRequest performs an HTTP request against the handler and returns the recorder.
func doRequest(handler http.Handler, method, path, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	return w
}

// newTestTailscaleClient returns an official Tailscale API client pointed at a
// test server, so tests can check what the client (and so the Kubernetes
// operator) makes of headtotails' responses.
func newTestTailscaleClient(t *testing.T, baseURL, token string) *tailscale.Client {
	t.Helper()
	u, err := url.Parse(baseURL)
	require.NoError(t, err)
	return &tailscale.Client{BaseURL: u, APIKey: token, Tailnet: "-"}
}
