package imagestatus

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	portainer "github.com/portainer/portainer/api"
	"github.com/portainer/portainer/api/docker/consts"
	"github.com/portainer/portainer/api/docker/images"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/image"
	dockerclient "github.com/docker/docker/client"
	"github.com/opencontainers/go-digest"
	"github.com/stretchr/testify/require"
)

const imageID = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

var (
	oldDigest = digest.FromString("old")
	newDigest = digest.FromString("new")
)

type fakeClient struct {
	repoDigests []string
	taggedAt    time.Time
	imageErr    error
	containers  []container.Summary
	images      map[string]string
}

func (f *fakeClient) ContainerInspect(_ context.Context, id string) (container.InspectResponse, error) {
	name, ok := f.images[id]
	if !ok {
		return container.InspectResponse{}, cerrdefs.ErrNotFound
	}

	return inspectOf(name), nil
}

func (f *fakeClient) ContainerList(context.Context, container.ListOptions) ([]container.Summary, error) {
	return f.containers, nil
}

func (f *fakeClient) ImageInspect(context.Context, string, ...dockerclient.ImageInspectOption) (image.InspectResponse, error) {
	return image.InspectResponse{RepoDigests: f.repoDigests, Metadata: image.Metadata{LastTagTime: f.taggedAt}}, f.imageErr
}

func inspectOf(name string) container.InspectResponse {
	return container.InspectResponse{
		ContainerJSONBase: &container.ContainerJSONBase{Image: imageID},
		Config:            &container.Config{Image: name},
	}
}

func newTestChecker(fetch digestFetcher, registries ...portainer.Registry) *Checker {
	return &Checker{registries: registries, digests: newDigestCache(), fetch: fetch}
}

func remoteIs(d digest.Digest) digestFetcher {
	return func(context.Context, images.Image, images.RegistryAuthProvider) (digest.Digest, error) {
		return d, nil
	}
}

func TestContainer_ComparesWithRegistry(t *testing.T) {
	t.Parallel()

	cli := &fakeClient{repoDigests: []string{"nginx@" + oldDigest.String()}}

	require.Equal(t, images.Updated, newTestChecker(remoteIs(oldDigest)).Container(t.Context(), cli, inspectOf("nginx:1.29")).Status)

	outdated := newTestChecker(remoteIs(newDigest)).Container(t.Context(), cli, inspectOf("nginx:1.29"))
	require.Equal(t, images.Outdated, outdated.Status)
	require.Contains(t, outdated.Message, "nginx:1.29")
}

func TestContainer_ChecksAgainAfterPull(t *testing.T) {
	t.Parallel()

	remote, lookups := oldDigest, 0
	checker := newTestChecker(func(context.Context, images.Image, images.RegistryAuthProvider) (digest.Digest, error) {
		lookups++

		return remote, nil
	})

	before := &fakeClient{repoDigests: []string{"nginx@" + oldDigest.String()}, taggedAt: time.Now().Add(-time.Hour)}
	require.Equal(t, images.Updated, checker.Container(t.Context(), before, inspectOf("nginx:1.29")).Status)

	// A new version is published, then pulled, while the old digest is still cached
	remote = newDigest
	pulled := &fakeClient{repoDigests: []string{"nginx@" + newDigest.String()}, taggedAt: time.Now()}

	for range 2 {
		require.Equal(t, images.Updated, checker.Container(t.Context(), pulled, inspectOf("nginx:1.29")).Status)
	}

	require.Equal(t, 2, lookups)
}

// The registry must not be contacted for images that did not come from it.
func TestContainer_SkippedWithoutContactingRegistry(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name        string
		image       string
		repoDigests []string
		imageErr    error
	}{
		{name: "created from an image ID", image: imageID},
		{name: "pinned to a digest", image: "nginx@" + oldDigest.String(), repoDigests: []string{"nginx@" + oldDigest.String()}},
		{name: "pinned to a tag and digest", image: "nginx:1.29@" + oldDigest.String(), repoDigests: []string{"nginx@" + oldDigest.String()}},
		{name: "built locally", image: "my-app:latest"},
		{name: "retagged to another host", image: "169.254.169.254/nginx:latest", repoDigests: []string{"nginx@" + oldDigest.String()}},
		{name: "localhost image", image: "localhost/my-app:latest", repoDigests: []string{"localhost/my-app@" + oldDigest.String()}},
		{name: "image removed from the host", image: "nginx:1.29", imageErr: cerrdefs.ErrNotFound},
		{name: "invalid name", image: "NOT VALID"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			checker := newTestChecker(func(_ context.Context, img images.Image, _ images.RegistryAuthProvider) (digest.Digest, error) {
				t.Errorf("unexpected registry lookup for %s", img.FullName())

				return "", nil
			})

			result := checker.Container(t.Context(), &fakeClient{repoDigests: tc.repoDigests, imageErr: tc.imageErr}, inspectOf(tc.image))
			require.Equal(t, images.Skipped, result.Status)
			require.NotEmpty(t, result.Message)
		})
	}
}

