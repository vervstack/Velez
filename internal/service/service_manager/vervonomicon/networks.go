package vervonomicon

import (
	"maps"
	"path"
	"slices"

	"go.redsock.ru/rerrors"
	"gopkg.in/yaml.v3"

	verv "go.vervstack.ru/Velez/internal/domain/vervonomicon"
)

// WithNetworks returns a copy of the descriptor files with the deployment's
// networks list replaced by networks. Same node-level editing rationale as
// WithImage: comments and unrelated keys in the deployment yaml survive.
func WithNetworks(files map[string][]byte, environment string, networks []verv.Network) (map[string][]byte, error) {
	descriptor, err := MergeEnvironment(files, environment)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	filename := resolvePath(descriptor.Index.Deployment, defaultDeploymentFile)
	if environment != "" {
		filename = path.Join(environment, filename)
	}

	var document yaml.Node

	if raw, ok := files[filename]; ok {
		err = yaml.Unmarshal(raw, &document)
		if err != nil {
			return nil, rerrors.Wrap(err, "error parsing deployment yaml")
		}
	}

	if len(document.Content) == 0 {
		document = yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{{Kind: yaml.MappingNode, Tag: yamlMapTag}}}
	}

	root := document.Content[0]
	if root.Kind != yaml.MappingNode {
		return nil, rerrors.New("deployment yaml must be a mapping")
	}

	var listNode yaml.Node

	encodedList, err := yaml.Marshal(networks)
	if err != nil {
		return nil, rerrors.Wrap(err, "error encoding networks list")
	}

	err = yaml.Unmarshal(encodedList, &listNode)
	if err != nil {
		return nil, rerrors.Wrap(err, "error parsing encoded networks list")
	}

	networksNode := yamlMappingValue(root, "networks")
	if networksNode == nil {
		root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: yamlStringTag, Value: "networks"})
		root.Content = append(root.Content, listNode.Content[0])
	} else {
		*networksNode = *listNode.Content[0]
	}

	encoded, err := yaml.Marshal(&document)
	if err != nil {
		return nil, rerrors.Wrap(err, "error encoding deployment yaml")
	}

	result := maps.Clone(files)

	result[filename] = encoded

	return result, nil
}

// UpsertNetwork returns networks with entry added or, when an entry with the
// same type and name exists, its aliases replaced.
func UpsertNetwork(networks []verv.Network, entry verv.Network) []verv.Network {
	out := slices.Clone(networks)

	for i, existing := range out {
		if existing.Type == entry.Type && existing.Name == entry.Name {
			out[i].Aliases = entry.Aliases

			return out
		}
	}

	return append(out, entry)
}

// RemoveNetwork returns networks without the entry of the given type and name.
func RemoveNetwork(networks []verv.Network, networkType verv.NetworkType, name string) []verv.Network {
	return slices.DeleteFunc(slices.Clone(networks), func(existing verv.Network) bool {
		return existing.Type == networkType && existing.Name == name
	})
}
