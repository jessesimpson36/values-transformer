package yamlpath

import (
	"fmt"
	"testing"

	"gopkg.in/yaml.v3"
)

func mustParse(t *testing.T, data string) *yaml.Node {
	t.Helper()
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(data), &doc); err != nil {
		t.Fatalf("failed to parse YAML: %v", err)
	}
	return &doc
}

func TestGet_TopLevel(t *testing.T) {
	doc := mustParse(t, `
name: myapp
version: "1.0"
`)
	node := Get(doc, "name")
	if node == nil {
		t.Fatal("expected node, got nil")
	}
	if node.Value != "myapp" {
		t.Errorf("expected 'myapp', got %q", node.Value)
	}
}

func TestGet_Nested(t *testing.T) {
	doc := mustParse(t, `
server:
  host: localhost
  port: "8080"
`)
	node := Get(doc, "server.port")
	if node == nil {
		t.Fatal("expected node, got nil")
	}
	if node.Value != "8080" {
		t.Errorf("expected '8080', got %q", node.Value)
	}
}

func TestGet_DeeplyNested(t *testing.T) {
	doc := mustParse(t, `
a:
  b:
    c:
      d: deep
`)
	node := Get(doc, "a.b.c.d")
	if node == nil {
		t.Fatal("expected node, got nil")
	}
	if node.Value != "deep" {
		t.Errorf("expected 'deep', got %q", node.Value)
	}
}

func TestGet_NotFound(t *testing.T) {
	doc := mustParse(t, `name: myapp`)
	node := Get(doc, "missing")
	if node != nil {
		t.Error("expected nil for missing key")
	}
}

func TestGet_NestedNotFound(t *testing.T) {
	doc := mustParse(t, `
server:
  host: localhost
`)
	node := Get(doc, "server.port")
	if node != nil {
		t.Error("expected nil for missing nested key")
	}
}

func TestGet_MappingNode(t *testing.T) {
	doc := mustParse(t, `
server:
  host: localhost
  port: "8080"
`)
	node := Get(doc, "server")
	if node == nil {
		t.Fatal("expected node, got nil")
	}
	if node.Kind != yaml.MappingNode {
		t.Errorf("expected mapping node, got kind=%d", node.Kind)
	}
}

func TestSet_NewTopLevel(t *testing.T) {
	doc := mustParse(t, `name: myapp`)
	newNode := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "1.0"}
	old, err := Set(doc, "version", newNode)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if old != nil {
		t.Error("expected nil for new key, got existing node")
	}
	node := Get(doc, "version")
	if node == nil || node.Value != "1.0" {
		t.Errorf("expected '1.0', got %v", node)
	}
}

func TestSet_ReplaceExisting(t *testing.T) {
	doc := mustParse(t, `name: myapp`)
	newNode := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "otherapp"}
	old, err := Set(doc, "name", newNode)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if old == nil || old.Value != "myapp" {
		t.Error("expected old value 'myapp'")
	}
	node := Get(doc, "name")
	if node == nil || node.Value != "otherapp" {
		t.Errorf("expected 'otherapp', got %v", node)
	}
}

func TestSet_CreateIntermediateMappings(t *testing.T) {
	doc := mustParse(t, `name: myapp`)
	newNode := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "deep"}
	_, err := Set(doc, "a.b.c", newNode)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	node := Get(doc, "a.b.c")
	if node == nil || node.Value != "deep" {
		t.Errorf("expected 'deep', got %v", node)
	}
}

func TestSet_NestedExisting(t *testing.T) {
	doc := mustParse(t, `
server:
  host: localhost
`)
	newNode := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "8080"}
	_, err := Set(doc, "server.port", newNode)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	node := Get(doc, "server.port")
	if node == nil || node.Value != "8080" {
		t.Errorf("expected '8080', got %v", node)
	}
	// Original key should still exist
	host := Get(doc, "server.host")
	if host == nil || host.Value != "localhost" {
		t.Error("original key 'server.host' should still exist")
	}
}

func TestDelete_TopLevel(t *testing.T) {
	doc := mustParse(t, `
name: myapp
version: "1.0"
`)
	removed := Delete(doc, "version")
	if removed == nil || removed.Value != "1.0" {
		t.Error("expected removed node with value '1.0'")
	}
	if Exists(doc, "version") {
		t.Error("'version' should no longer exist")
	}
	// Other keys should remain
	if !Exists(doc, "name") {
		t.Error("'name' should still exist")
	}
}

func TestDelete_Nested(t *testing.T) {
	doc := mustParse(t, `
server:
  host: localhost
  port: "8080"
`)
	removed := Delete(doc, "server.port")
	if removed == nil || removed.Value != "8080" {
		t.Error("expected removed node with value '8080'")
	}
	if Exists(doc, "server.port") {
		t.Error("'server.port' should no longer exist")
	}
	if !Exists(doc, "server.host") {
		t.Error("'server.host' should still exist")
	}
}

func TestDelete_NotFound(t *testing.T) {
	doc := mustParse(t, `name: myapp`)
	removed := Delete(doc, "missing")
	if removed != nil {
		t.Error("expected nil for missing key delete")
	}
}

func TestExists(t *testing.T) {
	doc := mustParse(t, `
server:
  host: localhost
`)
	if !Exists(doc, "server") {
		t.Error("'server' should exist")
	}
	if !Exists(doc, "server.host") {
		t.Error("'server.host' should exist")
	}
	if Exists(doc, "server.port") {
		t.Error("'server.port' should not exist")
	}
	if Exists(doc, "missing") {
		t.Error("'missing' should not exist")
	}
}

