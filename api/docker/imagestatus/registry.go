package imagestatus

import (
	"errors"

	portainer "github.com/portainer/portainer/api"
	"github.com/portainer/portainer/api/dataservices"
	"github.com/portainer/portainer/api/docker/images"
	"github.com/portainer/portainer/api/internal/registryutils"
)

var errNoCredentials = errors.New("no registry credentials for this image")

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
