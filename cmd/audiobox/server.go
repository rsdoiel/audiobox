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
	if format != FormatText {
		if err := printServerReport(status, format); err != nil {
			return err
		}
	} else if status != nil {
		printServerStatus(status)
	}
	if status == nil {
		return negativef("not running on port %d", port)
	}
	return nil
}

// printServerReport writes the server as it now is, nil for none, in a
// structured format.
func printServerReport(status *audiobox.ServerStatus, format OutputFormat) error {
	report := serverReport{Running: status != nil, ServerStatus: status}
	var data []byte
	var err error
	switch format {
	case FormatJSON:
		data, err = json.MarshalIndent(report, "", "  ")
	case FormatYAML:
		data, err = yaml.Marshal(report)
	case FormatXML:
		data, err = xml.MarshalIndent(report, "", "  ")
	}
	if err != nil {
		return err
	}
	fmt.Println(string(data))
	return nil
}

// handleServerStop shuts the server on this home's port down. None running is
// not an error: it is already as asked.
func handleServerStop(format OutputFormat) error {
	port, err := serverPort()
	if err != nil {
		return err
	}
	stopped, err := audiobox.StopServer(port)
	if err != nil {
		return classErrorf(classUnavailable, "%w", err)
	}
	if format != FormatText {
		return printServerReport(nil, format)
	}
	if stopped {
		fmt.Printf("stopped the server on port %d\n", port)
	} else {
		fmt.Printf("nothing to stop: not running on port %d\n", port)
	}
	return nil
}

// handleServerUnshare switches sharing off on the server on this home's port.
// Nothing running or nothing shared is not an error.
func handleServerUnshare(format OutputFormat) error {
	port, err := serverPort()
	if err != nil {
		return err
	}
	status, changed, err := audiobox.UnshareServer(port)
	if err != nil {
		return classErrorf(classUnavailable, "%w", err)
	}
	if format != FormatText {
		return printServerReport(status, format)
	}
	switch {
	case changed:
		fmt.Printf("no longer shared; still at %s\n", status.URL)
	case status != nil:
		fmt.Println("nothing is shared")
	default:
		fmt.Printf("nothing is shared: not running on port %d\n", port)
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
