package audiobox

import (
	"bytes"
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
 *   URL          (string) — the server's address on this machine
 *   Shared       (bool)   — true when other devices can reach it
 *   ShareURL     (string) — its plain address on the network, "" unless shared
 *   NameURL      (string) — the same by machine name, "" unless shared and
 *                           the machine has a .local name
 *   HTTPSURL     (string) — its HTTPS address on the network, "" unless shared
 *   HTTPSNameURL (string) — the same by machine name, "" as NameURL is
 *   Version      (string) — the server's version
 *   Name         (string) — the collection's name
 *   AudioDir     (string) — the folder of audio files it serves
 *   Tracks       (int)    — how many records the collection holds
 *
 * Example:
 *   s, err := audiobox.QueryServer(8010)
 *   if err == nil && s != nil && s.Shared { fmt.Println(s.ShareURL) }
 */
type ServerStatus struct {
	URL          string `json:"url" yaml:"url" xml:"url"`
	Shared       bool   `json:"shared" yaml:"shared" xml:"shared"`
	ShareURL     string `json:"shareURL,omitempty" yaml:"shareURL,omitempty" xml:"shareURL,omitempty"`
	NameURL      string `json:"nameURL,omitempty" yaml:"nameURL,omitempty" xml:"nameURL,omitempty"`
	HTTPSURL     string `json:"httpsURL,omitempty" yaml:"httpsURL,omitempty" xml:"httpsURL,omitempty"`
	HTTPSNameURL string `json:"httpsNameURL,omitempty" yaml:"httpsNameURL,omitempty" xml:"httpsNameURL,omitempty"`
	Version      string `json:"version" yaml:"version" xml:"version"`
	Name         string `json:"name" yaml:"name" xml:"name"`
	AudioDir     string `json:"audioDir" yaml:"audioDir" xml:"audioDir"`
	Tracks       int    `json:"tracks" yaml:"tracks" xml:"tracks"`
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
		Sharing      bool   `json:"sharing"`
		ShareURL     string `json:"share_url"`
		HTTPSURL     string `json:"https_url"`
		HTTPSNameURL string `json:"https_name_url"`
	}
	code, reason, err = getJSON(client, base+"/api/share/status", &share)
	if err != nil {
		return nil, fmt.Errorf("asking %s about sharing: %w", base, err)
	}
	if code != http.StatusOK {
		return nil, fmt.Errorf("the server at %s failed: %d %s", base, code, reason)
	}

	status := &ServerStatus{
		URL:          base,
		Shared:       share.Sharing,
		ShareURL:     share.ShareURL,
		HTTPSURL:     share.HTTPSURL,
		HTTPSNameURL: share.HTTPSNameURL,
		Version:      *st.Version,
		Name:         *st.Name,
		AudioDir:     st.AudioDir,
		Tracks:       st.Tracks,
	}
	if share.Sharing {
		status.NameURL = ShareNameURL(port)
	}
	return status, nil
}

/** Links is the addresses of a shared server, as ShareLinks orders them.
 *
 * Returns:
 *   ShareLinks — all "" when nothing is shared
 *
 * Example:
 *   fmt.Println(status.Links().HTTPSAddresses())
 */
func (s *ServerStatus) Links() ShareLinks {
	return ShareLinks{HTTPSName: s.HTTPSNameURL, HTTPS: s.HTTPSURL, HTTPName: s.NameURL, HTTP: s.ShareURL}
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

// controlWait is how long StopServer and UnshareServer wait for the server to
// make the change.
const controlWait = 10 * time.Second

/** StopServer shuts down the audiobox server on port and returns when nothing
 * answers there.
 *
 * Parameters:
 *   port (int) — the server's port
 *
 * Returns:
 *   bool  — false when no server was running, so nothing was done
 *   error — the server refused, or still answers after ten seconds
 *
 * Example:
 *   stopped, err := audiobox.StopServer(8010)
 */
func StopServer(port int) (bool, error) {
	status, err := QueryServer(port)
	if err != nil || status == nil {
		return false, err
	}
	if err := postServer(status.URL+"/api/shutdown", nil); err != nil {
		return false, err
	}
	for deadline := time.Now().Add(controlWait); time.Now().Before(deadline); {
		if s, err := QueryServer(port); s == nil && err == nil {
			return true, nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return false, fmt.Errorf("the server at %s still answers after %s", status.URL, controlWait)
}

/** UnshareServer switches sharing off on the server on port and returns when
 * the server reports it.
 *
 * Parameters:
 *   port (int) — the server's port
 *
 * Returns:
 *   *ServerStatus — the server afterwards; nil when no server is running
 *   bool          — false when nothing was shared, so nothing was done
 *   error         — the server refused, or still shares after ten seconds
 *
 * Example:
 *   status, changed, err := audiobox.UnshareServer(8010)
 */
func UnshareServer(port int) (*ServerStatus, bool, error) {
	status, err := QueryServer(port)
	if err != nil || status == nil || !status.Shared {
		return status, false, err
	}
	if err := postServer(status.URL+"/api/share/off", nil); err != nil {
		return nil, false, err
	}
	for deadline := time.Now().Add(controlWait); time.Now().Before(deadline); {
		// Nothing answers while the listener is being replaced, so a failed
		// query is only a reason to ask again.
		if s, err := QueryServer(port); err == nil && s != nil && !s.Shared {
			return s, true, nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return nil, false, fmt.Errorf("the server at %s still shares after %s", status.URL, controlWait)
}

// postServer posts body, which may be nil, to url; any reply but 200 is an
// error carrying the server's reason.
func postServer(url string, body []byte) error {
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Post(url, "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		return nil
	}
	var e struct {
		Error string `json:"error"`
	}
	json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&e) //nolint:errcheck
	return fmt.Errorf("%s: %d %s", url, resp.StatusCode, e.Error)
}

/** ShareServer switches sharing on, at addr, in the server on port and
 * returns when the server reports it. A server already shared there is left
 * alone, so its listeners are not cut off.
 *
 * Parameters:
 *   port (int)    — the server's port
 *   addr (string) — this machine's address on the network
 *
 * Returns:
 *   *ServerStatus — the server afterwards; nil when no server is running
 *   bool          — false when it was already shared at addr
 *   error         — the server refused, or does not share after ten seconds
 *
 * Example:
 *   status, changed, err := audiobox.ShareServer(8010, "192.168.1.5")
 */
func ShareServer(port int, addr string) (*ServerStatus, bool, error) {
	status, err := QueryServer(port)
	if err != nil || status == nil {
		return nil, false, err
	}
	want := fmt.Sprintf("http://%s:%d", addr, port)
	if status.Shared && status.ShareURL == want {
		return status, false, nil
	}
	body, err := json.Marshal(map[string]string{"address": addr})
	if err != nil {
		return nil, false, err
	}
	if err := postServer(status.URL+"/api/share/on", body); err != nil {
		return nil, false, err
	}
	for deadline := time.Now().Add(controlWait); time.Now().Before(deadline); {
		if s, err := QueryServer(port); err == nil && s != nil && s.Shared && s.ShareURL == want {
			return s, true, nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return nil, false, fmt.Errorf("the server at %s is not shared on %s after %s; see its log", status.URL, addr, controlWait)
}
