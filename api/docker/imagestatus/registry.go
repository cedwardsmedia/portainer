package imagestatus

import (
	"errors"
	"strings"

	portainer "github.com/portainer/portainer/api"
	"github.com/portainer/portainer/api/dataservices"
	"github.com/portainer/portainer/api/docker/images"
	"github.com/portainer/portainer/api/http/proxy/factory/docker"
	"github.com/portainer/portainer/api/http/security"
	"github.com/portainer/portainer/api/internal/registryutils"
)

var errNoCredentials = errors.New("no registry credentials for this image")

// AccessibleRegistries returns the registries whose credentials the user may use on the environment.
func AccessibleRegistries(tx dataservices.DataStoreTx, securityContext *security.RestrictedRequestContext, endpointID portainer.EndpointID) ([]portainer.Registry, error) {
	registries, err := tx.Registry().ReadAll()
	if err != nil {
		return nil, err
	}

	accessible := make([]portainer.Registry, 0, len(registries))
	for _, registry := range registries {
		if security.AuthorizedRegistryAccess(&registry, securityContext.User, securityContext.UserMemberships, endpointID) {
			accessible = append(accessible, registry)
		}
	}

	return accessible, nil
}

// matchRegistry returns the registry to authenticate with for the image, or nil for anonymous access.
// Only a registry on the image's own host can match, so that credentials are never sent to another host.
func matchRegistry(img images.Image, registries []portainer.Registry) *portainer.Registry {
	var (
		match     *portainer.Registry
		matchRank int
	)

	for i := range registries {
		registry := &registries[i]
		if !registry.Authentication || !docker.ImageMatchesRegistryURL(img.Name(), registry.URL) {
			continue
		}

		// Prefer the most specific URL, then the registry whose user owns the image namespace
		rank := 1 + 2*len(strings.Trim(registry.URL, "/"))
		if registry.Username != "" && strings.HasPrefix(img.Path, registry.Username+"/") {
			rank++
		}

		if rank > matchRank {
			match, matchRank = registry, rank
		}
	}

	return match
}

// registryAuth provides the credentials of one registry that was already matched to the image.
type registryAuth struct {
	dataStore dataservices.DataStoreTx
	registry  *portainer.Registry
}

func (a registryAuth) RegistryAuth(images.Image) (string, string, error) {
	if a.registry == nil {
		return "", "", errNoCredentials
	}

	registry := *a.registry
	if err := registryutils.PrepareRegistryCredentials(a.dataStore, &registry); err != nil {
		return "", "", err
	}

	return registry.Username, registry.Password, nil
}
