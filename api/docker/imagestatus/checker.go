// Package imagestatus reports whether a newer version of a container's image is available in its registry.
package imagestatus

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	portainer "github.com/portainer/portainer/api"
	"github.com/portainer/portainer/api/dataservices"
	"github.com/portainer/portainer/api/docker/consts"
	"github.com/portainer/portainer/api/docker/images"
	"github.com/portainer/portainer/api/internal/registryutils"
	"github.com/portainer/portainer/pkg/libhttp/ssrf"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/filters"
	"github.com/docker/docker/api/types/image"
	dockerclient "github.com/docker/docker/client"
	"github.com/opencontainers/go-digest"
	"github.com/patrickmn/go-cache"
	"github.com/rs/zerolog/log"
	imagetypes "go.podman.io/image/v5/types"
	"golang.org/x/sync/errgroup"
	"golang.org/x/sync/singleflight"
)

const (
	digestTTL           = time.Hour
	digestErrorTTL      = 5 * time.Minute
	maxConcurrentChecks = 4

	composeServiceLabel = "com.docker.compose.service"
	composeOneOffLabel  = "com.docker.compose.oneoff"
)

// Result is the image status of a container or a stack
type Result struct {
	// Whether a newer image is available
	Status images.Status `json:"Status" enums:"updated,outdated,skipped,error" example:"outdated"`
	// Explanation of the status
	Message string `json:"Message" example:"A newer version of nginx:latest is available"`
}

// DockerClient is the part of the Docker API client needed to check image statuses.
type DockerClient interface {
	ContainerInspect(ctx context.Context, containerID string) (container.InspectResponse, error)
	ContainerList(ctx context.Context, options container.ListOptions) ([]container.Summary, error)
	ImageInspect(ctx context.Context, imageID string, opts ...dockerclient.ImageInspectOption) (image.InspectResponse, error)
}

type digestFetcher func(ctx context.Context, img images.Image, auth images.RegistryAuthProvider) (digest.Digest, error)

type digestResult struct {
	digest    digest.Digest
	err       error
	checkedAt time.Time
}

// digestCache keeps the digests found in registries, so that listing containers does not contact them every time.
type digestCache struct {
	entries *cache.Cache
	flight  singleflight.Group
}

func newDigestCache() *digestCache {
	return &digestCache{entries: cache.New(digestTTL, digestTTL)}
}

var sharedDigestCache = newDigestCache()

// Checker compares the images used by containers with the ones in their registries.
type Checker struct {
	dataStore  dataservices.DataStoreTx
	registries []portainer.Registry
	digests    *digestCache
	fetch      digestFetcher
}

// NewChecker creates a Checker which can authenticate with the given registries only.
func NewChecker(dataStore dataservices.DataStoreTx, registries []portainer.Registry) *Checker {
	return &Checker{
		dataStore:  dataStore,
		registries: registries,
		digests:    sharedDigestCache,
		fetch:      fetchRemoteDigest,
	}
}

func fetchRemoteDigest(ctx context.Context, img images.Image, auth images.RegistryAuthProvider) (digest.Digest, error) {
	if err := ssrf.CheckURL(ctx, "https://"+img.Domain); err != nil {
		return "", err
	}

	// An empty DockerAuthConfig prevents the use of credentials stored in the server's home directory
	sysCtx := &imagetypes.SystemContext{DockerAuthConfig: &imagetypes.DockerAuthConfig{}}

	return images.NewClientWithRegistry(auth, nil).WithSystemContext(sysCtx).RemoteDigest(ctx, img)
}

// Container returns the image status of an inspected container.
func (c *Checker) Container(ctx context.Context, cli DockerClient, ctr container.InspectResponse) Result {
	if ctr.ContainerJSONBase == nil || ctr.Config == nil {
		return skipped("The image of this container is unknown")
	}

	name := ctr.Config.Image
	if name == "" || strings.HasPrefix(name, "sha256:") {
		return skipped("This container was not created from a named image")
	}

	img, err := images.ParseImage(images.ParseImageOptions{Name: name})
	if err != nil {
		return skipped("The image name cannot be checked")
	}

	if img.Digest != "" {
		return skipped("This image is pinned to a digest")
	}

	inspect, err := cli.ImageInspect(ctx, ctr.Image)
	if cerrdefs.IsNotFound(err) {
		return skipped("The image of this container is no longer on the host")
	} else if err != nil {
		log.Debug().Err(err).Str("image", name).Msg("unable to inspect the image to check its status")

		return Result{Status: images.Error, Message: "Unable to inspect " + name}
	}

	// Without a digest for this name, the image did not come from its registry and there is nothing to compare.
	// The opposite is not certain: with the containerd image store, Docker also records digests for local tags.
	// The host to contact is therefore chosen by whoever named the image, and fetch applies the SSRF policy to it.
	local := localDigests(img, inspect.RepoDigests)
	if img.Domain == "localhost" || len(local) == 0 {
		return skipped("This image did not come from a registry")
	}

	// A pull makes older registry results stale: they may predate the version that was just pulled
	remote, err := c.remoteDigest(ctx, img, inspect.Metadata.LastTagTime)
	if err != nil {
		log.Debug().Err(err).Str("image", name).Msg("unable to get the image digest from its registry")

		return Result{Status: images.Error, Message: "Unable to check " + name + " in its registry. It may be a local image, or need registry credentials"}
	}

	if slices.Contains(local, remote) {
		return Result{Status: images.Updated, Message: name + " is up to date"}
	}

	return Result{Status: images.Outdated, Message: "A newer version of " + name + " is available"}
}

