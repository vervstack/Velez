package vervonomicon

import (
	"maps"
	"path"

	"go.redsock.ru/rerrors"
	"gopkg.in/yaml.v3"

	verv "go.vervstack.ru/Velez/internal/domain/vervonomicon"
)

func WithEnv(files map[string][]byte, environment string, env map[string]verv.EnvEntry) (map[string][]byte, error) {
	var node yaml.Node

	err := node.Encode(env)
	if err != nil {
		return nil, rerrors.Wrap(err, "error encoding env")
	}

	return withDeploymentNode(files, environment, "env", &node)
}

func WithPublished(
	files map[string][]byte, environment string, published []verv.PublishedPort,
) (map[string][]byte, error) {
	var node yaml.Node

	err := node.Encode(published)
	if err != nil {
		return nil, rerrors.Wrap(err, "error encoding published ports")
	}

	return withDeploymentNode(files, environment, "published", &node)
}

func withDeploymentNode(files map[string][]byte, environment, key string, value *yaml.Node) (map[string][]byte, error) {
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
		root := &yaml.Node{Kind: yaml.MappingNode, Tag: yamlMapTag}

		document = yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{root}}
	}

	root := document.Content[0]
	if root.Kind != yaml.MappingNode {
		return nil, rerrors.New("deployment yaml must be a mapping")
	}

	existing := yamlMappingValue(root, key)
	if existing == nil {
		root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: yamlStringTag, Value: key}, value)
	} else {
		*existing = *value
	}

	encoded, err := yaml.Marshal(&document)
	if err != nil {
		return nil, rerrors.Wrap(err, "error encoding deployment yaml")
	}

	result := maps.Clone(files)

	result[filename] = encoded

	return result, nil
}

func WithDependencies(files map[string][]byte, environment string, dependencies []string) (map[string][]byte, error) {
	if dependencies == nil {
		dependencies = []string{}
	}

	var node yaml.Node

	err := node.Encode(dependencies)
	if err != nil {
		return nil, rerrors.Wrap(err, "error encoding dependencies")
	}

	return withDeploymentNode(files, environment, "dependencies", &node)
}
