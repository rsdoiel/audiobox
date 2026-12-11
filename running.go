package audiobox

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

/** ServerRunningAt reports whether an audiobox server answers at baseURL.
 * It asks GET /api/status and says yes only for a 200 reply whose JSON has
 * audiobox's "collection_name" and "version" fields, so another program on
 * the same port does not count.
 *
 * Parameters:
 *   baseURL (string) — the server's address, e.g. "http://127.0.0.1:8010"
 *
 * Returns:
 *   bool — true when an audiobox server is answering
 *
 * Example:
 *   if ServerRunningAt("http://127.0.0.1:8010") { ... }
 */
func ServerRunningAt(baseURL string) bool {
	client := &http.Client{Timeout: 1500 * time.Millisecond}
	resp, err := client.Get(baseURL + "/api/status")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return false
	}
	var st map[string]any
	if err := json.Unmarshal(body, &st); err != nil {
		return false
	}
	_, hasName := st["collection_name"]
	_, hasVersion := st["version"]
	return hasName && hasVersion
}

/** ServerRunning reports whether an audiobox server answers on 127.0.0.1 at
 * port. Starting a second server would fail to bind, so the command line
 * uses this to open the browser at the running one instead.
 *
 * Parameters:
 *   port (int) — the server's port
 *
 * Returns:
 *   bool — true when an audiobox server is answering
 *
 * Example:
 *   if ServerRunning(8010) { openBrowser(url) }
 */
func ServerRunning(port int) bool {
	return ServerRunningAt(fmt.Sprintf("http://127.0.0.1:%d", port))
}
