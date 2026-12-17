package api

import (
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"

	"github.com/go-chi/chi/v5"
	v1 "github.com/juanfont/headscale/gen/go/headscale/v1"

	"github.com/alam0rt/headtotails/internal/headscale"
	"github.com/alam0rt/headtotails/internal/model"
	"github.com/alam0rt/headtotails/internal/translate"
)

type devicesHandler struct {
	hs          headscale.HeadscaleClient
	tailnetName string
}

// deviceFilterAttrs maps the device attributes that can be used as list
// filters (GET /tailnet/{t}/devices?<attr>=<value>) to their values. As in the
// Tailscale API, a filter matches when any of the device's values equals any
// of the requested values, and filters on attributes not listed here are
// ignored. Callers that need an exact match must still check the attribute;
// the Kubernetes operator does.
var deviceFilterAttrs = map[string]func(model.Device) []string{
	"id":         func(d model.Device) []string { return []string{d.ID} },
	"nodeId":     func(d model.Device) []string { return []string{d.NodeID} },
	"name":       func(d model.Device) []string { return []string{d.Name} },
	"hostname":   func(d model.Device) []string { return []string{d.Hostname} },
	"machineKey": func(d model.Device) []string { return []string{d.MachineKey} },
	"nodeKey":    func(d model.Device) []string { return []string{d.NodeKey} },
	"user":       func(d model.Device) []string { return []string{d.User} },
	"os":         func(d model.Device) []string { return []string{d.OS} },
	"tags":       func(d model.Device) []string { return d.Tags },
	"addresses":  func(d model.Device) []string { return d.Addresses },
}

// ListDevices handles GET /tailnet/{tailnet}/devices
func (h *devicesHandler) ListDevices(w http.ResponseWriter, r *http.Request) {
	nodes, err := h.hs.ListNodes(r.Context(), "")
	if err != nil {
		writeGRPCError(w, r, err)
		return
	}

	query := r.URL.Query()
	allFields := query.Get("fields") == "all"

	devices := make([]model.Device, 0, len(nodes))
	for _, n := range nodes {
		d := nodeToDevice(n, allFields)
		if !deviceMatchesFilters(d, query) {
			continue
		}
		devices = append(devices, d)
	}

	writeJSON(w, http.StatusOK, model.DeviceList{Devices: devices})
}

func deviceMatchesFilters(d model.Device, query url.Values) bool {
	for attr, wanted := range query {
		values, ok := deviceFilterAttrs[attr]
		if !ok || len(wanted) == 0 {
			continue
		}
		if !anyEqual(values(d), wanted) {
			return false
		}
	}
	return true
}

func anyEqual(have, wanted []string) bool {
	for _, h := range have {
		if slices.Contains(wanted, h) {
			return true
		}
	}
	return false
}

// GetDevice handles GET /device/{deviceId}
func (h *devicesHandler) GetDevice(w http.ResponseWriter, r *http.Request) {
	id, err := parseDeviceID(r)
	if err != nil {
		writeError(w, http.StatusNotFound, deviceNotFound)
		return
	}

	node, err := h.hs.GetNode(r.Context(), id)
	if err != nil {
		writeGRPCError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, nodeToDevice(node, r.URL.Query().Get("fields") == "all"))
}

// nodeToDevice translates a node, adding its routes when the caller asked for
// all fields (?fields=all), as the Tailscale API does.
func nodeToDevice(n *v1.Node, allFields bool) model.Device {
	d := translate.NodeToDevice(n)
	if allFields {
		routes := translate.NodeToDeviceRoutes(n)
		d.AdvertisedRoutes = routes.AdvertisedRoutes
		d.EnabledRoutes = routes.EnabledRoutes
	}
	return d
}

// DeleteDevice handles DELETE /device/{deviceId}
func (h *devicesHandler) DeleteDevice(w http.ResponseWriter, r *http.Request) {
	id, err := parseDeviceID(r)
	if err != nil {
		writeError(w, http.StatusNotFound, deviceNotFound)
		return
	}

	if err := h.hs.DeleteNode(r.Context(), id); err != nil {
		writeGRPCError(w, r, err)
		return
	}

	w.WriteHeader(http.StatusOK)
}

