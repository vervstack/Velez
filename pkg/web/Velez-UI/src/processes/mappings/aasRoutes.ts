import {Routes} from "@/app/router/Routes.ts"

// Derived labels the API attaches to GetService.labels — see
// internal/domain/service_labels.go's ClassifyService, the single source of
// truth these strings must match.
const AAS_ROUTES: {label: string; route: Routes}[] = [
    {label: "service-runner-gitlab", route: Routes.Runners},
    {label: "service-runner-github", route: Routes.Runners},
    {label: "service-pgaas", route: Routes.Postgres},
    {label: "service-couchdb", route: Routes.Couchdb},
    {label: "service-clickhouse", route: Routes.Clickhouse},
    {label: "service-redis", route: Routes.Redis},
    {label: "service-s3", route: Routes.S3},
    {label: "service-registry", route: Routes.ContainerRegistry},
    {label: "service-haproxy", route: Routes.Haproxy},
    {label: "service-webserver", route: Routes.WebServers},
    {label: "service-dind", route: Routes.Dinds},
    {label: "service-grafana", route: Routes.Grafana},
    {label: "service-loki", route: Routes.Loki},
    {label: "service-victoriametrics", route: Routes.VictoriaMetrics},
    {label: "service-tempo", route: Routes.Tempo},
]

export function aasRouteForLabels(labels: string[] | undefined): Routes | undefined {
    return AAS_ROUTES.find((entry) => labels?.includes(entry.label))?.route
}

