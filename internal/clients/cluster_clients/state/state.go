package state

import (
	"sync/atomic"

	"go.vervstack.ru/Velez/internal/clients/cluster_clients"
	"go.vervstack.ru/Velez/internal/storage"
)

type stateManager struct {
	state atomic.Pointer[cluster_clients.ClusterStateManager]
}

func NewContainer(init cluster_clients.ClusterStateManager) cluster_clients.ClusterStateManagerContainer {
	sm := &stateManager{
		state: atomic.Pointer[cluster_clients.ClusterStateManager]{},
	}

	sm.Set(init)

	return sm
}

func (s *stateManager) Set(manager cluster_clients.ClusterStateManager) {
	s.state.Store(&manager)
}

func (s *stateManager) IsStatefull() bool {
	l := s.state.Load()
	if l == nil {
		return false
	}

	return (*l).IsStatefull()
}

func (s *stateManager) IsClusterMode() bool {
	return s.IsStatefull()
}

func (s *stateManager) Nodes() storage.NodesStorage {
	l := s.state.Load()
	if l == nil {
		return nil
	}

	return (*l).Nodes()
}

func (s *stateManager) Services() storage.ServicesStorage {
	l := s.state.Load()
	if l == nil {
		return nil
	}

	return (*l).Services()
}

func (s *stateManager) Vervonomicons() storage.VervonomiconStorage {
	l := s.state.Load()
	if l == nil {
		return nil
	}

	return (*l).Vervonomicons()
}

func (s *stateManager) Deployments() storage.DeploymentsStorage {
	l := s.state.Load()
	if l == nil {
		return nil
	}

	return (*l).Deployments()
}

func (s *stateManager) TxManager() storage.Transactor {
	l := s.state.Load()
	if l == nil {
		return nil
	}

	return (*l).TxManager()
}

func (s *stateManager) Plugins() storage.PluginsStorage {
	l := s.state.Load()
	if l == nil {
		return nil
	}

	return (*l).Plugins()
}

func (s *stateManager) ServiceDependencies() storage.ServiceDependenciesStorage {
	l := s.state.Load()
	if l == nil {
		return nil
	}

	return (*l).ServiceDependencies()
}

func (s *stateManager) ServiceResources() storage.ServiceResourcesStorage {
	l := s.state.Load()
	if l == nil {
		return nil
	}

	return (*l).ServiceResources()
}

func (s *stateManager) Tasks() storage.TasksStorage {
	l := s.state.Load()
	if l == nil {
		return nil
	}

	return (*l).Tasks()
}

func (s *stateManager) Jobs() storage.JobsStorage {
	l := s.state.Load()
	if l == nil {
		return nil
	}

	return (*l).Jobs()
}

func (s *stateManager) Environments() storage.EnvironmentsStorage {
	l := s.state.Load()
	if l == nil {
		return nil
	}

	return (*l).Environments()
}

func (s *stateManager) Registries() storage.RegistriesStorage {
	l := s.state.Load()
	if l == nil {
		return nil
	}

	return (*l).Registries()
}

func (s *stateManager) ResourceBoxes() storage.ResourceBoxesStorage {
	l := s.state.Load()
	if l == nil {
		return nil
	}

	return (*l).ResourceBoxes()
}

func (s *stateManager) Secrets() storage.SecretsStorage {
	l := s.state.Load()
	if l == nil {
		return nil
	}

	return (*l).Secrets()
}

func (s *stateManager) PgInstances() storage.PgInstancesStorage {
	l := s.state.Load()
	if l == nil {
		return nil
	}

	return (*l).PgInstances()
}

func (s *stateManager) Runners() storage.RunnersStorage {
	l := s.state.Load()
	if l == nil {
		return nil
	}

	return (*l).Runners()
}

func (s *stateManager) RegistryInstances() storage.RegistryInstancesStorage {
	l := s.state.Load()
	if l == nil {
		return nil
	}

	return (*l).RegistryInstances()
}

func (s *stateManager) CouchdbInstances() storage.CouchdbInstancesStorage {
	l := s.state.Load()
	if l == nil {
		return nil
	}

	return (*l).CouchdbInstances()
}

func (s *stateManager) Settings() storage.SettingsStorage {
	l := s.state.Load()
	if l == nil {
		return nil
	}

	return (*l).Settings()
}

func (s *stateManager) Whitelist() storage.WhitelistStorage {
	l := s.state.Load()
	if l == nil {
		return nil
	}

	return (*l).Whitelist()
}

func (s *stateManager) DindInstances() storage.DindInstancesStorage {
	l := s.state.Load()
	if l == nil {
		return nil
	}

	return (*l).DindInstances()
}

func (s *stateManager) Transfers() storage.TransfersStorage {
	l := s.state.Load()
	if l == nil {
		return nil
	}

	return (*l).Transfers()
}

func (s *stateManager) Networks() storage.NetworksStorage {
	l := s.state.Load()
	if l == nil {
		return nil
	}

	provider, hasNetworks := (*l).(storage.NetworksProvider)
	if !hasNetworks {
		return nil
	}

	return provider.Networks()
}

func (s *stateManager) Containers() storage.ContainersStorage {
	l := s.state.Load()
	if l == nil {
		return nil
	}

	return (*l).Containers()
}

func (s *stateManager) CronJobs() storage.CronJobsStorage {
	state := s.state.Load()
	if state == nil {
		return nil
	}

	provider, ok := (*state).(interface {
		CronJobs() storage.CronJobsStorage
	})
	if !ok {
		return nil
	}

	return provider.CronJobs()
}
