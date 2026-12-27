package main

import (
	"encoding/json"
	"encoding/xml"
	"fmt"

	"github.com/rsdoiel/audiobox"
	"gopkg.in/yaml.v3"
)

// configuredAudioDir is the home's audioDir as it stands, or "" when there is
// no configuration to read.
func configuredAudioDir() string {
	_, settings, err := audiobox.Settings()
	if err != nil {
		return ""
	}
	for _, s := range settings {
		if s.Key == "audioDir" {
			return s.Value
		}
	}
	return ""
}

// handleConfig shows the home and its settings, or changes one with
// "set KEY VALUE". It does not open the library.
func handleConfig(args []string, format OutputFormat) error {
	if len(args) > 0 {
		if args[0] != "set" || len(args) != 3 {
			return usagef("usage: %s config [set KEY VALUE]", programName())
		}
		return audiobox.ChangeSetting(args[1], args[2])
	}
	home, settings, err := audiobox.Settings()
	if err != nil {
		return err
	}
	out := struct {
		XMLName  xml.Name           `json:"-" yaml:"-" xml:"config"`
		Home     string             `json:"home" yaml:"home" xml:"home"`
		Settings []audiobox.Setting `json:"settings" yaml:"settings" xml:"setting"`
	}{Home: home, Settings: settings}
	switch format {
	case FormatJSON:
		data, err := json.MarshalIndent(out, "", "  ")
		if err != nil {
			return err
		}
		fmt.Println(string(data))
	case FormatYAML:
		data, err := yaml.Marshal(out)
		if err != nil {
			return err
		}
		fmt.Print(string(data))
	case FormatXML:
		data, err := xml.MarshalIndent(out, "", "  ")
		if err != nil {
			return err
		}
		fmt.Println(string(data))
	default:
		fmt.Printf("home: %s\n", home)
		for _, s := range settings {
			fmt.Printf("%s: %s\n", s.Key, s.Value)
		}
	}
	return nil
}
