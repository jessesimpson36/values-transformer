package transform

import (
	"testing"

	"gopkg.in/yaml.v3"

	yamlpath "github.com/jessebot/values-transform/pkg/yaml"
)

func mustParseDoc(t *testing.T, data string) *yaml.Node {
	t.Helper()
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(data), &doc); err != nil {
		t.Fatalf("failed to parse YAML: %v", err)
	}
	return &doc
}

// --- Move tests ---

func TestApplyMove_Basic(t *testing.T) {
	doc := mustParseDoc(t, `
image:
  tag: "1.0"
`)
	original := yamlpath.Clone(doc)
	rule := &Rule{
		Type: RuleMove,
		To:   "global.image.tag",
	}
	rule.From = yaml.Node{Kind: yaml.ScalarNode, Value: "image.tag"}

	result := applyMove(doc, original, rule)
	if !result.Applied {
		t.Fatalf("expected applied, got: %+v", result)
	}

	// Value should be at new location
	node := yamlpath.Get(doc, "global.image.tag")
	if node == nil || node.Value != "1.0" {
		t.Errorf("expected '1.0' at new path, got %v", node)
	}

	// Value should be gone from old location
	if yamlpath.Exists(doc, "image.tag") {
		t.Error("old path should be deleted")
	}
}

func TestApplyMove_TargetExists(t *testing.T) {
	doc := mustParseDoc(t, `
image:
  tag: "1.0"
global:
  image:
    tag: "2.0"
`)
	original := yamlpath.Clone(doc)
	rule := &Rule{
		Type: RuleMove,
		To:   "global.image.tag",
	}
	rule.From = yaml.Node{Kind: yaml.ScalarNode, Value: "image.tag"}

	result := applyMove(doc, original, rule)
	if !result.Skipped {
		t.Fatalf("expected skipped due to conflict, got: %+v", result)
	}

	// Original value should remain unchanged
	node := yamlpath.Get(doc, "global.image.tag")
	if node == nil || node.Value != "2.0" {
		t.Errorf("target should keep original value '2.0', got %v", node)
	}
}

func TestApplyMove_SourceNotFound(t *testing.T) {
	doc := mustParseDoc(t, `name: myapp`)
	original := yamlpath.Clone(doc)
	rule := &Rule{
		Type: RuleMove,
		To:   "new.path",
	}
	rule.From = yaml.Node{Kind: yaml.ScalarNode, Value: "missing.path"}

	result := applyMove(doc, original, rule)
	if !result.NotFound {
		t.Fatalf("expected not found, got: %+v", result)
	}
}

func TestApplyMove_PreservesComments(t *testing.T) {
	doc := mustParseDoc(t, `
image:
  tag: "1.0" # important version
`)
	original := yamlpath.Clone(doc)
	rule := &Rule{
		Type: RuleMove,
		To:   "global.image.tag",
	}
	rule.From = yaml.Node{Kind: yaml.ScalarNode, Value: "image.tag"}

	result := applyMove(doc, original, rule)
	if !result.Applied {
		t.Fatalf("expected applied, got: %+v", result)
	}

	node := yamlpath.Get(doc, "global.image.tag")
	if node == nil {
		t.Fatal("expected node at new path")
	}
	if node.LineComment != "# important version" {
		t.Errorf("expected comment preserved, got %q", node.LineComment)
	}
}

// --- Delete tests ---

func TestApplyDelete_Basic(t *testing.T) {
	doc := mustParseDoc(t, `
legacy:
  mode: enabled
name: myapp
`)
	rule := &Rule{
		Type: RuleDelete,
		Path: "legacy.mode",
	}
	result := applyDelete(doc, rule)
	if !result.Applied {
		t.Fatalf("expected applied, got: %+v", result)
	}
	if yamlpath.Exists(doc, "legacy.mode") {
		t.Error("path should be deleted")
	}
}

func TestApplyDelete_NotFound(t *testing.T) {
	doc := mustParseDoc(t, `name: myapp`)
	rule := &Rule{
		Type: RuleDelete,
		Path: "missing",
	}
	result := applyDelete(doc, rule)
	if !result.NotFound {
		t.Fatalf("expected not found, got: %+v", result)
	}
}

// --- Retype tests ---

func TestApplyRetype_StringToInt(t *testing.T) {
	doc := mustParseDoc(t, `
server:
  port: "8080"
`)
	rule := &Rule{
		Type:   RuleRetype,
		Path:   "server.port",
		ToType: "int",
	}
	result := applyRetype(doc, rule)
	if !result.Applied {
		t.Fatalf("expected applied, got: %+v", result)
	}
	node := yamlpath.Get(doc, "server.port")
	if node.Tag != "!!int" {
		t.Errorf("expected tag !!int, got %s", node.Tag)
	}
	if node.Value != "8080" {
		t.Errorf("expected value '8080', got %q", node.Value)
	}
}

