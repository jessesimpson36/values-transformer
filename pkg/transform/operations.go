package transform

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
	"text/template"

	yamlpath "github.com/jessebot/values-transform/pkg/yaml"
	"gopkg.in/yaml.v3"
)

// applyMove moves a value from one path to another.
// If the target already exists in originalUserValues, it skips with a warning.
// Falls back to defaults if the source path is not in root.
func applyMove(root, originalUserValues, defaults *yaml.Node, r *Rule) ApplyResult {
	fromPath := r.FromPath()
	toPath := r.To

	// Check if target already exists in the user's original values
	if yamlpath.Exists(originalUserValues, toPath) {
		return ApplyResult{
			Skipped: true,
			Detail:  fmt.Sprintf("target %q already exists in user values, skipping", toPath),
		}
	}

	// Get the source value, falling back to defaults
	srcNode, fromDefaults := getWithFallback(root, defaults, fromPath)
	if srcNode == nil {
		return ApplyResult{
			NotFound: true,
			Detail:   fmt.Sprintf("source path %q not found", fromPath),
		}
	}

	// If the value only exists in defaults (user never set it), skip the move —
	// there's nothing user-specific to migrate.
	if fromDefaults {
		// Clean up: remove the default value that getWithFallback inserted into root
		yamlpath.Delete(root, fromPath)
		return ApplyResult{
			NotFound: true,
			Detail:   fmt.Sprintf("source path %q only found in defaults, skipping", fromPath),
		}
	}

	// Clone the node to preserve comments, then set at new location
	cloned := yamlpath.Clone(srcNode)
	if _, err := yamlpath.Set(root, toPath, cloned); err != nil {
		return ApplyResult{
			Err: fmt.Errorf("setting %q: %w", toPath, err),
		}
	}

	// Remove from old location
	yamlpath.Delete(root, fromPath)

	return ApplyResult{
		Applied: true,
		Detail:  fmt.Sprintf("%s -> %s", fromPath, toPath),
	}
}

// applyDelete removes a key from the tree.
func applyDelete(root *yaml.Node, r *Rule) ApplyResult {
	path := r.Path

	removed := yamlpath.Delete(root, path)
	if removed == nil {
		return ApplyResult{
			NotFound: true,
			Detail:   fmt.Sprintf("path %q not found, nothing to delete", path),
		}
	}

	return ApplyResult{
		Applied: true,
		Detail:  fmt.Sprintf("deleted %s", path),
	}
}

// applyRetype changes the type of a scalar value.
// Falls back to defaults if the path is not in root.
func applyRetype(root, defaults *yaml.Node, r *Rule) ApplyResult {
	path := r.Path

	node, _ := getWithFallback(root, defaults, path)
	if node == nil {
		return ApplyResult{
			NotFound: true,
			Detail:   fmt.Sprintf("path %q not found", path),
		}
	}

	if node.Kind != yaml.ScalarNode {
		return ApplyResult{
			Err: fmt.Errorf("path %q is not a scalar value (kind=%d), cannot retype", path, node.Kind),
		}
	}

	oldValue := node.Value
	targetType := TargetType(r.ToType)

	switch targetType {
	case TargetInt:
		_, err := strconv.ParseInt(oldValue, 10, 64)
		if err != nil {
			return ApplyResult{
				Err: fmt.Errorf("cannot convert %q to int: %w", oldValue, err),
			}
		}
		node.Tag = "!!int"
		node.Style = 0 // remove any quoting

	case TargetFloat:
		_, err := strconv.ParseFloat(oldValue, 64)
		if err != nil {
			return ApplyResult{
				Err: fmt.Errorf("cannot convert %q to float: %w", oldValue, err),
			}
		}
		node.Tag = "!!float"
		node.Style = 0

	case TargetBool:
		lower := strings.ToLower(oldValue)
		switch lower {
		case "true", "yes", "on", "1":
			node.Value = "true"
		case "false", "no", "off", "0":
			node.Value = "false"
		default:
			return ApplyResult{
				Err: fmt.Errorf("cannot convert %q to bool", oldValue),
			}
		}
		node.Tag = "!!bool"
		node.Style = 0

	case TargetString:
		node.Tag = "!!str"
		// Keep the value as-is, just ensure it's typed as string

	default:
		return ApplyResult{
			Err: fmt.Errorf("unknown target type %q", targetType),
		}
	}

	return ApplyResult{
		Applied: true,
		Detail:  fmt.Sprintf("%s: %q retyped to %s", path, oldValue, targetType),
	}
}

// applyMapValues maps discrete old values to new values.
// Falls back to defaults if the path is not in root.
func applyMapValues(root, defaults *yaml.Node, r *Rule) ApplyResult {
	path := r.Path
	if path == "" {
		path = r.FromPath()
	}

	node, _ := getWithFallback(root, defaults, path)
	if node == nil {
		return ApplyResult{
			NotFound: true,
			Detail:   fmt.Sprintf("path %q not found", path),
		}
	}

	if node.Kind != yaml.ScalarNode {
		return ApplyResult{
			Err: fmt.Errorf("path %q is not a scalar value, cannot map", path),
		}
	}

	newVal, ok := r.Mapping[node.Value]
	if !ok {
		return ApplyResult{
			Skipped: true,
			Detail:  fmt.Sprintf("value %q at %s not in mapping, leaving unchanged", node.Value, path),
		}
	}

	oldVal := node.Value
	node.Value = newVal

	return ApplyResult{
		Applied: true,
		Detail:  fmt.Sprintf("%s: %q -> %q", path, oldVal, newVal),
	}
}

