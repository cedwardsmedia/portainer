package stacks

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	portainer "github.com/portainer/portainer/api"
	"github.com/portainer/portainer/api/datastore"
	dockerclient "github.com/portainer/portainer/api/docker/client"
	"github.com/portainer/portainer/api/docker/images"
	"github.com/portainer/portainer/api/docker/imagestatus"
	"github.com/portainer/portainer/api/internal/authorization"
	"github.com/portainer/portainer/api/internal/testhelpers"
	"github.com/portainer/portainer/api/stacks/stackutils"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStackImagesStatus(t *testing.T) {
	t.Parallel()

	const ownerID, otherUserID = portainer.UserID(1002), portainer.UserID(1003)

	// The daemon has no containers for the stack
	daemon := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/containers/json") {
			assert.Contains(t, r.URL.Query().Get("filters"), "com.docker.compose.project=app")
			_, err := w.Write([]byte("[]"))
			assert.NoError(t, err)

			return
		}
		w.Header().Set("Api-Version", "1.41")
	}))
	t.Cleanup(daemon.Close)

	for _, tc := range []struct {
		name             string
		disabled         bool
		stacksRestricted bool
		stackType        portainer.StackType
		userID           portainer.UserID
		target           string
		want             int
	}{
		{name: "owner", userID: ownerID, want: http.StatusOK},
		{name: "no access to the stack", userID: otherUserID, want: http.StatusForbidden},
		{name: "stack management hidden from users", stacksRestricted: true, userID: ownerID, want: http.StatusForbidden},
		{name: "disabled for the environment", disabled: true, userID: ownerID, want: http.StatusBadRequest},
		{name: "swarm stack", stackType: portainer.DockerSwarmStack, userID: ownerID, want: http.StatusBadRequest},
		{name: "unknown stack", target: "/stacks/9/images_status", userID: ownerID, want: http.StatusNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, store := datastore.MustNewTestStore(t, true, false)

			endpoint := &portainer.Endpoint{ID: 1, Type: portainer.DockerEnvironment, URL: "tcp://" + strings.TrimPrefix(daemon.URL, "http://"), EnableImageNotification: !tc.disabled}
			endpoint.SecuritySettings.AllowStackManagementForRegularUsers = !tc.stacksRestricted
			require.NoError(t, store.Endpoint().Create(endpoint))

			for _, id := range []portainer.UserID{ownerID, otherUserID} {
				require.NoError(t, store.User().Update(id, &portainer.User{ID: id, Role: portainer.StandardUserRole}))
			}

			stackType := portainer.DockerComposeStack
			if tc.stackType != 0 {
				stackType = tc.stackType
			}
			require.NoError(t, store.Stack().Create(&portainer.Stack{ID: 1, Name: "app", EndpointID: 1, Type: stackType}))
			require.NoError(t, store.ResourceControl().Create(authorization.NewPrivateResourceControl(stackutils.ResourceControlID(1, "app"), portainer.StackResourceControl, ownerID)))

			handler := NewHandler(testhelpers.NewTestRequestBouncer(), nil)
			handler.DataStore = store
			handler.DockerClientFactory = dockerclient.NewClientFactory(nil, nil)

			target := "/stacks/1/images_status"
			if tc.target != "" {
				target = tc.target
			}

			rr := serveAsUser(handler, tc.userID, target)
			require.Equal(t, tc.want, rr.Code, rr.Body.String())

			if tc.want == http.StatusOK {
				var result imagestatus.Result
				require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &result))
				require.Equal(t, images.Skipped, result.Status)
			}
		})
	}
}
