package report

import (
	"fmt"
	"io"
	"strings"
)

// EntryKind categorizes a report entry.
type EntryKind string

const (
	KindChange  EntryKind = "change"
	KindWarning EntryKind = "warning"
	KindSkip    EntryKind = "skip"
	KindError   EntryKind = "error"
)

// Entry represents a single item in the transformation report.
type Entry struct {
	Kind        EntryKind
	RuleType    string
	Path        string
	Description string
	Detail      string
}

// Report collects all entries produced during a transformation run.
type Report struct {
	Entries []Entry
}

// New creates a new empty Report.
func New() *Report {
	return &Report{}
}

// AddChange records a successful transformation.
func (r *Report) AddChange(ruleType, path, description, detail string) {
	r.Entries = append(r.Entries, Entry{
		Kind:        KindChange,
		RuleType:    ruleType,
		Path:        path,
		Description: description,
		Detail:      detail,
	})
}

// AddWarning records a warning (e.g., skipped conflict).
func (r *Report) AddWarning(ruleType, path, description, detail string) {
	r.Entries = append(r.Entries, Entry{
		Kind:        KindWarning,
		RuleType:    ruleType,
		Path:        path,
		Description: description,
		Detail:      detail,
	})
}

// AddSkip records a skipped rule (key not found).
func (r *Report) AddSkip(ruleType, path, description, detail string) {
	r.Entries = append(r.Entries, Entry{
		Kind:        KindSkip,
		RuleType:    ruleType,
		Path:        path,
		Description: description,
		Detail:      detail,
	})
}

// AddError records an error during rule application.
func (r *Report) AddError(ruleType, path, description, detail string) {
	r.Entries = append(r.Entries, Entry{
		Kind:        KindError,
		RuleType:    ruleType,
		Path:        path,
		Description: description,
		Detail:      detail,
	})
}

// HasErrors returns true if any error entries were recorded.
func (r *Report) HasErrors() bool {
	for _, e := range r.Entries {
		if e.Kind == KindError {
			return true
		}
	}
	return false
}

// HasWarnings returns true if any warning entries were recorded.
func (r *Report) HasWarnings() bool {
	for _, e := range r.Entries {
		if e.Kind == KindWarning {
			return true
		}
	}
	return false
}

// CountByKind returns the number of entries of a given kind.
func (r *Report) CountByKind(kind EntryKind) int {
	count := 0
	for _, e := range r.Entries {
		if e.Kind == kind {
			count++
		}
	}
	return count
}

// Print writes a human-readable report to the given writer.
func (r *Report) Print(w io.Writer) {
	changes := r.CountByKind(KindChange)
	warnings := r.CountByKind(KindWarning)
	skips := r.CountByKind(KindSkip)
	errors := r.CountByKind(KindError)

	fmt.Fprintf(w, "\n=== Transformation Report ===\n")
	fmt.Fprintf(w, "Changes: %d | Warnings: %d | Skipped: %d | Errors: %d\n\n", changes, warnings, skips, errors)

	if changes > 0 {
		fmt.Fprintf(w, "Changes:\n")
		for _, e := range r.Entries {
			if e.Kind == KindChange {
				printEntry(w, e)
			}
		}
		fmt.Fprintln(w)
	}

	if warnings > 0 {
		fmt.Fprintf(w, "Warnings:\n")
		for _, e := range r.Entries {
			if e.Kind == KindWarning {
				printEntry(w, e)
			}
		}
		fmt.Fprintln(w)
	}

	if skips > 0 {
		fmt.Fprintf(w, "Skipped:\n")
		for _, e := range r.Entries {
			if e.Kind == KindSkip {
				printEntry(w, e)
			}
		}
		fmt.Fprintln(w)
	}

	if errors > 0 {
		fmt.Fprintf(w, "Errors:\n")
		for _, e := range r.Entries {
			if e.Kind == KindError {
				printEntry(w, e)
			}
		}
		fmt.Fprintln(w)
	}
}

// Summary returns a one-line summary string.
func (r *Report) Summary() string {
	changes := r.CountByKind(KindChange)
	warnings := r.CountByKind(KindWarning)
	skips := r.CountByKind(KindSkip)
	errors := r.CountByKind(KindError)
	return fmt.Sprintf("%d changes, %d warnings, %d skipped, %d errors", changes, warnings, skips, errors)
}

func printEntry(w io.Writer, e Entry) {
	desc := e.Description
	if desc == "" {
		desc = e.Detail
	}
	parts := []string{fmt.Sprintf("  [%s]", e.RuleType)}
	if e.Path != "" {
		parts = append(parts, e.Path)
	}
	if desc != "" {
		parts = append(parts, "-", desc)
	}
	if e.Detail != "" && e.Detail != desc {
		parts = append(parts, fmt.Sprintf("(%s)", e.Detail))
	}
	fmt.Fprintln(w, strings.Join(parts, " "))
}
