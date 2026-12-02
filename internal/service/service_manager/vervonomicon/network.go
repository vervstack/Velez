package vervonomicon

import (
	"slices"

	"go.vervstack.ru/Velez/internal/api/server/velez_api"
	"go.vervstack.ru/Velez/internal/cluster/env"
)

func EnvironmentNetworkBind(request *velez_api.CreateSmerd_Request) *velez_api.NetworkBind {
	var bind *velez_api.NetworkBind

	if len(request.GetSettings().GetPorts()) != 0 {
		bind = &velez_api.NetworkBind{NetworkName: env.VervNetwork}
	}

	for _, requested := range request.GetSettings().GetNetwork() {
		if requested.GetNetworkName() != env.VervNetwork {
			continue
		}

		if bind == nil {
			bind = &velez_api.NetworkBind{NetworkName: env.VervNetwork}
		}

		for _, alias := range requested.GetAliases() {
			if !slices.Contains(bind.GetAliases(), alias) {
				bind.Aliases = append(bind.Aliases, alias)
			}
		}
	}

	if bind != nil && !slices.Contains(bind.GetAliases(), request.GetName()) {
		bind.Aliases = append(bind.Aliases, request.GetName())
	}

	return bind
}

func BindEnvironmentNetwork(request *velez_api.CreateSmerd_Request) {
	if request.GetSettings() == nil {
		request.Settings = &velez_api.Container_Settings{}
	}

	bind := EnvironmentNetworkBind(request)
	if bind == nil {
		bind = &velez_api.NetworkBind{NetworkName: env.VervNetwork, Aliases: []string{request.GetName()}}
	}

	networks := request.GetSettings().GetNetwork()

	request.Settings.Network = slices.DeleteFunc(networks, func(existing *velez_api.NetworkBind) bool {
		return existing.GetNetworkName() == env.VervNetwork
	})
	request.Settings.Network = append(request.Settings.Network, bind)
}
