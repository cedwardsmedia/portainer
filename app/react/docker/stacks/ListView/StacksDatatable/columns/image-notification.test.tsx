import { render, screen, waitFor } from '@testing-library/react';
import { CellContext } from '@tanstack/react-table';
import { http, HttpResponse } from 'msw';
import { ComponentType } from 'react';
import { vi } from 'vitest';

import { server } from '@/setup-tests/server';
import { StackType } from '@/react/common/stacks/types';
import { withTestQueryProvider } from '@/react/test-utils/withTestQuery';
import { createMockEnvironment } from '@/react-tools/test-mocks';

import { DecoratedStack } from '../types';

import { imageNotificationColumn } from './image-notification';

vi.mock('@/react/hooks/useEnvironmentId', () => ({
  useEnvironmentId: () => 1,
}));

const message = 'Newer images are available for: web';

function renderCell(stack: { Type?: StackType; Regular?: boolean } = {}) {
  const requests: Array<string> = [];

  server.use(
    http.get('/api/endpoints/1', () =>
      HttpResponse.json({
        ...createMockEnvironment(),
        Id: 1,
        EnableImageNotification: true,
      })
    ),
    http.get('/api/stacks/:id/images_status', ({ params }) => {
      requests.push(String(params.id));
      return HttpResponse.json({ Status: 'outdated', Message: message });
    })
  );

  const Cell = imageNotificationColumn.cell as ComponentType<
    CellContext<DecoratedStack, unknown>
  >;
  const context = {
    row: {
      original: {
        Id: 5,
        Type: StackType.DockerCompose,
        Regular: true,
        ...stack,
      },
    },
  } as unknown as CellContext<DecoratedStack, unknown>;

  const Wrapped = withTestQueryProvider(() => <Cell {...context} />);

  return { requests, ...render(<Wrapped />) };
}

describe('stack images column', () => {
  it('shows the status of a Compose stack', async () => {
    const { requests } = renderCell();

    expect(await screen.findByRole('img', { name: message })).toBeVisible();
    expect(requests).toEqual(['5']);
  });

  it.each([
    ['Swarm stacks', { Type: StackType.DockerSwarm }],
    ['stacks created outside of Portainer', { Regular: false }],
  ])('shows nothing for %s', async (_, stack) => {
    const { container, requests } = renderCell(stack);

    await waitFor(() => expect(container).toBeEmptyDOMElement());
    expect(requests).toEqual([]);
  });
});
