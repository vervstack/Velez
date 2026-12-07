import ServiceComingSoon from "@/pages/service/widgets/ServiceComingSoon.tsx";
import cls from "@/pages/service/widgets/ServiceOverviewTab.module.css";
import {
    GetServiceByNameQuery,
    ListDeploymentsByServiceNameQuery,
    useGetServiceAboutQuery,
} from "@/processes/queries/services.ts";
import {s3InstanceNameOf} from "@/processes/mappings/s3.ts";
import PgConnectionSection from "@/widgets/service/PgConnectionSection/PgConnectionSection.tsx";
import ServiceHero from "@/widgets/service/ServiceHero/ServiceHero.tsx";
import ObservabilityTools from "@/widgets/service/ObservabilityTools/ObservabilityTools.tsx";
import CronsSection from "@/widgets/service/CronsSection/CronsSection.tsx";
import ResourcesSection from "@/widgets/service/ResourcesSection/ResourcesSection.tsx";
import ServiceGraph from "@/widgets/service/ServiceGraph/ServiceGraph.tsx";
import DeploymentHistory from "@/widgets/service/DeploymentHistory/DeploymentHistory.tsx";
import Vervonomicon from "@/widgets/service/Vervonomicon/Vervonomicon.tsx";
import S3Credentials from "@/widgets/S3Credentials/S3Credentials.tsx";

import {useNetworkStatusQuery} from "@/processes/queries/networks.ts";
import ServiceInstancesTab from "@/pages/service/widgets/ServiceInstancesTab/ServiceInstancesTab.tsx";

interface Props {
    serviceName: string;
}

export default function ServiceOverviewTab({serviceName}: Props) {
    const serviceQuery = GetServiceByNameQuery(serviceName);
    const deploymentsQuery = ListDeploymentsByServiceNameQuery(serviceName);
    const aboutQuery = useGetServiceAboutQuery(serviceName);

    const networkStatusQuery = useNetworkStatusQuery();
    const service = serviceQuery.data;
    const deployments = deploymentsQuery.data?.deployments || [];
    const s3InstanceName = s3InstanceNameOf(serviceName);

    return (
        <>
            <ServiceHero
                serviceName={serviceName}
                serviceStatus={service?.status as string | undefined}
            />

            <PgConnectionSection serviceName={serviceName}/>

            <div className={cls.ObservabilityWrapper}>
                <ObservabilityTools serviceName={serviceName}/>
            </div>

            <ResourcesSection serviceName={serviceName}/>
            <CronsSection serviceName={serviceName}/>
            <ServiceInstancesTab serviceName={serviceName}/>
            {s3InstanceName && <S3Credentials key={s3InstanceName} instanceName={s3InstanceName}/>}
            <section aria-label="Metrics">
                <h2 className={cls.SectionTitle}>Metrics</h2>
                <ServiceComingSoon label="Metrics"/>
            </section>
            <section aria-label="Access">
                <h2 className={cls.SectionTitle}>Access</h2>
                <ServiceComingSoon label="Access"/>
            </section>
            <ServiceGraph serviceName={serviceName} sidecars={aboutQuery.data?.sidecars}/>
            <Vervonomicon serviceName={serviceName}/>
            {networkStatusQuery.data?.isClusterMode === false ? (
                <section className={cls.DisabledHistory} aria-disabled="true">
                    <h2 className={cls.SectionTitle}>History</h2>
                    <p>Available in cluster mode</p>
                </section>
            ) : networkStatusQuery.data?.isClusterMode === true ? (
                <DeploymentHistory deployments={deployments} currentDeploymentId={service?.currentDeploymentId}/>
            ) : null}
        </>
    );
}
