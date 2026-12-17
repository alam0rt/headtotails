package api

import (
	"fmt"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/alam0rt/headtotails/internal/model"
)

// servicesUnsupported is the reason given when a caller tries to create or
// change a Tailscale Service.
const servicesUnsupported = "services are a Tailscale SaaS feature; headscale has no equivalent"

// servicesHandler serves the Tailscale Services (VIP services) API.
//
// headscale does not implement Tailscale Services: it cannot allocate a
// service VIP, advertise it to peers, or grant a node the service-host
// capability. So headtotails never creates one. What it can answer truthfully
// is the read side: the tailnet has no services, and any named service does
// not exist. Writes return 501.
//
// This split matters for the Kubernetes operator. Its Tailnet resource only
// becomes Ready once it can list services, and its ProxyGroup cleanup paths
// treat a 404 as "already gone" but any other error as a failure. A blanket
// 501 kept every Tailnet resource at InvalidOAuth. Creating a ProxyGroup
// Ingress or Service still fails, with the 501 reason in the operator's
// events, because that genuinely needs Tailscale Services.
type servicesHandler struct{}

// List handles GET /tailnet/{tailnet}/services and /vip-services.
func (servicesHandler) List(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, model.ServiceList{VIPServices: []model.Service{}})
}

// NotFound handles reads of, and deletes of, a named service.
func (servicesHandler) NotFound(w http.ResponseWriter, r *http.Request) {
	writeError(w, http.StatusNotFound, fmt.Sprintf(
		"service %q not found: headscale does not implement Tailscale Services",
		chi.URLParam(r, "serviceName"),
	))
}
