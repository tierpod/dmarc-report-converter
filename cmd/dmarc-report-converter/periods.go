package main

import (
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/tierpod/dmarc-report-converter/pkg/dmarc"
)

// Period is an item of the periods section of config. Each period produces its own set of output
// files from the same input directory.
type Period struct {
	Name string `yaml:"name"`
	// Days limits the period to the reports which ended within this number of days. Zero means no
	// limit.
	Days int `yaml:"days"`
}

// contains returns true if a report with the given end of date range belongs to the period.
func (p Period) contains(end, now time.Time) bool {
	return p.Days == 0 || now.Sub(end) < time.Duration(p.Days)*24*time.Hour
}

var fileExtRegexp = regexp.MustCompile(`^\.[A-Za-z0-9]+$`)

// validatePeriods checks periods and output.clean_dir options.
func validatePeriods(c *config) error {
	if c.Output.CleanDir != "" {
		if c.Output.isStdout() {
			return fmt.Errorf("'output.clean_dir' can't be used if output is stdout")
		}
		if !fileExtRegexp.MatchString(filepath.Ext(c.Output.File)) {
			return fmt.Errorf("'output.file' must have a file extension to use 'output.clean_dir'")
		}
	}

	if len(c.Periods) == 0 {
		return nil
	}

	if c.Input.Delete {
		return fmt.Errorf("'input.delete' can't be used with 'periods': input files are needed for the next run")
	}

	// without the period name, periods would overwrite or delete output files of each other
	if !c.Output.isStdout() && !strings.Contains(c.Output.File, ".Period") {
		return fmt.Errorf("'output.file' must contain {{ .Period }} to use 'periods'")
	}
	if c.Output.CleanDir != "" && !strings.Contains(c.Output.CleanDir, ".Period") {
		return fmt.Errorf("'output.clean_dir' must contain {{ .Period }} to use 'periods'")
	}

	names := make(map[string]bool)
	for _, p := range c.Periods {
		if p.Name == "" || p.Name == "." || p.Name == ".." || strings.ContainsAny(p.Name, `/\`) {
			return fmt.Errorf("'periods': invalid name '%v'", p.Name)
		}
		if names[p.Name] {
			return fmt.Errorf("'periods': duplicate name '%v'", p.Name)
		}
		if p.Days < 0 {
			return fmt.Errorf("'periods': days must not be negative for '%v'", p.Name)
		}
		names[p.Name] = true
	}

	return nil
}

// selectReports returns copies of the reports which belong to the period. Merging modifies records
// in place, so periods must not share them.
func selectReports(reports []dmarc.Report, p Period, now time.Time) []dmarc.Report {
	var result []dmarc.Report
	for _, r := range reports {
		if p.contains(r.ReportMetadata.DateRange.End.Time, now) {
			r.Records = append([]dmarc.Record(nil), r.Records...)
			result = append(result, r)
		}
	}
	return result
}

// cleanDir deletes files with extension ext from dir and its subdirectories, except files listed in
// keep, then deletes subdirectories which became empty.
func cleanDir(dir, ext string, keep []string) error {
	dir = filepath.Clean(dir)

	keepSet := make(map[string]bool)
	for _, f := range keep {
		rel, err := filepath.Rel(dir, f)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return fmt.Errorf("output file %v is outside of clean_dir %v, nothing deleted", f, dir)
		}
		keepSet[filepath.Clean(f)] = true
	}

	if _, err := os.Stat(dir); os.IsNotExist(err) {
		return nil
	}

	parents := make(map[string]bool)
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.Type().IsRegular() || filepath.Ext(path) != ext || keepSet[path] {
			return nil
		}

		log.Printf("[DEBUG] clean: delete %v", path)
		if err := os.Remove(path); err != nil {
			return err
		}
		parents[filepath.Dir(path)] = true
		return nil
	})
	if err != nil {
		return err
	}

	for p := range parents {
		// os.Remove refuses to delete a non-empty directory, so stop at the first error
		for ; p != dir; p = filepath.Dir(p) {
			if os.Remove(p) != nil {
				break
			}
		}
	}

	return nil
}
