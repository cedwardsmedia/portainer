package images

import (
	"testing"

	portainer "github.com/portainer/portainer/api"

	"github.com/stretchr/testify/require"
)

func TestFindBestMatchRegistryCachesResult(t *testing.T) {
	t.Parallel()

	repository := "caching-test/nginx:latest"
	registries := []portainer.Registry{createNewRegistry("docker.io", "", true)}

	r, err := findBestMatchRegistry(repository, registries)
	require.NoError(t, err)

	cached, err := cachedRegistry(repository)
	require.NoError(t, err)
	require.Equal(t, r.URL, cached.URL)
	require.Equal(t, r.Authentication, cached.Authentication)
}

func createNewRegistry(domain, username string, auth bool) portainer.Registry {
	registry := portainer.Registry{
		URL:            domain,
		Authentication: auth,
		Username:       username,
	}

	if domain == "docker.io" {
		registry.Type = portainer.DockerHubRegistry
	}

	return registry
}
