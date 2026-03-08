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

	result := applyMove(doc, original, nil, rule)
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

	result := applyMove(doc, original, nil, rule)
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

	result := applyMove(doc, original, nil, rule)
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

	result := applyMove(doc, original, nil, rule)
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

func TestApplyMove_SkipsDefaultsOnly(t *testing.T) {
	// User doc has no "postgresql" key
	doc := mustParseDoc(t, `
name: my-release
`)
	original := yamlpath.Clone(doc)

	// Defaults has a full postgresql mapping
	defaults := mustParseDoc(t, `
postgresql:
  enabled: true
  auth:
    username: camunda
    database: camunda
  primary:
    resources:
      limits:
        cpu: "2"
        memory: 2Gi
`)

	rule := &Rule{
		Type: RuleMove,
		To:   "webModelerPostgresql",
	}
	rule.From = yaml.Node{Kind: yaml.ScalarNode, Value: "postgresql"}

	result := applyMove(doc, original, defaults, rule)

	// Should be skipped (not found in user values, only in defaults)
	if !result.NotFound {
		t.Fatalf("expected not found for defaults-only source, got: %+v", result)
	}

	// Target should NOT exist in output
	if yamlpath.Exists(doc, "webModelerPostgresql") {
		t.Error("webModelerPostgresql should not exist (source was only in defaults)")
	}

	// Source should also not linger in the user doc
	if yamlpath.Exists(doc, "postgresql") {
		t.Error("postgresql should not have been inserted from defaults")
	}

	// User's original values should be untouched
	name := yamlpath.Get(doc, "name")
	if name == nil || name.Value != "my-release" {
		t.Errorf("expected name='my-release', got %v", name)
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
	result := applyRetype(doc, nil, rule)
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
	result := applyRetype(doc, nil, rule)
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
	result := applyRetype(doc, nil, rule)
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
	result := applyRetype(doc, nil, rule)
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
	result := applyRetype(doc, nil, rule)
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
	result := applyRetype(doc, nil, rule)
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
	result := applyMapValues(doc, nil, rule)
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
	result := applyMapValues(doc, nil, rule)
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
	result := applyMapValues(doc, nil, rule)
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

	result := applyTemplate(doc, original, nil, rule)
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

	result := applyTemplate(doc, original, nil, rule)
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

	result := applyTemplate(doc, original, nil, rule)
	if !result.NotFound {
		t.Fatalf("expected not found, got: %+v", result)
	}
}

// --- Rules parsing tests ---

// --- MergeToList tests ---

func TestApplyMergeToList_Basic(t *testing.T) {
	doc := mustParseDoc(t, `
identity:
  auth:
    operate:
      audience: operate
    tasklist:
      audience: tasklist
`)
	original := yamlpath.Clone(doc)
	rule := &Rule{
		Type: RuleMergeToList,
		To:   "orchestration.security.authentication.oidc.backwardsCompatibleAudiences",
	}
	rule.From = yaml.Node{
		Kind: yaml.SequenceNode,
		Content: []*yaml.Node{
			{Kind: yaml.ScalarNode, Value: "identity.auth.operate.audience"},
			{Kind: yaml.ScalarNode, Value: "identity.auth.tasklist.audience"},
		},
	}

	result := applyMergeToList(doc, original, nil, rule)
	if !result.Applied {
		t.Fatalf("expected applied, got: %+v", result)
	}

	// Verify the target is a sequence node with 2 items
	node := yamlpath.Get(doc, "orchestration.security.authentication.oidc.backwardsCompatibleAudiences")
	if node == nil {
		t.Fatal("expected node at target path")
	}
	if node.Kind != yaml.SequenceNode {
		t.Fatalf("expected sequence node, got kind=%d", node.Kind)
	}
	if len(node.Content) != 2 {
		t.Fatalf("expected 2 items, got %d", len(node.Content))
	}
	if node.Content[0].Value != "operate" {
		t.Errorf("expected first item 'operate', got %q", node.Content[0].Value)
	}
	if node.Content[1].Value != "tasklist" {
		t.Errorf("expected second item 'tasklist', got %q", node.Content[1].Value)
	}

	// Verify source paths were deleted
	if yamlpath.Exists(doc, "identity.auth.operate.audience") {
		t.Error("source path identity.auth.operate.audience should be deleted")
	}
	if yamlpath.Exists(doc, "identity.auth.tasklist.audience") {
		t.Error("source path identity.auth.tasklist.audience should be deleted")
	}
}

func TestApplyMergeToList_SingleSource(t *testing.T) {
	doc := mustParseDoc(t, `
config:
  value: single-item
`)
	original := yamlpath.Clone(doc)
	rule := &Rule{
		Type: RuleMergeToList,
		To:   "config.list",
	}
	rule.From = yaml.Node{Kind: yaml.ScalarNode, Value: "config.value"}

	result := applyMergeToList(doc, original, nil, rule)
	if !result.Applied {
		t.Fatalf("expected applied, got: %+v", result)
	}

	node := yamlpath.Get(doc, "config.list")
	if node == nil {
		t.Fatal("expected node at target path")
	}
	if node.Kind != yaml.SequenceNode {
		t.Fatalf("expected sequence node, got kind=%d", node.Kind)
	}
	if len(node.Content) != 1 {
		t.Fatalf("expected 1 item, got %d", len(node.Content))
	}
	if node.Content[0].Value != "single-item" {
		t.Errorf("expected 'single-item', got %q", node.Content[0].Value)
	}
}

func TestApplyMergeToList_TargetExists(t *testing.T) {
	doc := mustParseDoc(t, `
source:
  a: val-a
  b: val-b
target:
  list:
    - existing
`)
	original := yamlpath.Clone(doc)
	rule := &Rule{
		Type: RuleMergeToList,
		To:   "target.list",
	}
	rule.From = yaml.Node{
		Kind: yaml.SequenceNode,
		Content: []*yaml.Node{
			{Kind: yaml.ScalarNode, Value: "source.a"},
			{Kind: yaml.ScalarNode, Value: "source.b"},
		},
	}

	result := applyMergeToList(doc, original, nil, rule)
	if !result.Skipped {
		t.Fatalf("expected skipped due to conflict, got: %+v", result)
	}
}

func TestApplyMergeToList_PartialMissing(t *testing.T) {
	doc := mustParseDoc(t, `
source:
  a: val-a
  c: val-c
`)
	original := yamlpath.Clone(doc)
	rule := &Rule{
		Type: RuleMergeToList,
		To:   "result.list",
	}
	rule.From = yaml.Node{
		Kind: yaml.SequenceNode,
		Content: []*yaml.Node{
			{Kind: yaml.ScalarNode, Value: "source.a"},
			{Kind: yaml.ScalarNode, Value: "source.b"}, // missing
			{Kind: yaml.ScalarNode, Value: "source.c"},
		},
	}

	result := applyMergeToList(doc, original, nil, rule)
	if !result.Applied {
		t.Fatalf("expected applied, got: %+v", result)
	}

	node := yamlpath.Get(doc, "result.list")
	if node == nil {
		t.Fatal("expected node at target path")
	}
	if len(node.Content) != 2 {
		t.Fatalf("expected 2 items (skipping missing), got %d", len(node.Content))
	}
	if node.Content[0].Value != "val-a" {
		t.Errorf("expected 'val-a', got %q", node.Content[0].Value)
	}
	if node.Content[1].Value != "val-c" {
		t.Errorf("expected 'val-c', got %q", node.Content[1].Value)
	}
}

func TestApplyMergeToList_AllMissing(t *testing.T) {
	doc := mustParseDoc(t, `name: myapp`)
	original := yamlpath.Clone(doc)
	rule := &Rule{
		Type: RuleMergeToList,
		To:   "result.list",
	}
	rule.From = yaml.Node{
		Kind: yaml.SequenceNode,
		Content: []*yaml.Node{
			{Kind: yaml.ScalarNode, Value: "missing.a"},
			{Kind: yaml.ScalarNode, Value: "missing.b"},
		},
	}

	result := applyMergeToList(doc, original, nil, rule)
	if !result.NotFound {
		t.Fatalf("expected not found, got: %+v", result)
	}
}

func TestApplyMergeToList_SourcesDeleted(t *testing.T) {
	doc := mustParseDoc(t, `
items:
  first: alpha
  second: beta
  third: gamma
`)
	original := yamlpath.Clone(doc)
	rule := &Rule{
		Type: RuleMergeToList,
		To:   "combined",
	}
	rule.From = yaml.Node{
		Kind: yaml.SequenceNode,
		Content: []*yaml.Node{
			{Kind: yaml.ScalarNode, Value: "items.first"},
			{Kind: yaml.ScalarNode, Value: "items.second"},
			{Kind: yaml.ScalarNode, Value: "items.third"},
		},
	}

	result := applyMergeToList(doc, original, nil, rule)
	if !result.Applied {
		t.Fatalf("expected applied, got: %+v", result)
	}

	// All source paths should be gone
	for _, p := range []string{"items.first", "items.second", "items.third"} {
		if yamlpath.Exists(doc, p) {
			t.Errorf("source path %q should have been deleted", p)
		}
	}

	// Target should have 3 items
	node := yamlpath.Get(doc, "combined")
	if node == nil || len(node.Content) != 3 {
		t.Fatalf("expected 3-element list at 'combined'")
	}
}

// --- Notify tests ---

func TestApplyNotify_PathExists(t *testing.T) {
	doc := mustParseDoc(t, `
security:
  tls:
    enabled: true
`)
	rule := &Rule{
		Type:    RuleNotify,
		Path:    "security.tls.enabled",
		Message: "TLS configuration has changed in v3. Please review the new security.tls options and update your values manually.",
	}

	result := applyNotify(doc, rule)
	if !result.Skipped {
		t.Fatalf("expected skipped (warning), got: %+v", result)
	}
	if result.Detail != rule.Message {
		t.Errorf("expected message %q, got %q", rule.Message, result.Detail)
	}
}

func TestApplyNotify_PathNotSet(t *testing.T) {
	doc := mustParseDoc(t, `
name: my-release
`)
	rule := &Rule{
		Type:    RuleNotify,
		Path:    "security.tls.enabled",
		Message: "TLS configuration has changed in v3.",
	}

	result := applyNotify(doc, rule)
	if !result.NotFound {
		t.Fatalf("expected not found (silent skip), got: %+v", result)
	}
}

func TestApplyNotify_DoesNotModifyDoc(t *testing.T) {
	doc := mustParseDoc(t, `
security:
  tls:
    enabled: true
name: my-release
`)
	original := yamlpath.Clone(doc)
	rule := &Rule{
		Type:    RuleNotify,
		Path:    "security.tls.enabled",
		Message: "Please configure TLS manually.",
	}

	applyNotify(doc, rule)

	// Verify doc is unchanged -- security.tls.enabled should still exist with same value
	node := yamlpath.Get(doc, "security.tls.enabled")
	origNode := yamlpath.Get(original, "security.tls.enabled")
	if node == nil || origNode == nil {
		t.Fatal("expected security.tls.enabled to exist in both docs")
	}
	if node.Value != origNode.Value {
		t.Errorf("doc was modified: expected %q, got %q", origNode.Value, node.Value)
	}
	name := yamlpath.Get(doc, "name")
	if name == nil || name.Value != "my-release" {
		t.Errorf("expected name='my-release', got %v", name)
	}
}

func TestApplyNotify_NestedPath(t *testing.T) {
	doc := mustParseDoc(t, `
identity:
  auth:
    issuerBackendUrl: http://keycloak:8080
`)
	rule := &Rule{
		Type:    RuleNotify,
		Path:    "identity.auth.issuerBackendUrl",
		Message: "issuerBackendUrl has been replaced by identity.issuerBackendUrl in v3. You must update this manually.",
	}

	result := applyNotify(doc, rule)
	if !result.Skipped {
		t.Fatalf("expected skipped (warning), got: %+v", result)
	}
	if result.Detail != rule.Message {
		t.Errorf("expected message %q, got %q", rule.Message, result.Detail)
	}
}

// --- SetDefault tests ---

func TestApplySetDefault_PathNotSet(t *testing.T) {
	doc := mustParseDoc(t, `
name: my-release
`)
	original := yamlpath.Clone(doc)
	rule := &Rule{
		Type: RuleSetDefault,
		Path: "elasticsearch.enabled",
		Value: yaml.Node{
			Kind:  yaml.ScalarNode,
			Tag:   "!!bool",
			Value: "true",
		},
	}

	result := applySetDefault(doc, original, rule)
	if !result.Applied {
		t.Fatalf("expected applied, got: %+v", result)
	}

	node := yamlpath.Get(doc, "elasticsearch.enabled")
	if node == nil {
		t.Fatal("expected elasticsearch.enabled to be set")
	}
	if node.Value != "true" {
		t.Errorf("expected 'true', got %q", node.Value)
	}
	if node.Tag != "!!bool" {
		t.Errorf("expected tag !!bool, got %s", node.Tag)
	}
}

func TestApplySetDefault_PathAlreadySet(t *testing.T) {
	doc := mustParseDoc(t, `
elasticsearch:
  enabled: false
`)
	original := yamlpath.Clone(doc)
	rule := &Rule{
		Type: RuleSetDefault,
		Path: "elasticsearch.enabled",
		Value: yaml.Node{
			Kind:  yaml.ScalarNode,
			Tag:   "!!bool",
			Value: "true",
		},
	}

	result := applySetDefault(doc, original, rule)
	if !result.Skipped {
		t.Fatalf("expected skipped (user already set), got: %+v", result)
	}

	// User's value should be preserved
	node := yamlpath.Get(doc, "elasticsearch.enabled")
	if node == nil || node.Value != "false" {
		t.Errorf("expected user's 'false' preserved, got %v", node)
	}
}

func TestApplySetDefault_BoolValue(t *testing.T) {
	doc := mustParseDoc(t, `name: my-release`)
	original := yamlpath.Clone(doc)
	rule := &Rule{
		Type: RuleSetDefault,
		Path: "feature.enabled",
		Value: yaml.Node{
			Kind:  yaml.ScalarNode,
			Tag:   "!!bool",
			Value: "true",
		},
	}

	result := applySetDefault(doc, original, rule)
	if !result.Applied {
		t.Fatalf("expected applied, got: %+v", result)
	}

	node := yamlpath.Get(doc, "feature.enabled")
	if node == nil {
		t.Fatal("expected node")
	}
	if node.Tag != "!!bool" {
		t.Errorf("expected !!bool tag, got %s", node.Tag)
	}
	if node.Value != "true" {
		t.Errorf("expected 'true', got %q", node.Value)
	}
}

func TestApplySetDefault_IntValue(t *testing.T) {
	doc := mustParseDoc(t, `name: my-release`)
	original := yamlpath.Clone(doc)
	rule := &Rule{
		Type: RuleSetDefault,
		Path: "server.replicas",
		Value: yaml.Node{
			Kind:  yaml.ScalarNode,
			Tag:   "!!int",
			Value: "3",
		},
	}

	result := applySetDefault(doc, original, rule)
	if !result.Applied {
		t.Fatalf("expected applied, got: %+v", result)
	}

	node := yamlpath.Get(doc, "server.replicas")
	if node == nil {
		t.Fatal("expected node")
	}
	if node.Tag != "!!int" {
		t.Errorf("expected !!int tag, got %s", node.Tag)
	}
	if node.Value != "3" {
		t.Errorf("expected '3', got %q", node.Value)
	}
}

func TestApplySetDefault_StringValue(t *testing.T) {
	doc := mustParseDoc(t, `name: my-release`)
	original := yamlpath.Clone(doc)
	rule := &Rule{
		Type: RuleSetDefault,
		Path: "log.level",
		Value: yaml.Node{
			Kind:  yaml.ScalarNode,
			Tag:   "!!str",
			Value: "info",
		},
	}

	result := applySetDefault(doc, original, rule)
	if !result.Applied {
		t.Fatalf("expected applied, got: %+v", result)
	}

	node := yamlpath.Get(doc, "log.level")
	if node == nil {
		t.Fatal("expected node")
	}
	if node.Tag != "!!str" {
		t.Errorf("expected !!str tag, got %s", node.Tag)
	}
	if node.Value != "info" {
		t.Errorf("expected 'info', got %q", node.Value)
	}
}

func TestApplySetDefault_NestedPath(t *testing.T) {
	doc := mustParseDoc(t, `
server:
  host: myhost.example.com
`)
	original := yamlpath.Clone(doc)
	rule := &Rule{
		Type: RuleSetDefault,
		Path: "server.metrics.enabled",
		Value: yaml.Node{
			Kind:  yaml.ScalarNode,
			Tag:   "!!bool",
			Value: "true",
		},
	}

	result := applySetDefault(doc, original, rule)
	if !result.Applied {
		t.Fatalf("expected applied, got: %+v", result)
	}

	node := yamlpath.Get(doc, "server.metrics.enabled")
	if node == nil || node.Value != "true" {
		t.Errorf("expected server.metrics.enabled='true', got %v", node)
	}

	// Existing values should be untouched
	host := yamlpath.Get(doc, "server.host")
	if host == nil || host.Value != "myhost.example.com" {
		t.Errorf("expected server.host preserved, got %v", host)
	}
}

// --- Notify parsing tests ---

func TestParseRules_Notify_Valid(t *testing.T) {
	data := []byte(`
version: 1
rules:
  - type: notify
    path: security.tls.enabled
    message: "TLS config changed, please review manually."
    description: "Alert about TLS changes"
`)
	rf, err := ParseRules(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(rf.Rules) != 1 {
		t.Fatalf("expected 1 rule, got %d", len(rf.Rules))
	}
	if rf.Rules[0].Type != RuleNotify {
		t.Errorf("expected notify, got %s", rf.Rules[0].Type)
	}
	if rf.Rules[0].Message != "TLS config changed, please review manually." {
		t.Errorf("unexpected message: %q", rf.Rules[0].Message)
	}
}

func TestParseRules_Notify_MissingFields(t *testing.T) {
	tests := []struct {
		name string
		data string
	}{
		{
			name: "notify missing path",
			data: `version: 1
rules:
  - type: notify
    message: "some message"`,
		},
		{
			name: "notify missing message",
			data: `version: 1
rules:
  - type: notify
    path: some.path`,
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

// --- SetDefault parsing tests ---

func TestParseRules_SetDefault_Valid(t *testing.T) {
	data := []byte(`
version: 1
rules:
  - type: set-default
    path: elasticsearch.enabled
    value: true
    description: "Ensure elasticsearch stays enabled"
`)
	rf, err := ParseRules(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(rf.Rules) != 1 {
		t.Fatalf("expected 1 rule, got %d", len(rf.Rules))
	}
	if rf.Rules[0].Type != RuleSetDefault {
		t.Errorf("expected set-default, got %s", rf.Rules[0].Type)
	}
	if rf.Rules[0].Value.Value != "true" {
		t.Errorf("expected value 'true', got %q", rf.Rules[0].Value.Value)
	}
	if rf.Rules[0].Value.Tag != "!!bool" {
		t.Errorf("expected !!bool tag, got %s", rf.Rules[0].Value.Tag)
	}
}

func TestParseRules_SetDefault_IntValue(t *testing.T) {
	data := []byte(`
version: 1
rules:
  - type: set-default
    path: server.replicas
    value: 3
`)
	rf, err := ParseRules(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rf.Rules[0].Value.Value != "3" {
		t.Errorf("expected value '3', got %q", rf.Rules[0].Value.Value)
	}
	if rf.Rules[0].Value.Tag != "!!int" {
		t.Errorf("expected !!int tag, got %s", rf.Rules[0].Value.Tag)
	}
}

func TestParseRules_SetDefault_StringValue(t *testing.T) {
	data := []byte(`
version: 1
rules:
  - type: set-default
    path: log.level
    value: "info"
`)
	rf, err := ParseRules(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rf.Rules[0].Value.Value != "info" {
		t.Errorf("expected value 'info', got %q", rf.Rules[0].Value.Value)
	}
}

func TestParseRules_SetDefault_MissingFields(t *testing.T) {
	tests := []struct {
		name string
		data string
	}{
		{
			name: "set-default missing path",
			data: `version: 1
rules:
  - type: set-default
    value: true`,
		},
		{
			name: "set-default missing value",
			data: `version: 1
rules:
  - type: set-default
    path: some.path`,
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

// --- MergeToList parsing tests ---

func TestParseRules_MergeToList_Valid(t *testing.T) {
	data := []byte(`
version: 1
rules:
  - type: merge-to-list
    from:
      - source.a
      - source.b
    to: target.list
    description: "merge into list"
`)
	rf, err := ParseRules(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(rf.Rules) != 1 {
		t.Errorf("expected 1 rule, got %d", len(rf.Rules))
	}
	if rf.Rules[0].Type != RuleMergeToList {
		t.Errorf("expected merge-to-list, got %s", rf.Rules[0].Type)
	}
}

func TestParseRules_MergeToList_MissingFields(t *testing.T) {
	tests := []struct {
		name string
		data string
	}{
		{
			name: "merge-to-list missing from",
			data: `version: 1
rules:
  - type: merge-to-list
    to: target.list`,
		},
		{
			name: "merge-to-list missing to",
			data: `version: 1
rules:
  - type: merge-to-list
    from:
      - source.a`,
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
  - type: notify
    path: deprecated.feature
    message: "deprecated.feature has been removed. Please configure newFeature manually."
  - type: set-default
    path: elasticsearch.enabled
    value: true
`)
	rf, err := ParseRules(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(rf.Rules) != 7 {
		t.Errorf("expected 7 rules, got %d", len(rf.Rules))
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
