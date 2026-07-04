package krm

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// LoadYAML reads a YAML file into a Node tree
func LoadYAML(path string) (*yaml.Node, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var node yaml.Node
	decoder := yaml.NewDecoder(f)
	if err := decoder.Decode(&node); err != nil {
		return nil, err
	}
	return &node, nil
}

// SaveYAML writes the Node tree back to a file
func SaveYAML(path string, node *yaml.Node) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	encoder := yaml.NewEncoder(f)
	encoder.SetIndent(2)
	return encoder.Encode(node)
}

// SetLabel adds or updates a label in metadata.labels
func SetLabel(root *yaml.Node, key, value string) error {
	labelsMap, err := ensureLabelsMap(root)
	if err != nil {
		return err
	}

	// Update existing or Append
	for i := 0; i < len(labelsMap.Content); i += 2 {
		if labelsMap.Content[i].Value == key {
			labelsMap.Content[i+1].Value = value
			return nil
		}
	}

	// Key not found, append
	labelsMap.Content = append(labelsMap.Content,
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key},
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value},
	)
	return nil
}

// RemoveLabel removes a label from metadata.labels
func RemoveLabel(root *yaml.Node, key string) error {
	labelsMap, err := findLabelsMap(root)
	if err != nil {
		return nil // Not found, nothing to do (ignoring error? or checking specific error?)
		// If metadata or labels don't exist, we can't remove anything, so consider success.
	}
	if labelsMap == nil {
		return nil
	}

	newContent := make([]*yaml.Node, 0, len(labelsMap.Content))
	found := false
	for i := 0; i < len(labelsMap.Content); i += 2 {
		if labelsMap.Content[i].Value == key {
			found = true
			continue // skip key and value
		}
		newContent = append(newContent, labelsMap.Content[i], labelsMap.Content[i+1])
	}
	labelsMap.Content = newContent

	if !found {
		return fmt.Errorf("label %q not found", key)
	}
	return nil
}

// SetField sets a scalar value at the given dot-notation path
// Currently supports simple scalar updates. Creating intermediate maps is complex but implemented minimally.
func SetField(root *yaml.Node, path string, value string) error {
	parts := strings.Split(path, ".")
	current := getDocNode(root)

	for i, part := range parts {
		if current.Kind != yaml.MappingNode {
			return fmt.Errorf("node at %s is not a mapping", strings.Join(parts[:i], "."))
		}

		// Find key
		var next *yaml.Node
		for j := 0; j < len(current.Content); j += 2 {
			if current.Content[j].Value == part {
				next = current.Content[j+1]
				break
			}
		}

		if i == len(parts)-1 {
			// Last part: set value
			if next != nil {
				// Update existing
				next.Value = value
				next.Tag = inferTag(value)
			} else {
				// Create new key-value
				keyNode := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: part}
				valNode := &yaml.Node{Kind: yaml.ScalarNode, Tag: inferTag(value), Value: value}
				current.Content = append(current.Content, keyNode, valNode)
			}
		} else {
			// Intermediate part: find or create map
			if next == nil {
				// Create new mapping
				keyNode := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: part}
				next = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
				current.Content = append(current.Content, keyNode, next)
			}
			current = next
		}
	}
	return nil
}

// Helpers

func getDocNode(root *yaml.Node) *yaml.Node {
	if root.Kind == yaml.DocumentNode {
		if len(root.Content) > 0 {
			return root.Content[0]
		}
	}
	return root
}

func ensureLabelsMap(root *yaml.Node) (*yaml.Node, error) {
	doc := getDocNode(root)
	if doc.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("root is not a mapping node")
	}

	metadata, err := ensureMapKey(doc, "metadata")
	if err != nil {
		return nil, err
	}

	labels, err := ensureMapKey(metadata, "labels")
	if err != nil {
		return nil, err
	}

	return labels, nil
}

func findLabelsMap(root *yaml.Node) (*yaml.Node, error) {
	doc := getDocNode(root)
	metadata := findMapKey(doc, "metadata")
	if metadata == nil {
		return nil, nil
	}
	labels := findMapKey(metadata, "labels")
	return labels, nil
}

func ensureMapKey(mapNode *yaml.Node, key string) (*yaml.Node, error) {
	for i := 0; i < len(mapNode.Content); i += 2 {
		if mapNode.Content[i].Value == key {
			return mapNode.Content[i+1], nil
		}
	}

	// Create
	keyNode := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}
	valNode := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	mapNode.Content = append(mapNode.Content, keyNode, valNode)
	return valNode, nil
}

func findMapKey(mapNode *yaml.Node, key string) *yaml.Node {
	for i := 0; i < len(mapNode.Content); i += 2 {
		if mapNode.Content[i].Value == key {
			return mapNode.Content[i+1]
		}
	}
	return nil
}

func inferTag(val string) string {
	if _, err := strconv.ParseBool(val); err == nil {
		return "!!bool"
	}
	if _, err := strconv.ParseInt(val, 10, 64); err == nil {
		return "!!int"
	}
	if _, err := strconv.ParseFloat(val, 64); err == nil {
		return "!!float"
	}
	return "!!str"
}

// Encode just primarily for debugging
func Encode(w io.Writer, node *yaml.Node) error {
	enc := yaml.NewEncoder(w)
	enc.SetIndent(2)
	return enc.Encode(node)
}
