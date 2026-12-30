import { CellContext } from '@tanstack/react-table';
import { useSref } from '@uirouter/react';

import type { ContainerListViewModel } from '@/react/docker/containers/types';
import { ImageStatus } from '@/react/docker/components/ImageStatus';
import { ImageUpToDateTooltip } from '@/react/docker/components/datatable/TableColumnHeaderImageUpToDate';
import { useEnvironmentId } from '@/react/hooks/useEnvironmentId';

import { columnHelper } from './helper';

export const image = columnHelper.accessor('Image', {
  header: Header,
  id: 'image',
  cell: ImageCell,
});

function Header() {
  return (
    <>
      Image
      <ImageUpToDateTooltip />
    </>
  );
}

function ImageCell({
  getValue,
  row: { original: container },
}: CellContext<ContainerListViewModel, string>) {
  const environmentId = useEnvironmentId();
  const imageName = getValue();
  const linkProps = useSref('docker.images.image', { id: imageName });
  const shortImageName = trimSHASum(imageName);

  return (
    <>
      <ImageStatus
        environmentId={environmentId}
        resourceId={container.Id}
        nodeName={container.NodeName}
      />
      <a href={linkProps.href} onClick={linkProps.onClick}>
        {shortImageName}
      </a>
    </>
  );

  function trimSHASum(imageName: string) {
    if (!imageName) {
      return '';
    }

    if (imageName.indexOf('sha256:') === 0) {
      return imageName.substring(7, 19);
    }

    return imageName.split('@sha256')[0];
  }
}
