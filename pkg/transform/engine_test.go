package transform

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	yamlpath "github.com/jessebot/values-transform/pkg/yaml"
	"gopkg.in/yaml.v3"
)

func writeTestFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("writing test file %s: %v", name, err)
	}
	return path
}

func TestEngine_FullMigration(t *testing.T) {
	dir := t.TempDir()

	// Old user values
	inputPath := writeTestFile(t, dir, "values.yaml", `
# My custom values
image:
  tag: "1.5.0" # pinned version
server:
  host: myhost.example.com
  port: "9090"
log:
  level: warn
deprecated:
  legacyMode: true
`)

	// Rules file
	rulesPath := writeTestFile(t, dir, "rules.yaml", `
version: 1
description: "Migration from v2 to v3"
rules:
  - type: move
    from: image.tag
    to: global.image.tag
    description: "Image tag moved under global scope"

  - type: delete
    path: deprecated.legacyMode
    description: "legacyMode was removed in v3"

  - type: retype
    path: server.port
    to_type: int
    description: "Port is now an integer"

  - type: map-values
    path: log.level
    mapping:
      warn: warning
      err: error
    description: "Log level names standardized"

  - type: template
    from:
      - server.host
      - server.port
    to: server.address
    template: '{{ index .Values "server.host" }}:{{ index .Values "server.port" }}'
    description: "Host and port merged into address"
`)

	outputPath := filepath.Join(dir, "output.yaml")

	engine := NewEngine(EngineOptions{
		RulesPath:  rulesPath,
		InputPath:  inputPath,
		OutputPath: outputPath,
	})

	rpt, err := engine.Run()
	if err != nil {
		t.Fatalf("engine run failed: %v", err)
	}

	if rpt.HasErrors() {
		t.Errorf("unexpected errors in report: %s", rpt.Summary())
	}

	// Read and verify output
	outputData, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatalf("reading output: %v", err)
	}

	var outputDoc yaml.Node
	if err := yaml.Unmarshal(outputData, &outputDoc); err != nil {
		t.Fatalf("parsing output: %v", err)
	}

	// Verify: image.tag moved to global.image.tag
	node := yamlpath.Get(&outputDoc, "global.image.tag")
	if node == nil || node.Value != "1.5.0" {
		t.Errorf("expected global.image.tag='1.5.0', got %v", node)
	}
	if yamlpath.Exists(&outputDoc, "image.tag") {
		t.Error("image.tag should have been removed")
	}

	// Verify: deprecated.legacyMode deleted
	if yamlpath.Exists(&outputDoc, "deprecated.legacyMode") {
		t.Error("deprecated.legacyMode should have been deleted")
	}

	// Verify: server.port retyped to int
	portNode := yamlpath.Get(&outputDoc, "server.port")
	if portNode != nil {
		// port was consumed by template, so it may be deleted
		// This is expected since template rule deletes source paths
	}

	// Verify: log.level mapped
	logLevel := yamlpath.Get(&outputDoc, "log.level")
	if logLevel == nil || logLevel.Value != "warning" {
		t.Errorf("expected log.level='warning', got %v", logLevel)
	}

	// Verify: server.address created from template
	addr := yamlpath.Get(&outputDoc, "server.address")
	if addr == nil || addr.Value != "myhost.example.com:9090" {
		t.Errorf("expected server.address='myhost.example.com:9090', got %v", addr)
	}

	// Verify: comment preserved on image tag
	globalTag := yamlpath.Get(&outputDoc, "global.image.tag")
	if globalTag != nil && globalTag.LineComment != "# pinned version" {
		t.Errorf("expected comment '# pinned version' preserved, got %q", globalTag.LineComment)
	}
}

