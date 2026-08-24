// Command origin-calibration evaluates a reviewed Origin annotation dataset.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/winezer0/codeindex/qualitybaseline"
)

type cliOptions struct {
	input string
}

func main() {
	options := cliOptions{}
	flag.StringVar(&options.input, "input", "", "JSON origin label dataset; defaults to the embedded baseline")
	flag.Parse()
	if err := run(options); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func run(options cliOptions) error {
	var (
		dataset qualitybaseline.OriginLabelDataset
		err     error
	)
	if options.input == "" {
		dataset, err = qualitybaseline.LoadEmbeddedOriginLabelDataset()
	} else {
		dataset, err = qualitybaseline.LoadOriginLabelDatasetFile(options.input)
	}
	if err != nil {
		return err
	}
	calibration, err := qualitybaseline.EvaluateOriginLabelDataset(dataset)
	if err != nil {
		return err
	}
	output, err := json.MarshalIndent(struct {
		DatasetName string                            `json:"dataset_name"`
		Samples     int                               `json:"samples"`
		Calibration qualitybaseline.OriginCalibration `json:"calibration"`
	}{
		DatasetName: dataset.Name,
		Samples:     len(dataset.Samples),
		Calibration: calibration,
	}, "", "  ")
	if err != nil {
		return fmt.Errorf("encode calibration report: %w", err)
	}
	_, err = fmt.Println(string(output))
	return err
}
