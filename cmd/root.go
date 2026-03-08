package cmd

import (
	"fmt"
	"os"

	"github.com/jessebot/values-transform/pkg/transform"
	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "values-transform",
	Short: "Transform Helm chart values.yaml between major versions",
	Long: `values-transform reads a YAML rules file that defines transformations
between Helm chart major versions, and applies those transformations to a
user's values.yaml to produce an updated file compatible with the new chart version.

Supported transformation types:
  - move:       Rename or relocate a key (e.g., image.tag -> global.image.tag)
  - delete:     Remove a deprecated key
  - retype:     Change a value's type (e.g., string -> int)
  - map-values: Map old discrete values to new ones
  - template:   Compute a new value from old values using Go templates`,
}

var migrateCmd = &cobra.Command{
	Use:   "migrate",
	Short: "Apply transformation rules to a values.yaml file",
	Long: `Migrate applies the transformation rules defined in a rules file to the input
values.yaml and writes the result to the output path.

Examples:
  # Basic migration
  values-transform migrate --rules rules/v2-to-v3.yaml --input my-values.yaml --output my-values-v3.yaml

  # With old chart defaults for fallback resolution
  values-transform migrate --rules rules/v2-to-v3.yaml --input my-values.yaml \
    --old-defaults charts/v2/values.yaml --output my-values-v3.yaml

  # Dry-run (show what would change without writing)
  values-transform migrate --rules rules/v2-to-v3.yaml --input my-values.yaml --dry-run`,
	RunE: runMigrate,
}

var (
	rulesPath       string
	inputPath       string
	outputPath      string
	oldDefaultsPath string
	newDefaultsPath string
	dryRun          bool
)

func init() {
	migrateCmd.Flags().StringVarP(&rulesPath, "rules", "r", "", "Path to the transformation rules YAML file (required)")
	migrateCmd.Flags().StringVarP(&inputPath, "input", "i", "", "Path to the user's values.yaml file (required)")
	migrateCmd.Flags().StringVarP(&outputPath, "output", "o", "", "Path to write the transformed values.yaml (default: stdout)")
	migrateCmd.Flags().StringVar(&oldDefaultsPath, "old-defaults", "", "Path to the old chart's default values.yaml (optional)")
	migrateCmd.Flags().StringVar(&newDefaultsPath, "new-defaults", "", "Path to the new chart's default values.yaml (optional, reserved)")
	migrateCmd.Flags().BoolVar(&dryRun, "dry-run", false, "Show what would change without writing output")

	_ = migrateCmd.MarkFlagRequired("rules")
	_ = migrateCmd.MarkFlagRequired("input")

	rootCmd.AddCommand(migrateCmd)
}

func runMigrate(cmd *cobra.Command, args []string) error {
	engine := transform.NewEngine(transform.EngineOptions{
		RulesPath:       rulesPath,
		InputPath:       inputPath,
		OutputPath:      outputPath,
		OldDefaultsPath: oldDefaultsPath,
		NewDefaultsPath: newDefaultsPath,
		DryRun:          dryRun,
	})

	rpt, err := engine.Run()
	if err != nil {
		return err
	}

	// Always print the report to stderr so it doesn't mix with YAML output
	rpt.Print(os.Stderr)

	if rpt.HasErrors() {
		return fmt.Errorf("transformation completed with errors (see report above)")
	}

	return nil
}

// Execute runs the root command.
func Execute() error {
	return rootCmd.Execute()
}