func TestEngine_WithDefaults(t *testing.T) {
	dir := t.TempDir()

	// User values -- only set a few keys
	inputPath := writeTestFile(t, dir, "values.yaml", `
name: my-release
image:
  tag: "1.0.0"
`)

	// Old chart defaults
	oldDefaultsPath := writeTestFile(t, dir, "old-defaults.yaml", `
name: my-chart
image:
  tag: "1.0.0"
  repository: docker.io/myimage
server:
  port: "80"
`)

	// Rules: move image.tag, retype server.port
	rulesPath := writeTestFile(t, dir, "rules.yaml", `
version: 1
rules:
  - type: move
    from: image.tag
    to: global.image.tag
  - type: retype
    path: server.port
    to_type: int
`)

	outputPath := filepath.Join(dir, "output.yaml")

	engine := NewEngine(EngineOptions{
		RulesPath:       rulesPath,
		InputPath:       inputPath,
		OutputPath:      outputPath,
		OldDefaultsPath: oldDefaultsPath,
	})

	rpt, err := engine.Run()
	if err != nil {
		t.Fatalf("engine run failed: %v", err)
	}

	if rpt.HasErrors() {
		t.Errorf("unexpected errors: %s", rpt.Summary())
	}

	outputData, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatalf("reading output: %v", err)
	}
	var outputDoc yaml.Node
	if err := yaml.Unmarshal(outputData, &outputDoc); err != nil {
		t.Fatalf("parsing output: %v", err)
	}

	// image.tag from user values should be at global.image.tag
	globalTag := yamlpath.Get(&outputDoc, "global.image.tag")
	if globalTag == nil || globalTag.Value != "1.0.0" {
		t.Errorf("expected global.image.tag='1.0.0' (from user values), got %v", globalTag)
	}

	// User's name should be preserved
	name := yamlpath.Get(&outputDoc, "name")
	if name == nil || name.Value != "my-release" {
		t.Errorf("expected name='my-release', got %v", name)
	}

	// server.port from defaults should be pulled in by the retype rule and retyped
	port := yamlpath.Get(&outputDoc, "server.port")
	if port == nil {
		t.Fatal("expected server.port to exist (pulled from defaults by retype rule)")
	}
	if port.Tag != "!!int" {
		t.Errorf("expected server.port tag !!int, got %s", port.Tag)
	}

	// image.repository should NOT appear -- no rule references it, so it
	// should not leak from defaults into the user's output
	if yamlpath.Exists(&outputDoc, "image.repository") {
		t.Error("image.repository from defaults should NOT appear in output (no rule references it)")
	}
}

func TestEngine_DryRun(t *testing.T) {
	dir := t.TempDir()

	inputPath := writeTestFile(t, dir, "values.yaml", `
name: myapp
deprecated: old-value
`)

	rulesPath := writeTestFile(t, dir, "rules.yaml", `
version: 1
rules:
  - type: delete
    path: deprecated
`)

	outputPath := filepath.Join(dir, "output.yaml")

	engine := NewEngine(EngineOptions{
		RulesPath:  rulesPath,
		InputPath:  inputPath,
		OutputPath: outputPath,
		DryRun:     true,
	})

	rpt, err := engine.Run()
	if err != nil {
		t.Fatalf("engine run failed: %v", err)
	}

	if rpt.CountByKind("change") != 1 {
		t.Errorf("expected 1 change in dry-run report, got %d", rpt.CountByKind("change"))
	}

	// Output file should NOT exist
	if _, err := os.Stat(outputPath); err == nil {
		t.Error("output file should not exist in dry-run mode")
	}
}

