package registryutils

import (
	"testing"

	portainer "github.com/portainer/portainer/api"

	"github.com/stretchr/testify/require"
)

func TestImageMatchesRegistryURL(t *testing.T) {
	t.Parallel()

	f := func(image, registryURL string, expected bool) {
		t.Helper()

		require.Equal(t, expected, ImageMatchesRegistryURL(image, registryURL), "image %q, registry %q", image, registryURL)
	}

	// Docker Hub short name normalizes to docker.io
	f("nginx", "docker.io", true)
	f("user/nginx:latest", "docker.io", true)
	f("index.docker.io/user/nginx", "docker.io", true)

	// Docker Hub registry saved with another of its hosts
	f("nginx", "https://index.docker.io/v1/", true)
	f("user/nginx", "registry-1.docker.io", true)
	f("ghcr.io/user/nginx", "registry-1.docker.io", false)

	// Custom registry with port and feed path
	f("registry.example.com:5000/feed/app:1.0", "registry.example.com:5000/feed", true)
	f("REGISTRY.example.com/app", "registry.example.com", true)
	f("registry.example.com:5000/feed/team/app", "registry.example.com:5000/feed", true)

	// Registry URL stored with a scheme or a trailing slash
	f("registry.example.com/app", "https://registry.example.com", true)
	f("registry.example.com/app", "http://registry.example.com", true)
	f("registry.example.com/app", "registry.example.com/", true)
	f("registry.example.com/feed/app", "https://registry.example.com/feed/", true)

	// Image outside the registry path
	f("registry.example.com:5000/other/app", "registry.example.com:5000/feed", false)
	f("registry.example.com:5000/feedx/app", "registry.example.com:5000/feed", false)
	f("registry.example.com/app", "https://registry.example.com/feed", false)

	// Image on a different host than the registry
	f("attacker.example/x", "registry.example.com", false)
	f("attacker.example/registry.example.com/x", "registry.example.com", false)
	f("registry.example.com.attacker.example/x", "registry.example.com", false)
	f("registry.example.com:5001/x", "registry.example.com:5000", false)
	f("nginx", "registry.example.com", false)

	// Missing or invalid image
	f("", "registry.example.com", false)
	f("Invalid//Image", "registry.example.com", false)
}

func TestMatchRegistry(t *testing.T) {
	t.Parallel()

	registries := []portainer.Registry{
		{ID: 1, Type: portainer.DockerHubRegistry, URL: "docker.io", Username: "someone", Authentication: true},
		{ID: 2, Type: portainer.DockerHubRegistry, URL: "docker.io", Username: "Acme", Authentication: true},
		{ID: 3, URL: "registry.example.com", Authentication: true},
		{ID: 4, URL: "registry.example.com/team", Authentication: true},
		{ID: 5, URL: "open.example.com"},
		{ID: 6, Type: portainer.DockerHubRegistry, URL: "docker.io", Username: "public"},
	}

	for image, want := range map[string]portainer.RegistryID{
		"nginx":                              1,
		"acme/app:1":                         2,
		"docker.io/acme/app":                 2,
		"public/app":                         1,
		"registry.example.com/app":           3,
		"registry.example.com/team/app":      4,
		"registry.example.com/teammates/app": 3,
		"open.example.com/app":               0,
		"NOT VALID":                          0,

		// Credentials must never be sent to a host other than their registry's
		"ghcr.io/acme/app":                      0,
		"evil.example/app":                      0,
		"evil.example/registry.example.com/app": 0,
		"evil.example/docker.io/app":            0,
		"registry.example.com.evil.example/app": 0,
		"registry.example.com:5000/app":         0,
	} {
		var got portainer.RegistryID
		if registry := MatchRegistry(image, registries); registry != nil {
			got = registry.ID
		}
		require.Equal(t, want, got, image)
	}
}