func TestApplyRetype_StringToBool(t *testing.T) {
	doc := mustParseDoc(t, `
feature:
  enabled: "yes"
`)
	rule := &Rule{
		Type:   RuleRetype,
		Path:   "feature.enabled",
		ToType: "bool",
	}
	result := applyRetype(doc, rule)
	if !result.Applied {
		t.Fatalf("expected applied, got: %+v", result)
	}
	node := yamlpath.Get(doc, "feature.enabled")
	if node.Tag != "!!bool" {
		t.Errorf("expected tag !!bool, got %s", node.Tag)
	}
	if node.Value != "true" {
		t.Errorf("expected 'true', got %q", node.Value)
	}
}

func TestApplyRetype_InvalidConversion(t *testing.T) {
	doc := mustParseDoc(t, `port: "not-a-number"`)
	rule := &Rule{
		Type:   RuleRetype,
		Path:   "port",
		ToType: "int",
	}
	result := applyRetype(doc, rule)
	if result.Err == nil {
		t.Fatal("expected error for invalid conversion")
	}
}

func TestApplyRetype_NotFound(t *testing.T) {
	doc := mustParseDoc(t, `name: myapp`)
	rule := &Rule{
		Type:   RuleRetype,
		Path:   "missing",
		ToType: "int",
	}
	result := applyRetype(doc, rule)
	if !result.NotFound {
		t.Fatalf("expected not found, got: %+v", result)
	}
}

func TestApplyRetype_StringToFloat(t *testing.T) {
	doc := mustParseDoc(t, `ratio: "3.14"`)
	rule := &Rule{
		Type:   RuleRetype,
		Path:   "ratio",
		ToType: "float",
	}
	result := applyRetype(doc, rule)
	if !result.Applied {
		t.Fatalf("expected applied, got: %+v", result)
	}
	node := yamlpath.Get(doc, "ratio")
	if node.Tag != "!!float" {
		t.Errorf("expected tag !!float, got %s", node.Tag)
	}
}

func TestApplyRetype_IntToString(t *testing.T) {
	doc := mustParseDoc(t, `port: 8080`)
	rule := &Rule{
		Type:   RuleRetype,
		Path:   "port",
		ToType: "string",
	}
	result := applyRetype(doc, rule)
	if !result.Applied {
		t.Fatalf("expected applied, got: %+v", result)
	}
	node := yamlpath.Get(doc, "port")
	if node.Tag != "!!str" {
		t.Errorf("expected tag !!str, got %s", node.Tag)
	}
}

// --- MapValues tests ---

func TestApplyMapValues_Basic(t *testing.T) {
	doc := mustParseDoc(t, `
log:
  level: "warn"
`)
	rule := &Rule{
		Type: RuleMapValues,
		Path: "log.level",
		Mapping: map[string]string{
			"warn": "warning",
			"err":  "error",
		},
	}
	result := applyMapValues(doc, rule)
	if !result.Applied {
		t.Fatalf("expected applied, got: %+v", result)
	}
	node := yamlpath.Get(doc, "log.level")
	if node.Value != "warning" {
		t.Errorf("expected 'warning', got %q", node.Value)
	}
}

func TestApplyMapValues_ValueNotInMapping(t *testing.T) {
	doc := mustParseDoc(t, `
log:
  level: "debug"
`)
	rule := &Rule{
		Type: RuleMapValues,
		Path: "log.level",
		Mapping: map[string]string{
			"warn": "warning",
		},
	}
	result := applyMapValues(doc, rule)
	if !result.Skipped {
		t.Fatalf("expected skipped for unknown value, got: %+v", result)
	}
}

func TestApplyMapValues_NotFound(t *testing.T) {
	doc := mustParseDoc(t, `name: myapp`)
	rule := &Rule{
		Type: RuleMapValues,
		Path: "missing",
		Mapping: map[string]string{
			"old": "new",
		},
	}
	result := applyMapValues(doc, rule)
	if !result.NotFound {
		t.Fatalf("expected not found, got: %+v", result)
	}
}

// --- Template tests ---

