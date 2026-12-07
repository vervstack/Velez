package vervonomicon

import (
	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	verv "go.vervstack.ru/Velez/internal/domain/vervonomicon"
)

// ResolveCrons assigns a descriptor's cron definitions to the deployed service and environment.
func ResolveCrons(descriptor verv.Descriptor, serviceName, environment string) []*velez_api.CronJob {
	jobs := make([]*velez_api.CronJob, 0, len(descriptor.Index.Crons))
	for _, cron := range descriptor.Index.Crons {
		volumes := make([]*velez_api.Volume, 0, len(cron.Volumes))
		for _, volume := range cron.Volumes {
			item := &velez_api.Volume{
				VolumeName:    volume.Name,
				ContainerPath: volume.Path,
				Subpath:       optionalString(volume.Subpath),
				IsReadOnly:    volume.IsReadOnly,
			}

			volumes = append(volumes, item)
		}

		hooks := make([]*velez_api.CronHook, 0, len(cron.OnSuccess))
		for _, hook := range cron.OnSuccess {
			exec := &velez_api.CronExec{ContainerName: hook.Exec.ContainerName, Command: hook.Exec.Command}
			item := &velez_api.CronHook{Exec: exec}

			hooks = append(hooks, item)
		}

		job := &velez_api.CronJob{
			Name:        cron.Name,
			ServiceName: serviceName,
			Environment: environment,
			Schedule:    cron.Schedule,
			Image:       cron.Image,
			Command:     cron.Command,
			Env:         cron.Env,
			Volumes:     volumes,
			OnSuccess:   hooks,
		}

		jobs = append(jobs, job)
	}

	return jobs
}
