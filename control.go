package audiobox

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"syscall"
	"time"
)

/** ServerStatus is what a running audiobox server says about itself.
 *
 * Fields:
 *   URL      (string) — the server's address on this machine
 *   Shared   (bool)   — true when other devices can reach it
 *   ShareURL (string) — its address on the network, "" unless shared
 *   NameURL  (string) — its address by machine name, "" unless shared and
 *                       the machine has a .local name
 *   Version  (string) — the server's version
 *   Name     (string) — the collection's name
 *   AudioDir (string) — the folder of audio files it serves
 *   Tracks   (int)    — how many records the collection holds
 *
 * Example:
 *   s, err := audiobox.QueryServer(8010)
 *   if err == nil && s != nil && s.Shared { fmt.Println(s.ShareURL) }
 */
type ServerStatus struct {
	URL      string `json:"url" yaml:"url" xml:"url"`
	Shared   bool   `json:"shared" yaml:"shared" xml:"shared"`
	ShareURL string `json:"shareURL,omitempty" yaml:"shareURL,omitempty" xml:"shareURL,omitempty"`
	NameURL  string `json:"nameURL,omitempty" yaml:"nameURL,omitempty" xml:"nameURL,omitempty"`
	Version  string `json:"version" yaml:"version" xml:"version"`
	Name     string `json:"name" yaml:"name" xml:"name"`
	AudioDir string `json:"audioDir" yaml:"audioDir" xml:"audioDir"`
	Tracks   int    `json:"tracks" yaml:"tracks" xml:"tracks"`
}

/** QueryServer asks the audiobox server on 127.0.0.1 at port about itself.
 *
 * Parameters:
 *   port (int) — the server's port
 *
 * Returns:
 *   *ServerStatus — nil when no audiobox is there: nothing listens, or
 *                   another program answers
 *   error         — an audiobox, or something that does not answer in time,
 *                   failed the request
 *
 * Example:
 *   s, err := audiobox.QueryServer(8010)
 */
func QueryServer(port int) (*ServerStatus, error) {
	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	client := &http.Client{Timeout: 5 * time.Second}

	var st struct {
		Version  *string `json:"version"`
		Name     *string `json:"collection_name"`
		AudioDir string  `json:"audio_dir"`
		Tracks   int     `json:"track_count"`
	}
	code, reason, err := getJSON(client, base+"/api/status", &st)
	switch {
	case errors.Is(err, syscall.ECONNREFUSED):
		return nil, nil
	case code == http.StatusInternalServerError && reason != "":
		// audiobox's own error reply: it is there, and it failed.
		return nil, fmt.Errorf("the server at %s failed: %s", base, reason)
	case code == 0 && err != nil:
		return nil, fmt.Errorf("asking %s: %w", base, err)
	case code != http.StatusOK || err != nil || st.Version == nil || st.Name == nil:
		return nil, nil
	}

	var share struct {
		Sharing  bool   `json:"sharing"`
		ShareURL string `json:"share_url"`
	}
	code, reason, err = getJSON(client, base+"/api/share/status", &share)
	if err != nil {
		return nil, fmt.Errorf("asking %s about sharing: %w", base, err)
	}
	if code != http.StatusOK {
		return nil, fmt.Errorf("the server at %s failed: %d %s", base, code, reason)
	}

	status := &ServerStatus{
		URL:      base,
		Shared:   share.Sharing,
		ShareURL: share.ShareURL,
		Version:  *st.Version,
		Name:     *st.Name,
		AudioDir: st.AudioDir,
		Tracks:   st.Tracks,
	}
	if share.Sharing {
		status.NameURL = ShareNameURL(port)
	}
	return status, nil
}

// getJSON gets url and, for a 200 reply, decodes it into v. code is 0 when
// there was no reply; reason is the "error" member of a reply that is not 200.
func getJSON(client *http.Client, url string, v any) (code int, reason string, err error) {
	resp, err := client.Get(url)
	if err != nil {
		return 0, "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return resp.StatusCode, "", err
	}
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Error string `json:"error"`
		}
		json.Unmarshal(body, &e) //nolint:errcheck
		return resp.StatusCode, e.Error, nil
	}
	return resp.StatusCode, "", json.Unmarshal(body, v)
}
