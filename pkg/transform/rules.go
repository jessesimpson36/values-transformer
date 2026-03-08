package transform

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

// LoadRules reads and parses a rules file from disk.
func LoadRules(path string) (*RulesFile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading rules file: %w", err)
	}
	return ParseRules(data)
}

// ParseRules parses a rules file from YAML bytes.
func ParseRules(data []byte) (*RulesFile, error) {
	var rf RulesFile
	if err := yaml.Unmarshal(data, &rf); err != nil {
		return nil, fmt.Errorf("parsing rules YAML: %w", err)
	}
	if rf.Version == 0 {
		rf.Version = 1
	}
	if rf.Version != 1 {
		return nil, fmt.Errorf("unsupported rules file version: %d", rf.Version)
	}
	if err := validateRules(&rf); err != nil {
		return nil, err
	}
	return &rf, nil
}

// validateRules checks that each rule has the required fields for its type.
func validateRules(rf *RulesFile) error {
	for i, r := range rf.Rules {
		switch r.Type {
		case RuleMove:
			if r.FromPath() == "" {
				return fmt.Errorf("rule %d (move): 'from' is required", i+1)
			}
			if r.To == "" {
				return fmt.Errorf("rule %d (move): 'to' is required", i+1)
			}

		case RuleDelete:
			if r.Path == "" {
				return fmt.Errorf("rule %d (delete): 'path' is required", i+1)
			}

		case RuleRetype:
			if r.Path == "" {
				return fmt.Errorf("rule %d (retype): 'path' is required", i+1)
			}
			switch TargetType(r.ToType) {
			case TargetInt, TargetFloat, TargetBool, TargetString:
				// valid
			default:
				return fmt.Errorf("rule %d (retype): invalid to_type %q (must be int, float, bool, or string)", i+1, r.ToType)
			}

		case RuleMapValues:
			path := r.Path
			if path == "" {
				path = r.FromPath()
			}
			if path == "" {
				return fmt.Errorf("rule %d (map-values): 'path' is required", i+1)
			}
			if len(r.Mapping) == 0 {
				return fmt.Errorf("rule %d (map-values): 'mapping' must not be empty", i+1)
			}

		case RuleTemplate:
			if len(r.FromPaths()) == 0 {
				return fmt.Errorf("rule %d (template): 'from' is required (string or list)", i+1)
			}
			if r.To == "" {
				return fmt.Errorf("rule %d (template): 'to' is required", i+1)
			}
			if r.Template == "" {
				return fmt.Errorf("rule %d (template): 'template' is required", i+1)
			}

		case RuleMergeToList:
			if len(r.FromPaths()) == 0 {
				return fmt.Errorf("rule %d (merge-to-list): 'from' is required (one or more paths)", i+1)
			}
			if r.To == "" {
				return fmt.Errorf("rule %d (merge-to-list): 'to' is required", i+1)
			}

		case RuleNotify:
			if r.Path == "" {
				return fmt.Errorf("rule %d (notify): 'path' is required", i+1)
			}
			if r.Message == "" {
				return fmt.Errorf("rule %d (notify): 'message' is required", i+1)
			}

		case RuleSetDefault:
			if r.Path == "" {
				return fmt.Errorf("rule %d (set-default): 'path' is required", i+1)
			}
			if r.Value.Kind == 0 {
				return fmt.Errorf("rule %d (set-default): 'value' is required", i+1)
			}

		default:
			return fmt.Errorf("rule %d: unknown rule type %q", i+1, r.Type)
		}
	}
	return nil
}
