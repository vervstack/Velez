package cronjobs

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	"go.redsock.ru/rerrors"
	"google.golang.org/protobuf/proto"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
)

const (
	runRetention       = 20
	storeDirectoryMode = 0o700
)

type diskEntry struct {
	Job  *velez_api.CronJob   `json:"job"`
	Runs []*velez_api.CronRun `json:"runs"`
}

type DiskStore struct {
	path string
	mu   sync.Mutex
}

func NewDiskStore(localStatePath string) *DiskStore {
	return &DiskStore{path: filepath.Join(filepath.Dir(localStatePath), "cron-jobs.json")}
}

func (s *DiskStore) Upsert(job *velez_api.CronJob) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	entries, err := s.read()
	if err != nil {
		return rerrors.Wrap(err)
	}

	job = proto.CloneOf(job)
	job.LastRun = nil

	for i := range entries {
		if sameJob(entries[i].Job, job.GetServiceName(), job.GetEnvironment(), job.GetName()) {
			entries[i].Job = job

			err = s.write(entries)
			if err != nil {
				return rerrors.Wrap(err)
			}

			return nil
		}
	}

	entry := diskEntry{Job: job}

	entries = append(entries, entry)

	err = s.write(entries)
	if err != nil {
		return rerrors.Wrap(err)
	}

	return nil
}

func (s *DiskStore) List() ([]*velez_api.CronJob, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	entries, err := s.read()
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	jobs := make([]*velez_api.CronJob, 0, len(entries))
	for _, entry := range entries {
		if len(entry.Runs) > 0 {
			entry.Job.LastRun = entry.Runs[len(entry.Runs)-1]
		}

		jobs = append(jobs, entry.Job)
	}

	return jobs, nil
}

func sameJob(job *velez_api.CronJob, serviceName, environment, name string) bool {
	return job != nil && job.GetServiceName() == serviceName &&
		job.GetEnvironment() == environment && job.GetName() == name
}

func (s *DiskStore) Get(serviceName, environment, name string) (*velez_api.CronJob, []*velez_api.CronRun, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	entries, err := s.read()
	if err != nil {
		return nil, nil, rerrors.Wrap(err)
	}

	for _, entry := range entries {
		if sameJob(entry.Job, serviceName, environment, name) {
			if len(entry.Runs) > 0 {
				entry.Job.LastRun = entry.Runs[len(entry.Runs)-1]
			}

			return entry.Job, entry.Runs, nil
		}
	}

	return nil, nil, nil
}

func (s *DiskStore) Delete(serviceName, environment, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	entries, err := s.read()
	if err != nil {
		return rerrors.Wrap(err)
	}

	for i := range entries {
		if sameJob(entries[i].Job, serviceName, environment, name) {
			entries = append(entries[:i], entries[i+1:]...)

			err = s.write(entries)
			if err != nil {
				return rerrors.Wrap(err)
			}

			return nil
		}
	}

	return nil
}

func (s *DiskStore) RecordRun(serviceName, environment, name string, run *velez_api.CronRun) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	entries, err := s.read()
	if err != nil {
		return rerrors.Wrap(err)
	}

	for i := range entries {
		if sameJob(entries[i].Job, serviceName, environment, name) {
			run = proto.CloneOf(run)

			isUpdated := false

			for j, previous := range entries[i].Runs {
				if proto.Equal(previous.GetStartedAt(), run.GetStartedAt()) {
					entries[i].Runs[j] = run
					isUpdated = true

					break
				}
			}

			if !isUpdated {
				entries[i].Runs = append(entries[i].Runs, run)
			}

			if len(entries[i].Runs) > runRetention {
				entries[i].Runs = entries[i].Runs[len(entries[i].Runs)-runRetention:]
			}

			err = s.write(entries)
			if err != nil {
				return rerrors.Wrap(err)
			}

			return nil
		}
	}

	return nil
}

func (s *DiskStore) read() ([]diskEntry, error) {
	data, err := os.ReadFile(s.path)
	if os.IsNotExist(err) {
		return nil, nil
	}

	if err != nil {
		return nil, rerrors.Wrap(err, "error reading cron store")
	}

	var entries []diskEntry

	err = json.Unmarshal(data, &entries)
	if err != nil {
		return nil, rerrors.Wrap(err, "error decoding cron store")
	}

	return entries, nil
}

func (s *DiskStore) write(entries []diskEntry) error {
	data, err := json.Marshal(entries)
	if err != nil {
		return rerrors.Wrap(err, "error encoding cron store")
	}

	err = os.MkdirAll(filepath.Dir(s.path), storeDirectoryMode)
	if err != nil {
		return rerrors.Wrap(err, "error creating cron store directory")
	}

	file, err := os.CreateTemp(filepath.Dir(s.path), ".cron-jobs-*")
	if err != nil {
		return rerrors.Wrap(err, "error creating cron store")
	}

	defer func() { _ = os.Remove(file.Name()) }()

	_, err = file.Write(data)
	if err != nil {
		_ = file.Close()

		return rerrors.Wrap(err, "error writing cron store")
	}

	err = file.Sync()
	if err != nil {
		_ = file.Close()

		return rerrors.Wrap(err, "error syncing cron store")
	}

	err = file.Close()
	if err != nil {
		return rerrors.Wrap(err, "error closing cron store")
	}

	err = os.Rename(file.Name(), s.path)
	if err != nil {
		return rerrors.Wrap(err, "error replacing cron store")
	}

	return nil
}
