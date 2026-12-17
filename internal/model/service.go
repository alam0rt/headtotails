package model

// Service is a Tailscale Service (formerly "VIP service"). headscale does not
// implement Tailscale Services, so headtotails never returns one; the type
// exists so list responses have the shape the Tailscale API documents.
type Service struct {
	Name string `json:"name"`
}

// ServiceList is the response for listing Tailscale Services. The Tailscale
// API and client still use the "vipServices" key on both the /services and
// the legacy /vip-services paths.
type ServiceList struct {
	VIPServices []Service `json:"vipServices"`
}