func TestClone(t *testing.T) {
	doc := mustParse(t, `
server:
  # This is a comment
  host: localhost
`)
	original := Get(doc, "server")
	cloned := Clone(original)

	// Verify the clone has the same structure
	if cloned.Kind != original.Kind {
		t.Errorf("expected kind %d, got %d", original.Kind, cloned.Kind)
	}

	// Modify the clone -- original should not change
	cloned.Content[1].Value = "modified"
	if original.Content[1].Value == "modified" {
		t.Error("clone should be independent of original")
	}
}

func TestClone_PreservesComments(t *testing.T) {
	doc := mustParse(t, `
# head comment
server:
  host: localhost # line comment
`)
	serverNode := Get(doc, "server")
	cloned := Clone(serverNode)

	// The host key node should have its line comment preserved
	if len(cloned.Content) >= 2 {
		hostValue := cloned.Content[1]
		if hostValue.LineComment != "# line comment" {
			t.Errorf("expected line comment '# line comment', got %q", hostValue.LineComment)
		}
	}
}

func TestFlattenToMap(t *testing.T) {
	doc := mustParse(t, `
server:
  host: localhost
  port: "8080"
name: myapp
`)
	result := FlattenToMap(doc)
	expected := map[string]string{
		"server.host": "localhost",
		"server.port": "8080",
		"name":        "myapp",
	}
	for k, v := range expected {
		if result[k] != v {
			t.Errorf("FlattenToMap[%q] = %q, want %q", k, result[k], v)
		}
	}
	if len(result) != len(expected) {
		t.Errorf("FlattenToMap returned %d entries, want %d", len(result), len(expected))
	}
}

func TestToMap(t *testing.T) {
	doc := mustParse(t, `
server:
  host: localhost
  port: 8080
`)
	m, err := ToMap(doc)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	server, ok := m["server"].(map[string]interface{})
	if !ok {
		t.Fatal("expected 'server' to be a map")
	}
	if server["host"] != "localhost" {
		t.Errorf("expected 'localhost', got %v", server["host"])
	}
	if server["port"] != 8080 {
		t.Errorf("expected 8080, got %v", server["port"])
	}
}

func TestGet_EmptyPath(t *testing.T) {
	doc := mustParse(t, `name: myapp`)
	node := Get(doc, "")
	if node != nil {
		t.Error("expected nil for empty path")
	}
}

func TestSet_EmptyPath(t *testing.T) {
	doc := mustParse(t, `name: myapp`)
	newNode := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "v"}
	_, err := Set(doc, "", newNode)
	if err == nil {
		t.Error("expected error for empty path")
	}
}

func TestDelete_EmptyPath(t *testing.T) {
	doc := mustParse(t, `name: myapp`)
	removed := Delete(doc, "")
	if removed != nil {
		t.Error("expected nil for empty path delete")
	}
}

func TestStripComments(t *testing.T) {
	doc := mustParse(t, `
# file header comment
server:
  # head comment on host
  host: localhost # inline comment
  port: "8080"
# foot comment on server
name: myapp # name comment
`)

	StripComments(doc)

	// Walk the entire tree and verify no comments remain
	var walk func(n *yaml.Node, path string)
	walk = func(n *yaml.Node, path string) {
		if n.HeadComment != "" {
			t.Errorf("HeadComment not stripped at %s: %q", path, n.HeadComment)
		}
		if n.LineComment != "" {
			t.Errorf("LineComment not stripped at %s: %q", path, n.LineComment)
		}
		if n.FootComment != "" {
			t.Errorf("FootComment not stripped at %s: %q", path, n.FootComment)
		}
		for i, child := range n.Content {
			walk(child, fmt.Sprintf("%s[%d]", path, i))
		}
	}
	walk(doc, "root")

	// Values should be untouched
	host := Get(doc, "server.host")
	if host == nil || host.Value != "localhost" {
		t.Errorf("expected 'localhost', got %v", host)
	}
	name := Get(doc, "name")
	if name == nil || name.Value != "myapp" {
		t.Errorf("expected 'myapp', got %v", name)
	}
}

func TestStripComments_Nil(t *testing.T) {
	// Should not panic on nil
	StripComments(nil)
}

func TestPruneEmptyMappings(t *testing.T) {
	doc := mustParse(t, `
image:
  tag: "1.0"
  repository: myrepo
server:
  host: localhost
name: myapp
`)
	// Delete all keys under image, leaving it empty
	Delete(doc, "image.tag")
	Delete(doc, "image.repository")

	// Before pruning, image should still exist as empty mapping
	if !Exists(doc, "image") {
		t.Fatal("image should still exist before pruning")
	}

	PruneEmptyMappings(doc)

	// After pruning, image should be gone
	if Exists(doc, "image") {
		t.Error("image should be pruned (empty mapping)")
	}

	// Other keys should remain
	if !Exists(doc, "server.host") {
		t.Error("server.host should still exist")
	}
	if !Exists(doc, "name") {
		t.Error("name should still exist")
	}
}

func TestPruneEmptyMappings_NestedEmpty(t *testing.T) {
	doc := mustParse(t, `
a:
  b:
    c: value
other: kept
`)
	Delete(doc, "a.b.c")
	PruneEmptyMappings(doc)

	// Both a and a.b should be pruned (cascading empty)
	if Exists(doc, "a") {
		t.Error("a should be pruned (nested empty)")
	}
	if !Exists(doc, "other") {
		t.Error("other should still exist")
	}
}

func TestPruneEmptyMappings_PartialEmpty(t *testing.T) {
	doc := mustParse(t, `
parent:
  keep: value
  empty_child: {}
`)
	PruneEmptyMappings(doc)

	// parent should remain because it still has 'keep'
	if !Exists(doc, "parent.keep") {
		t.Error("parent.keep should still exist")
	}
	// empty_child should be pruned
	if Exists(doc, "parent.empty_child") {
		t.Error("parent.empty_child should be pruned")
	}
}
