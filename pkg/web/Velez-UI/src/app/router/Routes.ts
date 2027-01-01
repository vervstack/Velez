export enum Routes {
    ControlPlane = "/cp",
    Deploy = "/deploy",
    Containers = "/containers",
    Services = "/services",
    Smerd = "/smerd",
    Container = "/container",
    VCN = "/vcn",
    Networks = "/networks",
    Volumes = "/volumes",
    NewVervService = '/new_verv_service',
    Service = '/service',
    Postgres = '/postgres',
    ContainerRegistry = '/container-registries',
    Runners = '/runners',
    Dinds = '/dinds',
    S3 = '/s3',
    DMS = '/dms',
    Couchdb = '/couchdb',
    Clickhouse = '/clickhouse',
    Redis = '/redis',
    Grafana = '/grafana',
    Loki = '/loki',
    VictoriaMetrics = '/victoria-metrics',
    Tempo = '/tempo',
    Haproxy = '/haproxy',
    WebServers = '/webservers',
    Transfer = '/transfer',
    AutoUpdate = '/auto-update',
    Settings = '/settings',
    Auth = '/auth',
    Login = '/login'
}

export enum Arguments {
    Name = "name",
    Key = "key",
    Id = "id"
}
