package report

import (
	"bytes"
	"strings"
	"testing"
)

func TestReport_AddEntries(t *testing.T) {
	r := New()
	r.AddChange("move", "image.tag", "moved", "image.tag -> global.image.tag")
	r.AddWarning("move", "other.key", "conflict", "target exists")
	r.AddSkip("delete", "missing.key", "not found", "key not in input")
	r.AddError("retype", "bad.key", "failed", "cannot convert")

	if r.CountByKind(KindChange) != 1 {
		t.Errorf("expected 1 change, got %d", r.CountByKind(KindChange))
	}
	if r.CountByKind(KindWarning) != 1 {
		t.Errorf("expected 1 warning, got %d", r.CountByKind(KindWarning))
	}
	if r.CountByKind(KindSkip) != 1 {
		t.Errorf("expected 1 skip, got %d", r.CountByKind(KindSkip))
	}
	if r.CountByKind(KindError) != 1 {
		t.Errorf("expected 1 error, got %d", r.CountByKind(KindError))
	}
}

func TestReport_HasErrors(t *testing.T) {
	r := New()
	if r.HasErrors() {
		t.Error("empty report should not have errors")
	}
	r.AddError("test", "path", "desc", "detail")
	if !r.HasErrors() {
		t.Error("report should have errors")
	}
}

func TestReport_HasWarnings(t *testing.T) {
	r := New()
	if r.HasWarnings() {
		t.Error("empty report should not have warnings")
	}
	r.AddWarning("test", "path", "desc", "detail")
	if !r.HasWarnings() {
		t.Error("report should have warnings")
	}
}

func TestReport_Summary(t *testing.T) {
	r := New()
	r.AddChange("move", "a", "", "")
	r.AddChange("delete", "b", "", "")
	r.AddWarning("move", "c", "", "")

	summary := r.Summary()
	if !strings.Contains(summary, "2 changes") {
		t.Errorf("summary should mention 2 changes: %s", summary)
	}
	if !strings.Contains(summary, "1 warning") {
		t.Errorf("summary should mention 1 warning: %s", summary)
	}
}

func TestReport_Print(t *testing.T) {
	r := New()
	r.AddChange("move", "image.tag", "moved tag", "image.tag -> global.image.tag")
	r.AddWarning("move", "conflict.key", "conflict", "target exists")
	r.AddSkip("delete", "missing", "not found", "key not in input")
	r.AddError("retype", "bad", "conversion failed", "cannot convert 'abc' to int")

	var buf bytes.Buffer
	r.Print(&buf)

	output := buf.String()
	if !strings.Contains(output, "Transformation Report") {
		t.Error("output should contain header")
	}
	if !strings.Contains(output, "Changes:") {
		t.Error("output should contain Changes section")
	}
	if !strings.Contains(output, "Warnings:") {
		t.Error("output should contain Warnings section")
	}
	if !strings.Contains(output, "Skipped:") {
		t.Error("output should contain Skipped section")
	}
	if !strings.Contains(output, "Errors:") {
		t.Error("output should contain Errors section")
	}
	if !strings.Contains(output, "image.tag") {
		t.Error("output should contain affected paths")
	}
}

func TestReport_EmptyPrint(t *testing.T) {
	r := New()
	var buf bytes.Buffer
	r.Print(&buf)

	output := buf.String()
	if !strings.Contains(output, "Changes: 0") {
		t.Error("empty report should show 0 changes")
	}
}
