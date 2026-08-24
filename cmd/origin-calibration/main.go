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
	input    string
	observed string
}

func main() {
	options := cliOptions{}
	flag.StringVar(&options.input, "input", "", "JSON origin label dataset; defaults to the embedded baseline")
	flag.StringVar(&options.observed, "observed", "", "JSON normalized relations exported by a real index run")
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
	var calibration qualitybaseline.OriginCalibration
	if options.observed == "" {
		calibration, err = qualitybaseline.EvaluateOriginLabelDataset(dataset)
	} else {
		observed, loadErr := qualitybaseline.LoadObservedRelationDatasetFile(options.observed)
		if loadErr != nil {
			return loadErr
		}
		calibration, err = qualitybaseline.EvaluateObservedOriginCalibration(dataset, observed.Relations)
	}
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
