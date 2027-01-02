package main

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"

	"github.com/tierpod/dmarc-report-converter/pkg/dmarc"
)

type output struct {
	cfg    *config
	w      io.Writer
	period string
	// file is the output file name, empty for stdout
	file string
}

func newOutput(cfg *config, period string) *output {
	w := os.Stdout
	return &output{w: w, cfg: cfg, period: period}
}

func (o *output) do(d dmarc.Report) error {
	var err error

	// if config Output.File is set, choose output file name and open file for writing
	if !o.cfg.Output.isStdout() {
		// generate output filename from config filename template
		var buf bytes.Buffer
		data := struct {
			dmarc.Report
			Period string
		}{d, o.period}
		err := o.cfg.Output.fileTemplate.Execute(&buf, data)
		if err != nil {
			return err
		}

		file := buf.String()
		dir := filepath.Dir(file)
		err = os.MkdirAll(dir, 0755)
		if err != nil {
			return err
		}

		log.Printf("[INFO] output: write to file %v", file)
		f, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0644)
		if err != nil {
			return err
		}
		o.w = f
		o.file = file
		defer f.Close()
	}

	switch o.cfg.Output.Format {
	case "txt", "external_template":
		err = o.template(d)
	case "html", "html_static":
		err = o.templateHTML(d)
	case "json":
		err = o.json(d)
	default:
		return fmt.Errorf("unknown output format %v", o.cfg.Output.Format)
	}

	return err
}

func (o *output) template(d dmarc.Report) error {
	data := struct {
		AssetsPath string
		Report     dmarc.Report

		// Deprecated
		XMLName         xml.Name
		ReportMetadata  dmarc.ReportMetadata
		PolicyPublished dmarc.PolicyPublished
		Records         []dmarc.Record
		MessagesStats   dmarc.MessagesStats
	}{
		o.cfg.Output.AssetsPath,
		d,

		d.XMLName,
		d.ReportMetadata,
		d.PolicyPublished,
		d.Records,
		d.MessagesStats,
	}

	return o.cfg.Output.template.Execute(o.w, data)
}

func (o *output) templateHTML(d dmarc.Report) error {
	data := struct {
		AssetsPath string
		Report     dmarc.Report
	}{o.cfg.Output.AssetsPath, d}

	return o.cfg.Output.template.Execute(o.w, data)
}

func (o *output) json(d dmarc.Report) error {
	js, err := json.Marshal(d)
	if err != nil {
		return err
	}

	fmt.Fprint(o.w, string(js))
	return nil
}
