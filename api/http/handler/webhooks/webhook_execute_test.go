package webhooks

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	portainer "github.com/portainer/portainer/api"
	"github.com/portainer/portainer/api/datastore"
	dockerclient "github.com/portainer/portainer/api/docker/client"
	"github.com/portainer/portainer/api/internal/testhelpers"

	"github.com/docker/docker/api/types/swarm"
	"github.com/stretchr/testify/require"
)

// The credentials of the webhook's registry must only be used for images on that registry.
func TestWebhookExecute_RegistryCredentials(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name     string
		image    string
		query    string
		wantAuth bool
	}{
		{name: "image on the registry", image: "registry.example.com/app:1", wantAuth: true},
		{name: "image on the registry with a new tag", image: "registry.example.com/app:1", query: "?tag=2", wantAuth: true},
		{name: "image on another registry", image: "third-party.example/app:1"},
		{name: "image on another registry with a new tag", image: "third-party.example/app:1", query: "?tag=2"},
		{name: "image on Docker Hub", image: "nginx:1.29"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var auths []string
			daemon := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")

				switch {
				case strings.HasSuffix(r.URL.Path, "/_ping"):
					w.Header().Set("Api-Version", "1.41")
				case strings.HasSuffix(r.URL.Path, "/images/create"), strings.HasSuffix(r.URL.Path, "/services/svc/update"):
					auths = append(auths, r.Header.Get("X-Registry-Auth"))
					_, _ = w.Write([]byte("{}"))
				case strings.HasSuffix(r.URL.Path, "/services/svc"):
					_ = json.NewEncoder(w).Encode(swarm.Service{ID: "svc", Spec: swarm.ServiceSpec{
						TaskTemplate: swarm.TaskSpec{ContainerSpec: &swarm.ContainerSpec{Image: tc.image}},
					}})
				default:
					w.WriteHeader(http.StatusInternalServerError)
				}
			}))
			t.Cleanup(daemon.Close)

			_, store := datastore.MustNewTestStore(t, true, false)
			require.NoError(t, store.Endpoint().Create(&portainer.Endpoint{ID: 1, Type: portainer.DockerEnvironment, URL: "tcp://" + strings.TrimPrefix(daemon.URL, "http://")}))

			registry := &portainer.Registry{URL: "registry.example.com", Authentication: true, Username: "reguser", Password: "regpass"}
			require.NoError(t, store.Registry().Create(registry))
			require.NoError(t, store.Webhook().Create(&portainer.Webhook{Token: "token", ResourceID: "svc", EndpointID: 1, RegistryID: registry.ID, WebhookType: portainer.ServiceWebhook}))

			h := NewHandler(testhelpers.NewTestRequestBouncer())
			h.DataStore = store
			h.DockerClientFactory = dockerclient.NewClientFactory(nil, nil)

			rr := httptest.NewRecorder()
			h.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/webhooks/token"+tc.query, nil))
			require.Equal(t, http.StatusNoContent, rr.Code, rr.Body.String())

			calls := 1
			if tc.query != "" {
				calls = 2 // the image is pulled before the service is updated
			}
			require.Len(t, auths, calls)

			for _, auth := range auths {
				// Without a header, Docker would keep using the credentials stored with the service
				require.NotEmpty(t, auth)

				decoded, err := base64.URLEncoding.DecodeString(auth)
				require.NoError(t, err)

				if tc.wantAuth {
					require.Contains(t, string(decoded), "regpass")
				} else {
					require.JSONEq(t, "{}", string(decoded))
				}
			}
		})
	}
}
