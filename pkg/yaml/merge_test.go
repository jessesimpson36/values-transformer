package yamlpath

import (
	"testing"

	"gopkg.in/yaml.v3"
)

func TestMergeNodes_OverlayWins(t *testing.T) {
	base := mustParse(t, `
name: base-app
version: "1.0"
`)
	overlay := mustParse(t, `
name: overlay-app
`)
	result := MergeNodes(base, overlay)
	node := Get(result, "name")
	if node == nil || node.Value != "overlay-app" {
		t.Errorf("expected 'overlay-app', got %v", node)
	}
	// version should still exist from base
	version := Get(result, "version")
	if version == nil || version.Value != "1.0" {
		t.Errorf("expected '1.0', got %v", version)
	}
}

func TestMergeNodes_NestedMerge(t *testing.T) {
	base := mustParse(t, `
server:
  host: default-host
  port: 80
`)
	overlay := mustParse(t, `
server:
  host: custom-host
`)
	result := MergeNodes(base, overlay)

	host := Get(result, "server.host")
	if host == nil || host.Value != "custom-host" {
		t.Errorf("expected 'custom-host', got %v", host)
	}
	// port should remain from base
	port := Get(result, "server.port")
	if port == nil || port.Value != "80" {
		t.Errorf("expected '80', got %v", port)
	}
}

func TestMergeNodes_NewKeysFromOverlay(t *testing.T) {
	base := mustParse(t, `
name: app
`)
	overlay := mustParse(t, `
version: "2.0"
`)
	result := MergeNodes(base, overlay)

	name := Get(result, "name")
	if name == nil || name.Value != "app" {
		t.Errorf("expected 'app', got %v", name)
	}
	version := Get(result, "version")
	if version == nil || version.Value != "2.0" {
		t.Errorf("expected '2.0', got %v", version)
	}
}

func TestMergeNodes_NilBase(t *testing.T) {
	overlay := mustParse(t, `name: app`)
	result := MergeNodes(nil, overlay)
	if result == nil {
		t.Fatal("expected non-nil result")
	}
}

func TestMergeNodes_NilOverlay(t *testing.T) {
	base := mustParse(t, `name: app`)
	result := MergeNodes(base, nil)
	if result == nil {
		t.Fatal("expected non-nil result")
	}
}

func TestMergeNodes_ScalarOverridesMapping(t *testing.T) {
	base := mustParse(t, `
config:
  key: value
`)
	overlay := mustParse(t, `
config: simple-string
`)
	result := MergeNodes(base, overlay)
	node := Get(result, "config")
	if node == nil {
		t.Fatal("expected node")
	}
	if node.Kind != yaml.ScalarNode || node.Value != "simple-string" {
		t.Errorf("expected scalar 'simple-string', got kind=%d value=%q", node.Kind, node.Value)
	}
}
