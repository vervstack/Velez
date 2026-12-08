package vervonomicon

import (
	"maps"
	"path"

	"go.redsock.ru/rerrors"
	"gopkg.in/yaml.v3"
)

const (
	yamlStringTag = "!!str"
	yamlMapTag    = "!!map"
)

// WithImage returns a copy of the descriptor files with the desired app image changed.
func WithImage(files map[string][]byte, environment, image string) (map[string][]byte, error) {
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

	app := yamlMappingValue(root, "app")
	if app == nil {
		app = &yaml.Node{Kind: yaml.MappingNode, Tag: yamlMapTag}
		root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: yamlStringTag, Value: "app"}, app)
	}

	if app.Kind != yaml.MappingNode {
		return nil, rerrors.New("deployment app must be a mapping")
	}

	imageNode := yamlMappingValue(app, "image")
	if imageNode == nil {
		imageNode = &yaml.Node{}
		app.Content = append(app.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: yamlStringTag, Value: "image"}, imageNode)
	}

	*imageNode = yaml.Node{Kind: yaml.ScalarNode, Tag: yamlStringTag, Value: image}

	encoded, err := yaml.Marshal(&document)
	if err != nil {
		return nil, rerrors.Wrap(err, "error encoding deployment yaml")
	}

	result := maps.Clone(files)

	result[filename] = encoded

	return result, nil
}

func yamlMappingValue(node *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			return node.Content[i+1]
		}
	}

	return nil
}
