import {useNavigate} from 'react-router-dom';

import cls from './NodeResourcesGrid.module.css';

import Button from '@/components/base/Button';
import {Routes} from '@/app/router/Routes';
import {useListContainersQuery} from '@/processes/queries/containers';
import {useListNetworksQuery} from '@/processes/queries/networks';
import {useListVolumesQuery} from '@/processes/queries/volumes';
import {useToaster} from '@/app/hooks/toaster/Toaster';

export function formatVolumeSize(bytes: number): string {
    if (!Number.isFinite(bytes) || bytes <= 0) {
        return '0 MB';
    }

    const mb = bytes / (1024 * 1024);
    if (mb < 1) {
        return '< 1 MB';
    }
    if (mb < 1024) {
        return `${Math.round(mb)} MB`;
    }

    return `${(mb / 1024).toFixed(1)} GB`;
}

interface NodeResourcesGridProps {
    servicesCount: number;
}

export default function NodeResourcesGrid({servicesCount}: NodeResourcesGridProps) {
    const navigate = useNavigate();
    const toaster = useToaster();

    const containersQuery = useListContainersQuery();
    const networksQuery = useListNetworksQuery('', false);
    const volumesMetaQuery = useListVolumesQuery(false);
    const volumesUsageQuery = useListVolumesQuery(true);

    const containersCount = containersQuery.data?.containers?.length;
    const networksCount = networksQuery.data?.networks?.length;
    const volumesCount = volumesMetaQuery.data?.volumes?.length;

    const rawTotal = volumesUsageQuery.data?.totalSizeBytes;
    const totalBytes = rawTotal !== undefined ? Number(rawTotal) : undefined;
    let sizeText = '…';
    if (volumesUsageQuery.isError) {
        sizeText = 'n/a';
    } else if (totalBytes !== undefined && Number.isFinite(totalBytes)) {
        sizeText = formatVolumeSize(totalBytes);
    }

    function handleVolumesClick() {
        toaster.bake({
            title: 'Volumes',
            description: 'The Volumes page is on the roadmap and will open from this tile once ready.',
            level: 'Info',
        });
    }

    return (
        <div className={cls.ResourcesGrid}>
            <Button variant="tile" onClick={() => navigate(Routes.Services)}>
                <span className={cls.TileValue}>{servicesCount}</span>
                <span className={cls.TileLabel}>services</span>
            </Button>

            <Button variant="tile" onClick={() => navigate(Routes.Deployments)}>
                <span className={cls.TileValue}>{containersCount ?? '…'}</span>
                <span className={cls.TileLabel}>containers</span>
            </Button>

            <Button variant="tile" onClick={() => navigate(Routes.Networks)}>
                <span className={cls.TileValue}>{networksCount ?? '…'}</span>
                <span className={cls.TileLabel}>networks</span>
            </Button>

            <Button variant="tile" onClick={handleVolumesClick}
                    tooltipContent="Total space occupied by Docker volumes">
                <span className={cls.TileValue}>{volumesCount ?? '…'}</span>
                <span className={cls.TileFooter}>
                    <span className={cls.TileLabel}>volumes</span>
                    <span className={cls.TileSize}>{sizeText}</span>
                </span>
            </Button>
        </div>
    );
}
