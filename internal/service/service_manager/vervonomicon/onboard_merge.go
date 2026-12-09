package vervonomicon

import (
	"maps"
	"path"
	"slices"

	"go.redsock.ru/rerrors"
	"gopkg.in/yaml.v3"

	verv "go.vervstack.ru/Velez/internal/domain/vervonomicon"
)

const (
	onboardAppKey = "app"
)

// MergeOnboardDeployment preserves the existing descriptor and merges the
// observed container's deployment entries into the selected environment.
func MergeOnboardDeployment(
	files map[string][]byte, environment string, observed verv.Descriptor,
) (map[string][]byte, error) {
	current, err := MergeEnvironment(files, environment)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	mergedEnv := map[string]verv.EnvEntry{}
	if current.Deployment.Env != nil {
		maps.Copy(mergedEnv, *current.Deployment.Env)
	}

	if observed.Deployment.Env != nil {
		maps.Copy(mergedEnv, *observed.Deployment.Env)
	}

	files, err = WithEnv(files, environment, mergedEnv)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	networks := slices.Clone(current.Deployment.Networks)
	for _, network := range observed.Deployment.Networks {
		networks = UpsertNetwork(networks, network)
	}

	files, err = WithNetworks(files, environment, networks)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	published := []verv.PublishedPort{}
	if current.Deployment.Published != nil {
		published = slices.Clone(*current.Deployment.Published)
	}

	if observed.Deployment.Published != nil {
		for _, entry := range *observed.Deployment.Published {
			published = slices.DeleteFunc(published, func(old verv.PublishedPort) bool {
				return old.Container == entry.Container && old.Proto == entry.Proto
			})
			published = append(published, entry)
		}
	}

	files, err = WithPublished(files, environment, published)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	volumes := slices.Clone(current.Deployment.App.Volumes)
	for _, entry := range observed.Deployment.App.Volumes {
		volumes = slices.DeleteFunc(volumes, func(old verv.VolumeMount) bool { return old.Path == entry.Path })
		volumes = append(volumes, entry)
	}

	var volumesNode yaml.Node

	err = volumesNode.Encode(volumes)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	files, err = withAppField(files, environment, "volumes", &volumesNode)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	var commandNode yaml.Node

	err = commandNode.Encode(observed.Deployment.App.Command)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	return withAppField(files, environment, "command", &commandNode)
}

func withAppField(files map[string][]byte, environment, key string, value *yaml.Node) (map[string][]byte, error) {
	descriptor, err := MergeEnvironment(files, environment)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	filename := resolvePath(descriptor.Index.Deployment, defaultDeploymentFile)
	if environment != "" {
		filename = path.Join(environment, filename)
	}

	var doc yaml.Node

	if raw, ok := files[filename]; ok {
		err = yaml.Unmarshal(raw, &doc)
		if err != nil {
			return nil, rerrors.Wrap(err)
		}
	}

	if len(doc.Content) == 0 {
		doc = yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{{Kind: yaml.MappingNode, Tag: yamlMapTag}}}
	}

	root := doc.Content[0]
	app := yamlMappingValue(root, onboardAppKey)

	if app == nil {
		app = &yaml.Node{Kind: yaml.MappingNode, Tag: yamlMapTag}
		root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: yamlStringTag, Value: onboardAppKey}, app)
	}

	current := yamlMappingValue(app, key)
	if current == nil {
		app.Content = append(app.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: yamlStringTag, Value: key}, value)
	} else {
		*current = *value
	}

	raw, err := yaml.Marshal(&doc)
	if err != nil {
		return nil, rerrors.Wrap(err)
	}

	result := maps.Clone(files)

	result[filename] = raw

	return result, nil
}
