package storage

import (
	"sync/atomic"
)

type Container struct {
	impl atomic.Pointer[Storage]
}

func NewStorageContainer(initial Storage) *Container {
	c := &Container{}
	c.Set(initial)

	return c
}

func (c *Container) Set(impl Storage) {
	c.impl.Store(&impl)
}

func (c *Container) IsStatefull() bool {
	return (*c.impl.Load()).IsStatefull()
}

func (c *Container) Nodes() NodesStorage {
	return (*c.impl.Load()).Nodes()
}

func (c *Container) Services() ServicesStorage {
	return (*c.impl.Load()).Services()
}

func (c *Container) Vervonomicons() VervonomiconStorage {
	return (*c.impl.Load()).Vervonomicons()
}

func (c *Container) Deployments() DeploymentsStorage {
	return (*c.impl.Load()).Deployments()
}

func (c *Container) Plugins() PluginsStorage {
	return (*c.impl.Load()).Plugins()
}

func (c *Container) TxManager() Transactor {
	return (*c.impl.Load()).TxManager()
}

func (c *Container) ServiceDependencies() ServiceDependenciesStorage {
	return (*c.impl.Load()).ServiceDependencies()
}

func (c *Container) ServiceResources() ServiceResourcesStorage {
	return (*c.impl.Load()).ServiceResources()
}

func (c *Container) Tasks() TasksStorage {
	return (*c.impl.Load()).Tasks()
}

func (c *Container) Jobs() JobsStorage {
	return (*c.impl.Load()).Jobs()
}

func (c *Container) Environments() EnvironmentsStorage {
	return (*c.impl.Load()).Environments()
}

func (c *Container) Registries() RegistriesStorage {
	return (*c.impl.Load()).Registries()
}

func (c *Container) ResourceBoxes() ResourceBoxesStorage {
	return (*c.impl.Load()).ResourceBoxes()
}

func (c *Container) Secrets() SecretsStorage {
	return (*c.impl.Load()).Secrets()
}

func (c *Container) PgInstances() PgInstancesStorage {
	return (*c.impl.Load()).PgInstances()
}

func (c *Container) Runners() RunnersStorage {
	return (*c.impl.Load()).Runners()
}

func (c *Container) RegistryInstances() RegistryInstancesStorage {
	return (*c.impl.Load()).RegistryInstances()
}

func (c *Container) Settings() SettingsStorage {
	return (*c.impl.Load()).Settings()
}

func (c *Container) Whitelist() WhitelistStorage {
	return (*c.impl.Load()).Whitelist()
}

func (c *Container) DindInstances() DindInstancesStorage {
	return (*c.impl.Load()).DindInstances()
}

func (c *Container) Transfers() TransfersStorage {
	return (*c.impl.Load()).Transfers()
}

func (c *Container) Networks() NetworksStorage {
	provider, hasNetworks := (*c.impl.Load()).(NetworksProvider)
	if !hasNetworks {
		return nil
	}

	return provider.Networks()
}

func (c *Container) Containers() ContainersStorage {
	return (*c.impl.Load()).Containers()
}

func (c *Container) CouchdbInstances() CouchdbInstancesStorage {
	return (*c.impl.Load()).CouchdbInstances()
}
