package images

import (
	portainer "github.com/portainer/portainer/api"
	"github.com/portainer/portainer/api/dataservices"
	"github.com/portainer/portainer/api/internal/registryutils"

	"github.com/pkg/errors"
)

var errNoRegistryMatched = errors.New("no registries matched")

type RegistryClient struct {
	dataStore dataservices.DataStore
}

func NewRegistryClient(dataStore dataservices.DataStore) *RegistryClient {
	return &RegistryClient{dataStore: dataStore}
}

// EncodedRegistryAuth returns the credentials for the image from any saved registry.
// Use EncodedRegistryAuthFrom when the image is pulled on behalf of a user.
func (c *RegistryClient) EncodedRegistryAuth(image Image) (string, error) {
	var registries []portainer.Registry
	if err := c.dataStore.ViewTx(func(tx dataservices.DataStoreTx) error {
		var err error
		registries, err = tx.Registry().ReadAll()

		return err
	}); err != nil {
		return "", err
	}

	return c.EncodedRegistryAuthFrom(image, registries)
}

// EncodedRegistryAuthFrom returns the credentials for the image from one of the given registries.
func (c *RegistryClient) EncodedRegistryAuthFrom(image Image, registries []portainer.Registry) (string, error) {
	registry := registryutils.MatchRegistry(image.Name(), registries)
	if registry == nil {
		return "", errNoRegistryMatched
	}

	if err := registryutils.EnsureRegTokenValid(c.dataStore, registry); err != nil {
		return "", err
	}

	return registryutils.GetRegistryAuthHeader(registry)
}
