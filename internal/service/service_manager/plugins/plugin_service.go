package plugins

import (
	"context"
	"sort"

	"go.redsock.ru/rerrors"

	pb "go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/service"
	"go.vervstack.ru/Velez/internal/storage"
)

type WorkerStatus interface {
	WorkerSettings() (isEnabled bool, periodSeconds int64)
}

type pluginServiceImpl struct {
	storage storage.Storage

	worker WorkerStatus
}

func New(stg storage.Storage, worker WorkerStatus) service.PluginService {
	return &pluginServiceImpl{
		storage: stg,

		worker: worker,
	}
}

func (p *pluginServiceImpl) ListPlugins(ctx context.Context) (*pb.ListPlugins_Response, error) {
	rows, err := p.storage.Plugins().ListPlugins(ctx)
	if err != nil {
		return nil, rerrors.Wrap(err, "error listing plugins")
	}

	var active []*pb.Plugin

	for _, row := range rows {
		plugin := &pb.Plugin{
			Type:         pb.VervPluginType(pb.VervPluginType_value[row.Name]),
			State:        row.State,
			ServiceName:  row.ServiceName,
			NodeIds:      row.NodeIds,
			MasterNodeId: row.MasterNodeId,
		}

		active = append(active, plugin)
	}

	isEnabled, _ := p.worker.WorkerSettings()

	if obsStorage := storage.ObservabilityOf(p.storage); obsStorage != nil &&
		!hasPluginType(active, pb.VervPluginType_grafana) {
		grafanaCfg, cfgErr := obsStorage.GetConfig(ctx)
		if cfgErr == nil && grafanaCfg.GrafanaLink.Source != "" {
			grafanaPlugin := &pb.Plugin{
				Type:  pb.VervPluginType_grafana,
				State: pb.VervPlugin_running,
			}
			if grafanaCfg.GrafanaLink.ServiceName != "" {
				grafanaPlugin.ServiceName = grafanaCfg.GrafanaLink.ServiceName
			}

			active = append(active, grafanaPlugin)
		}
	}

	active = append(active, autoUpdatePlugin(isEnabled))

	active = append(active,
		listInactivePlugins(active)...)

	sort.Slice(active, func(i, j int) bool {
		return active[i].GetType() < active[j].GetType()
	})

	resp := &pb.ListPlugins_Response{
		Plugins: active,
	}

	return resp, nil
}

func autoUpdatePlugin(isEnabled bool) *pb.Plugin {
	state := pb.VervPlugin_disabled
	if isEnabled {
		state = pb.VervPlugin_running
	}

	return &pb.Plugin{
		Type:  pb.VervPluginType_auto_update,
		State: state,
	}
}

func listInactivePlugins(activePlugins []*pb.Plugin) []*pb.Plugin {
	activeMap := make(map[pb.VervPluginType]struct{})
	for _, p := range activePlugins {
		activeMap[p.GetType()] = struct{}{}
	}

	var disabled []*pb.Plugin

	for vervService := range pb.VervPluginType_name {
		if vervService == 0 {
			continue
		}

		_, exists := activeMap[pb.VervPluginType(vervService)]
		if exists {
			continue
		}

		plugin := &pb.Plugin{
			Type: pb.VervPluginType(vervService),
		}

		disabled = append(disabled, plugin)
	}

	return disabled
}

func hasPluginType(plugins []*pb.Plugin, target pb.VervPluginType) bool {
	for _, p := range plugins {
		if p.GetType() == target {
			return true
		}
	}

	return false
}
