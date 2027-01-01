import cls from "@/pages/service/widgets/ServiceOverviewTab.module.css";
import {
    GetServiceByNameQuery,
    ListDeploymentsByServiceNameQuery,
    useGetServiceAboutQuery,
} from "@/processes/queries/services.ts";
import {s3InstanceNameOf} from "@/processes/mappings/s3.ts";
import CouchdbConnectionSection from "@/widgets/service/CouchdbConnectionSection/CouchdbConnectionSection.tsx";
import ClickhouseConnectionSection from "@/widgets/service/ClickhouseConnectionSection/ClickhouseConnectionSection.tsx";
import RedisConnectionSection from "@/widgets/service/RedisConnectionSection/RedisConnectionSection.tsx";
import PgConnectionSection from "@/widgets/service/PgConnectionSection/PgConnectionSection.tsx";
import ObservabilityConnectionSection from "@/widgets/service/ObservabilityConnectionSection/ObservabilityConnectionSection.tsx";
import PostgresMetricsSection from "@/widgets/service/ObservabilityConnectionSection/PostgresMetricsSection.tsx";
import ServiceHero from "@/widgets/service/ServiceHero/ServiceHero.tsx";
import Button from "@/components/base/Button.tsx";
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx";
import PgDatabaseReplicateDialog from "@/dialogs/PgDatabaseReplicateDialog/PgDatabaseReplicateDialog.tsx";
import CronsSection from "@/widgets/service/CronsSection/CronsSection.tsx";
import ResourcesSection from "@/widgets/service/ResourcesSection/ResourcesSection.tsx";
import ServiceGraph from "@/widgets/service/ServiceGraph/ServiceGraph.tsx";
import DeploymentHistory from "@/widgets/service/DeploymentHistory/DeploymentHistory.tsx";
import Vervonomicon from "@/widgets/service/Vervonomicon/Vervonomicon.tsx";
import S3Credentials from "@/widgets/S3Credentials/S3Credentials.tsx";
import {useNetworkStatusQuery} from "@/processes/queries/networks.ts";

interface Props {
    serviceName: string;
}

export default function ServiceOverviewTab({serviceName}: Props) {
    const {OpenDialog} = useDialog();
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
                labels={service?.labels}
            />

            <PgConnectionSection serviceName={serviceName}/>
            {service?.labels?.includes("service-pgaas") && <div className={cls.PgActions}>
                <Button onClick={() => OpenDialog(<PgDatabaseReplicateDialog initialSourceInstanceId={serviceName}/>)}>Replicate</Button>
            </div>}
            {service?.labels?.includes("service-couchdb") && <CouchdbConnectionSection serviceName={serviceName}/>}
            {service?.labels?.includes("service-clickhouse") && <ClickhouseConnectionSection serviceName={serviceName}/>}
            {service?.labels?.includes("service-redis") && <RedisConnectionSection serviceName={serviceName}/>}
            <ObservabilityConnectionSection serviceName={serviceName}/>
            {service?.labels?.includes("service-pgaas") && <PostgresMetricsSection serviceName={serviceName}/>}

            <ResourcesSection serviceName={serviceName}/>
            <CronsSection serviceName={serviceName}/>
            {s3InstanceName && <S3Credentials key={s3InstanceName} instanceName={s3InstanceName}/>}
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
