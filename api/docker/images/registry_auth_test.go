package images_test

import (
	"encoding/base64"
	"testing"

	portainer "github.com/portainer/portainer/api"
	"github.com/portainer/portainer/api/datastore"
	"github.com/portainer/portainer/api/docker/images"

	"github.com/stretchr/testify/require"
)

func TestEncodedRegistryAuth_OnlyForTheRegistryHost(t *testing.T) {
	t.Parallel()

	_, store := datastore.MustNewTestStore(t, true, false)
	require.NoError(t, store.Registry().Create(&portainer.Registry{
		Type:           portainer.DockerHubRegistry,
		URL:            "docker.io",
		Authentication: true,
		Username:       "hubuser",
		Password:       "hubpass",
	}))

	auth := func(name string) (string, error) {
		img, err := images.ParseImage(images.ParseImageOptions{Name: name})
		require.NoError(t, err)

		return images.NewRegistryClient(store).EncodedRegistryAuth(img)
	}

	encoded, err := auth("hubuser/registry-auth-test:1")
	require.NoError(t, err)

	decoded, err := base64.StdEncoding.DecodeString(encoded)
	require.NoError(t, err)
	require.Contains(t, string(decoded), "hubpass")

	for _, name := range []string{"third-party.example/app:1", "third-party.example/docker.io/app:1", "ghcr.io/hubuser/app:1"} {
		encoded, err := auth(name)
		require.Error(t, err, name)
		require.Empty(t, encoded, name)
	}
}
