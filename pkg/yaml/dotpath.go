// Package yamlpath provides operations on yaml.Node trees using dot-notation paths.
// All operations work directly on the yaml.Node tree to preserve comments and formatting.
package yamlpath

import (
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

// Get retrieves the yaml.Node at the given dot-separated path.
// Returns nil if the path does not exist.
func Get(root *yaml.Node, path string) *yaml.Node {
	if path == "" {
		return nil
	}
	node := resolve(root)
	if node == nil {
		return nil
	}
	parts := splitPath(path)
	return getNode(node, parts)
}

// Set sets the value at the given dot-separated path, creating intermediate
// mapping nodes as needed. If the path already exists, the node at that path
// is replaced. Returns the previous node at that path (or nil if it didn't exist).
func Set(root *yaml.Node, path string, value *yaml.Node) (*yaml.Node, error) {
	node := resolve(root)
	if node == nil {
		return nil, fmt.Errorf("root node is nil")
	}
	if node.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("root node is not a mapping (kind=%d)", node.Kind)
	}
	parts := splitPath(path)
	if len(parts) == 0 {
		return nil, fmt.Errorf("empty path")
	}
	return setNode(node, parts, value)
}

// Delete removes the key at the given dot-separated path.
// Returns the removed node, or nil if the path did not exist.
func Delete(root *yaml.Node, path string) *yaml.Node {
	node := resolve(root)
	if node == nil {
		return nil
	}
	parts := splitPath(path)
	if len(parts) == 0 {
		return nil
	}
	return deleteNode(node, parts)
}

// Exists returns true if the given dot-separated path exists in the tree.
func Exists(root *yaml.Node, path string) bool {
	return Get(root, path) != nil
}

// Clone performs a deep copy of a yaml.Node and all its children.
func Clone(node *yaml.Node) *yaml.Node {
	if node == nil {
		return nil
	}
	cp := &yaml.Node{
		Kind:        node.Kind,
		Style:       node.Style,
		Tag:         node.Tag,
		Value:       node.Value,
		Anchor:      node.Anchor,
		Alias:       node.Alias, // shallow alias copy
		HeadComment: node.HeadComment,
		LineComment: node.LineComment,
		FootComment: node.FootComment,
		Line:        node.Line,
		Column:      node.Column,
	}
	if len(node.Content) > 0 {
		cp.Content = make([]*yaml.Node, len(node.Content))
		for i, child := range node.Content {
			cp.Content[i] = Clone(child)
		}
	}
	return cp
}

// ToMap converts a yaml.Node tree into a map[string]interface{} for use in
// Go template execution. This is a lossy conversion (comments are lost).
func ToMap(root *yaml.Node) (map[string]interface{}, error) {
	node := resolve(root)
	if node == nil {
		return nil, nil
	}
	var result map[string]interface{}
	// Re-encode the node to YAML bytes and decode into a map.
	data, err := yaml.Marshal(node)
	if err != nil {
		return nil, fmt.Errorf("marshal node: %w", err)
	}
	if err := yaml.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("unmarshal to map: %w", err)
	}
	return result, nil
}

// FlattenToMap converts a yaml.Node tree into a flat map with dot-notation keys.
// e.g. {"server.host": "localhost", "server.port": "8080"}
// Only leaf (scalar) values are included.
func FlattenToMap(root *yaml.Node) map[string]string {
	result := make(map[string]string)
	node := resolve(root)
	if node == nil {
		return result
	}
	flattenNode(node, "", result)
	return result
}

// StripComments recursively clears all HeadComment, LineComment, and FootComment
// fields on a yaml.Node tree. This is used to remove comments from chart default
// files before merging, so that only user comments survive in the output.
func StripComments(node *yaml.Node) {
	if node == nil {
		return
	}
	node.HeadComment = ""
	node.LineComment = ""
	node.FootComment = ""
	for _, child := range node.Content {
		StripComments(child)
	}
}

// PruneEmptyMappings recursively removes mapping nodes that have no children.
// This cleans up empty parent nodes left behind after moves/deletes.
// e.g., if all keys under "image:" were moved, the empty "image: {}" is removed.
func PruneEmptyMappings(root *yaml.Node) {
	node := resolve(root)
	if node == nil {
		return
	}
	pruneEmpty(node)
}

