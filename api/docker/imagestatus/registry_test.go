package imagestatus

import (
	"testing"

	portainer "github.com/portainer/portainer/api"
	"github.com/portainer/portainer/api/dataservices"
	"github.com/portainer/portainer/api/datastore"
	"github.com/portainer/portainer/api/docker/images"
	"github.com/portainer/portainer/api/http/security"

	"github.com/stretchr/testify/require"
)

func TestMatchRegistry(t *testing.T) {
	t.Parallel()

	registries := []portainer.Registry{
		{ID: 1, Type: portainer.DockerHubRegistry, URL: "docker.io", Username: "someone", Authentication: true},
		{ID: 2, Type: portainer.DockerHubRegistry, URL: "docker.io", Username: "acme", Authentication: true},
		{ID: 3, URL: "registry.example.com", Authentication: true},
		{ID: 4, URL: "registry.example.com/team", Authentication: true},
		{ID: 5, URL: "open.example.com"},
	}

	for name, want := range map[string]portainer.RegistryID{
		"nginx":                              1,
		"acme/app:1":                         2,
		"registry.example.com/app":           3,
		"registry.example.com/team/app":      4,
		"registry.example.com/teammates/app": 3,
		"open.example.com/app":               0,

		// Credentials must never be sent to a host other than their registry's
		"ghcr.io/acme/app":                      0,
		"evil.example/registry.example.com/app": 0,
		"evil.example/docker.io/app":            0,
		"registry.example.com.evil.example/app": 0,
		"registry.example.com:5000/app":         0,
	} {
		img, err := images.ParseImage(images.ParseImageOptions{Name: name})
		require.NoError(t, err, name)

		var got portainer.RegistryID
		if registry := matchRegistry(img, registries); registry != nil {
			got = registry.ID
		}
		require.Equal(t, want, got, name)
	}
}

func TestRegistryAuth(t *testing.T) {
	t.Parallel()

	_, _, err := registryAuth{}.RegistryAuth(images.Image{})
	require.ErrorIs(t, err, errNoCredentials)

	username, password, err := registryAuth{registry: &portainer.Registry{Authentication: true, Username: "u", Password: "p"}}.RegistryAuth(images.Image{})
	require.NoError(t, err)
	require.Equal(t, "u", username)
	require.Equal(t, "p", password)
}

func TestAccessibleRegistries(t *testing.T) {
	t.Parallel()

	const userID = portainer.UserID(2)

	_, store := datastore.MustNewTestStore(t, true, false)

	require.NoError(t, store.Registry().Create(&portainer.Registry{Name: "granted", RegistryAccesses: portainer.RegistryAccesses{
		1: {UserAccessPolicies: portainer.UserAccessPolicies{userID: {}}},
	}}))
	require.NoError(t, store.Registry().Create(&portainer.Registry{Name: "other environment", RegistryAccesses: portainer.RegistryAccesses{
		2: {UserAccessPolicies: portainer.UserAccessPolicies{userID: {}}},
	}}))

	names := func(role portainer.UserRole) []string {
		t.Helper()

		var names []string
		require.NoError(t, store.ViewTx(func(tx dataservices.DataStoreTx) error {
			registries, err := AccessibleRegistries(tx, &security.RestrictedRequestContext{UserID: userID, User: &portainer.User{ID: userID, Role: role}}, 1)
			for _, registry := range registries {
				names = append(names, registry.Name)
			}

			return err
		}))

		return names
	}

	require.Equal(t, []string{"granted"}, names(portainer.StandardUserRole))
	require.ElementsMatch(t, []string{"granted", "other environment"}, names(portainer.AdministratorRole))
}
