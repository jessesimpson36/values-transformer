package transform

import (
	"fmt"
	"os"

	"github.com/jessebot/values-transform/pkg/report"
	yamlpath "github.com/jessebot/values-transform/pkg/yaml"
	"gopkg.in/yaml.v3"
)

// EngineOptions configures the transformation engine.
type EngineOptions struct {
	// RulesPath is the path to the rules YAML file.
	RulesPath string

	// InputPath is the path to the user's values.yaml.
	InputPath string

	// OutputPath is the path to write the transformed values.yaml.
	// If empty, output is written to stdout.
	OutputPath string

	// OldDefaultsPath is the optional path to the old chart's default values.yaml.
	OldDefaultsPath string

	// NewDefaultsPath is the optional path to the new chart's default values.yaml.
	// (reserved for future use)
	NewDefaultsPath string

	// DryRun if true, only reports what would change without writing output.
	DryRun bool
}

// Engine performs the transformation of a user's values.yaml.
type Engine struct {
	opts EngineOptions
}

// NewEngine creates a new Engine with the given options.
func NewEngine(opts EngineOptions) *Engine {
	return &Engine{opts: opts}
}

// Run executes the full transformation pipeline:
// 1. Load rules
// 2. Load user values
// 3. Optionally load and merge old chart defaults
// 4. Apply rules
// 5. Write output
func (e *Engine) Run() (*report.Report, error) {
	// 1. Load rules
	rules, err := LoadRules(e.opts.RulesPath)
	if err != nil {
		return nil, fmt.Errorf("loading rules: %w", err)
	}

	// 2. Load user values as yaml.Node tree
	userDoc, err := loadYAMLFile(e.opts.InputPath)
	if err != nil {
		return nil, fmt.Errorf("loading input values: %w", err)
	}

	// Keep a pristine clone of user values for conflict detection
	originalUserValues := yamlpath.Clone(userDoc)

	// 3. Optionally load old chart defaults and merge with user values
	if e.opts.OldDefaultsPath != "" {
		defaultsDoc, err := loadYAMLFile(e.opts.OldDefaultsPath)
		if err != nil {
			return nil, fmt.Errorf("loading old defaults: %w", err)
		}
		// Merge: user values take precedence over defaults.
		// We merge defaults under user values, so that any key the user
		// hasn't set gets the default value for rule resolution.
		userDoc = yamlpath.MergeNodes(defaultsDoc, userDoc)
	}

	// 4. Apply rules
	rpt := e.applyRules(userDoc, originalUserValues, rules)

	// 5. Prune empty mappings left behind by moves/deletes
	yamlpath.PruneEmptyMappings(userDoc)

	// 6. Write output
	if !e.opts.DryRun {
		if err := e.writeOutput(userDoc); err != nil {
			return rpt, fmt.Errorf("writing output: %w", err)
		}
	}

	return rpt, nil
}

// applyRules applies each rule in order and collects results into a report.
func (e *Engine) applyRules(root, originalUserValues *yaml.Node, rf *RulesFile) *report.Report {
	rpt := report.New()

	for _, rule := range rf.Rules {
		ruleType := string(rule.Type)
		desc := rule.Description

		var result ApplyResult

		switch rule.Type {
		case RuleMove:
			result = applyMove(root, originalUserValues, &rule)
		case RuleDelete:
			result = applyDelete(root, &rule)
		case RuleRetype:
			result = applyRetype(root, &rule)
		case RuleMapValues:
			result = applyMapValues(root, &rule)
		case RuleTemplate:
			result = applyTemplate(root, originalUserValues, &rule)
		case RuleMergeToList:
			result = applyMergeToList(root, originalUserValues, &rule)
		default:
			rpt.AddError(ruleType, "", desc, fmt.Sprintf("unknown rule type: %s", rule.Type))
			continue
		}

		path := rule.Path
		if path == "" {
			path = rule.FromPath()
		}
		if path == "" {
			path = rule.To
		}

		switch {
		case result.Err != nil:
			rpt.AddError(ruleType, path, desc, result.Err.Error())
		case result.NotFound:
			rpt.AddSkip(ruleType, path, desc, result.Detail)
		case result.Skipped:
			rpt.AddWarning(ruleType, path, desc, result.Detail)
		case result.Applied:
			rpt.AddChange(ruleType, path, desc, result.Detail)
		}
	}

	return rpt
}

// writeOutput serializes the yaml.Node tree to the output path or stdout.
func (e *Engine) writeOutput(doc *yaml.Node) error {
	var encoder *yaml.Encoder
	if e.opts.OutputPath == "" || e.opts.OutputPath == "-" {
		encoder = yaml.NewEncoder(os.Stdout)
	} else {
		f, err := os.Create(e.opts.OutputPath)
		if err != nil {
			return fmt.Errorf("creating output file: %w", err)
		}
		defer f.Close()
		encoder = yaml.NewEncoder(f)
	}
	encoder.SetIndent(2)
	defer encoder.Close()

	if err := encoder.Encode(doc); err != nil {
		return fmt.Errorf("encoding YAML: %w", err)
	}
	return nil
}

// loadYAMLFile reads a YAML file and returns its yaml.Node tree.
func loadYAMLFile(path string) (*yaml.Node, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("parsing %s: %w", path, err)
	}
	return &doc, nil
}
