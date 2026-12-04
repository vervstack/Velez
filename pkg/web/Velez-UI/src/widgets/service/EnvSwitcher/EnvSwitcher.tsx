import CollapsibleListSection from "@/components/CollapsibleListSection/CollapsibleListSection.tsx";
import { useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';

import cls from '@/widgets/service/EnvSwitcher/EnvSwitcher.module.css';
import EnvCard from '@/components/complex/EnvCard/EnvCard.tsx';

import { Routes } from '@/app/router/Routes';
import { useListServiceEnvsQuery } from '@/processes/queries/services.ts';
import { sidecarToEnvironment } from '@/processes/mappings/serviceSidecars';
import type { ServiceEnvironment, ServiceSidecarView } from '@/model/service_page/ServicePageModel';

interface EnvSwitcherProps {
    serviceName?: string;
    sidecars?: ServiceSidecarView[];
}

export default function EnvSwitcher({ serviceName = '', sidecars }: EnvSwitcherProps) {
    const navigate = useNavigate();
    const { data } = useListServiceEnvsQuery(serviceName);
    const envs: ServiceEnvironment[] = data ?? [];
    const sidecarEnvs = useMemo(() => (sidecars ?? []).map(sidecarToEnvironment), [sidecars]);

    const [activeEnv, setActiveEnv] = useState<string>(() =>
        envs.length > 0 ? envs[0].id : 'prod'
    );

    if (envs.length === 0 && sidecarEnvs.length === 0) {
        return (
            <div className={cls.EnvSwitcherContainer}>
                <p className={cls.Empty}>No environment data available</p>
            </div>
        );
    }

    return (
        <div className={cls.EnvSwitcherContainer}>
            <CollapsibleListSection title="Instances" items={[...envs, ...sidecarEnvs]}
                searchableText={env => `${env.label} ${env.containerName} ${env.containerId} ${env.version} ${env.status} ${env.health}`}
                renderList={items => <div className={cls.CardsWrapper}>{items}</div>}
                renderItem={env => {
                    const isSidecar = sidecarEnvs.includes(env);
                    function handleClick() {
                        if (!isSidecar) setActiveEnv(env.id);
                        if (env.containerId) navigate(Routes.Container + '/' + env.containerId);
                    }
                    return <EnvCard key={isSidecar ? 'sidecar-' + env.containerId : env.id} env={env}
                        isActive={!isSidecar && env.id === activeEnv} isLinked={isSidecar || !!env.containerId} onClick={handleClick}/>;
                }}/>

        </div>
    );
}
