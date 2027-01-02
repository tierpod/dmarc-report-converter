package main

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"
)

const day = 24 * time.Hour

const periodsConfig = `
input:
  dir: "%[1]s/in"
output:
  file: "%[1]s/out/{{ .Period }}/{{ .PolicyPublished.Domain }}/{{ .ReportMetadata.ReportID }}.txt"
  clean_dir: "%[1]s/out/{{ .Period }}"
  format: "external_template"
  external_template: "%[1]s/tmpl"
merge_reports: yes
periods:
  - name: "today"
    days: 1
  - name: "week"
    days: 7
  - name: "all"
`

func writeFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0644); err != nil {
		t.Fatal(err)
	}
}

// writeReport creates an input file with one record, its one-day date range ended age ago.
func writeReport(t *testing.T, root, id, domain string, count int, age time.Duration) {
	t.Helper()
	end := time.Now().Add(-age)
	writeFile(t, filepath.Join(root, "in", id+".xml"), fmt.Sprintf(`<?xml version="1.0"?>
<feedback>
  <report_metadata><org_name>org</org_name><email>a@org.test</email><report_id>%s</report_id>
    <date_range><begin>%d</begin><end>%d</end></date_range></report_metadata>
  <policy_published><domain>%s</domain></policy_published>
  <record><row><source_ip>192.0.2.1</source_ip><count>%d</count></row></record>
</feedback>`, id, end.Add(-day).Unix(), end.Unix(), domain, count))
}

// readOutput returns content of all files from the output directory.
func readOutput(t *testing.T, root string) map[string]string {
	t.Helper()
	result := make(map[string]string)
	out := filepath.Join(root, "out")
	err := filepath.Walk(out, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		rel, _ := filepath.Rel(out, path)
		result[filepath.ToSlash(rel)] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func convertPeriods(t *testing.T, root string) error {
	t.Helper()
	writeFile(t, filepath.Join(root, "tmpl"), "{{ .Report.MessagesStats.All }}")
	cfgPath := filepath.Join(root, "config.yaml")
	writeFile(t, cfgPath, fmt.Sprintf(periodsConfig, filepath.ToSlash(root)))
	cfg, err := loadConfig(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	c, err := newFilesConverter(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return c.ConvertWrite()
}

func TestPeriods(t *testing.T) {
	root := t.TempDir()
	writeReport(t, root, "1", "a.test", 1, time.Hour)
	writeReport(t, root, "2", "a.test", 10, 3*day)
	writeReport(t, root, "3", "a.test", 100, 30*day)
	writeReport(t, root, "4", "b.test", 1000, 3*day)

	// outdated output files, and files which don't belong to clean_dir
	writeFile(t, filepath.Join(root, "out/today/gone.test/0.txt"), "old")
	writeFile(t, filepath.Join(root, "out/today/a.test/0.txt"), "old")
	writeFile(t, filepath.Join(root, "out/today/a.test/keep.css"), "css")
	writeFile(t, filepath.Join(root, "out/index.txt"), "index")

	if err := convertPeriods(t, root); err != nil {
		t.Fatal(err)
	}

	expect := map[string]string{
		"today/a.test/1.txt":    "1",
		"week/a.test/1.txt":     "11",
		"week/b.test/4.txt":     "1000",
		"all/a.test/1.txt":      "111",
		"all/b.test/4.txt":      "1000",
		"today/a.test/keep.css": "css",
		"index.txt":             "index",
	}
	if got := readOutput(t, root); !reflect.DeepEqual(got, expect) {
		t.Errorf("got %v, expect %v", got, expect)
	}
	if _, err := os.Stat(filepath.Join(root, "out/today/gone.test")); !os.IsNotExist(err) {
		t.Errorf("empty directory is not deleted: %v", err)
	}
}

func TestPeriodsEmpty(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "out/today/a.test/0.txt"), "old")

	// nothing to convert at all: return error and keep existing files
	if err := convertPeriods(t, root); err == nil {
		t.Error("expect error for empty input directory")
	}
	if got := readOutput(t, root); len(got) != 1 {
		t.Errorf("unexpected output files: %v", got)
	}

	// nothing to convert for one of periods: not an error
	writeReport(t, root, "1", "a.test", 1, 3*day)
	if err := convertPeriods(t, root); err != nil {
		t.Fatal(err)
	}
	var names []string
	for k := range readOutput(t, root) {
		names = append(names, k)
	}
	sort.Strings(names)
	if expect := []string{"all/a.test/1.txt", "week/a.test/1.txt"}; !reflect.DeepEqual(names, expect) {
		t.Errorf("got %v, expect %v", names, expect)
	}
}

func TestPeriodContains(t *testing.T) {
	now := time.Now()
	tests := []struct {
		days   int
		age    time.Duration
		expect bool
	}{
		{1, 0, true},
		{1, day - time.Second, true},
		{1, day, false},
		{7, 7*day - time.Second, true},
		{7, 7 * day, false},
		{0, 10000 * day, true},
	}
	for _, tt := range tests {
		if got := (Period{Days: tt.days}).contains(now.Add(-tt.age), now); got != tt.expect {
			t.Errorf("days %v, age %v: got %v", tt.days, tt.age, got)
		}
	}
}

func TestCleanDirOutside(t *testing.T) {
	root := t.TempDir()
	old := filepath.Join(root, "a", "old.html")
	writeFile(t, old, "")

	if err := cleanDir(filepath.Join(root, "a"), ".html", []string{filepath.Join(root, "b", "new.html")}); err == nil {
		t.Error("expect error")
	}
	if _, err := os.Stat(old); err != nil {
		t.Errorf("file must not be deleted: %v", err)
	}
}

func TestValidatePeriods(t *testing.T) {
	tests := map[string]struct {
		file, cleanDir string
		delete         bool
		periods        []Period
		err            string
	}{
		"no periods":            {file: "/x/a.html"},
		"valid":                 {file: "/x/{{ .Period }}/a.html", cleanDir: "/x/{{ .Period }}", periods: []Period{{"a", 1}, {"b", 0}}},
		"stdout":                {file: "stdout", periods: []Period{{"a", 1}}},
		"clean_dir, stdout":     {file: "stdout", cleanDir: "/x", err: "stdout"},
		"clean_dir, no ext":     {file: "/x/{{ .ID }}", cleanDir: "/x", err: "extension"},
		"input.delete":          {file: "/x/{{ .Period }}.html", delete: true, periods: []Period{{"a", 1}}, err: "input.delete"},
		"file without period":   {file: "/x/a.html", periods: []Period{{"a", 1}}, err: "output.file"},
		"clean without period":  {file: "/x/{{ .Period }}.html", cleanDir: "/x", periods: []Period{{"a", 1}}, err: "output.clean_dir"},
		"empty name":            {file: "stdout", periods: []Period{{"", 1}}, err: "invalid name"},
		"name with a separator": {file: "stdout", periods: []Period{{"../a", 1}}, err: "invalid name"},
		"duplicate name":        {file: "stdout", periods: []Period{{"a", 1}, {"a", 2}}, err: "duplicate"},
		"negative days":         {file: "stdout", periods: []Period{{"a", -1}}, err: "negative"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			c := &config{Periods: tt.periods}
			c.Input.Delete = tt.delete
			c.Output.File = tt.file
			c.Output.CleanDir = tt.cleanDir
			err := validatePeriods(c)
			if tt.err == "" && err != nil {
				t.Errorf("unexpected error: %v", err)
			}
			if tt.err != "" && (err == nil || !strings.Contains(err.Error(), tt.err)) {
				t.Errorf("got %v, expect %v", err, tt.err)
			}
		})
	}
}
