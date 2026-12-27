package main

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"strconv"

	"gopkg.in/yaml.v3"

	"github.com/rsdoiel/audiobox"
)

// serverPort is the port in this home's audio.yaml. It reads the settings
// only, so it works when the audio folder is missing.
func serverPort() (int, error) {
	_, settings, err := audiobox.Settings()
	if err != nil {
		return 0, err
	}
	for _, s := range settings {
		if s.Key == "port" {
			return strconv.Atoi(s.Value)
		}
	}
	return 0, fmt.Errorf("no port in the settings")
}

// serverReport is what "server status" prints in a structured format.
type serverReport struct {
	XMLName                xml.Name `json:"-" yaml:"-" xml:"server"`
	Running                bool     `json:"running" yaml:"running" xml:"running"`
	*audiobox.ServerStatus `yaml:",inline"`
}

// handleServerStatus prints what the server on this home's port says about
// itself. No server is a negative answer (exit 1).
func handleServerStatus(format OutputFormat) error {
	port, err := serverPort()
	if err != nil {
		return err
	}
	status, err := audiobox.QueryServer(port)
	if err != nil {
		return classErrorf(classUnavailable, "%w", err)
	}
	report := serverReport{Running: status != nil, ServerStatus: status}
	var data []byte
	switch format {
	case FormatJSON:
		data, err = json.MarshalIndent(report, "", "  ")
	case FormatYAML:
		data, err = yaml.Marshal(report)
	case FormatXML:
		data, err = xml.MarshalIndent(report, "", "  ")
	default:
		if status != nil {
			printServerStatus(status)
		}
	}
	if err != nil {
		return err
	}
	if len(data) > 0 {
		fmt.Println(string(data))
	}
	if status == nil {
		return negativef("not running on port %d", port)
	}
	return nil
}

func printServerStatus(s *audiobox.ServerStatus) {
	shared := "no"
	if s.Shared {
		shared = s.ShareURL
		if s.NameURL != "" {
			shared += " (" + s.NameURL + ")"
		}
	}
	fmt.Printf("running:  %s\nshared:   %s\nversion:  %s\nname:     %s\naudio:    %s\ntracks:   %d\n",
		s.URL, shared, s.Version, s.Name, s.AudioDir, s.Tracks)
}