// ComposeStack returns the combined image status of the containers of a Compose project.
func (c *Checker) ComposeStack(ctx context.Context, cli DockerClient, projectName string) (Result, error) {
	containers, err := cli.ContainerList(ctx, container.ListOptions{
		All:     true,
		Filters: filters.NewArgs(filters.Arg("label", consts.ComposeStackNameLabel+"="+projectName)),
	})
	if err != nil {
		return Result{}, fmt.Errorf("unable to list the containers of the stack: %w", err)
	}

	containers = slices.DeleteFunc(containers, func(ctr container.Summary) bool {
		return strings.EqualFold(ctr.Labels[composeOneOffLabel], "true")
	})

	if len(containers) == 0 {
		return skipped("This stack has no containers"), nil
	}

	results := make([]Result, len(containers))

	var g errgroup.Group
	g.SetLimit(maxConcurrentChecks)

	for i, ctr := range containers {
		g.Go(func() error {
			inspect, err := cli.ContainerInspect(ctx, ctr.ID)
			if cerrdefs.IsNotFound(err) {
				results[i] = skipped("The container was removed")
			} else if err != nil {
				results[i] = Result{Status: images.Error}
			} else {
				results[i] = c.Container(ctx, cli, inspect)
			}

			return nil
		})
	}

	_ = g.Wait()

	return combine(containers, results), nil
}

func combine(containers []container.Summary, results []Result) Result {
	statuses := make([]images.Status, len(results))
	for i := range results {
		statuses[i] = results[i].Status
	}

	status := images.AggregateImageStatus(statuses)

	var services []string
	for i := range results {
		if results[i].Status == status {
			services = append(services, serviceName(containers[i]))
		}
	}

	slices.Sort(services)
	names := strings.Join(slices.Compact(services), ", ")

	switch status {
	case images.Outdated:
		return Result{Status: status, Message: "Newer images are available for: " + names}
	case images.Error:
		return Result{Status: status, Message: "Unable to check the images of: " + names}
	case images.Skipped:
		return Result{Status: status, Message: "None of the images of this stack can be checked"}
	}

	return Result{Status: status, Message: "Images are up to date"}
}

func serviceName(ctr container.Summary) string {
	if name := ctr.Labels[composeServiceLabel]; name != "" {
		return name
	}

	if len(ctr.Names) > 0 {
		return strings.TrimPrefix(ctr.Names[0], "/")
	}

	return ctr.ID
}

// remoteDigest returns the digest of an image in its registry, from the cache unless it was checked before notBefore.
func (c *Checker) remoteDigest(ctx context.Context, img images.Image, notBefore time.Time) (digest.Digest, error) {
	registry := registryutils.MatchRegistry(img.Name(), c.registries)

	// Results are kept apart by registry, so that users only see what the credentials they may use can see
	var registryID portainer.RegistryID
	if registry != nil {
		registryID = registry.ID
	}
	key := fmt.Sprintf("%d|%s", registryID, img.FullName())

	if cached, ok := c.digests.entries.Get(key); ok {
		if result, ok := cached.(digestResult); ok && !result.checkedAt.Before(notBefore) {
			return result.digest, result.err
		}
	}

	// The lookup is shared and cached, so it must outlive the request that started it. RemoteDigest has its own timeout.
	ctx = context.WithoutCancel(ctx)

	result, _, _ := c.digests.flight.Do(key, func() (any, error) {
		checkedAt := time.Now()
		remote, err := c.fetch(ctx, img, registryAuth{dataStore: c.dataStore, registry: registry})

		ttl := digestTTL
		if err != nil {
			ttl = digestErrorTTL
		}

		result := digestResult{digest: remote, err: err, checkedAt: checkedAt}
		c.digests.entries.Set(key, result, ttl)

		return result, nil
	})

	found, _ := result.(digestResult)

	return found.digest, found.err
}

func localDigests(img images.Image, repoDigests []string) []digest.Digest {
	var digests []digest.Digest

	for _, repoDigest := range repoDigests {
		name, _, _ := strings.Cut(repoDigest, "@")

		repo, err := images.ParseImage(images.ParseImageOptions{Name: name})
		if err != nil || repo.Name() != img.Name() {
			continue
		}

		if d := images.ParseRepoDigest(repoDigest); d != "" {
			digests = append(digests, d)
		}
	}

	return digests
}

func skipped(message string) Result {
	return Result{Status: images.Skipped, Message: message}
}
