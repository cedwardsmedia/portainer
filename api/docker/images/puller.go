package images

import (
	"context"
	"io"

	portainer "github.com/portainer/portainer/api"
	"github.com/portainer/portainer/api/logs"

	"github.com/docker/docker/api/types/image"
	"github.com/docker/docker/client"
	"github.com/rs/zerolog/log"
)

type Puller struct {
	client         *client.Client
	registryClient *RegistryClient
	registries     []portainer.Registry
}

// NewPuller creates a Puller which can authenticate with the given registries only.
func NewPuller(client *client.Client, registryClient *RegistryClient, registries []portainer.Registry) *Puller {
	return &Puller{
		client:         client,
		registryClient: registryClient,
		registries:     registries,
	}
}

func (puller *Puller) Pull(ctx context.Context, img Image) error {
	log.Debug().Str("image", img.FullName()).Msg("starting to pull the image")

	registryAuth, err := puller.registryClient.EncodedRegistryAuthFrom(img, puller.registries)
	if err != nil {
		log.Debug().
			Str("image", img.FullName()).
			Err(err).
			Msg("failed to get an encoded registry auth via image, try to pull image without registry auth")
	}

	out, err := puller.client.ImagePull(ctx, img.FullName(), image.PullOptions{
		RegistryAuth: registryAuth,
	})
	if err != nil {
		return err
	}
	defer logs.CloseAndLogErr(out)

	_, err = io.ReadAll(out)

	return err
}
