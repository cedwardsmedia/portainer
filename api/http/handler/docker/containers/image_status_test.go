package containers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path"
	"strings"
	"testing"

	portainer "github.com/portainer/portainer/api"
	"github.com/portainer/portainer/api/datastore"
	"github.com/portainer/portainer/api/docker"
	dockerclient "github.com/portainer/portainer/api/docker/client"
	"github.com/portainer/portainer/api/docker/images"
	"github.com/portainer/portainer/api/docker/imagestatus"
	"github.com/portainer/portainer/api/http/middlewares"
	"github.com/portainer/portainer/api/http/security"
	"github.com/portainer/portainer/api/internal/authorization"
	"github.com/portainer/portainer/api/internal/testhelpers"
	httperror "github.com/portainer/portainer/pkg/libhttp/error"

	"github.com/gorilla/mux"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeImageStatusDaemon serves one container, created from an image that was built locally.
func fakeImageStatusDaemon(t *testing.T) string {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body any

		switch {
		case strings.HasSuffix(r.URL.Path, "/_ping"):
			w.Header().Set("Api-Version", "1.41")
		case strings.HasSuffix(r.URL.Path, "/containers/target/json"):
			body = map[string]any{"Id": "target", "Image": "sha256:local", "Config": map[string]any{"Image": "my-app:latest"}}
		case strings.Contains(r.URL.Path, "/images/"):
			body = map[string]any{"Id": "sha256:local", "RepoTags": []string{"my-app:latest"}}
		default:
			w.WriteHeader(http.StatusNotFound)
			body = map[string]string{"message": "No such object: " + path.Base(r.URL.Path)}
		}

		if body != nil {
			assert.NoError(t, json.NewEncoder(w).Encode(body))
		}
	}))
	t.Cleanup(srv.Close)

	return "tcp://" + strings.TrimPrefix(srv.URL, "http://")
}

func TestContainerImageStatus(t *testing.T) {
	t.Parallel()

	const ownerID, otherUserID = portainer.UserID(2), portainer.UserID(3)

	for _, tc := range []struct {
		name      string
		enabled   bool
		userID    portainer.UserID
		container string
		want      int
	}{
		{name: "owner", enabled: true, userID: ownerID, container: "target", want: http.StatusOK},
		{name: "no access to the container", enabled: true, userID: otherUserID, container: "target", want: http.StatusForbidden},
		{name: "unknown container", enabled: true, userID: ownerID, container: "missing", want: http.StatusNotFound},
		{name: "disabled for the environment", userID: ownerID, container: "target", want: http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, store := datastore.MustNewTestStore(t, true, false)
			require.NoError(t, store.Endpoint().Create(&portainer.Endpoint{ID: 1, Type: portainer.DockerEnvironment, URL: fakeImageStatusDaemon(t), EnableImageNotification: tc.enabled}))
			require.NoError(t, store.ResourceControl().Create(authorization.NewPrivateResourceControl("target", portainer.ContainerResourceControl, ownerID)))

			factory := dockerclient.NewClientFactory(nil, nil)
			handler := NewHandler("/containers", testhelpers.NewTestRequestBouncer(), store, factory, docker.NewContainerService(factory, store))

			serve := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				httperror.LoggerHandler(handler.containerImageStatus).ServeHTTP(w, r.WithContext(security.StoreRestrictedRequestContext(r, &security.RestrictedRequestContext{
					UserID: tc.userID,
					User:   &portainer.User{ID: tc.userID, Role: portainer.StandardUserRole},
				})))
			})

			router := mux.NewRouter()
			router.Handle("/{id}/containers/{containerId}/image_status", middlewares.WithEndpoint(store.Endpoint(), "id")(serve))

			rr := httptest.NewRecorder()
			router.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/1/containers/"+tc.container+"/image_status", nil))
			require.Equal(t, tc.want, rr.Code, rr.Body.String())

			if tc.want == http.StatusOK {
				var result imagestatus.Result
				require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &result))
				require.Equal(t, images.Skipped, result.Status)
			}
		})
	}
}