func TestContainer_ErrorsDoNotExposeDetails(t *testing.T) {
	t.Parallel()

	cli := &fakeClient{repoDigests: []string{"nginx@" + oldDigest.String()}}
	checker := newTestChecker(func(context.Context, images.Image, images.RegistryAuthProvider) (digest.Digest, error) {
		return "", errors.New("dial tcp 10.0.0.1: secret detail")
	})

	result := checker.Container(t.Context(), cli, inspectOf("nginx:1.29"))
	require.Equal(t, images.Error, result.Status)
	require.NotContains(t, result.Message, "secret detail")

	require.Equal(t, images.Error, checker.Container(t.Context(), &fakeClient{imageErr: errors.New("boom")}, inspectOf("nginx:1.29")).Status)
}

func TestRemoteDigest_CachedPerRegistry(t *testing.T) {
	t.Parallel()

	var lookups atomic.Int32
	fetch := func(context.Context, images.Image, images.RegistryAuthProvider) (digest.Digest, error) {
		lookups.Add(1)

		return newDigest, nil
	}

	img, err := images.ParseImage(images.ParseImageOptions{Name: "registry.example.com/app:1"})
	require.NoError(t, err)

	anonymous := newTestChecker(fetch)
	authenticated := newTestChecker(fetch, portainer.Registry{ID: 1, URL: "registry.example.com", Authentication: true})
	authenticated.digests = anonymous.digests

	for range 3 {
		_, err = anonymous.remoteDigest(t.Context(), img, time.Time{})
		require.NoError(t, err)
	}
	require.EqualValues(t, 1, lookups.Load())

	_, err = authenticated.remoteDigest(t.Context(), img, time.Time{})
	require.NoError(t, err)
	require.EqualValues(t, 2, lookups.Load(), "a result obtained with credentials must not be shared with users without them")
}

// A user who leaves the page must not turn the shared result into an error.
func TestRemoteDigest_SurvivesCancelledRequest(t *testing.T) {
	t.Parallel()

	img, err := images.ParseImage(images.ParseImageOptions{Name: "nginx:1"})
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err = newTestChecker(func(ctx context.Context, _ images.Image, _ images.RegistryAuthProvider) (digest.Digest, error) {
		return newDigest, ctx.Err()
	}).remoteDigest(ctx, img, time.Time{})
	require.NoError(t, err)
}

func TestComposeStack(t *testing.T) {
	t.Parallel()

	summary := func(id, service string, labels ...string) container.Summary {
		ctr := container.Summary{ID: id, Labels: map[string]string{consts.ComposeStackNameLabel: "app", composeServiceLabel: service}}
		for _, label := range labels {
			ctr.Labels[label] = "True"
		}

		return ctr
	}

	fetch := func(_ context.Context, img images.Image, _ images.RegistryAuthProvider) (digest.Digest, error) {
		if img.Tag == "stale" {
			return newDigest, nil
		}

		return oldDigest, nil
	}

	cli := &fakeClient{
		repoDigests: []string{"nginx@" + oldDigest.String()},
		images:      map[string]string{"1": "nginx:fresh", "2": "nginx:stale", "3": "nginx:stale", "4": "local-app"},
	}

	check := func(containers ...container.Summary) Result {
		t.Helper()

		cli.containers = containers
		result, err := newTestChecker(fetch).ComposeStack(t.Context(), cli, "app")
		require.NoError(t, err)

		return result
	}

	// Replicas are named once, and "docker compose run" containers are ignored
	result := check(summary("1", "db"), summary("2", "web"), summary("3", "web"), summary("4", "tool"))
	require.Equal(t, Result{Status: images.Outdated, Message: "Newer images are available for: web"}, result)

	require.Equal(t, images.Updated, check(summary("1", "db"), summary("2", "web", composeOneOffLabel)).Status)
	require.Equal(t, images.Updated, check(summary("1", "db"), summary("4", "tool")).Status)
	require.Equal(t, images.Skipped, check(summary("4", "tool")).Status)
	require.Equal(t, images.Skipped, check().Status)
}
