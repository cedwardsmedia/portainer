package imagestatus

import (
	"testing"

	portainer "github.com/portainer/portainer/api"
	"github.com/portainer/portainer/api/docker/images"

	"github.com/stretchr/testify/require"
)

func TestRegistryAuth(t *testing.T) {
	t.Parallel()

	_, _, err := registryAuth{}.RegistryAuth(images.Image{})
	require.ErrorIs(t, err, errNoCredentials)

	username, password, err := registryAuth{registry: &portainer.Registry{Authentication: true, Username: "u", Password: "p"}}.RegistryAuth(images.Image{})
	require.NoError(t, err)
	require.Equal(t, "u", username)
	require.Equal(t, "p", password)
}