// pruneEmpty recursively removes empty mapping children from a mapping node.
// Returns true if the node itself is an empty mapping (so the caller can remove it).
func pruneEmpty(node *yaml.Node) bool {
	if node.Kind != yaml.MappingNode {
		return false
	}

	// First, recurse into all child values
	for i := 1; i < len(node.Content); i += 2 {
		pruneEmpty(node.Content[i])
	}

	// Then, remove any key-value pairs where the value is an empty mapping
	i := 0
	for i < len(node.Content)-1 {
		val := node.Content[i+1]
		if val.Kind == yaml.MappingNode && len(val.Content) == 0 {
			node.Content = append(node.Content[:i], node.Content[i+2:]...)
		} else {
			i += 2
		}
	}

	return len(node.Content) == 0
}

// --- internal helpers ---

// resolve unwraps a DocumentNode to get its first content node.
func resolve(node *yaml.Node) *yaml.Node {
	if node == nil {
		return nil
	}
	if node.Kind == yaml.DocumentNode {
		if len(node.Content) == 0 {
			return nil
		}
		return node.Content[0]
	}
	return node
}

// splitPath splits a dot-separated path into parts.
// Handles empty strings gracefully.
func splitPath(path string) []string {
	if path == "" {
		return nil
	}
	return strings.Split(path, ".")
}

// getNode walks the yaml.Node tree following the given path parts.
func getNode(node *yaml.Node, parts []string) *yaml.Node {
	if len(parts) == 0 {
		return node
	}
	if node.Kind != yaml.MappingNode {
		return nil
	}
	key := parts[0]
	for i := 0; i < len(node.Content)-1; i += 2 {
		if node.Content[i].Value == key {
			return getNode(node.Content[i+1], parts[1:])
		}
	}
	return nil
}

// setNode sets a value at the path, creating intermediate mappings as needed.
func setNode(node *yaml.Node, parts []string, value *yaml.Node) (*yaml.Node, error) {
	key := parts[0]

	if len(parts) == 1 {
		// Find existing key and replace
		for i := 0; i < len(node.Content)-1; i += 2 {
			if node.Content[i].Value == key {
				old := node.Content[i+1]
				node.Content[i+1] = value
				return old, nil
			}
		}
		// Key doesn't exist -- append
		keyNode := &yaml.Node{
			Kind:  yaml.ScalarNode,
			Tag:   "!!str",
			Value: key,
		}
		node.Content = append(node.Content, keyNode, value)
		return nil, nil
	}

	// Intermediate key -- find or create mapping
	for i := 0; i < len(node.Content)-1; i += 2 {
		if node.Content[i].Value == key {
			child := node.Content[i+1]
			if child.Kind != yaml.MappingNode {
				return nil, fmt.Errorf("path element %q exists but is not a mapping", key)
			}
			return setNode(child, parts[1:], value)
		}
	}

	// Create intermediate mapping
	child := &yaml.Node{
		Kind: yaml.MappingNode,
		Tag:  "!!map",
	}
	keyNode := &yaml.Node{
		Kind:  yaml.ScalarNode,
		Tag:   "!!str",
		Value: key,
	}
	node.Content = append(node.Content, keyNode, child)
	return setNode(child, parts[1:], value)
}

// deleteNode removes the key at the path.
func deleteNode(node *yaml.Node, parts []string) *yaml.Node {
	if node.Kind != yaml.MappingNode {
		return nil
	}
	key := parts[0]

	if len(parts) == 1 {
		for i := 0; i < len(node.Content)-1; i += 2 {
			if node.Content[i].Value == key {
				removed := node.Content[i+1]
				// Remove the key-value pair (2 elements)
				node.Content = append(node.Content[:i], node.Content[i+2:]...)
				return removed
			}
		}
		return nil
	}

	// Recurse into child mapping
	for i := 0; i < len(node.Content)-1; i += 2 {
		if node.Content[i].Value == key {
			return deleteNode(node.Content[i+1], parts[1:])
		}
	}
	return nil
}

// flattenNode recursively flattens a yaml.Node tree into dot-notation keys.
func flattenNode(node *yaml.Node, prefix string, result map[string]string) {
	if node.Kind == yaml.MappingNode {
		for i := 0; i < len(node.Content)-1; i += 2 {
			k := node.Content[i].Value
			v := node.Content[i+1]
			newPrefix := k
			if prefix != "" {
				newPrefix = prefix + "." + k
			}
			flattenNode(v, newPrefix, result)
		}
		return
	}
	if node.Kind == yaml.ScalarNode {
		result[prefix] = node.Value
	}
}
