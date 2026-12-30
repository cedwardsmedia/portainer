import { render, screen, waitFor } from '@testing-library/react';
import { http, HttpResponse } from 'msw';

import { server } from '@/setup-tests/server';
import { withTestQueryProvider } from '@/react/test-utils/withTestQuery';
import { createMockEnvironment } from '@/react-tools/test-mocks';

import { ImageStatus } from './ImageStatus';
import { ResourceType } from './types';

function renderStatus({
  enabled = true,
  resourceType,
}: { enabled?: boolean; resourceType?: ResourceType } = {}) {
  const requests: Array<{ path: string; node: string | null }> = [];

  server.use(
    http.get('/api/endpoints/1', () =>
      HttpResponse.json({
        ...createMockEnvironment(),
        Id: 1,
        EnableImageNotification: enabled,
      })
    ),
    http.get('/api/docker/1/:type/abc/image_status', ({ request }) => {
      requests.push({
        path: new URL(request.url).pathname,
        node: request.headers.get('X-PortainerAgent-Target'),
      });

      return HttpResponse.json({
        Status: 'outdated',
        Message: 'A newer version of nginx:latest is available',
      });
    })
  );

  const Wrapped = withTestQueryProvider(() => (
    <ImageStatus
      environmentId={1}
      resourceId="abc"
      resourceType={resourceType}
      nodeName="node-1"
    />
  ));

  return { requests, ...render(<Wrapped />) };
}

describe('ImageStatus', () => {
  it('shows the status of a container image', async () => {
    const { requests } = renderStatus();

    expect(
      await screen.findByRole('img', {
        name: 'A newer version of nginx:latest is available',
      })
    ).toBeVisible();
    expect(requests).toEqual([
      { path: '/api/docker/1/containers/abc/image_status', node: 'node-1' },
    ]);
  });

  it('shows nothing and does not check when disabled for the environment', async () => {
    const { requests, container, unmount } = renderStatus({ enabled: false });

    await waitFor(() => expect(container).toBeEmptyDOMElement());
    unmount();
    expect(requests).toEqual([]);
  });

  it('shows nothing for services', async () => {
    const { container } = renderStatus({ resourceType: ResourceType.SERVICE });

    await waitFor(() => expect(container).toBeEmptyDOMElement());
  });
});
