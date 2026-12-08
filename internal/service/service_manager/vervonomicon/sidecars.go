package vervonomicon

import (
	"sort"
	"strings"

	"github.com/docker/docker/api/types/container"
	"go.redsock.ru/rerrors"
	"gopkg.in/yaml.v3"

	"go.vervstack.ru/Velez/internal/clients/node_clients/docker/dockerutils/network_owner"
	verv "go.vervstack.ru/Velez/internal/domain/vervonomicon"
	"go.vervstack.ru/Velez/internal/patterns"
)

// NetworkGroup returns the host and all members of the app's network namespace.
func NetworkGroup(containers []container.Summary, appId string) (container.Summary, []container.Summary, error) {
	owners := network_owner.OwnerIds(containers)
	hostId := appId

	if ownerId, isJoined := owners[appId]; isJoined {
		hostId = ownerId
	}

	var (
		host    container.Summary
		members []container.Summary
	)

	for _, current := range containers {
		if current.ID == hostId {
			host = current
		}

		if current.ID != appId && (current.ID == hostId || owners[current.ID] == hostId) {
			members = append(members, current)
		}
	}

	if host.ID == "" || len(host.Names) == 0 {
		return container.Summary{}, nil, rerrors.New("network namespace host not found")
	}

	return host, members, nil
}

// WithSidecarGroup writes the network namespace owner and inspected group to a descriptor.
func WithSidecarGroup(
	files map[string][]byte, hostName string, members []container.InspectResponse, variables map[string]string,
) (map[string][]byte, error) {
	sidecars := make([]verv.Sidecar, 0, len(members))
	for _, member := range members {
		if member.ContainerJSONBase == nil || member.Config == nil {
			return nil, rerrors.New("sidecar inspect has no metadata or config")
		}

		name := strings.TrimPrefix(member.Name, "/")
		role := verv.SidecarRoleMember

		if name == hostName {
			role = verv.SidecarRoleHost
		}

		env := EnvFromInspect(member.Config.Env, variables)
		sidecar := verv.Sidecar{Name: name, Image: member.Config.Image, Role: role, Env: env}

		if strings.HasSuffix(name, "-"+patterns.TailscaleSidecarSuffix) {
			delete(sidecar.Env, "TS_AUTHKEY")

			vcn := &verv.SidecarVcn{}

			for _, entry := range member.Config.Env {
				key, value, _ := strings.Cut(entry, "=")
				switch key {
				case "TS_HOSTNAME":
					vcn.Hostname = value
				case "TS_EXTRA_ARGS":
					for arg := range strings.FieldsSeq(value) {
						if loginServer, ok := strings.CutPrefix(arg, "--login-server="); ok {
							vcn.LoginServer = loginServer
						}
					}
				}
			}

			sidecar.Vcn = vcn
		}

		sidecars = append(sidecars, sidecar)
	}

	sort.Slice(sidecars, func(i, j int) bool { return sidecars[i].Name < sidecars[j].Name })

	var hostNode, sidecarsNode yaml.Node

	err := hostNode.Encode(hostName)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	err = sidecarsNode.Encode(sidecars)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	files, err = withDeploymentNode(files, "", "network_host", &hostNode)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return withDeploymentNode(files, "", "sidecars", &sidecarsNode)
}

func WithSidecars(files map[string][]byte, environment string, sidecars []verv.Sidecar) (map[string][]byte, error) {
	var node yaml.Node

	err := node.Encode(sidecars)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return withDeploymentNode(files, environment, "sidecars", &node)
}

func WithNetworkHost(files map[string][]byte, environment, host string) (map[string][]byte, error) {
	var node yaml.Node

	err := node.Encode(host)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return withDeploymentNode(files, environment, "network_host", &node)
}
