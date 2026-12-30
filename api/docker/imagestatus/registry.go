package imagestatus

import (
	"errors"

	portainer "github.com/portainer/portainer/api"
	"github.com/portainer/portainer/api/dataservices"
	"github.com/portainer/portainer/api/docker/images"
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
