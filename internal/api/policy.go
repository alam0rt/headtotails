package api

import (
	"io"
	"net/http"
	"strings"

	"github.com/alam0rt/headtotails/internal/headscale"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type policyHandler struct {
	hs headscale.HeadscaleClient
}

// GetPolicy handles GET /tailnet/{tailnet}/acl
func (h *policyHandler) GetPolicy(w http.ResponseWriter, r *http.Request) {
	policy, err := h.hs.GetPolicy(r.Context())
	if err != nil {
		// headscale 0.28 returns NotFound when no policy has been set yet.
		// Return an empty default policy so callers get a usable response.
		if status.Code(err) == codes.NotFound || status.Code(err) == codes.Unknown {
			policy = "{}"
		} else {
			writeGRPCError(w, r, err)
			return
		}
	}

	// Respond according to Accept header.
	accept := r.Header.Get("Accept")
	if strings.Contains(accept, "application/hujson") {
		w.Header().Set("Content-Type", "application/hujson")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(policy))
		return
	}

	// Default to JSON-wrapping the policy string.
	writeJSON(w, http.StatusOK, map[string]string{"policy": policy})
}

// SetPolicy handles POST /tailnet/{tailnet}/acl
func (h *policyHandler) SetPolicy(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "failed to read request body")
		return
	}

	policyStr := string(body)

	// If the content type is JSON (not HuJSON), we still pass through directly.
	// headscale accepts HuJSON natively.
	if err := h.hs.SetPolicy(r.Context(), policyStr); err != nil {
		writeGRPCError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"policy": policyStr})
}

// ValidatePolicy handles POST /tailnet/{tailnet}/acl/validate.
//
// Tailscale accepts either a policy document (JSON/HuJSON object) or a list of
// ACL tests (JSON array) in the body, and validates the currently-saved policy
// when the body is empty. headscale's CheckPolicy RPC (added in 0.29) validates
// a policy document only, so ACL test runs are reported as unimplemented.
//
// On success the response is 200 with an empty body, matching the upstream API;
// validation failures are returned as 400 with a message, which the official
// tailscale client surfaces as an APIError.
func (h *policyHandler) ValidatePolicy(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "failed to read request body")
		return
	}

	policy := strings.TrimSpace(string(body))

	switch {
	case policy == "":
		// Empty body means "validate what is currently saved".
		current, err := h.hs.GetPolicy(r.Context())
		if err != nil {
			if status.Code(err) == codes.NotFound || status.Code(err) == codes.Unknown {
				current = "{}"
			} else {
				writeGRPCError(w, r, err)
				return
			}
		}
		policy = current
	case strings.HasPrefix(policy, "["):
		writeError(w, http.StatusNotImplemented,
			"headscale has no ACL test runner; only policy document validation is supported")
		return
	}

	if err := h.hs.CheckPolicy(r.Context(), policy); err != nil {
		if status.Code(err) == codes.Unimplemented {
			writeError(w, http.StatusNotImplemented,
				"policy validation requires headscale >= 0.29, which added the CheckPolicy RPC")
			return
		}
		// A failed check is a property of the submitted policy, not a transport
		// failure, so report it as a client error rather than mapping the gRPC code.
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	w.WriteHeader(http.StatusOK)
}
