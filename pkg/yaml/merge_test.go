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

func TestMergeNodes_OverlayKeyCommentsWin(t *testing.T) {
	base := mustParse(t, `
# base head comment on server
server: # base inline comment
  host: default-host
`)
	overlay := mustParse(t, `
# user head comment on server
server: # user inline comment
  host: custom-host
`)
	result := MergeNodes(base, overlay)

	// Find the "server" key node in the merged result
	resolved := resolve(result)
	if resolved == nil || resolved.Kind != yaml.MappingNode {
		t.Fatal("expected mapping node")
	}

	var serverKeyNode *yaml.Node
	for i := 0; i < len(resolved.Content)-1; i += 2 {
		if resolved.Content[i].Value == "server" {
			serverKeyNode = resolved.Content[i]
			break
		}
	}
	if serverKeyNode == nil {
		t.Fatal("server key not found")
	}

	// The overlay's comments should have won
	if serverKeyNode.HeadComment != "# user head comment on server" {
		t.Errorf("expected overlay head comment, got %q", serverKeyNode.HeadComment)
	}
	if serverKeyNode.LineComment != "# user inline comment" {
		t.Errorf("expected overlay line comment, got %q", serverKeyNode.LineComment)
	}

	// Value should also be from overlay
	host := Get(result, "server.host")
	if host == nil || host.Value != "custom-host" {
		t.Errorf("expected 'custom-host', got %v", host)
	}
}

func TestMergeNodes_StrippedBaseNoCommentLeak(t *testing.T) {
	// Simulate the engine workflow: strip defaults, then merge user on top
	base := mustParse(t, `
# default comment
server:
  # default host comment
  host: default-host # default inline
`)
	overlay := mustParse(t, `
server:
  host: custom-host # user inline
`)

	// Strip comments from base (as engine would do)
	StripComments(base)

	result := MergeNodes(base, overlay)

	// The merged result should have no default comments, only user comments
	host := Get(result, "server.host")
	if host == nil {
		t.Fatal("expected server.host")
	}
	if host.LineComment != "# user inline" {
		t.Errorf("expected user inline comment, got %q", host.LineComment)
	}
}
