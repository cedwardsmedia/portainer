package endpoints

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	portainer "github.com/portainer/portainer/api"
	"github.com/portainer/portainer/api/datastore"
	"github.com/portainer/portainer/api/internal/testhelpers"

	"github.com/stretchr/testify/require"
)

func TestEndpointSettingsUpdate_ImageNotification(t *testing.T) {
	t.Parallel()

	_, store := datastore.MustNewTestStore(t, true, false)
	require.NoError(t, store.Endpoint().Create(&portainer.Endpoint{ID: 1, Type: portainer.DockerEnvironment}))

	h := NewHandler(testhelpers.NewTestRequestBouncer())
	h.DataStore = store

	// The steps run in order: each one starts from the setting the previous one left
	steps := []struct {
		name    string
		payload string
		want    bool
	}{
		{"off by default", `{}`, false},
		{"turned on", `{"enableImageNotification":true}`, true},
		{"kept when left out", `{"enableGPUManagement":true}`, true},
		{"turned off", `{"enableImageNotification":false}`, false},
	}

	for _, step := range steps {
		req := httptest.NewRequest(http.MethodPut, "/endpoints/1/settings", strings.NewReader(step.payload))
		req.Header.Set("Content-Type", "application/json")

		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		require.Equal(t, http.StatusOK, rr.Code, step.name)

		endpoint, err := store.Endpoint().Endpoint(1)
		require.NoError(t, err, step.name)
		require.Equal(t, step.want, endpoint.EnableImageNotification, step.name)
	}
}