// AuthorizeDevice handles POST /device/{deviceId}/authorized
func (h *devicesHandler) AuthorizeDevice(w http.ResponseWriter, r *http.Request) {
	id, err := parseDeviceID(r)
	if err != nil {
		writeError(w, http.StatusNotFound, deviceNotFound)
		return
	}

	var req model.DeviceAuthorizeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// headscale uses RegisterNode for authorization; we use the node key.
	node, err := h.hs.GetNode(r.Context(), id)
	if err != nil {
		writeGRPCError(w, r, err)
		return
	}

	if req.Authorized {
		user := ""
		if u := node.GetUser(); u != nil {
			user = u.GetName()
		}
		_, err = h.hs.AuthApprove(r.Context(), user, node.GetNodeKey())
		if err != nil {
			writeGRPCError(w, r, err)
			return
		}
	}

	w.WriteHeader(http.StatusOK)
}

// ExpireDevice handles POST /device/{deviceId}/expire
func (h *devicesHandler) ExpireDevice(w http.ResponseWriter, r *http.Request) {
	id, err := parseDeviceID(r)
	if err != nil {
		writeError(w, http.StatusNotFound, deviceNotFound)
		return
	}

	if err := h.hs.ExpireNode(r.Context(), id); err != nil {
		writeGRPCError(w, r, err)
		return
	}

	w.WriteHeader(http.StatusOK)
}

// RenameDevice handles POST /device/{deviceId}/name
func (h *devicesHandler) RenameDevice(w http.ResponseWriter, r *http.Request) {
	id, err := parseDeviceID(r)
	if err != nil {
		writeError(w, http.StatusNotFound, deviceNotFound)
		return
	}

	var req model.DeviceNameRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	node, err := h.hs.RenameNode(r.Context(), id, req.Name)
	if err != nil {
		writeGRPCError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, translate.NodeToDevice(node))
}

// SetDeviceTags handles POST /device/{deviceId}/tags
func (h *devicesHandler) SetDeviceTags(w http.ResponseWriter, r *http.Request) {
	id, err := parseDeviceID(r)
	if err != nil {
		writeError(w, http.StatusNotFound, deviceNotFound)
		return
	}

	var req model.DeviceTagsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	node, err := h.hs.SetTags(r.Context(), id, req.Tags)
	if err != nil {
		writeGRPCError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, translate.NodeToDevice(node))
}

// GetDeviceRoutes handles GET /device/{deviceId}/routes
func (h *devicesHandler) GetDeviceRoutes(w http.ResponseWriter, r *http.Request) {
	id, err := parseDeviceID(r)
	if err != nil {
		writeError(w, http.StatusNotFound, deviceNotFound)
		return
	}

	node, err := h.hs.GetNode(r.Context(), id)
	if err != nil {
		writeGRPCError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, translate.NodeToDeviceRoutes(node))
}

// SetDeviceRoutes handles POST /device/{deviceId}/routes
func (h *devicesHandler) SetDeviceRoutes(w http.ResponseWriter, r *http.Request) {
	id, err := parseDeviceID(r)
	if err != nil {
		writeError(w, http.StatusNotFound, deviceNotFound)
		return
	}

	var req model.DeviceRoutesRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	node, err := h.hs.SetApprovedRoutes(r.Context(), id, req.Routes)
	if err != nil {
		writeGRPCError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, translate.NodeToDeviceRoutes(node))
}

// deviceNotFound is returned for a device ID that is not a headscale node ID.
// headscale IDs are numeric, so such a device cannot exist. The Tailscale API
// answers 404 for an unknown device too, and the Kubernetes operator treats a
// 404 on cleanup as "already deleted".
const deviceNotFound = "device not found"

func parseDeviceID(r *http.Request) (uint64, error) {
	raw := chi.URLParam(r, "deviceId")
	return strconv.ParseUint(raw, 10, 64)
}
