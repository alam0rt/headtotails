package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	v1 "github.com/juanfont/headscale/gen/go/headscale/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	tailscale "tailscale.com/client/tailscale/v2"

	"github.com/alam0rt/headtotails/internal/headscale"
	"github.com/alam0rt/headtotails/internal/model"
)

const (
	mkeyA = "mkey:aaaa000000000000000000000000000000000000000000000000000000000000"
	mkeyB = "mkey:bbbb000000000000000000000000000000000000000000000000000000000000"
)

func filterTestNodes() []*v1.Node {
	return []*v1.Node{
		{
			Id: 1, Name: "web", MachineKey: mkeyA, NodeKey: "nodekey:01",
			User: &v1.User{Name: "alice"}, Tags: []string{"tag:k8s"},
			IpAddresses:     []string{"100.64.0.1"},
			AvailableRoutes: []string{"10.0.0.0/8"}, ApprovedRoutes: []string{"10.0.0.0/8"},
		},
		{
			Id: 2, Name: "db", MachineKey: mkeyB, NodeKey: "nodekey:02",
			User: &v1.User{Name: "bob"}, Tags: []string{"tag:db", "tag:k8s"},
			IpAddresses: []string{"100.64.0.2"},
		},
	}
}

func TestListDevicesFilters(t *testing.T) {
	tests := []struct {
		name    string
		query   string
		wantIDs []string
	}{
		{"no filter", "", []string{"1", "2"}},
		{"machineKey", "?machineKey=" + mkeyB, []string{"2"}},
		{"machineKey no match", "?machineKey=mkey:cccc", []string{}},
		{"nodeKey", "?nodeKey=nodekey:01", []string{"1"}},
		{"nodeId", "?nodeId=2", []string{"2"}},
		{"name", "?name=web", []string{"1"}},
		{"user", "?user=bob", []string{"2"}},
		{"tags any of", "?tags=tag:db&tags=tag:none", []string{"2"}},
		{"tags shared", "?tags=tag:k8s", []string{"1", "2"}},
		{"several values", "?id=1&id=2", []string{"1", "2"}},
		{"filters combine", "?tags=tag:k8s&user=alice", []string{"1"}},
		{"unknown filter ignored", "?favouriteColour=blue", []string{"1", "2"}},
		{"fields is not a filter", "?fields=all", []string{"1", "2"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := &headscale.MockHeadscaleClient{}
			m.On("ListNodes", mock.Anything, "").Return(filterTestNodes(), nil)
			router, tok := setupTestRouter(m)

			w := doRequest(router, http.MethodGet, "/api/v2/tailnet/-/devices"+tt.query, tok)
			require.Equal(t, http.StatusOK, w.Code)

			var resp model.DeviceList
			require.NoError(t, json.NewDecoder(w.Body).Decode(&resp))
			gotIDs := make([]string, 0, len(resp.Devices))
			for _, d := range resp.Devices {
				gotIDs = append(gotIDs, d.ID)
			}
			assert.Equal(t, tt.wantIDs, gotIDs)
		})
	}
}

func TestListDevicesAllFields(t *testing.T) {
	m := &headscale.MockHeadscaleClient{}
	m.On("ListNodes", mock.Anything, "").Return(filterTestNodes(), nil)
	router, tok := setupTestRouter(m)

	w := doRequest(router, http.MethodGet, "/api/v2/tailnet/-/devices", tok)
	require.Equal(t, http.StatusOK, w.Code)
	assert.NotContains(t, w.Body.String(), "advertisedRoutes",
		"routes are only included with fields=all")

	w = doRequest(router, http.MethodGet, "/api/v2/tailnet/-/devices?fields=all", tok)
	require.Equal(t, http.StatusOK, w.Code)
	var resp model.DeviceList
	require.NoError(t, json.NewDecoder(w.Body).Decode(&resp))
	require.Len(t, resp.Devices, 2)
	assert.Equal(t, []string{"10.0.0.0/8"}, resp.Devices[0].AdvertisedRoutes)
	assert.Equal(t, []string{"10.0.0.0/8"}, resp.Devices[0].EnabledRoutes)
}

func TestGetDeviceAllFields(t *testing.T) {
	m := &headscale.MockHeadscaleClient{}
	m.On("GetNode", mock.Anything, uint64(1)).Return(filterTestNodes()[0], nil)
	router, tok := setupTestRouter(m)

	w := doRequest(router, http.MethodGet, "/api/v2/device/1?fields=all", tok)
	require.Equal(t, http.StatusOK, w.Code)
	var d model.Device
	require.NoError(t, json.NewDecoder(w.Body).Decode(&d))
	assert.Equal(t, []string{"10.0.0.0/8"}, d.AdvertisedRoutes)
}

// TestOperatorOrphanedDeviceCleanup follows the Kubernetes operator's
// EnsureUnreportedDeviceDeleted: a proxy registered but died before writing
// its device ID to its state Secret, so the operator finds the device by
// machine key and deletes it by NodeID. Without machineKey and nodeId in the
// response, the device would be leaked.
func TestOperatorOrphanedDeviceCleanup(t *testing.T) {
	m := &headscale.MockHeadscaleClient{}
	m.On("ListNodes", mock.Anything, "").Return(filterTestNodes(), nil)
	m.On("DeleteNode", mock.Anything, uint64(2)).Return(nil)
	router, tok := setupTestRouter(m)
	srv := httptest.NewServer(router)
	defer srv.Close()

	client := newTestTailscaleClient(t, srv.URL, tok)
	ctx := context.Background()

	devices, err := client.Devices().List(ctx, tailscale.WithFilter("machineKey", []string{mkeyB}))
	require.NoError(t, err)
	require.Len(t, devices, 1)
	dev := devices[0]
	assert.Equal(t, mkeyB, dev.MachineKey)
	assert.Equal(t, "2", dev.NodeID)

	require.NoError(t, client.Devices().Delete(ctx, dev.NodeID))
	m.AssertExpectations(t)
}

// A device ID that isn't a headscale node ID can't exist: answer 404, which
// the operator treats as already deleted, not 400.
func TestDeleteDeviceNonNumericIDIsNotFound(t *testing.T) {
	router, tok := setupTestRouter(&headscale.MockHeadscaleClient{})
	srv := httptest.NewServer(router)
	defer srv.Close()

	client := newTestTailscaleClient(t, srv.URL, tok)
	err := client.Devices().Delete(context.Background(), "nAbCdEf1CNTRL")
	require.Error(t, err)
	assert.True(t, tailscale.IsNotFound(err), "got %v", err)
}
