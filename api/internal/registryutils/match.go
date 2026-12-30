package registryutils

import (
	"slices"
	"strings"

	portainer "github.com/portainer/portainer/api"

	"github.com/distribution/reference"
)

const dockerHubDomain = "docker.io"

// dockerHubHosts are the hosts of Docker Hub. Image names always use docker.io, but a registry can be saved with any of them.
var dockerHubHosts = []string{dockerHubDomain, "index.docker.io", "registry-1.docker.io"}

// ImageMatchesRegistryURL reports whether the image is on the host, and under the path, of the registry.
func ImageMatchesRegistryURL(image, registryURL string) bool {
	named, err := reference.ParseNormalizedNamed(image)
	if err != nil {
		return false
	}

	registryHost, registryPath := splitRegistryURL(registryURL)
	if !strings.EqualFold(reference.Domain(named), registryHost) {
		return false
	}

	imagePath := reference.Path(named)

	return registryPath == "" || imagePath == registryPath || strings.HasPrefix(imagePath, registryPath+"/")
}

// MatchRegistry returns the registry whose credentials can be used for the image, or nil for anonymous access.
// Docker sends the credentials to the host in the image name, so only a registry on that same host can match.
func MatchRegistry(image string, registries []portainer.Registry) *portainer.Registry {
	named, err := reference.ParseNormalizedNamed(image)
	if err != nil {
		return nil
	}

	var (
		match     *portainer.Registry
		matchRank int
	)

	for i := range registries {
		registry := &registries[i]
		if !registry.Authentication || !ImageMatchesRegistryURL(image, registry.URL) {
			continue
		}

		// Prefer the most specific path, then the registry whose user owns the image namespace
		_, registryPath := splitRegistryURL(registry.URL)
		rank := 1 + 2*len(registryPath)
		if registry.Username != "" && strings.HasPrefix(reference.Path(named), strings.ToLower(registry.Username)+"/") {
			rank++
		}

		if rank > matchRank {
			match, matchRank = registry, rank
		}
	}

	return match
}

func splitRegistryURL(registryURL string) (host, path string) {
	registryURL = strings.TrimPrefix(registryURL, "https://")
	registryURL = strings.TrimPrefix(registryURL, "http://")
	host, path, _ = strings.Cut(strings.Trim(registryURL, "/"), "/")

	// The path of a Docker Hub URL is an API version, such as index.docker.io/v1/
	if slices.Contains(dockerHubHosts, strings.ToLower(host)) {
		return dockerHubDomain, ""
	}

	return host, path
}
