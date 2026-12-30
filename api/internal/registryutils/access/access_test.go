package access

import (
	"testing"

	portainer "github.com/portainer/portainer/api"
	"github.com/portainer/portainer/api/dataservices"
	"github.com/portainer/portainer/api/datastore"
	"github.com/portainer/portainer/api/http/security"

	"github.com/stretchr/testify/require"
)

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