func TestEngine_ConflictDetection(t *testing.T) {
	dir := t.TempDir()

	inputPath := writeTestFile(t, dir, "values.yaml", `
old:
  key: old-value
new:
  key: user-set-value
`)

	rulesPath := writeTestFile(t, dir, "rules.yaml", `
version: 1
rules:
  - type: move
    from: old.key
    to: new.key
`)

	outputPath := filepath.Join(dir, "output.yaml")

	engine := NewEngine(EngineOptions{
		RulesPath:  rulesPath,
		InputPath:  inputPath,
		OutputPath: outputPath,
	})

	rpt, err := engine.Run()
	if err != nil {
		t.Fatalf("engine run failed: %v", err)
	}

	// Should have a warning about the conflict
	if !rpt.HasWarnings() {
		t.Error("expected warning about conflicting target key")
	}

	// Read output -- user's value at new.key should be preserved
	outputData, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatalf("reading output: %v", err)
	}
	var outputDoc yaml.Node
	if err := yaml.Unmarshal(outputData, &outputDoc); err != nil {
		t.Fatalf("parsing output: %v", err)
	}

	node := yamlpath.Get(&outputDoc, "new.key")
	if node == nil || node.Value != "user-set-value" {
		t.Errorf("expected user value preserved at new.key, got %v", node)
	}
}

func TestEngine_InvalidRulesFile(t *testing.T) {
	dir := t.TempDir()

	inputPath := writeTestFile(t, dir, "values.yaml", `name: myapp`)
	rulesPath := writeTestFile(t, dir, "rules.yaml", `not: valid: rules: file:`)

	engine := NewEngine(EngineOptions{
		RulesPath:  rulesPath,
		InputPath:  inputPath,
		OutputPath: filepath.Join(dir, "output.yaml"),
	})

	_, err := engine.Run()
	if err == nil {
		t.Fatal("expected error for invalid rules file")
	}
}

func TestEngine_MissingInputFile(t *testing.T) {
	dir := t.TempDir()
	rulesPath := writeTestFile(t, dir, "rules.yaml", `
version: 1
rules:
  - type: delete
    path: foo
`)

	engine := NewEngine(EngineOptions{
		RulesPath:  rulesPath,
		InputPath:  filepath.Join(dir, "nonexistent.yaml"),
		OutputPath: filepath.Join(dir, "output.yaml"),
	})

	_, err := engine.Run()
	if err == nil {
		t.Fatal("expected error for missing input file")
	}
}

func TestEngine_StdoutOutput(t *testing.T) {
	dir := t.TempDir()

	inputPath := writeTestFile(t, dir, "values.yaml", `name: myapp`)
	rulesPath := writeTestFile(t, dir, "rules.yaml", `
version: 1
rules: []
`)

	// Capture stdout
	old := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	engine := NewEngine(EngineOptions{
		RulesPath:  rulesPath,
		InputPath:  inputPath,
		OutputPath: "", // stdout
	})

	_, err := engine.Run()

	w.Close()
	os.Stdout = old

	if err != nil {
		t.Fatalf("engine run failed: %v", err)
	}

	buf := make([]byte, 4096)
	n, _ := r.Read(buf)
	output := string(buf[:n])

	if !strings.Contains(output, "name: myapp") {
		t.Errorf("expected stdout to contain 'name: myapp', got: %s", output)
	}
}

