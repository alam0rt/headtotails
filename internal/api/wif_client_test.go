package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	v1 "github.com/juanfont/headscale/gen/go/headscale/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	tailscale "tailscale.com/client/tailscale/v2"

	"github.com/alam0rt/headtotails/internal/headscale"
)

const operatorSubject = "system:serviceaccount:tailscale:operator"

// The Tailscale client's IdentityFederation sends only client_id and jwt.
func TestTokenExchangeHandler_NoGrantType(t *testing.T) {
	validator := &mockJWTValidator{claims: &JWTClaims{Subject: operatorSubject}}
	handler := TokenExchangeHandler(validator, testHMACSecret, "wif-client-id", newTokenStore())

	body := url.Values{
		"client_id": {"wif-client-id"},
		"jwt":       {"some-jwt"},
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v2/oauth/token-exchange",
		strings.NewReader(body.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()

	handler(w, req)

	assert.Equal(t, http.StatusOK, w.Code, "body: %s", w.Body.String())
}

func TestOIDCValidator_MissingExp(t *testing.T) {
	key := newTestJWTKey(t)
	srv := startFakeOIDCServer(t, key.jwkJSON(t))
	validator := NewOIDCValidator(srv.URL, "", "test-client", srv.Client())

	jwt := key.signJWT(t, map[string]any{
		"iss": srv.URL,
		"sub": operatorSubject,
		"iat": time.Now().Unix(),
	})

	_, err := validator.Validate(context.Background(), jwt)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no exp claim")
}

func TestOIDCValidator_Subjects(t *testing.T) {
	key := newTestJWTKey(t)
	srv := startFakeOIDCServer(t, key.jwkJSON(t))

	tests := []struct {
		name     string
		allowed  []string
		subject  string
		wantPass bool
	}{
		{"no allowlist allows any", nil, "system:serviceaccount:default:default", true},
		{"exact match", []string{operatorSubject}, operatorSubject, true},
		{"exact mismatch", []string{operatorSubject}, "system:serviceaccount:default:default", false},
		{"glob match", []string{"system:serviceaccount:tailscale:*"}, operatorSubject, true},
		{"glob mismatch", []string{"system:serviceaccount:tailscale:*"}, "system:serviceaccount:default:operator", false},
		{"one of several", []string{"a", " " + operatorSubject + " "}, operatorSubject, true},
		{"empty subject", []string{"*"}, "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			validator := NewOIDCValidator(srv.URL, "", "test-client", srv.Client()).WithSubjects(tt.allowed)
			jwt := key.signJWT(t, map[string]any{
				"iss": srv.URL,
				"sub": tt.subject,
				"exp": time.Now().Add(time.Hour).Unix(),
			})

			_, err := validator.Validate(context.Background(), jwt)
			if tt.wantPass {
				assert.NoError(t, err)
			} else {
				require.Error(t, err)
				assert.Contains(t, err.Error(), "is not allowed")
			}
		})
	}
}

// TestWIFWithTailscaleClient authenticates the official Tailscale client with
// workload identity federation, as the Kubernetes operator does when its
// Tailnet or operator config names only a client ID, then lists devices.
func TestWIFWithTailscaleClient(t *testing.T) {
	key := newTestJWTKey(t)
	oidc := startFakeOIDCServer(t, key.jwkJSON(t))

	m := &headscale.MockHeadscaleClient{}
	m.On("ListNodes", mock.Anything, "").Return([]*v1.Node{{Id: 1, Name: "node1"}}, nil)

	newClient := func(t *testing.T, subject string) *tailscale.Client {
		ro := NewRouter(m, testTailnet, testHeadscaleKey, testClientID, testClientSecret, testHMACSecret,
			WIFConfig{
				Enabled:   true,
				IssuerURL: oidc.URL,
				Audience:  "headtotails",
				ClientID:  "wif-client-id",
				Subjects:  []string{operatorSubject},
			})
		srv := httptest.NewServer(ro.Build())
		t.Cleanup(srv.Close)

		jwt := key.signJWT(t, map[string]any{
			"iss": oidc.URL,
			"sub": subject,
			"aud": []string{"headtotails"},
			"exp": time.Now().Add(10 * time.Minute).Unix(),
			"iat": time.Now().Unix(),
		})
		u, err := url.Parse(srv.URL)
		require.NoError(t, err)
		return &tailscale.Client{
			BaseURL: u,
			Tailnet: "-",
			Auth: &tailscale.IdentityFederation{
				ClientID:    "wif-client-id",
				IDTokenFunc: func() (string, error) { return jwt, nil },
			},
		}
	}

	t.Run("allowed subject", func(t *testing.T) {
		devices, err := newClient(t, operatorSubject).Devices().List(context.Background())
		require.NoError(t, err)
		assert.Len(t, devices, 1)
	})

	t.Run("other service account", func(t *testing.T) {
		_, err := newClient(t, "system:serviceaccount:default:default").Devices().List(context.Background())
		require.Error(t, err)
	})
}
