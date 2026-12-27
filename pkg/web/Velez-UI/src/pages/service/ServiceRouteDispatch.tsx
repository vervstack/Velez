import {useParams} from "react-router-dom";

import {useListDindsQuery} from "@/processes/queries/dinds.ts";
import DindServicePage from "@/pages/service/DindServicePage.tsx";
import {GetServiceByNameQuery} from "@/processes/queries/services.ts";
import SkeletonLoader from "@/components/base/SkeletonLoader.tsx";
import ServiceInfoPage from "@/pages/service/ServiceInfoPage.tsx";
import VervCoreServicePage from "@/pages/service/VervCoreServicePage.tsx";
import GitlabRunnerServicePage from "@/pages/service/GitlabRunnerServicePage.tsx";
import DmsServicePage from "@/pages/dms/DmsServicePage.tsx";
import WebServerServicePage from "@/pages/service/WebServerServicePage.tsx";

// Derived labels the API attaches to GetService.labels — see
// internal/domain/service_labels.go's ClassifyService, the single source of
// truth these strings must match.
const CORE_LABEL = "service-core";
const RUNNER_GITLAB_LABEL = "service-runner-gitlab";
const DMS_LABEL = "service-dms";
const WEBSERVER_LABEL = "service-webserver";

// LABEL_PAGES is checked in order: the first matching label picks the detail
// page for /service/:key. Everything else falls through to the generic
// ServiceInfoPage. Add a row here (and a matching label in
// service_labels.go) for each new service type that needs its own page —
// e.g. a future "service-runner-github" entry.
const LABEL_PAGES: {label: string; Component: () => React.ReactElement}[] = [
    {label: DMS_LABEL, Component: DmsServicePage},
    {label: RUNNER_GITLAB_LABEL, Component: GitlabRunnerServicePage},
    {label: CORE_LABEL, Component: VervCoreServicePage},
    {label: WEBSERVER_LABEL, Component: WebServerServicePage},
];

// ServiceRouteDispatch picks the detail page for /service/:key from the derived
// labels on GetService. Every candidate page re-runs the same query (React
// Query dedupes by key), so this only costs the branch.
export default function ServiceRouteDispatch() {
    const params = useParams<Record<string, string>>();
    const key = params["key"] || "";

    const serviceQuery = GetServiceByNameQuery(key);
    const dindsQuery = useListDindsQuery();

    if (key !== "" && (serviceQuery.isLoading || dindsQuery.isLoading)) {
        return <SkeletonLoader shape="block" width="100%" height="12rem"/>;
    }

    if (dindsQuery.data?.dinds?.some(dind => dind.name === key)) return <DindServicePage/>;

    const labels = serviceQuery.data?.labels ?? [];
    const match = LABEL_PAGES.find((entry) => labels.includes(entry.label));

    const Page = match?.Component ?? ServiceInfoPage;

    return <Page/>;
}
