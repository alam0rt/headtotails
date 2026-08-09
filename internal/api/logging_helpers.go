package api

import (
	"net"
	"net/http"

	"github.com/go-chi/chi/v5"
)

func requestRoute(r *http.Request) string {
	routeCtx := chi.RouteContext(r.Context())
	if routeCtx == nil {
		return "unknown"
	}
	route := routeCtx.RoutePattern()
	if route == "" {
		return "unknown"
	}
	return route
}

// requestRemoteIP returns the address of the immediate peer. When headtotails
// runs behind a gateway this is the gateway, not the original client — see
// requestForwardedFor for the (untrusted) client-supplied chain.
func requestRemoteIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}

// requestForwardedFor returns the X-Forwarded-For chain verbatim, for logging
// only. Any client can set this header, so it must never be used for access
// control or rate limiting. chi's RealIP middleware, which used to overwrite
// RemoteAddr with this value, was deprecated for exactly that reason
// (GHSA-3fxj-6jh8-hvhx).
func requestForwardedFor(r *http.Request) string {
	return r.Header.Get("X-Forwarded-For")
}