func TestApplyTemplate_Basic(t *testing.T) {
	doc := mustParseDoc(t, `
server:
  host: localhost
  port: "8080"
`)
	original := yamlpath.Clone(doc)
	rule := &Rule{
		Type:     RuleTemplate,
		To:       "server.address",
		Template: `{{ index .Values "server.host" }}:{{ index .Values "server.port" }}`,
	}
	rule.From = yaml.Node{
		Kind: yaml.SequenceNode,
		Content: []*yaml.Node{
			{Kind: yaml.ScalarNode, Value: "server.host"},
			{Kind: yaml.ScalarNode, Value: "server.port"},
		},
	}

	result := applyTemplate(doc, original, rule)
	if !result.Applied {
		t.Fatalf("expected applied, got: %+v", result)
	}
	node := yamlpath.Get(doc, "server.address")
	if node == nil || node.Value != "localhost:8080" {
		t.Errorf("expected 'localhost:8080', got %v", node)
	}
}

func TestApplyTemplate_TargetExists(t *testing.T) {
	doc := mustParseDoc(t, `
server:
  host: localhost
  port: "8080"
  address: "already-set"
`)
	original := yamlpath.Clone(doc)
	rule := &Rule{
		Type:     RuleTemplate,
		To:       "server.address",
		Template: `{{ index .Values "server.host" }}:{{ index .Values "server.port" }}`,
	}
	rule.From = yaml.Node{
		Kind: yaml.SequenceNode,
		Content: []*yaml.Node{
			{Kind: yaml.ScalarNode, Value: "server.host"},
			{Kind: yaml.ScalarNode, Value: "server.port"},
		},
	}

	result := applyTemplate(doc, original, rule)
	if !result.Skipped {
		t.Fatalf("expected skipped due to conflict, got: %+v", result)
	}
}

func TestApplyTemplate_SourcesNotFound(t *testing.T) {
	doc := mustParseDoc(t, `name: myapp`)
	original := yamlpath.Clone(doc)
	rule := &Rule{
		Type:     RuleTemplate,
		To:       "result",
		Template: `computed`,
	}
	rule.From = yaml.Node{
		Kind: yaml.SequenceNode,
		Content: []*yaml.Node{
			{Kind: yaml.ScalarNode, Value: "missing.a"},
			{Kind: yaml.ScalarNode, Value: "missing.b"},
		},
	}

	result := applyTemplate(doc, original, rule)
	if !result.NotFound {
		t.Fatalf("expected not found, got: %+v", result)
	}
}

// --- Rules parsing tests ---

func TestParseRules_Valid(t *testing.T) {
	data := []byte(`
version: 1
description: "test migration"
rules:
  - type: move
    from: old.path
    to: new.path
    description: "move a key"
  - type: delete
    path: deprecated.key
  - type: retype
    path: port
    to_type: int
  - type: map-values
    path: log.level
    mapping:
      warn: warning
  - type: template
    from:
      - host
      - port
    to: address
    template: "{{ index .Values \"host\" }}:{{ index .Values \"port\" }}"
`)
	rf, err := ParseRules(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(rf.Rules) != 5 {
		t.Errorf("expected 5 rules, got %d", len(rf.Rules))
	}
}

func TestParseRules_InvalidType(t *testing.T) {
	data := []byte(`
version: 1
rules:
  - type: unknown-type
    path: foo
`)
	_, err := ParseRules(data)
	if err == nil {
		t.Fatal("expected error for unknown rule type")
	}
}

func TestParseRules_MissingRequiredFields(t *testing.T) {
	tests := []struct {
		name string
		data string
	}{
		{
			name: "move missing from",
			data: `version: 1
rules:
  - type: move
    to: new.path`,
		},
		{
			name: "move missing to",
			data: `version: 1
rules:
  - type: move
    from: old.path`,
		},
		{
			name: "delete missing path",
			data: `version: 1
rules:
  - type: delete`,
		},
		{
			name: "retype missing path",
			data: `version: 1
rules:
  - type: retype
    to_type: int`,
		},
		{
			name: "retype invalid type",
			data: `version: 1
rules:
  - type: retype
    path: foo
    to_type: invalid`,
		},
		{
			name: "map-values missing mapping",
			data: `version: 1
rules:
  - type: map-values
    path: foo`,
		},
		{
			name: "template missing template",
			data: `version: 1
rules:
  - type: template
    from: foo
    to: bar`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseRules([]byte(tc.data))
			if err == nil {
				t.Error("expected validation error")
			}
		})
	}
}

func TestParseRules_UnsupportedVersion(t *testing.T) {
	data := []byte(`
version: 99
rules: []
`)
	_, err := ParseRules(data)
	if err == nil {
		t.Fatal("expected error for unsupported version")
	}
}
