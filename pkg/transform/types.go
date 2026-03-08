package transform

import (
	"gopkg.in/yaml.v3"
)

// RuleType identifies the kind of transformation.
type RuleType string

const (
	RuleMove        RuleType = "move"
	RuleDelete      RuleType = "delete"
	RuleRetype      RuleType = "retype"
	RuleMapValues   RuleType = "map-values"
	RuleTemplate    RuleType = "template"
	RuleMergeToList RuleType = "merge-to-list"
	RuleNotify      RuleType = "notify"
	RuleSetDefault  RuleType = "set-default"
)

// Rule represents a single transformation rule.
type Rule struct {
	// Type is the kind of transformation.
	Type RuleType `yaml:"type"`

	// Description is a human-readable explanation of why this rule exists.
	Description string `yaml:"description,omitempty"`

	// --- move ---
	// From is the source dot-path (used by move and template).
	From yaml.Node `yaml:"from,omitempty"`
	// To is the destination dot-path (used by move and template).
	To string `yaml:"to,omitempty"`

	// --- delete ---
	// Path is the dot-path for delete and retype operations.
	Path string `yaml:"path,omitempty"`

	// --- retype ---
	// ToType is the target type for retype operations.
	// Valid values: "int", "float", "bool", "string"
	ToType string `yaml:"to_type,omitempty"`

	// --- map-values ---
	// Mapping maps old values to new values.
	Mapping map[string]string `yaml:"mapping,omitempty"`

	// --- template ---
	// Template is a Go template string for computing new values.
	Template string `yaml:"template,omitempty"`

	// --- notify ---
	// Message is the text to display to the user when a notify rule triggers.
	Message string `yaml:"message,omitempty"`

	// --- set-default ---
	// Value is the value to set when a set-default rule fires.
	// Uses yaml.Node to preserve the original YAML type (bool, int, string, etc.).
	Value yaml.Node `yaml:"value,omitempty"`
}

// FromPaths returns the source path(s) for the rule.
// For "move", this returns the single From string.
// For "template", From can be a string or a list of strings.
// For other types, it returns the Path field.
func (r *Rule) FromPaths() []string {
	switch r.From.Kind {
	case yaml.ScalarNode:
		if r.From.Value != "" {
			return []string{r.From.Value}
		}
	case yaml.SequenceNode:
		var paths []string
		for _, child := range r.From.Content {
			if child.Kind == yaml.ScalarNode && child.Value != "" {
				paths = append(paths, child.Value)
			}
		}
		return paths
	}
	if r.Path != "" {
		return []string{r.Path}
	}
	return nil
}

// FromPath returns the single source path for the rule.
// For rules that have multiple from paths (template), it returns the first one.
func (r *Rule) FromPath() string {
	paths := r.FromPaths()
	if len(paths) > 0 {
		return paths[0]
	}
	return ""
}

// RulesFile represents the top-level rules YAML file.
type RulesFile struct {
	// Version is the schema version of the rules file.
	Version int `yaml:"version"`

	// Description is a human-readable description of this migration.
	Description string `yaml:"description,omitempty"`

	// Rules is the ordered list of transformation rules.
	Rules []Rule `yaml:"rules"`
}

// TargetType represents the valid types for retype operations.
type TargetType string

const (
	TargetInt    TargetType = "int"
	TargetFloat  TargetType = "float"
	TargetBool   TargetType = "bool"
	TargetString TargetType = "string"
)