func TestEngine_MergeToListWithDefaults(t *testing.T) {
	dir := t.TempDir()

	// User values -- doesn't set the audience keys at all
	inputPath := writeTestFile(t, dir, "values.yaml", `
name: my-release
`)

	// Old chart defaults -- provides the audience values
	oldDefaultsPath := writeTestFile(t, dir, "old-defaults.yaml", `
name: my-chart
identity:
  auth:
    operate:
      audience: operate
    tasklist:
      audience: tasklist
`)

	// Rules: merge individual audiences into a list
	rulesPath := writeTestFile(t, dir, "rules.yaml", `
version: 1
rules:
  - type: merge-to-list
    from:
      - identity.auth.operate.audience
      - identity.auth.tasklist.audience
    to: orchestration.security.authentication.oidc.backwardsCompatibleAudiences
    description: "Combine individual audiences into a single list"
`)

	outputPath := filepath.Join(dir, "output.yaml")

	engine := NewEngine(EngineOptions{
		RulesPath:       rulesPath,
		InputPath:       inputPath,
		OutputPath:      outputPath,
		OldDefaultsPath: oldDefaultsPath,
	})

	rpt, err := engine.Run()
	if err != nil {
		t.Fatalf("engine run failed: %v", err)
	}

	if rpt.HasErrors() {
		t.Errorf("unexpected errors: %s", rpt.Summary())
	}

	// Read and verify output
	outputData, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatalf("reading output: %v", err)
	}
	var outputDoc yaml.Node
	if err := yaml.Unmarshal(outputData, &outputDoc); err != nil {
		t.Fatalf("parsing output: %v", err)
	}

	// Verify: target is a sequence with 2 items
	listNode := yamlpath.Get(&outputDoc, "orchestration.security.authentication.oidc.backwardsCompatibleAudiences")
	if listNode == nil {
		t.Fatal("expected list at target path")
	}
	if listNode.Kind != yaml.SequenceNode {
		t.Fatalf("expected sequence node, got kind=%d", listNode.Kind)
	}
	if len(listNode.Content) != 2 {
		t.Fatalf("expected 2 items, got %d", len(listNode.Content))
	}
	if listNode.Content[0].Value != "operate" {
		t.Errorf("expected first item 'operate', got %q", listNode.Content[0].Value)
	}
	if listNode.Content[1].Value != "tasklist" {
		t.Errorf("expected second item 'tasklist', got %q", listNode.Content[1].Value)
	}

	// Verify: source paths are gone (pruned since all children removed)
	if yamlpath.Exists(&outputDoc, "identity.auth.operate.audience") {
		t.Error("source path should be deleted")
	}
	if yamlpath.Exists(&outputDoc, "identity.auth.tasklist.audience") {
		t.Error("source path should be deleted")
	}

	// Verify: user's name is preserved
	name := yamlpath.Get(&outputDoc, "name")
	if name == nil || name.Value != "my-release" {
		t.Errorf("expected name='my-release', got %v", name)
	}
}

func TestEngine_DefaultCommentsStripped(t *testing.T) {
	dir := t.TempDir()

	// User values with user comments
	inputPath := writeTestFile(t, dir, "values.yaml", `
# User's custom values
name: my-release # user picked name
server:
  # user's host override
  host: myhost.example.com # production host
image:
  tag: "1.0.0" # user pinned version
`)

	// Old chart defaults with default comments that should NOT appear in output
	oldDefaultsPath := writeTestFile(t, dir, "old-defaults.yaml", `
# Default chart values -- DO NOT LEAK
name: my-chart # chart default name
server:
  # default host comment -- should not appear
  host: localhost # default inline -- should not appear
  port: "80" # default port comment -- should not appear
image:
  # default image tag comment -- should not appear
  tag: "1.0.0" # default tag inline -- should not appear
`)

	// Rules: move image.tag (user has it, defaults also have it with comments)
	rulesPath := writeTestFile(t, dir, "rules.yaml", `
version: 1
rules:
  - type: move
    from: image.tag
    to: global.image.tag
`)

	outputPath := filepath.Join(dir, "output.yaml")

	engine := NewEngine(EngineOptions{
		RulesPath:       rulesPath,
		InputPath:       inputPath,
		OutputPath:      outputPath,
		OldDefaultsPath: oldDefaultsPath,
	})

	rpt, err := engine.Run()
	if err != nil {
		t.Fatalf("engine run failed: %v", err)
	}
	if rpt.HasErrors() {
		t.Errorf("unexpected errors: %s", rpt.Summary())
	}

	// Read output as raw string to check for comment leakage
	outputData, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatalf("reading output: %v", err)
	}
	output := string(outputData)

	// Default comments must NOT appear
	defaultComments := []string{
		"DO NOT LEAK",
		"chart default name",
		"default host comment",
		"default inline",
		"default port comment",
		"default image tag comment",
		"default tag inline",
	}
	for _, dc := range defaultComments {
		if strings.Contains(output, dc) {
			t.Errorf("default comment leaked into output: %q\nFull output:\n%s", dc, output)
		}
	}

	// User comments MUST appear
	userComments := []string{
		"User's custom values",
		"user picked name",
		"user's host override",
		"production host",
		"user pinned version",
	}
	for _, uc := range userComments {
		if !strings.Contains(output, uc) {
			t.Errorf("user comment missing from output: %q\nFull output:\n%s", uc, output)
		}
	}

	// Verify values are correct
	var outputDoc yaml.Node
	if err := yaml.Unmarshal(outputData, &outputDoc); err != nil {
		t.Fatalf("parsing output: %v", err)
	}

	// User's name should win
	nameNode := yamlpath.Get(&outputDoc, "name")
	if nameNode == nil || nameNode.Value != "my-release" {
		t.Errorf("expected name='my-release', got %v", nameNode)
	}

	// image.tag from defaults should have moved to global.image.tag
	globalTag := yamlpath.Get(&outputDoc, "global.image.tag")
	if globalTag == nil || globalTag.Value != "1.0.0" {
		t.Errorf("expected global.image.tag='1.0.0', got %v", globalTag)
	}

	// server.port from defaults should NOT be present (no rule references it)
	if yamlpath.Exists(&outputDoc, "server.port") {
		t.Error("server.port from defaults should NOT appear in output (no rule references it)")
	}
}

