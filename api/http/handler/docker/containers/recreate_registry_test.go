package containers

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	portainer "github.com/portainer/portainer/api"
	"github.com/portainer/portainer/api/datastore"
	"github.com/portainer/portainer/api/docker"
	dockerclient "github.com/portainer/portainer/api/docker/client"
	"github.com/portainer/portainer/api/http/middlewares"
	"github.com/portainer/portainer/api/http/security"
	"github.com/portainer/portainer/api/internal/testhelpers"
	httperror "github.com/portainer/portainer/pkg/libhttp/error"

	"github.com/gorilla/mux"
	"github.com/stretchr/testify/require"
)

// The credentials used to pull the image must come from a registry that the user can access on the environment.
func TestRecreate_PullUsesAccessibleRegistriesOnly(t *testing.T) {
	t.Parallel()

	const (
		grantedID = portainer.UserID(2)
		otherID   = portainer.UserID(3)
		teamID    = portainer.TeamID(4)
	)

	// The daemon records the credentials, then refuses the pull so that nothing else happens
	var pulls []string
	daemon := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/_ping"):
			w.Header().Set("Api-Version", "1.41")
		case strings.HasSuffix(r.URL.Path, "/images/create"):
			auth, _ := base64.StdEncoding.DecodeString(r.Header.Get("X-Registry-Auth"))
			pulls = append(pulls, string(auth))
			w.WriteHeader(http.StatusInternalServerError)
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/json"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"Id":     recreateOldContainerID,
				"Config": map[string]any{"Image": "registry.example.com/app:1"},
			})
		default:
			t.Errorf("unexpected call after a failed pull: %s %s", r.Method, r.URL.Path)
		}
	}))
	t.Cleanup(daemon.Close)

	_, store := datastore.MustNewTestStore(t, true, false)
	require.NoError(t, store.Endpoint().Create(&portainer.Endpoint{ID: 1, Type: portainer.DockerEnvironment, URL: "tcp://" + strings.TrimPrefix(daemon.URL, "http://")}))
	require.NoError(t, store.ResourceControl().Create(&portainer.ResourceControl{ResourceID: recreateOldContainerID, Type: portainer.ContainerResourceControl, Public: true}))
	require.NoError(t, store.Registry().Create(&portainer.Registry{
		URL:            "registry.example.com",
		Authentication: true,
		Username:       "reguser",
		Password:       "regpass",
		RegistryAccesses: portainer.RegistryAccesses{
			1: {
				UserAccessPolicies: portainer.UserAccessPolicies{grantedID: {}},
				TeamAccessPolicies: portainer.TeamAccessPolicies{teamID: {}},
			},
			// Access on another environment does not count
			2: {UserAccessPolicies: portainer.UserAccessPolicies{otherID: {}}},
		},
	}))

	factory := dockerclient.NewClientFactory(nil, nil)
	handler := NewHandler("/containers", testhelpers.NewTestRequestBouncer(), store, factory, docker.NewContainerService(factory, store))

	// The order matters: what an allowed user pulled must not help the next one
	for _, tc := range []struct {
		name        string
		user        portainer.User
		memberships []portainer.TeamMembership
		wantAuth    bool
	}{
		{name: "administrator", user: portainer.User{ID: 1, Role: portainer.AdministratorRole}, wantAuth: true},
		{name: "user with access", user: portainer.User{ID: grantedID, Role: portainer.StandardUserRole}, wantAuth: true},
		{name: "user without access", user: portainer.User{ID: otherID, Role: portainer.StandardUserRole}},
		{name: "member of a team with access", user: portainer.User{ID: otherID, Role: portainer.StandardUserRole}, memberships: []portainer.TeamMembership{{UserID: otherID, TeamID: teamID}}, wantAuth: true},
	} {
		pulls = nil

		asUser := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			httperror.LoggerHandler(handler.recreate).ServeHTTP(w, r.WithContext(security.StoreRestrictedRequestContext(r, &security.RestrictedRequestContext{
				UserID:          tc.user.ID,
				User:            &tc.user,
				IsAdmin:         tc.user.Role == portainer.AdministratorRole,
				UserMemberships: tc.memberships,
			})))
		})

		router := mux.NewRouter()
		router.Handle("/{id}/containers/{containerId}/recreate", middlewares.WithEndpoint(store.Endpoint(), "id")(asUser))

		rr := serveRecreate(router, recreateOldContainerID, `{"PullImage": true}`)
		require.Equal(t, http.StatusInternalServerError, rr.Code, tc.name)
		require.Len(t, pulls, 1, tc.name)

		if tc.wantAuth {
			require.Contains(t, pulls[0], "regpass", tc.name)
		} else {
			require.Empty(t, pulls[0], tc.name)
		}
	}
}
