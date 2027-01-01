package vervonomicon

// Protocol is the closed vocabulary for a published port's transport.
type Protocol string

// RestartPolicy is the closed vocabulary for a container's restart policy.
type RestartPolicy string

// NetworkType is the closed vocabulary for a declared network attachment.
type NetworkType string

type SidecarRole string

const (
	ProtocolTcp Protocol = "tcp"
	ProtocolUdp Protocol = "udp"

	NetworkTypeDocker NetworkType = "docker"
	NetworkTypeVcn    NetworkType = "vcn"

	SidecarRoleHost   SidecarRole = "host"
	SidecarRoleMember SidecarRole = "member"

	RestartPolicyUnlessStopped RestartPolicy = "unless_stopped"
	RestartPolicyNo            RestartPolicy = "no"
	RestartPolicyAlways        RestartPolicy = "always"
	RestartPolicyOnFailure     RestartPolicy = "on_failure"
)

// Deployment is the parsed content of deployment.yaml — the primary
// container. Every field maps 1:1 onto CreateSmerd.Request.
type Deployment struct {
	App          App      `yaml:"app"`
	Dependencies []string `yaml:"dependencies"`

	NetworkHost string     `yaml:"network_host,omitempty"`
	Sidecars    *[]Sidecar `yaml:"sidecars,omitempty"`

	Env       *map[string]EnvEntry `yaml:"env,omitempty"`
	Published *[]PublishedPort     `yaml:"published,omitempty"`

	// Networks - desired network attachments, reconciled both ways by
	// sync_vervonomicon. A missing key (nil) means the descriptor predates
	// network tracking and sync leaves attachments untouched; an explicit
	// empty list means no user-defined networks are desired.
	Networks []Network `yaml:"networks"`
}

type Sidecar struct {
	Name  string              `yaml:"name"`
	Image string              `yaml:"image"`
	Role  SidecarRole         `yaml:"role"`
	Env   map[string]EnvEntry `yaml:"env,omitempty"`
	Vcn   *SidecarVcn         `yaml:"vcn,omitempty"`
}

type SidecarVcn struct {
	Hostname          string `yaml:"hostname,omitempty"`
	LoginServer       string `yaml:"login_server,omitempty"`
	NetworkId         string `yaml:"network_id,omitempty"`
	IsAuthKeyRequired bool   `yaml:"is_auth_key_required,omitempty"`
}

type EnvEntry struct {
	Value        *string `yaml:"value,omitempty"`
	VervVariable *string `yaml:"verv_variable,omitempty"`
}

type PublishedPort struct {
	Host      int      `yaml:"host"`
	Container int      `yaml:"container"`
	Proto     Protocol `yaml:"proto"`
}

// Network is one desired network attachment of the app container. Type
// docker entries are applied through docker network connect; type vcn
// entries describe a closed-network (tailscale) attachment.
type Network struct {
	Type    NetworkType `yaml:"type"`
	Name    string      `yaml:"name"`
	Aliases []string    `yaml:"aliases,omitempty"`
}

type App struct {
	// Image - normally omitted. Set only for the repo-url and client-push
	// sources; a deploy request's image always wins.
	Image string `yaml:"image,omitempty"`

	// Command - optional; overrides the image entrypoint args.
	Command string `yaml:"command,omitempty"`

	// UseImagePorts - publish every port the image EXPOSEs.
	UseImagePorts bool `yaml:"use_image_ports,omitempty"`

	// OtelPort explicitly declares the service telemetry/OTLP port in .verv;
	// required (together with linked traces backend) to unlock Traces tile.
	OtelPort int `yaml:"otel_port,omitempty"`

	Ports   []Port        `yaml:"ports,omitempty"`
	Volumes []VolumeMount `yaml:"volumes,omitempty"`

	Env    map[string]string `yaml:"env,omitempty"`
	Labels map[string]string `yaml:"labels,omitempty"`

	Healthcheck    Healthcheck `yaml:"healthcheck,omitempty"`
	LivenessProbe  *Probe      `yaml:"liveness_probe,omitempty"`
	ReadinessProbe *Probe      `yaml:"readiness_probe,omitempty"`

	Restart RestartPolicy `yaml:"restart,omitempty"`

	// RestartFailureCount - on_failure restart policy only.
	RestartFailureCount int `yaml:"restart_failure_count,omitempty"`

	AutoUpgrade bool `yaml:"auto_upgrade,omitempty"`

	// Box - optional; overrides the root-level box.
	Box string `yaml:"box,omitempty"`

	// Resources - optional; exact values, win over any box.
	Resources Sizing `yaml:"resources,omitempty"`
}

type Port struct {
	Port     int      `yaml:"port"`
	Protocol Protocol `yaml:"protocol,omitempty"`

	// Metrics marks this container port as serving Prometheus metrics.
	Metrics     bool   `yaml:"metrics,omitempty"`
	MetricsPath string `yaml:"metrics_path,omitempty"`

	// ExposeTo - optional host port; omit to keep it internal.
	ExposeTo int `yaml:"expose_to,omitempty"`
}

type VolumeMount struct {
	Name       string `yaml:"name"`
	Path       string `yaml:"path"`
	Subpath    string `yaml:"subpath,omitempty"`
	IsReadOnly bool   `yaml:"is_read_only,omitempty"`
}

type Healthcheck struct {
	// Command - empty Command and Exec mean just wait for the container to reach Running.
	Command string `yaml:"command,omitempty"`
	// Exec - exec form, runs without a shell; wins over Command.
	Exec           []string `yaml:"exec,omitempty"`
	IntervalSecond int      `yaml:"interval_second,omitempty"`
	TimeoutSecond  int      `yaml:"timeout_second,omitempty"`
	Retries        int      `yaml:"retries,omitempty"`
}

// Sizing is an exact resource allocation. It wins over any box when both are
// present.
type Sizing struct {
	Cpu          float64 `yaml:"cpu,omitempty"`
	RamMb        int64   `yaml:"ram_mb,omitempty"`
	MemorySwapMb int64   `yaml:"memory_swap_mb,omitempty"`
}

type Probe struct {
	Type           string           `yaml:"type"`
	HttpTarget     *ProbeHttpTarget `yaml:"http_target,omitempty"`
	ExecTarget     *ProbeExecTarget `yaml:"exec_target,omitempty"`
	TcpTarget      *ProbeTcpTarget  `yaml:"tcp_target,omitempty"`
	IntervalSecond uint32           `yaml:"interval_second"`
	TimeoutSecond  uint32           `yaml:"timeout_second"`
	Retries        uint32           `yaml:"retries"`
}
type ProbeHttpTarget struct {
	Path           string `yaml:"path"`
	ExpectedStatus uint32 `yaml:"expected_status"`
}
type ProbeExecTarget struct {
	Command string `yaml:"command"`
}
type ProbeTcpTarget struct {
	Port uint32 `yaml:"port"`
}
