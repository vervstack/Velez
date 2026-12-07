package vervonomicon

type Cron struct {
	Name      string            `yaml:"name"`
	Schedule  string            `yaml:"schedule"`
	Image     string            `yaml:"image"`
	Command   []string          `yaml:"command,omitempty"`
	Env       map[string]string `yaml:"env,omitempty"`
	Volumes   []VolumeMount     `yaml:"volumes,omitempty"`
	OnSuccess []CronHook        `yaml:"on_success,omitempty"`
}

type CronHook struct {
	Exec CronExec `yaml:"exec"`
}

type CronExec struct {
	ContainerName string   `yaml:"container_name"`
	Command       []string `yaml:"command"`
}