// applyTemplate computes a new value using a Go template.
// Falls back to defaults for source paths not in root.
func applyTemplate(root, originalUserValues, defaults *yaml.Node, r *Rule) ApplyResult {
	toPath := r.To

	// Check if target already exists in user's original values
	if yamlpath.Exists(originalUserValues, toPath) {
		return ApplyResult{
			Skipped: true,
			Detail:  fmt.Sprintf("target %q already exists in user values, skipping", toPath),
		}
	}

	// Resolve source paths, falling back to defaults as needed
	fromPaths := r.FromPaths()
	anyFound := false
	for _, p := range fromPaths {
		node, _ := getWithFallback(root, defaults, p)
		if node != nil {
			anyFound = true
		}
	}
	if !anyFound {
		return ApplyResult{
			NotFound: true,
			Detail:   fmt.Sprintf("none of the source paths %v found", fromPaths),
		}
	}

	// Build a flat map of all values for the template
	flatValues := yamlpath.FlattenToMap(root)

	// Also provide a structured .Values map
	structuredValues, err := yamlpath.ToMap(root)
	if err != nil {
		return ApplyResult{
			Err: fmt.Errorf("building template context: %w", err),
		}
	}

	tmplData := map[string]interface{}{
		"Values": flatValues,
		"V":      structuredValues,
	}

	// Parse and execute the template
	tmpl, err := template.New("rule").Parse(r.Template)
	if err != nil {
		return ApplyResult{
			Err: fmt.Errorf("parsing template: %w", err),
		}
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, tmplData); err != nil {
		return ApplyResult{
			Err: fmt.Errorf("executing template: %w", err),
		}
	}

	result := buf.String()

	// Set the computed value
	newNode := &yaml.Node{
		Kind:  yaml.ScalarNode,
		Tag:   "!!str",
		Value: result,
	}
	if _, err := yamlpath.Set(root, toPath, newNode); err != nil {
		return ApplyResult{
			Err: fmt.Errorf("setting %q: %w", toPath, err),
		}
	}

	// Optionally remove source paths that are no longer needed
	// (only if they differ from the target path)
	for _, p := range fromPaths {
		if p != toPath {
			yamlpath.Delete(root, p)
		}
	}

	return ApplyResult{
		Applied: true,
		Detail:  fmt.Sprintf("template -> %s = %q", toPath, result),
	}
}

// applyMergeToList collects scalar values from multiple source paths and
// combines them into a YAML sequence (list) at the target path.
// Missing source paths are silently skipped. Source paths are deleted after merging.
// Falls back to defaults for source paths not in root.
func applyMergeToList(root, originalUserValues, defaults *yaml.Node, r *Rule) ApplyResult {
	toPath := r.To

	// Conflict check
	if yamlpath.Exists(originalUserValues, toPath) {
		return ApplyResult{
			Skipped: true,
			Detail:  fmt.Sprintf("target %q already exists in user values, skipping", toPath),
		}
	}

	// Collect scalar values from each source path, falling back to defaults
	fromPaths := r.FromPaths()
	var items []*yaml.Node
	var collected []string
	for _, p := range fromPaths {
		node, _ := getWithFallback(root, defaults, p)
		if node == nil {
			continue
		}
		if node.Kind == yaml.ScalarNode {
			items = append(items, yamlpath.Clone(node))
			collected = append(collected, node.Value)
		}
	}

	if len(items) == 0 {
		return ApplyResult{
			NotFound: true,
			Detail:   fmt.Sprintf("none of the source paths %v found", fromPaths),
		}
	}

	// Build sequence node
	seqNode := &yaml.Node{
		Kind:    yaml.SequenceNode,
		Tag:     "!!seq",
		Content: items,
	}

	if _, err := yamlpath.Set(root, toPath, seqNode); err != nil {
		return ApplyResult{
			Err: fmt.Errorf("setting %q: %w", toPath, err),
		}
	}

	// Delete source paths
	for _, p := range fromPaths {
		yamlpath.Delete(root, p)
	}

	return ApplyResult{
		Applied: true,
		Detail:  fmt.Sprintf("merged %v -> %s = %v", fromPaths, toPath, collected),
	}
}

// applyNotify checks if a path exists in the user's values and, if so,
// emits a warning with the rule's message. This is used to alert users
// about new options they need to configure manually.
// It never modifies the document.
func applyNotify(originalUserValues *yaml.Node, r *Rule) ApplyResult {
	path := r.Path

	if !yamlpath.Exists(originalUserValues, path) {
		return ApplyResult{
			NotFound: true,
			Detail:   fmt.Sprintf("path %q not set by user, notification skipped", path),
		}
	}

	return ApplyResult{
		Skipped: true,
		Detail:  r.Message,
	}
}

// applySetDefault sets a path to a specific value if the user hasn't already
// set it. This is used when a new chart version changes a default (e.g., a
// component that was enabled by default is now disabled) and you want to
// ensure existing users keep their effective configuration.
func applySetDefault(root, originalUserValues *yaml.Node, r *Rule) ApplyResult {
	path := r.Path

	// If the user already has this path set, leave it alone
	if yamlpath.Exists(originalUserValues, path) {
		return ApplyResult{
			Skipped: true,
			Detail:  fmt.Sprintf("path %q already set by user, leaving unchanged", path),
		}
	}

	// Clone the value node from the rule and set it
	cloned := yamlpath.Clone(&r.Value)
	if _, err := yamlpath.Set(root, path, cloned); err != nil {
		return ApplyResult{
			Err: fmt.Errorf("setting %q: %w", path, err),
		}
	}

	return ApplyResult{
		Applied: true,
		Detail:  fmt.Sprintf("%s set to %s", path, r.Value.Value),
	}
}

// ApplyResult describes the outcome of applying a single rule.
type ApplyResult struct {
	Applied  bool
	Skipped  bool
	NotFound bool
	Err      error
	Detail   string
}
