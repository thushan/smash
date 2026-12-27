package cli

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/thushan/smash/internal/smash"
)

func TestScanReport(t *testing.T) {
	// Exercise the CLI defaults and the JSON on disk, including silent mode.
	defaults := *af
	t.Cleanup(func() { *af = defaults })
	root := t.TempDir()
	for name, data := range map[string][]byte{
		"small":       make([]byte, 200000),
		"small-copy":  make([]byte, 200000),
		"large":       make([]byte, 300000),
		"empty":       nil,
		"ignored.log": []byte("log"),
	} {
		if err := os.WriteFile(filepath.Join(root, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}

	af.Silent = true
	af.DisableMeta = true
	af.ExcludeFile = []string{"*.log"}
	af.OutputFile = filepath.Join(t.TempDir(), "report.json")
	scan := func() smash.ReportOutput {
		t.Helper()
		if err := runE(rootCmd, []string{root, root + string(os.PathSeparator) + "."}); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(af.OutputFile)
		if err != nil {
			t.Fatal(err)
		}
		var report smash.ReportOutput
		if err := json.Unmarshal(data, &report); err != nil {
			t.Fatal(err)
		}
		return report
	}

	report := scan()
	s := report.Summary
	if s.TotalFiles != 4 || s.UniqueFiles != 2 || s.DuplicateFiles != 1 || s.DuplicateFileSize != 200000 ||
		len(s.TopFiles) != 1 || s.TopFiles[0].Size != 200000 || len(report.Analysis.Dupes) != 1 {
		t.Fatalf("unexpected groups for same samples at different sizes: %+v", report)
	}
	if s.EmptyFiles != 0 || len(report.Analysis.Empty) != 0 {
		t.Fatal("empty file included by default")
	}
	af.IgnoreEmpty = false
	if got := scan(); got.Summary.EmptyFiles != 1 || len(got.Analysis.Empty) != 1 {
		t.Fatal("empty file missing with --ignore-empty=false")
	}
	af.MinSize = 1
	if got := scan(); got.Summary.EmptyFiles != 0 {
		t.Fatal("empty file below the minimum size was included")
	}
}

func TestSilentCommands(t *testing.T) {
	defaults := *af
	t.Cleanup(func() { *af = defaults })
	root := t.TempDir()
	af.Silent = true
	af.OutputFile = filepath.Join(root, "missing", "report.json")
	if err := runE(rootCmd, []string{root}); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing output directory: got %v", err)
	}
	af.OutputFile = filepath.Join(root, "report.json")
	af.ShowVersion = true
	if err := runE(rootCmd, []string{root}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(af.OutputFile); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("--version should skip scanning: %v", err)
	}
	af.ShowVersion = false
	af.ExcludeDir = []string{"["}
	if err := runE(rootCmd, []string{root}); err == nil {
		t.Fatal("malformed exclusion succeeded")
	}
}