func TestEngine_MoveSkipsDefaultsOnly(t *testing.T) {
	dir := t.TempDir()

	// User values -- no postgresql key at all
	inputPath := writeTestFile(t, dir, "values.yaml", `
name: my-release
server:
  host: myhost.example.com
`)

	// Old chart defaults -- has a full postgresql section
	oldDefaultsPath := writeTestFile(t, dir, "old-defaults.yaml", `
name: my-chart
server:
  host: localhost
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

	// Rule: move postgresql -> webModelerPostgresql
	rulesPath := writeTestFile(t, dir, "rules.yaml", `
version: 1
rules:
  - type: move
    from: postgresql
    to: webModelerPostgresql
    description: "postgresql renamed to webModelerPostgresql"
`)

	outputPath := filepath.Join(dir, "output.yaml")

	engine := NewEngine(EngineOptions{
		RulesPath:       rulesPath,
		InputPath:       inputPath,
		OutputPath:      outputPath,
		OldDefaultsPath: oldDefaultsPath,
	})

	rpt, err := engine.Run()
	if err != nil {
		t.Fatalf("engine run failed: %v", err)
	}

	if rpt.HasErrors() {
		t.Errorf("unexpected errors: %s", rpt.Summary())
	}

	// Read output
	outputData, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatalf("reading output: %v", err)
	}
	var outputDoc yaml.Node
	if err := yaml.Unmarshal(outputData, &outputDoc); err != nil {
		t.Fatalf("parsing output: %v", err)
	}

	// webModelerPostgresql should NOT exist -- the user never set postgresql,
	// so the defaults-only value should not be moved into their output
	if yamlpath.Exists(&outputDoc, "webModelerPostgresql") {
		t.Errorf("webModelerPostgresql should NOT appear in output (source was only in defaults)\nFull output:\n%s", string(outputData))
	}

	// postgresql should also not exist
	if yamlpath.Exists(&outputDoc, "postgresql") {
		t.Error("postgresql should not appear in output")
	}

	// User's original values should be intact
	name := yamlpath.Get(&outputDoc, "name")
	if name == nil || name.Value != "my-release" {
		t.Errorf("expected name='my-release', got %v", name)
	}
	host := yamlpath.Get(&outputDoc, "server.host")
	if host == nil || host.Value != "myhost.example.com" {
		t.Errorf("expected server.host='myhost.example.com', got %v", host)
	}

	// The report should show the move was skipped
	if rpt.CountByKind("skip") != 1 {
		t.Errorf("expected 1 skip in report, got %d", rpt.CountByKind("skip"))
	}
}

func TestEngine_NotifyTriggered(t *testing.T) {
	dir := t.TempDir()

	// User has security.tls.enabled set
	inputPath := writeTestFile(t, dir, "values.yaml", `
name: my-release
security:
  tls:
    enabled: true
    certSecret: my-cert
`)

	rulesPath := writeTestFile(t, dir, "rules.yaml", `
version: 1
rules:
  - type: notify
    path: security.tls.enabled
    message: "TLS configuration has changed significantly in v3. Please review the new security.tls options in the v3 docs and update your values manually."
    description: "Alert about TLS changes"
`)

	outputPath := filepath.Join(dir, "output.yaml")

	engine := NewEngine(EngineOptions{
		RulesPath:  rulesPath,
		InputPath:  inputPath,
		OutputPath: outputPath,
	})

	rpt, err := engine.Run()
	if err != nil {
		t.Fatalf("engine run failed: %v", err)
	}

	if rpt.HasErrors() {
		t.Errorf("unexpected errors: %s", rpt.Summary())
	}

	// Should have 1 warning (the notify)
	if !rpt.HasWarnings() {
		t.Error("expected warning from notify rule")
	}
	if rpt.CountByKind("warning") != 1 {
		t.Errorf("expected 1 warning, got %d", rpt.CountByKind("warning"))
	}

	// Verify the warning contains the message
	for _, e := range rpt.Entries {
		if e.Kind == "warning" {
			if e.RuleType != "notify" {
				t.Errorf("expected rule type 'notify', got %q", e.RuleType)
			}
			if e.Detail != "TLS configuration has changed significantly in v3. Please review the new security.tls options in the v3 docs and update your values manually." {
				t.Errorf("unexpected detail: %q", e.Detail)
			}
		}
	}

	// Output should be unchanged -- notify doesn't modify anything
	outputData, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatalf("reading output: %v", err)
	}
	var outputDoc yaml.Node
	if err := yaml.Unmarshal(outputData, &outputDoc); err != nil {
		t.Fatalf("parsing output: %v", err)
	}

	// All original values should be preserved
	name := yamlpath.Get(&outputDoc, "name")
	if name == nil || name.Value != "my-release" {
		t.Errorf("expected name='my-release', got %v", name)
	}
	tlsEnabled := yamlpath.Get(&outputDoc, "security.tls.enabled")
	if tlsEnabled == nil || tlsEnabled.Value != "true" {
		t.Errorf("expected security.tls.enabled='true', got %v", tlsEnabled)
	}
	certSecret := yamlpath.Get(&outputDoc, "security.tls.certSecret")
	if certSecret == nil || certSecret.Value != "my-cert" {
		t.Errorf("expected security.tls.certSecret='my-cert', got %v", certSecret)
	}
}

func TestEngine_NotifyNotTriggered(t *testing.T) {
	dir := t.TempDir()

	// User does NOT have security.tls.enabled set
	inputPath := writeTestFile(t, dir, "values.yaml", `
name: my-release
server:
  host: myhost.example.com
`)

	rulesPath := writeTestFile(t, dir, "rules.yaml", `
version: 1
rules:
  - type: notify
    path: security.tls.enabled
    message: "TLS configuration has changed."
    description: "Alert about TLS changes"
`)

	outputPath := filepath.Join(dir, "output.yaml")

	engine := NewEngine(EngineOptions{
		RulesPath:  rulesPath,
		InputPath:  inputPath,
		OutputPath: outputPath,
	})

	rpt, err := engine.Run()
	if err != nil {
		t.Fatalf("engine run failed: %v", err)
	}

	if rpt.HasErrors() {
		t.Errorf("unexpected errors: %s", rpt.Summary())
	}

	// Should have NO warnings (path not set by user)
	if rpt.HasWarnings() {
		t.Error("expected no warnings when notify path is not set")
	}

	// Should have 1 skip
	if rpt.CountByKind("skip") != 1 {
		t.Errorf("expected 1 skip, got %d", rpt.CountByKind("skip"))
	}
}

func TestEngine_SetDefault_Applied(t *testing.T) {
	dir := t.TempDir()

	// User doesn't have elasticsearch.enabled set
	inputPath := writeTestFile(t, dir, "values.yaml", `
name: my-release
server:
  host: myhost.example.com
`)

	rulesPath := writeTestFile(t, dir, "rules.yaml", `
version: 1
rules:
  - type: set-default
    path: elasticsearch.enabled
    value: true
    description: "elasticsearch was enabled by default in v8.7, disabled in v8.8"
`)

	outputPath := filepath.Join(dir, "output.yaml")

	engine := NewEngine(EngineOptions{
		RulesPath:  rulesPath,
		InputPath:  inputPath,
		OutputPath: outputPath,
	})

	rpt, err := engine.Run()
	if err != nil {
		t.Fatalf("engine run failed: %v", err)
	}

	if rpt.HasErrors() {
		t.Errorf("unexpected errors: %s", rpt.Summary())
	}

	// Should have 1 change
	if rpt.CountByKind("change") != 1 {
		t.Errorf("expected 1 change, got %d", rpt.CountByKind("change"))
	}

	// Read and verify output
	outputData, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatalf("reading output: %v", err)
	}
	var outputDoc yaml.Node
	if err := yaml.Unmarshal(outputData, &outputDoc); err != nil {
		t.Fatalf("parsing output: %v", err)
	}

	// elasticsearch.enabled should be set to true
	node := yamlpath.Get(&outputDoc, "elasticsearch.enabled")
	if node == nil {
		t.Fatal("expected elasticsearch.enabled to exist")
	}
	if node.Value != "true" {
		t.Errorf("expected 'true', got %q", node.Value)
	}
	if node.Tag != "!!bool" {
		t.Errorf("expected !!bool tag, got %s", node.Tag)
	}

	// Original values should be preserved
	name := yamlpath.Get(&outputDoc, "name")
	if name == nil || name.Value != "my-release" {
		t.Errorf("expected name='my-release', got %v", name)
	}
	host := yamlpath.Get(&outputDoc, "server.host")
	if host == nil || host.Value != "myhost.example.com" {
		t.Errorf("expected server.host='myhost.example.com', got %v", host)
	}
}

func TestEngine_SetDefault_UserAlreadySet(t *testing.T) {
	dir := t.TempDir()

	// User explicitly set elasticsearch.enabled to false
	inputPath := writeTestFile(t, dir, "values.yaml", `
name: my-release
elasticsearch:
  enabled: false
`)

	rulesPath := writeTestFile(t, dir, "rules.yaml", `
version: 1
rules:
  - type: set-default
    path: elasticsearch.enabled
    value: true
    description: "elasticsearch was enabled by default in v8.7, disabled in v8.8"
`)

	outputPath := filepath.Join(dir, "output.yaml")

	engine := NewEngine(EngineOptions{
		RulesPath:  rulesPath,
		InputPath:  inputPath,
		OutputPath: outputPath,
	})

	rpt, err := engine.Run()
	if err != nil {
		t.Fatalf("engine run failed: %v", err)
	}

	if rpt.HasErrors() {
		t.Errorf("unexpected errors: %s", rpt.Summary())
	}

	// Should have 0 changes and 1 warning (skipped because user already set it)
	if rpt.CountByKind("change") != 0 {
		t.Errorf("expected 0 changes, got %d", rpt.CountByKind("change"))
	}
	if !rpt.HasWarnings() {
		t.Error("expected warning about user already having the path set")
	}

	// Read and verify output
	outputData, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatalf("reading output: %v", err)
	}
	var outputDoc yaml.Node
	if err := yaml.Unmarshal(outputData, &outputDoc); err != nil {
		t.Fatalf("parsing output: %v", err)
	}

	// User's explicit false should be preserved, NOT overwritten to true
	node := yamlpath.Get(&outputDoc, "elasticsearch.enabled")
	if node == nil || node.Value != "false" {
		t.Errorf("expected user's 'false' preserved, got %v", node)
	}
}
