package main

import (
	"bytes"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/tierpod/dmarc-report-converter/pkg/dmarc"
)

type filesConverter struct {
	cfg          *config
	files        []string
	filesSuccess []string
	reports      []dmarc.Report
	// received contains modification time of the source file for each item of reports
	received []time.Time
}

func newFilesConverter(cfg *config) (*filesConverter, error) {
	if _, err := os.Stat(cfg.Input.Dir); os.IsNotExist(err) {
		err := os.MkdirAll(cfg.Input.Dir, 0775)
		if err != nil {
			return nil, err
		}
	}

	return &filesConverter{cfg: cfg}, nil
}

func (c *filesConverter) ConvertWrite() error {
	err := c.find()
	if err != nil {
		return err
	}

	c.convert()

	if len(c.cfg.Periods) > 0 {
		return c.writePeriods(time.Now())
	}

	err = c.mergeWrite(c.reports, "")
	if err != nil {
		return err
	}

	if c.cfg.Input.Delete {
		c.delete()
	}

	return nil
}

func (c *filesConverter) find() error {
	emlFiles, err := filepath.Glob(filepath.Join(c.cfg.Input.Dir, "*.eml"))
	if err != nil {
		return err
	}
	if len(emlFiles) > 0 {
		log.Printf("[INFO] files: found %d eml file(s), extract attachments to %v", len(emlFiles), c.cfg.Input.Dir)
		for _, eml := range emlFiles {
			br, err := os.Open(eml)
			if err != nil {
				log.Printf("[ERROR] files: unable to extract attachments from %v", eml)
				continue
			}

			isSuccess, err := extractAttachment(br, c.cfg.Input.Dir)
			if err != nil {
				log.Printf("[ERROR] files: %v, skip", err)
				continue
			}

			if isSuccess && c.cfg.Input.Delete {
				log.Printf("[DEBUG] files: delete %v", eml)
				err := os.Remove(eml)
				if err != nil {
					log.Printf("[ERROR] files: %v", err)
					continue
				}
			}
			br.Close()
		}
	}

	// Walk Input.Dir for a list of files to process, skipping eml files.
	var files []string
	err = filepath.Walk(c.cfg.Input.Dir, func(path string, info fs.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if info.IsDir() {
			// Process the root dir but don't recurse
			if path != c.cfg.Input.Dir {
				return filepath.SkipDir
			}
		} else if filepath.Ext(path) != ".eml" {
			files = append(files, path)
		}

		return nil
	})
	if err != nil {
		return err
	}

	log.Printf("[INFO] files: found %v input files in %v", len(files), c.cfg.Input.Dir)
	c.files = files
	return nil
}

func (c *filesConverter) convert() {
	var reports []dmarc.Report
	var filesSuccess []string
	var received []time.Time

	for _, f := range c.files {
		file, err := os.Open(f)
		if err != nil {
			log.Printf("[ERROR] files: %v, skip", err)
			continue
		}

		info, err := file.Stat()
		if err != nil {
			file.Close()
			log.Printf("[ERROR] files: %v, skip", err)
			continue
		}

		report, err := readParse(file, f, c.cfg.LookupAddr, c.cfg.LookupLimit)
		if err != nil {
			file.Close()
			log.Printf("[ERROR] files: %v in file %v, skip", err, f)
			continue
		}
		file.Close()

		filesSuccess = append(filesSuccess, f)
		reports = append(reports, report)
		received = append(received, info.ModTime())
	}

	c.filesSuccess = filesSuccess
	c.reports = reports
	c.received = received
}

// writePeriods writes reports for each of configured periods.
func (c *filesConverter) writePeriods(now time.Time) error {
	if len(c.reports) == 0 {
		return fmt.Errorf("no reports found in %v", c.cfg.Input.Dir)
	}

	for _, p := range c.cfg.Periods {
		reports := selectReports(c.reports, c.received, p, now)
		log.Printf("[INFO] periods: %v report(s) for '%v'", len(reports), p.Name)
		if err := c.mergeWrite(reports, p.Name); err != nil {
			return fmt.Errorf("period '%v': %w", p.Name, err)
		}
	}

	return nil
}

// mergeWrite merges reports if needed, writes them and deletes outdated output files.
func (c *filesConverter) mergeWrite(reports []dmarc.Report, period string) error {
	// an empty period is not an error
	if c.cfg.MergeReports && (period == "" || len(reports) > 0) {
		var err error
		reports, err = groupMergeReports(reports, c.cfg.Output.mergeKeyTemplate)
		if err != nil {
			return err
		}
	}

	files, err := c.write(reports, period)
	if err != nil {
		return err
	}

	if c.cfg.Output.CleanDir == "" {
		return nil
	}

	var buf bytes.Buffer
	err = c.cfg.Output.cleanDirTemplate.Execute(&buf, struct{ Period string }{period})
	if err != nil {
		return err
	}
	return cleanDir(buf.String(), filepath.Ext(c.cfg.Output.File), files)
}

func (c *filesConverter) delete() {
	for _, f := range c.filesSuccess {
		log.Printf("[INFO] files: delete %v", f)
		err := os.Remove(f)
		if err != nil {
			log.Printf("[ERROR] files: %v, skip", err)
			continue
		}
	}
}

// write writes reports and returns names of the written files.
func (c *filesConverter) write(reports []dmarc.Report, period string) ([]string, error) {
	var files []string
	for _, report := range reports {
		o := newOutput(c.cfg, period)
		err := o.do(report)
		if err != nil {
			return nil, err
		}
		if o.file != "" {
			files = append(files, o.file)
		}
	}
	return files, nil
}
