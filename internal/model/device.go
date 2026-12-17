package model

// Device represents a Tailscale device (maps to a headscale Node).
type Device struct {
	// ID is the legacy device identifier. NodeID is the preferred one. Both
	// carry the headscale node ID: headscale uses the decimal node ID as the
	// node's StableNodeID, which is what tailscaled reports as its device ID
	// and what the Kubernetes operator later passes to GET/DELETE /device/{id}.
	ID                        string   `json:"id"`
	NodeID                    string   `json:"nodeId"`
	Addresses                 []string `json:"addresses"`
	Name                      string   `json:"name"`
	Hostname                  string   `json:"hostname"`
	ClientVersion             string   `json:"clientVersion"`
	UpdateAvailable           bool     `json:"updateAvailable"`
	FullyQualifiedDomainName  string   `json:"fqdn,omitempty"` // FQDN TODO should be named "name"?
	OS                        string   `json:"os"`
	Created                   string   `json:"created"`
	LastSeen                  string   `json:"lastSeen"`
	ConnectedToControl        bool     `json:"connectedToControl"`
	KeyExpiryDisabled         bool     `json:"keyExpiryDisabled"`
	Expires                   string   `json:"expires"`
	Authorized                bool     `json:"authorized"`
	IsEphemeral               bool     `json:"isEphemeral"`
	IsExternal                bool     `json:"isExternal"`
	MachineKey                string   `json:"machineKey"`
	NodeKey                   string   `json:"nodeKey"`
	User                      string   `json:"user"`
	Tags                      []string `json:"tags"`
	BlocksIncomingConnections bool     `json:"blocksIncomingConnections"`

	// Only included when listing with ?fields=all, as in the Tailscale API.
	AdvertisedRoutes []string `json:"advertisedRoutes,omitempty"`
	EnabledRoutes    []string `json:"enabledRoutes,omitempty"`
}

// DeviceList is the response for listing devices.
type DeviceList struct {
	Devices []Device `json:"devices"`
}

// DeviceRoutes represents the routes for a device.
type DeviceRoutes struct {
	AdvertisedRoutes []string `json:"advertisedRoutes"`
	EnabledRoutes    []string `json:"enabledRoutes"`
}

// DeviceRoutesRequest is the request body for setting routes.
type DeviceRoutesRequest struct {
	Routes []string `json:"routes"`
}

// DeviceTagsRequest is the request body for setting device tags.
type DeviceTagsRequest struct {
	Tags []string `json:"tags"`
}

// DeviceNameRequest is the request body for renaming a device.
type DeviceNameRequest struct {
	Name string `json:"name"`
}

// DeviceAuthorizeRequest is the request body for authorizing a device.
type DeviceAuthorizeRequest struct {
	Authorized bool `json:"authorized"`
}
