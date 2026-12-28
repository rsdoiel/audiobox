package audiobox

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed htdocs
var embeddedHtdocs embed.FS

// asyncState tracks the status of an asynchronous operation (scan or sweep).
type asyncState struct {
	mu          sync.Mutex
	running     bool
	startedAt   time.Time
	completedAt time.Time
	count       int            // records affected (sweep only)
	data        map[string]any // extra fields merged into a completed status response (podcast sync only)
	err         error
}

// shareState holds the current network-sharing status, protected by a RWMutex.
type shareState struct {
	mu        sync.RWMutex
	sharing   bool
	shareAddr string // e.g. "192.168.1.5"
}

// ErrListen is wrapped by the error Serve and ServeShared return when the
// server cannot listen on its port, for example because another program has it.
var ErrListen = errors.New("cannot listen")

// listenRequest asks the listenerManager to swap to a new bind address.
type listenRequest struct {
	addr      string        // TCP address, e.g. "127.0.0.1:8010" or "0.0.0.0:8010"
	sharing   bool          // new sharing value to record in shareState
	shareAddr string        // human-readable LAN address stored in shareState
	done      chan struct{} // closed by manager after state is updated
}

// listenerManager owns a single http.Server goroutine and can hot-swap its
// bind address by receiving listenRequests over ctrl. While shared, the same
// server also answers HTTPS on the share address.
type listenerManager struct {
	port    int
	handler http.Handler
	ctrl    chan listenRequest
	state   *shareState
	logger  *log.Logger
	// https listens for HTTPS on a share address.
	https func(shareAddr string) (net.Listener, error)
}

// listening is what the server listens on: addr for HTTP and, when shareAddr
// is not empty, HTTPS there too.
type listening struct {
	addr      string
	shareAddr string
}

// start listens on all of l, or on none of it, and serves.
func (lm *listenerManager) start(l listening) (*http.Server, error) {
	plain, err := net.Listen("tcp", l.addr)
	if err != nil {
		return nil, fmt.Errorf("%w on %s: %w", ErrListen, l.addr, err)
	}
	var secure net.Listener
	if l.shareAddr != "" {
		if secure, err = lm.https(l.shareAddr); err != nil {
			plain.Close() //nolint:errcheck
			return nil, err
		}
	}
	srv := &http.Server{Handler: lm.handler, ErrorLog: lm.logger}
	lm.logger.Printf("audiobox server listening on http://%s", l.addr)
	go srv.Serve(plain) //nolint:errcheck
	if secure != nil {
		lm.logger.Printf("audiobox server listening on https://%s", secure.Addr())
		go srv.Serve(secure) //nolint:errcheck
	}
	return srv, nil
}

// closeServer stops srv, giving requests in flight five seconds to finish and
// then closing what is left: a listener must be cut off by "unshare", and a
// slow one must not turn a stop into a failure.
func closeServer(srv *http.Server, logger *log.Logger) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := srv.Shutdown(ctx)
	if errors.Is(err, context.DeadlineExceeded) {
		logger.Printf("closing connections still open")
		return srv.Close()
	}
	return err
}

// run starts the initial listeners and blocks until shutdownCh is closed. An
// address it cannot listen on at the start is returned as ErrListen.
// On each listenRequest the current server is cleanly shut down and a new
// one is started on the requested address before state is updated.
func (lm *listenerManager) run(initialAddr string, shutdownCh <-chan struct{}) error {
	current := listening{addr: initialAddr}
	lm.state.mu.RLock()
	if lm.state.sharing {
		current.shareAddr = lm.state.shareAddr
	}
	lm.state.mu.RUnlock()
	// Listen before serving, so a taken port is an error and not a server
	// that runs on with nothing listening.
	srv, err := lm.start(current)
	if err != nil {
		return err
	}

	for {
		select {
		case req := <-lm.ctrl:
			if err := closeServer(srv, lm.logger); err != nil {
				lm.logger.Printf("listener swap shutdown: %v", err)
			}
			// An address that cannot be listened on leaves the server, and
			// what it reports, as they were.
			wanted := listening{addr: req.addr}
			if req.sharing {
				wanted.shareAddr = req.shareAddr
			}
			next, err := lm.start(wanted)
			changed := err == nil
			if changed {
				current = wanted
			} else {
				lm.logger.Printf("%v", err)
				if next, err = lm.start(current); err != nil {
					return err
				}
			}
			srv = next
			if changed {
				lm.state.mu.Lock()
				lm.state.sharing = req.sharing
				lm.state.shareAddr = req.shareAddr
				lm.state.mu.Unlock()
			}
			close(req.done)
		case <-shutdownCh:
			lm.logger.Printf("audiobox server shutting down")
			return closeServer(srv, lm.logger)
		}
	}
}

/** Serve starts a localhost HTTP server for the collection.
 *
 * The server binds to 127.0.0.1 on cfg.Port (default 8010), whatever
 * cfg.ShareAddress says; ServeShared is the one that starts shared.
 * /api/* endpoints expose collection operations as JSON.
 * Static files are served from cfg.Htdocs when that field is set.
 * No CORS header is sent unless cfg.CORSOrigin names an origin (or "*"); "" and "off" send none.
 * A request whose Host header does not name the server is refused with 403 (hostMiddleware).
 * A POST, PUT, PATCH or DELETE sent by a page on another site is refused with 403
 * (crossSiteMiddleware); cfg.CORSOrigin, when it names one origin, is the one other site
 * allowed to write.
 * Serve blocks until the server exits cleanly or returns an error.
 *
 * Parameters:
 *   logger (*log.Logger) — receives startup and request-error messages
 *
 * Returns:
 *   error — ErrListen (wrapped) if the port cannot be listened on; non-nil
 *           if the server fails or exits unexpectedly
 *
 * Example:
 *   logger := log.New(os.Stderr, "", log.LstdFlags)
 *   if err := col.Serve(logger); err != nil { log.Fatal(err) }
 */
func (c *Collection) Serve(logger *log.Logger) error {
	return c.serve(logger, "")
}

/** ServeShared is Serve with sharing on from the start: it binds to every
 * interface, and shareAddr is the address reported to listeners.
 *
 * Parameters:
 *   logger    (*log.Logger) — receives startup and request-error messages
 *   shareAddr (string)      — this machine's address on the network
 *
 * Returns:
 *   error — as for Serve
 *
 * Example:
 *   if err := col.ServeShared(logger, "192.168.1.5"); err != nil { log.Fatal(err) }
 */
func (c *Collection) ServeShared(logger *log.Logger, shareAddr string) error {
	return c.serve(logger, shareAddr)
}

// serve runs the server, shared when shareAddr is not empty.
func (c *Collection) serve(logger *log.Logger, shareAddr string) error {
	port := c.cfg.Port
	if port == 0 {
		port = 8010
	}

	shutdownCh := make(chan struct{})

	ss := &shareState{sharing: shareAddr != "", shareAddr: shareAddr}

	lm := &listenerManager{
		port:   port,
		ctrl:   make(chan listenRequest, 1),
		state:  ss,
		logger: logger,
		https:  c.httpsListener,
	}

	handler, err := c.newHandler(logger, lm, ss, shutdownCh, port)
	if err != nil {
		return err
	}
	lm.handler = handler

	initialAddr := fmt.Sprintf("127.0.0.1:%d", port)
	if shareAddr != "" {
		initialAddr = fmt.Sprintf("0.0.0.0:%d", port)
	}
	return lm.run(initialAddr, shutdownCh)
}

// newHandler builds the server's whole handler: the routes and the middleware
// around them. Serve uses it, and so do the tests, so they exercise the stack
// as the running server has it.
func (c *Collection) newHandler(logger *log.Logger, lm *listenerManager, ss *shareState, shutdownCh chan struct{}, port int) (http.Handler, error) {
	scanSt := &asyncState{}
	sweepSt := &asyncState{}
	podcastSyncSt := &asyncState{}
	podcastFetchSt := &asyncState{}
	podcastSweepSt := &asyncState{}

	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/status", c.handleStatus(logger))
	mux.HandleFunc("POST /api/init", c.handleInit(logger))
	mux.HandleFunc("GET /api/list/albums", c.handleListAlbums(logger))
	mux.HandleFunc("GET /api/list/artists", c.handleListArtists(logger))
	mux.HandleFunc("GET /api/list/genres", c.handleListGenres(logger))
	mux.HandleFunc("GET /api/list/titles", c.handleListTitles(logger))
	mux.HandleFunc("GET /api/list/folders", c.handleListFolders(logger))
	mux.HandleFunc("GET /api/list/folder-tracks", c.handleListFolderTracks(logger))
	mux.HandleFunc("GET /api/list/album-tracks", c.handleListAlbumTracks(logger))
	mux.HandleFunc("GET /api/duplicates", c.handleDuplicates(logger))
	mux.HandleFunc("GET /api/duplicates/compare", c.handleCompare(logger))
	mux.HandleFunc("POST /api/merge/plan", c.handleMergePlan(logger))
	mux.HandleFunc("POST /api/merge", c.handleMerge(logger))
	mux.HandleFunc("POST /api/merge/track/plan", c.handleKeepPlan(logger))
	mux.HandleFunc("POST /api/merge/track", c.handleKeep(logger))
	mux.HandleFunc("GET /api/tracks", c.handleQueryTracks(logger))
	mux.HandleFunc("GET /api/search", c.handleSearch(logger))
	mux.HandleFunc("GET /api/show/{id}", c.handleShow(logger))
	mux.HandleFunc("DELETE /api/show/{id}", c.handleDelete(logger))
	mux.HandleFunc("POST /api/scan", c.handleScan(scanSt, logger))
	mux.HandleFunc("GET /api/scan/status", c.handleAsyncStatus(scanSt))
	mux.HandleFunc("POST /api/sweep", c.handleSweep(sweepSt, logger))
	mux.HandleFunc("GET /api/sweep/status", c.handleSweepStatus(sweepSt))
	mux.HandleFunc("POST /api/podcasts/sync", c.handlePodcastSync(podcastSyncSt, http.DefaultClient, logger))
	mux.HandleFunc("GET /api/podcasts/sync/status", c.handleAsyncStatus(podcastSyncSt))
	mux.HandleFunc("GET /api/podcasts/subscriptions", c.handlePodcastSubscriptions(logger))
	mux.HandleFunc("POST /api/podcasts/subscriptions", c.handlePodcastAddSubscription(logger))
	mux.HandleFunc("DELETE /api/podcasts/subscriptions/{label}", c.handlePodcastRemoveSubscription(logger))
	mux.HandleFunc("GET /api/podcasts/shows", c.handlePodcastShows(logger))
	mux.HandleFunc("GET /api/podcasts/shows/{label}/episodes", c.handlePodcastShowEpisodes(logger))
	mux.HandleFunc("GET /api/podcasts/shows/{label}/removal", c.handlePodcastRemoval(logger, c.PlanPodcastRemoval))
	mux.HandleFunc("DELETE /api/podcasts/shows/{label}", c.handlePodcastRemoval(logger, c.RemovePodcast))
	mux.HandleFunc("POST /api/podcasts/shows/{label}/download", c.handlePodcastShowDownload(podcastFetchSt, http.DefaultClient, logger))
	mux.HandleFunc("GET /api/podcasts/download/status", c.handleAsyncStatus(podcastFetchSt))
	mux.HandleFunc("POST /api/podcasts/episodes/{id}/download", c.handlePodcastEpisodeDownload(http.DefaultClient, logger))
	mux.HandleFunc("GET /api/podcasts/episodes/{id}/audio", c.handlePodcastEpisodeAudio(logger))
	mux.HandleFunc("POST /api/podcasts/episodes/{id}/listened", c.handlePodcastEpisodeListened(logger))
	mux.HandleFunc("POST /api/podcasts/episodes/{id}/unlistened", c.handlePodcastEpisodeUnlistened(logger))
	mux.HandleFunc("POST /api/podcasts/episodes/{id}/keep", c.handlePodcastEpisodeKeep(logger))
	mux.HandleFunc("DELETE /api/podcasts/episodes/{id}", c.handlePodcastEpisodeDelete(logger))
	mux.HandleFunc("POST /api/podcasts/episodes/{id}/migrate", c.handlePodcastEpisodeMigrate(logger))
	mux.HandleFunc("POST /api/podcasts/sweep", c.handlePodcastSweep(podcastSweepSt, logger))
	mux.HandleFunc("GET /api/podcasts/sweep/status", c.handleAsyncStatus(podcastSweepSt))
	mux.HandleFunc("GET /api/audio/{id}", c.handleAudio(logger))
	mux.HandleFunc("GET /api/help", handleAPIHelp())
	mux.HandleFunc("POST /api/shutdown", handleShutdown(shutdownCh, logger))
	mux.HandleFunc("GET /api/share/status", handleShareStatus(ss, port, c.HTTPSPort()))
	mux.HandleFunc("GET /api/share/addresses", handleShareAddresses())
	mux.HandleFunc("POST /api/share/on", c.handleShareOn(lm, logger))
	mux.HandleFunc("POST /api/share/off", c.handleShareOff(lm, logger))
	mux.HandleFunc("GET /api/excluded-folders", c.handleGetExcludedFolders())
	mux.HandleFunc("POST /api/excluded-folders", c.handleSetExcludedFolders(logger))
	mux.HandleFunc("GET /api/playlists", c.handleListPlaylists(logger))
	mux.HandleFunc("POST /api/playlists", c.handleSavePlaylist(logger))
	mux.HandleFunc("GET /api/playlists/{id}", c.handleLoadPlaylist(logger))
	mux.HandleFunc("DELETE /api/playlists/{id}", c.handleDeletePlaylist(logger))
	mux.HandleFunc("GET /api/playlists/{id}/opml", c.handleExportPlaylistOPML(logger))
	mux.HandleFunc("POST /api/playlists/import-opml", c.handleImportPlaylistOPML(logger))

	var files fs.FS
	if c.cfg.Htdocs != "" {
		files = os.DirFS(c.cfg.Htdocs)
	} else {
		sub, err := fs.Sub(embeddedHtdocs, "htdocs")
		if err != nil {
			return nil, fmt.Errorf("embedded htdocs: %w", err)
		}
		files = sub
	}
	player := http.FileServer(http.FS(files))
	mux.HandleFunc("GET /sw.js", handleServiceWorker(files))
	c.registerMarkdownRoutes(mux, logger, player)
	mux.Handle("/", player)

	return hostMiddleware(port, c.HTTPSPort(), ss, machineHostNames(), logger,
		crossSiteMiddleware(c.cfg.CORSOrigin, logger, remoteAccessMiddleware(corsMiddleware(c.cfg.CORSOrigin, mux)))), nil
}

// corsMiddleware adds CORS headers to every response and answers a preflight.
// origin is used as the Access-Control-Allow-Origin value: one origin, or "*"
// to name every site. An empty origin (the default), "off" or "none" sends no
// CORS header at all, so a page on another site cannot read an answer; the
// player is served by the same server and needs none.
func corsMiddleware(origin string, next http.Handler) http.Handler {
	switch origin {
	case "", "off", "none":
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

/** hostAllowed reports whether a request's Host header names this server.
 *
 * The rules, which keep a page on another site from reaching the server
 * through a name it controls (DNS rebinding):
 *
 *   - The port must be the one the server listens on; a Host with no port is
 *     refused, since the server is not on the default port.
 *   - An IP address is accepted, except the unspecified ones (0.0.0.0 and ::),
 *     which a cross-site page can use to reach a local server. Rebinding needs
 *     a name, so an address is not an attack.
 *   - "localhost" is accepted.
 *   - The machine's own names (names) are accepted only while sharing, since
 *     only then can anyone reach the server by them.
 *   - Case is ignored. Anything else is refused.
 *
 * Parameters:
 *   host    (string)   — the Host header
 *   port    (int)      — the port the server listens on
 *   sharing (bool)     — whether share mode is on
 *   names   ([]string) — the machine's own names, lower case
 *
 * Returns:
 *   bool — true when the request may be served
 *
 * Example:
 *   hostAllowed("harvey.local:8010", 8010, true, []string{"harvey", "harvey.local"}) // true
 */
func hostAllowed(host string, port int, sharing bool, names []string) bool {
	h, p, err := net.SplitHostPort(host)
	if err != nil || p != strconv.Itoa(port) {
		return false
	}
	h = strings.ToLower(h)
	if ip := net.ParseIP(h); ip != nil {
		return !ip.IsUnspecified()
	}
	if h == "localhost" {
		return true
	}
	if sharing {
		for _, n := range names {
			if h == n {
				return true
			}
		}
	}
	return false
}

/** machineHostNames returns the names this machine calls itself, lower case:
 * its hostname, the hostname's first label, and that label with ".local", so
 * a shared audiobox can be reached as "harvey" or "harvey.local". No names
 * when the hostname cannot be read.
 *
 * Returns:
 *   []string — the names, without duplicates
 *
 * Example:
 *   machineHostNames() // ["harvey", "harvey.local"]
 */
func machineHostNames() []string {
	h, err := os.Hostname()
	h = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(h), "."))
	if err != nil || h == "" {
		return nil
	}
	short := strings.SplitN(h, ".", 2)[0]
	var out []string
	for _, n := range []string{h, short, short + ".local"} {
		dup := false
		for _, o := range out {
			dup = dup || o == n
		}
		if !dup {
			out = append(out, n)
		}
	}
	return out
}

/** hostMiddleware answers 403 to any request whose Host header does not name
 * this server (see hostAllowed). It guards every route, the player's files
 * included, and every method.
 *
 * Parameters:
 *   port   (int)          — the port the server listens on for HTTP
 *   sport  (int)          — the port it answers HTTPS on
 *   ss     (*shareState)  — read for whether share mode is on
 *   names  ([]string)     — the machine's own names
 *   logger (*log.Logger)  — receives a line for each refused request
 *   next   (http.Handler) — the handler to protect
 *
 * Returns:
 *   http.Handler — next, behind the check
 *
 * Example:
 *   h := hostMiddleware(8010, 8443, ss, machineHostNames(), logger, mux)
 */
func hostMiddleware(port, sport int, ss *shareState, names []string, logger *log.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ss.mu.RLock()
		sharing := ss.sharing
		ss.mu.RUnlock()
		want := port
		if r.TLS != nil {
			want = sport
		}
		if !hostAllowed(r.Host, want, sharing, names) {
			logger.Printf("refused %s %s for Host %q", r.Method, r.URL.Path, r.Host)
			writeJSONError(w, http.StatusForbidden, "host not allowed")
			return
		}
		next.ServeHTTP(w, r)
	})
}

/** crossSiteMiddleware refuses a request that changes something (POST, PUT,
 * PATCH or DELETE) when a web page on another site sent it.
 *
 * A browser on the owner's machine reaches the server from 127.0.0.1, which
 * remoteAccessMiddleware treats as the owner, and a page can send a POST
 * without any CORS permission, so the request's own headers are what tell a
 * page on another site from the owner's player:
 *
 *   - Origin, when present, must be the address the request was made to
 *     (same origin), or the one origin set as corsOrigin. "null" and any other
 *     origin are refused.
 *   - Sec-Fetch-Site, when present, must be same-origin or none (an address
 *     typed in, a bookmark); cross-site and same-site are refused.
 *   - A request with neither header (curl, a script, the launcher) is not from
 *     a web page and is let through.
 *
 * corsOrigin "*" does not let a foreign page write: only a named origin does.
 * Reads are not checked here (see the CORS and Host checks).
 *
 * Parameters:
 *   corsOrigin (string)       — cfg.CORSOrigin; one origin names a page that may write
 *   logger     (*log.Logger)  — receives a line for each refused request
 *   next       (http.Handler) — the handler to protect
 *
 * Returns:
 *   http.Handler — next, behind the check
 *
 * Example:
 *   h := crossSiteMiddleware("", logger, mux)
 */
func crossSiteMiddleware(corsOrigin string, logger *log.Logger, next http.Handler) http.Handler {
	allowed := ""
	switch corsOrigin {
	case "", "*", "off", "none":
	default:
		allowed = corsOrigin
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		default:
			next.ServeHTTP(w, r)
			return
		}
		origin := r.Header.Get("Origin")
		if allowed != "" && origin == allowed {
			next.ServeHTTP(w, r)
			return
		}
		refuse := false
		if origin != "" {
			u, err := url.Parse(origin)
			refuse = err != nil || u.Host == "" || !strings.EqualFold(u.Host, r.Host)
		}
		if sfs := r.Header.Get("Sec-Fetch-Site"); sfs != "" && sfs != "same-origin" && sfs != "none" {
			refuse = true
		}
		if refuse {
			logger.Printf("refused cross-site %s %s (Origin %q, Sec-Fetch-Site %q)",
				r.Method, r.URL.Path, origin, r.Header.Get("Sec-Fetch-Site"))
			writeJSONError(w, http.StatusForbidden, "cross-site request refused")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// fromOwner reports whether a request comes from the server's own machine over
// loopback (127.0.0.1 or ::1), which is who may make changes.
func fromOwner(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	return host == "127.0.0.1" || host == "::1"
}

// remoteAccessMiddleware enforces read-only access for non-loopback clients.
// POST, PUT, and DELETE requests from any address other than 127.0.0.1 or ::1
// are rejected with 403 so that LAN clients can browse and stream but cannot
// modify the collection or toggle sharing.
func remoteAccessMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !fromOwner(r) {
			switch r.Method {
			case http.MethodPost, http.MethodPut, http.MethodDelete:
				writeJSONError(w, http.StatusForbidden, "read-only in share mode")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// handleServiceWorker serves the player's sw.js with the server's version
// written into it, so the browser takes a new release's worker as new.
func handleServiceWorker(files fs.FS) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		src, err := fs.ReadFile(files, "sw.js")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		io.WriteString(w, strings.ReplaceAll(string(src), "__AUDIOBOX_VERSION__", Version)) //nolint:errcheck
	}
}

// baseURL is the address a request was made to, for the links a page gives.
func baseURL(r *http.Request) string {
	if r.TLS != nil {
		return "https://" + r.Host
	}
	return "http://" + r.Host
}

// writeJSON serialises v as indented JSON.
func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.Encode(v) //nolint:errcheck
}

// writeJSONError writes a JSON error body with the given HTTP status code.
func writeJSONError(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": msg}) //nolint:errcheck
}

func (c *Collection) handleStatus(logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		count, err := c.Count()
		if err != nil {
			logger.Printf("status count: %v", err)
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, map[string]any{
			"initialized":     true,
			"version":         Version,
			"collection_name": c.cfg.Name,
			"audio_dir":       c.cfg.AudioDir,
			"track_count":     count,
			"writable":        fromOwner(r),
		})
	}
}

func (c *Collection) handleInit(logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		col, err := InitAudiobox()
		if err != nil {
			logger.Printf("init: %v", err)
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		col.Close()
		writeJSON(w, map[string]string{
			"status":    "initialized",
			"audio_dir": col.cfg.AudioDir,
		})
	}
}

func parseExcludeFolders(r *http.Request) []string {
	raw := r.URL.Query().Get("exclude")
	if raw == "" {
		return nil
	}
	var out []string
	for _, f := range strings.Split(raw, ",") {
		if f = strings.TrimSpace(f); f != "" {
			out = append(out, f)
		}
	}
	return out
}

func (c *Collection) handleListAlbums(logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		shelf := r.URL.Query().Get("shelf")
		if _, ok := shelfFolders[shelf]; shelf != "" && !ok {
			writeJSONError(w, http.StatusBadRequest, "shelf must be theater or books")
			return
		}
		items, err := c.GetAlbumEntries(parseExcludeFolders(r)...)
		if err != nil {
			logger.Printf("list albums: %v", err)
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		items = slices.DeleteFunc(items, func(a Album) bool { return !onShelf(a.Dir, shelf) })
		writeJSON(w, items)
	}
}

// handleDuplicates answers the candidate duplicate albums and the repeats
// inside albums. It only reads (audiobox/DS-0004).
func (c *Collection) handleDuplicates(logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rep, err := c.FindDuplicates()
		if err != nil {
			logger.Printf("duplicates: %v", err)
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, rep)
	}
}

func (c *Collection) handleListArtists(logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		items, err := c.GetArtists(musicExcludes(r)...)
		if err != nil {
			logger.Printf("list artists: %v", err)
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, items)
	}
}

func (c *Collection) handleListGenres(logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		items, err := c.GetGenres(musicExcludes(r)...)
		if err != nil {
			logger.Printf("list genres: %v", err)
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, items)
	}
}

func (c *Collection) handleListTitles(logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		items, err := c.GetTitles(musicExcludes(r)...)
		if err != nil {
			logger.Printf("list titles: %v", err)
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, items)
	}
}

func (c *Collection) handleListFolders(logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		folders, err := c.GetFolders()
		if err != nil {
			logger.Printf("list folders: %v", err)
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, folders)
	}
}

func (c *Collection) handleListFolderTracks(logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		dir := r.URL.Query().Get("dir")
		if dir == "" {
			writeJSONError(w, http.StatusBadRequest, "dir parameter required")
			return
		}
		tracks, err := c.GetFolderTracks(dir)
		if err != nil {
			logger.Printf("list folder-tracks %q: %v", dir, err)
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, tracks)
	}
}

func (c *Collection) handleListAlbumTracks(logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		dir := r.URL.Query().Get("dir")
		if dir == "" {
			writeJSONError(w, http.StatusBadRequest, "dir parameter required")
			return
		}
		tracks, err := c.GetTracksByAlbumDir(dir)
		if err != nil {
			logger.Printf("list album-tracks %q: %v", dir, err)
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, tracks)
	}
}

func (c *Collection) handleQueryTracks(logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		opts := TrackQueryOptions{
			Artist:         q.Get("artist"),
			Genre:          q.Get("genre"),
			ExcludeFolders: parseExcludeFolders(r),
		}
		if v := q.Get("yearFrom"); v != "" {
			y, err := strconv.Atoi(v)
			if err != nil {
				writeJSONError(w, http.StatusBadRequest, "yearFrom must be an integer")
				return
			}
			opts.YearFrom = y
		}
		if v := q.Get("yearTo"); v != "" {
			y, err := strconv.Atoi(v)
			if err != nil {
				writeJSONError(w, http.StatusBadRequest, "yearTo must be an integer")
				return
			}
			opts.YearTo = y
		}
		tracks, err := c.QueryTracks(opts)
		if err != nil {
			logger.Printf("query tracks: %v", err)
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, tracks)
	}
}

func handleShareStatus(ss *shareState, port, sport int) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ss.mu.RLock()
		sharing := ss.sharing
		addr := ss.shareAddr
		ss.mu.RUnlock()
		var links ShareLinks
		if sharing && addr != "" {
			links = NewShareLinks(addr, port, sport)
		}
		writeJSON(w, map[string]any{
			"sharing":        sharing,
			"share_address":  addr,
			"share_url":      links.HTTP,
			"https_url":      links.HTTPS,
			"https_name_url": links.HTTPSName,
		})
	}
}

func handleShareAddresses() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		addrs, err := LocalIPv4Addresses()
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, addrs)
	}
}

func (c *Collection) handleShareOn(lm *listenerManager, logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Address string `json:"address"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || net.ParseIP(body.Address).To4() == nil {
			writeJSONError(w, http.StatusBadRequest, "an IPv4 address is required")
			return
		}
		if err := c.SetShareAddress(body.Address); err != nil {
			logger.Printf("share on: save config: %v", err)
		}
		pollURL := fmt.Sprintf("http://127.0.0.1:%d/api/share/status", lm.port)
		writeJSON(w, map[string]string{"status": "restarting", "poll_url": pollURL})
		go func() {
			// Small delay so the HTTP response is fully delivered before the
			// listener restarts and closes the current connection.
			time.Sleep(300 * time.Millisecond)
			lm.ctrl <- listenRequest{
				addr:      fmt.Sprintf("0.0.0.0:%d", lm.port),
				sharing:   true,
				shareAddr: body.Address,
				done:      make(chan struct{}),
			}
		}()
	}
}

func (c *Collection) handleShareOff(lm *listenerManager, logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		pollURL := fmt.Sprintf("http://127.0.0.1:%d/api/share/status", lm.port)
		writeJSON(w, map[string]string{"status": "restarting", "poll_url": pollURL})
		go func() {
			time.Sleep(300 * time.Millisecond)
			lm.ctrl <- listenRequest{
				addr: fmt.Sprintf("127.0.0.1:%d", lm.port),
				done: make(chan struct{}),
			}
		}()
	}
}

func (c *Collection) handleGetExcludedFolders() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		folders := c.cfg.ExcludedFolders
		if folders == nil {
			folders = []string{}
		}
		writeJSON(w, folders)
	}
}

func (c *Collection) handleSetExcludedFolders(logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Excluded []string `json:"excluded"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid JSON")
			return
		}
		if err := c.SetExcludedFolders(body.Excluded); err != nil {
			logger.Printf("set excluded folders: %v", err)
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if body.Excluded == nil {
			body.Excluded = []string{}
		}
		writeJSON(w, body.Excluded)
	}
}

func (c *Collection) handleListPlaylists(logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		lists, err := c.GetPlaylists()
		if err != nil {
			logger.Printf("list playlists: %v", err)
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, lists)
	}
}

func (c *Collection) handleSavePlaylist(logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Name     string   `json:"name"`
			TrackIDs []string `json:"trackIds"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Name == "" {
			writeJSONError(w, http.StatusBadRequest, "name and trackIds required")
			return
		}
		id, err := c.SavePlaylist(body.Name, body.TrackIDs)
		if err != nil {
			logger.Printf("save playlist: %v", err)
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		w.WriteHeader(http.StatusCreated)
		writeJSON(w, map[string]string{"status": "created", "id": id})
	}
}

func (c *Collection) handleLoadPlaylist(logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		tracks, err := c.LoadPlaylist(id)
		if err != nil {
			if strings.Contains(err.Error(), "no rows") {
				writeJSONError(w, http.StatusNotFound, "playlist not found")
				return
			}
			logger.Printf("load playlist %s: %v", id, err)
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, tracks)
	}
}

func (c *Collection) handleDeletePlaylist(logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if err := c.DeletePlaylist(id); err != nil {
			if strings.Contains(err.Error(), "no rows") {
				writeJSONError(w, http.StatusNotFound, "playlist not found")
				return
			}
			logger.Printf("delete playlist %s: %v", id, err)
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, map[string]string{"status": "deleted", "id": id})
	}
}

func (c *Collection) handleExportPlaylistOPML(logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		data, err := c.ExportPlaylistOPML(id)
		if err != nil {
			if strings.Contains(err.Error(), "no rows") {
				writeJSONError(w, http.StatusNotFound, "playlist not found")
				return
			}
			logger.Printf("export playlist %s: %v", id, err)
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		name, _ := c.playlistName(id)
		w.Header().Set("Content-Type", "text/x-opml+xml; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.opml"`, sanitizeFilename(name)))
		w.Write(data) //nolint:errcheck
	}
}

func (c *Collection) handleImportPlaylistOPML(logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(10 << 20); err != nil {
			writeJSONError(w, http.StatusBadRequest, "expected multipart/form-data with a file field")
			return
		}
		file, _, err := r.FormFile("file")
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "file field required")
			return
		}
		defer file.Close()
		data, err := io.ReadAll(file)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "reading uploaded file: "+err.Error())
			return
		}
		result, err := c.ImportPlaylistOPML(data, r.FormValue("name"))
		if err != nil {
			logger.Printf("import playlist OPML: %v", err)
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		w.WriteHeader(http.StatusCreated)
		writeJSON(w, map[string]any{
			"id":         result.ID,
			"name":       result.Name,
			"trackCount": result.Imported,
			"imported":   result.Imported,
			"skipped":    result.Skipped,
		})
	}
}

// sanitizeFilename strips characters that are unsafe in a Content-Disposition
// filename (path separators, quotes, control characters), falling back to a
// generic name when the result would otherwise be empty.
func sanitizeFilename(name string) string {
	var b strings.Builder
	for _, r := range name {
		switch {
		case r == '/' || r == '\\' || r == '"' || r < 0x20:
			b.WriteRune('-')
		default:
			b.WriteRune(r)
		}
	}
	s := strings.TrimSpace(b.String())
	if s == "" {
		return "playlist"
	}
	return s
}

func (c *Collection) handleSearch(logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query().Get("q")
		results, err := c.SearchAudioFiles(q)
		if err != nil {
			logger.Printf("search %q: %v", q, err)
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, results)
	}
}

func (c *Collection) handleShow(logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		info, err := c.Read(id)
		if err != nil {
			writeJSONError(w, http.StatusNotFound, "record not found")
			return
		}
		writeJSON(w, info)
	}
}

func (c *Collection) handleDelete(logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if err := c.Delete(id); err != nil {
			logger.Printf("delete %s: %v", id, err)
			writeJSONError(w, http.StatusNotFound, "record not found")
			return
		}
		writeJSON(w, map[string]string{"status": "deleted", "id": id})
	}
}

func (c *Collection) handleScan(state *asyncState, logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		state.mu.Lock()
		if state.running {
			state.mu.Unlock()
			writeJSONError(w, http.StatusConflict, "scan already in progress")
			return
		}
		state.running = true
		state.startedAt = time.Now()
		state.completedAt = time.Time{}
		state.err = nil
		started := state.startedAt
		state.mu.Unlock()

		go func() {
			err := c.ScanDirectories()
			state.mu.Lock()
			state.running = false
			state.completedAt = time.Now()
			state.err = err
			state.mu.Unlock()
			if err != nil {
				logger.Printf("scan error: %v", err)
			} else {
				logger.Printf("scan completed")
			}
		}()

		w.WriteHeader(http.StatusAccepted)
		writeJSON(w, map[string]any{
			"status":     "started",
			"started_at": started,
		})
	}
}

func (c *Collection) handleSweep(state *asyncState, logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		state.mu.Lock()
		if state.running {
			state.mu.Unlock()
			writeJSONError(w, http.StatusConflict, "sweep already in progress")
			return
		}
		state.running = true
		state.startedAt = time.Now()
		state.completedAt = time.Time{}
		state.count = 0
		state.err = nil
		started := state.startedAt
		state.mu.Unlock()

		go func() {
			n, err := c.Sweep()
			state.mu.Lock()
			state.running = false
			state.completedAt = time.Now()
			state.count = n
			state.err = err
			state.mu.Unlock()
			if err != nil {
				logger.Printf("sweep error: %v", err)
			} else {
				logger.Printf("sweep completed: %d stale record(s) removed", n)
			}
		}()

		w.WriteHeader(http.StatusAccepted)
		writeJSON(w, map[string]any{
			"status":     "started",
			"started_at": started,
		})
	}
}

// handleAsyncStatus serves a generic async operation status (used for scan).
func (c *Collection) handleAsyncStatus(state *asyncState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		state.mu.Lock()
		defer state.mu.Unlock()
		writeJSON(w, buildAsyncStatusResponse(state))
	}
}

// handleSweepStatus serves sweep status including the removed-record count.
func (c *Collection) handleSweepStatus(state *asyncState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		state.mu.Lock()
		defer state.mu.Unlock()
		resp := buildAsyncStatusResponse(state)
		if !state.running && !state.completedAt.IsZero() && state.err == nil {
			resp["records_removed"] = state.count
		}
		writeJSON(w, resp)
	}
}

func buildAsyncStatusResponse(state *asyncState) map[string]any {
	resp := map[string]any{}
	switch {
	case state.running:
		resp["status"] = "running"
		resp["started_at"] = state.startedAt
		for k, v := range state.data { // progress, when the job reports any
			resp[k] = v
		}
	case state.startedAt.IsZero():
		resp["status"] = "idle"
	case state.err != nil:
		resp["status"] = "error"
		resp["started_at"] = state.startedAt
		resp["completed_at"] = state.completedAt
		resp["error"] = state.err.Error()
	default:
		resp["status"] = "completed"
		resp["started_at"] = state.startedAt
		resp["completed_at"] = state.completedAt
		for k, v := range state.data {
			resp[k] = v
		}
	}
	return resp
}

func (c *Collection) handlePodcastSync(state *asyncState, client *http.Client, logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		state.mu.Lock()
		if state.running {
			state.mu.Unlock()
			writeJSONError(w, http.StatusConflict, "podcast sync already in progress")
			return
		}
		state.running = true
		state.startedAt = time.Now()
		state.completedAt = time.Time{}
		state.count = 0
		state.data = nil
		state.err = nil
		started := state.startedAt
		state.mu.Unlock()

		go func() {
			result, err := c.SyncPodcastsWithClient(client)
			state.mu.Lock()
			state.running = false
			state.completedAt = time.Now()
			state.err = err
			if err == nil {
				state.count = result.NewEpisodes
				data := map[string]any{
					"feeds_checked": result.FeedsChecked,
					"new_episodes":  result.NewEpisodes,
					"downloaded":    result.Downloaded,
				}
				if len(result.Errors) > 0 {
					data["feed_errors"] = result.Errors
				}
				state.data = data
			}
			state.mu.Unlock()
			if err != nil {
				logger.Printf("podcast sync error: %v", err)
			} else {
				logger.Printf("podcast sync completed: %d new episode(s), %d downloaded, across %d feed(s)", result.NewEpisodes, result.Downloaded, result.FeedsChecked)
			}
		}()

		w.WriteHeader(http.StatusAccepted)
		writeJSON(w, map[string]any{
			"status":     "started",
			"started_at": started,
		})
	}
}

// handlePodcastShowDownload starts an async download of a show's newest N
// episodes (body {"count": N}) or of those published in a date range (body
// {"since": D} or {"since": D, "until": D}; D is YYYY-MM-DD in UTC, or an
// RFC 3339 timestamp). Progress is visible on the status endpoint
// while it runs: done and total episodes to fetch.
func (c *Collection) handlePodcastShowDownload(state *asyncState, client *http.Client, logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		label := r.PathValue("label")
		var body struct {
			Count *int   `json:"count"`
			Since string `json:"since"`
			Until string `json:"until"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid JSON body")
			return
		}
		// run is the job: either the newest count episodes or a date range.
		var run func(progress func(done, total int)) (PodcastBatchResult, error)
		switch {
		case body.Count != nil && (body.Since != "" || body.Until != ""):
			writeJSONError(w, http.StatusBadRequest, "give either count or since (with an optional until), not both")
			return
		case body.Count != nil:
			if *body.Count < 1 || *body.Count > maxPodcastBatch {
				writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("count must be between 1 and %d", maxPodcastBatch))
				return
			}
			count := *body.Count
			run = func(progress func(done, total int)) (PodcastBatchResult, error) {
				return c.DownloadNewestPodcastEpisodesWithClient(client, label, count, progress)
			}
		case body.Since != "":
			from, err := ParsePodcastDate(body.Since, false)
			if err != nil {
				writeJSONError(w, http.StatusBadRequest, "since: "+err.Error())
				return
			}
			var to time.Time
			if body.Until != "" {
				if to, err = ParsePodcastDate(body.Until, true); err != nil {
					writeJSONError(w, http.StatusBadRequest, "until: "+err.Error())
					return
				}
				if to.Before(from) {
					writeJSONError(w, http.StatusBadRequest, "until is before since")
					return
				}
			}
			run = func(progress func(done, total int)) (PodcastBatchResult, error) {
				return c.DownloadPodcastEpisodesBetweenWithClient(client, label, from, to, progress)
			}
		default:
			writeJSONError(w, http.StatusBadRequest, "give count, or since (with an optional until)")
			return
		}
		eps, err := c.ListPodcastEpisodesByShow(label)
		if err != nil {
			logger.Printf("download podcast show %q: %v", label, err)
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if len(eps) == 0 {
			writeJSONError(w, http.StatusNotFound, fmt.Sprintf("no episodes for show %q", label))
			return
		}

		state.mu.Lock()
		if state.running {
			state.mu.Unlock()
			writeJSONError(w, http.StatusConflict, "podcast download already in progress")
			return
		}
		state.running = true
		state.startedAt = time.Now()
		state.completedAt = time.Time{}
		state.count = 0
		state.data = map[string]any{"show": label, "done": 0, "total": 0}
		state.err = nil
		started := state.startedAt
		state.mu.Unlock()

		go func() {
			res, err := run(func(done, total int) {
				state.mu.Lock()
				state.data = map[string]any{"show": label, "done": done, "total": total}
				state.mu.Unlock()
			})
			state.mu.Lock()
			state.running = false
			state.completedAt = time.Now()
			state.err = err
			state.data = nil
			if err == nil {
				state.count = res.Downloaded
				state.data = map[string]any{
					"show":       label,
					"requested":  res.Requested,
					"downloaded": res.Downloaded,
					"failed":     res.Failed,
				}
				if len(res.Errors) > 0 {
					state.data["errors"] = res.Errors
				}
			}
			state.mu.Unlock()
			if err != nil {
				logger.Printf("podcast download %q error: %v", label, err)
			} else {
				logger.Printf("podcast download %q: %d fetched, %d failed", label, res.Downloaded, res.Failed)
			}
		}()

		w.WriteHeader(http.StatusAccepted)
		writeJSON(w, map[string]any{
			"status":     "started",
			"started_at": started,
		})
	}
}

func (c *Collection) handlePodcastSubscriptions(logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		subs, err := c.LoadSubscriptions()
		if err != nil {
			logger.Printf("load podcast subscriptions: %v", err)
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if subs == nil {
			subs = []Subscription{}
		}
		writeJSON(w, subs)
	}
}

func (c *Collection) handlePodcastRemoveSubscription(logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		label := r.PathValue("label")
		if err := c.RemoveSubscription(label); err != nil {
			code := http.StatusInternalServerError
			switch {
			case errors.Is(err, ErrNoSuchSubscription):
				code = http.StatusNotFound
			case errors.Is(err, errInvalidSubscription):
				code = http.StatusBadRequest
			default:
				logger.Printf("remove podcast subscription %q: %v", label, err)
			}
			writeJSONError(w, code, err.Error())
			return
		}
		subs, err := c.LoadSubscriptions()
		if err != nil {
			logger.Printf("load podcast subscriptions: %v", err)
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if subs == nil {
			subs = []Subscription{}
		}
		writeJSON(w, subs)
	}
}

// handlePodcastRemoval answers both the plan of removing a show and the
// removal itself; do is the one the route names.
func (c *Collection) handlePodcastRemoval(logger *log.Logger, do func(string) (PodcastRemoval, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, err := do(r.PathValue("label"))
		if errors.Is(err, ErrNoSuchSubscription) {
			writeJSONError(w, http.StatusNotFound, err.Error())
			return
		}
		if err != nil {
			logger.Printf("podcast removal %q: %v", r.PathValue("label"), err)
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, p)
	}
}

func (c *Collection) handlePodcastAddSubscription(logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Label   string `json:"label"`
			FeedURL string `json:"feedURL"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid JSON body")
			return
		}
		if err := c.AppendSubscription(body.Label, body.FeedURL); err != nil {
			logger.Printf("add podcast subscription: %v", err)
			code := http.StatusInternalServerError
			if errors.Is(err, errInvalidSubscription) {
				code = http.StatusBadRequest
			}
			writeJSONError(w, code, err.Error())
			return
		}
		subs, err := c.LoadSubscriptions()
		if err != nil {
			logger.Printf("load podcast subscriptions after add: %v", err)
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, subs)
	}
}

func (c *Collection) handlePodcastShows(logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		shows, err := c.ListPodcastShows()
		if err != nil {
			logger.Printf("list podcast shows: %v", err)
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, shows)
	}
}

func (c *Collection) handlePodcastShowEpisodes(logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		label := r.PathValue("label")
		episodes, err := c.ListPodcastEpisodesByShow(label)
		if err != nil {
			logger.Printf("list episodes for show %q: %v", label, err)
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, episodes)
	}
}

func (c *Collection) handlePodcastEpisodeDownload(client *http.Client, logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		ep, err := c.DownloadPodcastEpisodeWithClient(client, id)
		if err != nil {
			logger.Printf("download podcast episode %s: %v", id, err)
			code := http.StatusInternalServerError
			if errors.Is(err, sql.ErrNoRows) {
				code = http.StatusNotFound
			}
			writeJSONError(w, code, err.Error())
			return
		}
		writeJSON(w, ep)
	}
}

func (c *Collection) handlePodcastEpisodeAudio(logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		ep, err := c.getPodcastEpisode(id)
		if err != nil {
			writeJSONError(w, http.StatusNotFound, "record not found")
			return
		}
		if ep.ContentURL == "" {
			writeJSONError(w, http.StatusNotFound, "episode has not been downloaded")
			return
		}

		absPath := filepath.Join(filepath.Clean(c.cfg.AudioDir), ep.ContentURL)
		audioDir := filepath.Clean(c.cfg.AudioDir) + string(filepath.Separator)
		if !strings.HasPrefix(absPath+string(filepath.Separator), audioDir) {
			logger.Printf("podcast audio: path %q outside AudioDir", absPath)
			writeJSONError(w, http.StatusForbidden, "forbidden")
			return
		}

		f, err := os.Open(absPath)
		if err != nil {
			writeJSONError(w, http.StatusNotFound, "file not found")
			return
		}
		defer f.Close()

		fi, err := f.Stat()
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "stat failed")
			return
		}
		http.ServeContent(w, r, filepath.Base(absPath), fi.ModTime(), f)
	}
}

func (c *Collection) handlePodcastEpisodeListened(logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		ep, err := c.MarkPodcastEpisodeListened(id)
		if err != nil {
			logger.Printf("mark podcast episode %s listened: %v", id, err)
			code := http.StatusInternalServerError
			if errors.Is(err, sql.ErrNoRows) {
				code = http.StatusNotFound
			}
			writeJSONError(w, code, err.Error())
			return
		}
		writeJSON(w, ep)
	}
}

func (c *Collection) handlePodcastEpisodeUnlistened(logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		ep, err := c.MarkPodcastEpisodeUnlistened(id)
		if err != nil {
			logger.Printf("mark podcast episode %s unlistened: %v", id, err)
			code := http.StatusInternalServerError
			if errors.Is(err, sql.ErrNoRows) {
				code = http.StatusNotFound
			}
			writeJSONError(w, code, err.Error())
			return
		}
		writeJSON(w, ep)
	}
}

func (c *Collection) handlePodcastEpisodeKeep(logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		var body struct {
			Keep bool `json:"keep"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid JSON body")
			return
		}
		ep, err := c.SetPodcastEpisodeKeep(id, body.Keep)
		if err != nil {
			logger.Printf("set keep on podcast episode %s: %v", id, err)
			code := http.StatusInternalServerError
			if errors.Is(err, sql.ErrNoRows) {
				code = http.StatusNotFound
			}
			writeJSONError(w, code, err.Error())
			return
		}
		writeJSON(w, ep)
	}
}

func (c *Collection) handlePodcastEpisodeDelete(logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if err := c.DeletePodcastEpisode(id); err != nil {
			logger.Printf("delete podcast episode %s: %v", id, err)
			code := http.StatusInternalServerError
			if errors.Is(err, sql.ErrNoRows) {
				code = http.StatusNotFound
			}
			writeJSONError(w, code, err.Error())
			return
		}
		writeJSON(w, map[string]string{"status": "deleted", "id": id})
	}
}

func (c *Collection) handlePodcastEpisodeMigrate(logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		var body struct {
			Destination string `json:"destination"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid JSON body")
			return
		}
		audioID, err := c.MigratePodcastEpisodeToLibrary(id, body.Destination)
		if err != nil {
			logger.Printf("migrate podcast episode %s: %v", id, err)
			code := http.StatusInternalServerError
			if errors.Is(err, sql.ErrNoRows) {
				code = http.StatusNotFound
			}
			writeJSONError(w, code, err.Error())
			return
		}
		writeJSON(w, map[string]string{"status": "migrated", "audio_id": audioID})
	}
}

func (c *Collection) handlePodcastSweep(state *asyncState, logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		state.mu.Lock()
		if state.running {
			state.mu.Unlock()
			writeJSONError(w, http.StatusConflict, "podcast sweep already in progress")
			return
		}
		state.running = true
		state.startedAt = time.Now()
		state.completedAt = time.Time{}
		state.count = 0
		state.data = nil
		state.err = nil
		started := state.startedAt
		state.mu.Unlock()

		go func() {
			n, err := c.SweepPodcastEpisodes()
			state.mu.Lock()
			state.running = false
			state.completedAt = time.Now()
			state.err = err
			if err == nil {
				state.count = n
				state.data = map[string]any{"episodes_removed": n}
			}
			state.mu.Unlock()
			if err != nil {
				logger.Printf("podcast sweep error: %v", err)
			} else {
				logger.Printf("podcast sweep completed: %d stale episode(s) removed", n)
			}
		}()

		w.WriteHeader(http.StatusAccepted)
		writeJSON(w, map[string]any{
			"status":     "started",
			"started_at": started,
		})
	}
}

func handleShutdown(shutdownCh chan struct{}, logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]string{"status": "shutting down"})
		logger.Printf("shutdown requested via API")
		go func() { close(shutdownCh) }()
	}
}

func (c *Collection) handleAudio(logger *log.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		info, err := c.Read(id)
		if err != nil {
			writeJSONError(w, http.StatusNotFound, "record not found")
			return
		}

		// content_url is stored relative to AudioDir; resolve to absolute for open + security check.
		absPath := filepath.Join(filepath.Clean(c.cfg.AudioDir), info.ContentURL)

		// Guard: file must be within AudioDir (catches any .. traversal in stored paths).
		audioDir := filepath.Clean(c.cfg.AudioDir) + string(filepath.Separator)
		if !strings.HasPrefix(absPath+string(filepath.Separator), audioDir) {
			logger.Printf("audio: path %q outside AudioDir", absPath)
			writeJSONError(w, http.StatusForbidden, "forbidden")
			return
		}

		f, err := os.Open(absPath)
		if err != nil {
			writeJSONError(w, http.StatusNotFound, "file not found")
			return
		}
		defer f.Close()

		fi, err := f.Stat()
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "stat failed")
			return
		}

		if info.EncodingFormat != "" {
			w.Header().Set("Content-Type", info.EncodingFormat)
		}
		http.ServeContent(w, r, filepath.Base(absPath), fi.ModTime(), f)
	}
}

// apiHelpMarkdown is the Markdown reference document returned by GET /api/help.
const apiHelpMarkdown = `# audiobox API Reference

All endpoints are relative to http://127.0.0.1:<port> (default port 8010).

## Status & Init

` + "```" + `
GET  /api/status   — collection status (initialized, version, track_count,
                     writable: whether this request may make changes)
POST /api/init     — initialise or upgrade the ~/Audio collection
` + "```" + `

## List

` + "```" + `
GET /api/duplicates          — candidate duplicate albums (pairs: class duplicate or release) and repeats inside one album; read only
GET /api/duplicates/compare  — two albums side by side, recordings matched by artist and title (a=FOLDER&b=FOLDER); read only
POST /api/merge/plan         — body {"keep": FOLDER, "drop": FOLDER}; what merging DROP into KEEP would do, as audiobox merge prints it; changes nothing
POST /api/merge              — same body; does it, as audiobox merge --yes; answers moved, held, repointed, blocked and errors (a file that failed is put back); nothing is deleted
POST /api/merge/track/plan   — body {"keep": FILE, "drop": FILE}, two files of one recording in one album; what keeping KEEP and holding DROP would do, as audiobox keep prints it; changes nothing
POST /api/merge/track        — same body; does it, as audiobox keep --yes: DROP moves to the holding folder, its playlist entries point at KEEP; nothing is deleted
GET /api/list/albums         — album entries derived from directory structure: music, or with
                               shelf=theater or shelf=books those under Theater/ or Books/
GET /api/list/artists        — distinct artist names
GET /api/list/genres         — distinct genres (split on ";", case-insensitive)
GET /api/list/titles         — distinct recording titles
GET /api/list/folders        — directories containing audio files
GET /api/list/folder-tracks  — tracks inside a folder (?dir=relative/path)
GET /api/list/album-tracks   — tracks inside an album directory (?dir=Album.Dir from /api/list/albums)
` + "```" + `

albums returns a JSON array of Album objects: {name, displayName, dir}.
artists, genres and titles each return a JSON array of strings.
folders returns a JSON array of FolderEntry objects: {path, name, trackCount}.
folder-tracks and album-tracks each return a JSON array of AudioInfo objects, resolved by
directory rather than by tag — use these (not a field-scoped search) when the caller already
knows the exact directory, e.g. from a prior list/albums or list/folders response, so that
tag/directory-name mismatches or ambiguous tags never mix tracks from a different release.

## Build a playlist from criteria

` + "```" + `
GET /api/tracks?artist=NAME&yearFrom=YYYY&yearTo=YYYY&exclude=folder1,folder2
` + "```" + `

Returns a JSON array of AudioInfo objects matching all given filters (all optional; no
filters returns every track). artist is a case-insensitive substring match against any
artist name on the track. genre is a whole-genre, case-insensitive match against any one genre
of the track ("Rock" does not match "Alternative Rock"). yearFrom/yearTo bound DatePublished's leading year (inclusive);
when either is set, tracks with no parseable year are excluded. exclude is the same
comma-separated folder-path list used by the list endpoints' exclude parameter, applied
here as a one-off filter for this query — independent of any persisted folder exclusion.
Results are sorted by date published, then artist, then album, then track order — meant to
be added to the queue and saved as a playlist via the existing playlist endpoints.

## Search

` + "```" + `
GET /api/search?q=QUERY
` + "```" + `

Returns a JSON array of AudioInfo objects. Supports the same query syntax as
the CLI search action:

- Plain term: ` + "`Bach`" + `
- Regex: ` + "`/pattern/`" + `
- Field-scoped: ` + "`artist:Gould`" + `, ` + "`album:Bach`" + `
- Field regex: ` + "`artist:/Glenn Gould/`" + `

## Show / Delete

` + "```" + `
GET    /api/show/{id}   — full metadata for one record
DELETE /api/show/{id}   — remove a record from the collection
` + "```" + `

Status 404 when not found.

## Scan

` + "```" + `
POST /api/scan           — start async re-scan of audioDir
GET  /api/scan/status    — poll scan progress
` + "```" + `

POST returns HTTP 202 with ` + "`{\"status\":\"started\",\"started_at\":\"...\"}`" + `.
Returns HTTP 409 if a scan is already running.

## Sweep

` + "```" + `
POST /api/sweep          — start async sweep (remove stale records)
GET  /api/sweep/status   — poll sweep progress
` + "```" + `

Completed sweep status includes ` + "`records_removed`" + ` count.

## Podcasts

` + "```" + `
GET  /api/podcasts/subscriptions                — subscriptions parsed from Podcasts/subscriptions.md
POST /api/podcasts/subscriptions                — body {"label": "...", "feedURL": "..."}; appends one line
DELETE /api/podcasts/subscriptions/{label}      — remove that label's line from subscriptions.md; keeps stored episodes; 404 when no such label; answers the remaining subscriptions
POST /api/podcasts/sync                        — start async check of every feed in Podcasts/subscriptions.md
GET  /api/podcasts/sync/status                  — poll sync progress
GET  /api/podcasts/shows                        — subscribed shows with episode counts and last sync outcome
GET  /api/podcasts/shows/{label}/episodes       — episodes for one show
GET  /api/podcasts/shows/{label}/removal        — what removing the show would do: {"label", "subscribed", "delete", "kept"}; changes nothing
DELETE /api/podcasts/shows/{label}              — unsubscribe and delete the show's episodes and files, except those marked keep; answers as removal does
GET  /api/podcasts/episodes/{id}/audio          — stream a downloaded episode's audio (supports Range)
POST /api/podcasts/shows/{label}/download       — body {"count": N} or {"since": D[, "until": D]}; start async download of the newest N episodes (1..500) or those in the date range
GET  /api/podcasts/download/status               — poll that download's progress
POST /api/podcasts/episodes/{id}/download       — fetch an episode's audio and mark it downloaded
POST /api/podcasts/episodes/{id}/listened       — mark an episode listened (records listened_at)
POST /api/podcasts/episodes/{id}/unlistened     — revert to downloaded (or new), clears listened_at
POST /api/podcasts/episodes/{id}/keep           — body {"keep": true|false}; exempts from the sweep
DELETE /api/podcasts/episodes/{id}              — remove an episode's row and downloaded file
POST /api/podcasts/episodes/{id}/migrate        — body {"destination": "relative/path"}; move into the library
POST /api/podcasts/sweep                        — start async removal of stale listened episodes
GET  /api/podcasts/sweep/status                 — poll sweep progress
` + "```" + `

Sync catalogs new episodes (status ` + "`new`" + `), then downloads the newest few
of each feed's fresh episodes: the collection's ` + "`podcastAutoDownload`" + ` (audio.yaml;
default 3 per subscription, a negative value disables it). On a feed's first
sync that is its newest episodes; afterwards only episodes published since the
previous sync, so an old episode the sweep removed is not fetched again.
A failed download leaves the episode ` + "`new`" + ` and is reported in ` + "`feed_errors`" + `.
To catch up on a back catalog, POST ` + "`/api/podcasts/shows/{label}/download`" + ` with
` + "`{\"count\": N}`" + ` or ` + "`{\"since\": D, \"until\": D}`" + ` (until optional; D is YYYY-MM-DD, a whole
day in UTC, or an RFC 3339 timestamp): it makes sure the newest N episodes, or
those published in the range, are on disk, fetching only those that are not,
and runs asynchronously. A range over 500 episodes is refused. Its status
(` + "`/api/podcasts/download/status`" + `) has ` + "`done`" + ` and ` + "`total`" + ` while running and
` + "`requested`" + `, ` + "`downloaded`" + `, ` + "`failed`" + ` and ` + "`errors`" + ` when completed.
Completed sync status includes ` + "`feeds_checked`" + `, ` + "`new_episodes`" + `, ` + "`downloaded`" + `, and (when any feed
failed) ` + "`feed_errors`" + ` — a map of feed URL to error message. Download is idempotent:
calling it again on an already-downloaded episode is a no-op that returns the
existing result, and it rejects a response whose Content-Type does not start
with ` + "`audio/`" + `.

The sweep removes an episode (file and row) only when its status is
` + "`listened`" + ` and its ` + "`keep`" + ` flag is false. With ` + "`podcastRetentionDays`" + `
in audio.yaml it waits that many days after the episode was listened to; a
negative value turns the sweep off. Completed sweep status includes
` + "`episodes_removed`" + `.

Migrate moves the episode's file into ` + "`destination`" + ` (relative to AudioDir,
created if missing) and creates a normal audio_files record for it — the
episode is now an ordinary library track and is no longer subject to the
podcast sweep. Response: ` + "`{\"status\":\"migrated\",\"audio_id\":\"...\"}`" + `.

## Audio playback

` + "```" + `
GET /api/audio/{id}
` + "```" + `

Streams the audio file for the record identified by UUID.
Supports HTTP Range requests so browser ` + "`<audio>`" + ` elements can seek.
Returns 403 if the file is outside the collection's audioDir.

## Share

` + "```" + `
GET  /api/share/status     — {sharing, share_address, share_url, https_url, https_name_url}
GET  /api/share/addresses  — []string of available LAN IPv4 addresses
POST /api/share/on         — body: {"address":"192.168.1.5"}; responds immediately with {status, poll_url}
POST /api/share/off        — responds immediately with {status, poll_url}
` + "```" + `

share/on and share/off restart the listener asynchronously. Poll share/status until
sharing changes. POST endpoints are blocked (403) for non-loopback clients.

While shared, the server also answers HTTPS on the share address, on httpsPort
(default 8443), with a self-signed certificate it keeps in its home folder.

## Playlists

` + "```" + `
GET    /api/playlists              — []PlaylistInfo (id, name, trackCount, created)
POST   /api/playlists              — body: {"name":"…","trackIds":["uuid",…]}; returns {status, id}
GET    /api/playlists/{id}         — []AudioInfo for the playlist's tracks in order
DELETE /api/playlists/{id}         — remove playlist; 404 when not found
GET    /api/playlists/{id}/opml    — download the playlist as an OPML 2.0 file
POST   /api/playlists/import-opml  — multipart/form-data: "file" (OPML), optional "name" override;
                                      returns {id, name, trackCount, imported, skipped}
` + "```" + `

Each OPML <outline> is matched back to a track by its url attribute against content_url
(forward-slash normalized); entries with no url, or whose url matches no track in this
collection, are skipped and counted in "skipped" rather than failing the import.

POST and DELETE are blocked (403) for non-loopback clients in share mode.

## Markdown Web service

The collection is also served as Markdown pages, for a Markdown Web browser (BonBon, cmarkbrowser)
or a terminal client. The pages are read-only (GET and HEAD; anything else is 405), sit behind the
Host, cross-site and CORS rules below, and apply the excluded folders. A page's tracks are the
ones the player shows for the same item.

` + "```" + `
/                 home: the track count and links to the pages below
/search?q=WORDS   search, as /api/search (words, artist:, genre:, /regex/)
/albums           albums            /album?dir=FOLDER
/artists          artists           /artist?name=NAME
/genres           genres            /genre?name=NAME
/duplicates       candidate duplicate albums and repeats inside one album, as /api/duplicates; read only
/duplicates/compare?a=FOLDER&b=FOLDER  two albums side by side, as /api/duplicates/compare; read only
/opensearch.xml   OpenSearch description of /search
/api/help         this document
` + "```" + `

Each page above also has an address that always answers Markdown: /index.md, /search.md,
/albums.md, /album.md?dir=..., and so on. At the plain address (/, /search, /albums, ...) the answer
depends on the Accept header: a client that ranks text/markdown above text/html (it sends
"Accept: text/markdown") is sent Markdown, with Content-Location naming the .md address and
Vary: Accept; any other client is sent the player at / (and Markdown at the other plain addresses unless it
refuses text/markdown, which is 406). The player's head carries
<link rel="alternate" type="text/markdown" href="/index.md">, so a client that fetches HTML first can
find the Markdown. Every Markdown response carries Link: </opensearch.xml>; rel="search".

Lists are paged: count (1 to 100, default 50) and startIndex (from 1) are the only parameters
besides the item's own (q, dir or name), and a page links to the one before and the one after. A
parameter that is unknown, repeated, out of range or too long (a value over 1,024 bytes) is 400; an
empty count or startIndex means the default, as a client that fills an optional template
parameter with nothing sends it. An unknown or excluded album, artist or genre is a 404 page.

Playlists: /search.m3u?q=, /album.m3u?dir=, /artist.m3u?name= and /genre.m3u?name= answer an
extended M3U (audio/x-mpegurl) of all of the page's tracks, not one page of them, with absolute
addresses built from the Host the request used. Each search, album, artist and genre page that
has tracks has a "Play all" link to its playlist. The Markdown browsers show a track or playlist
link as a file and do not play it; a player (VLC, mpv) can open the playlist address.

Text from tags is escaped, so a title cannot become a link, an image or a macro in a page.

Discovery: /.well-known/toc.opml is a flat OPML outline of the pages (the home page, then
/albums.md, /artists.md, /genres.md and /duplicates.md) with absolute addresses, so a browser's next and
previous keys step through them. /.well-known/bonbon.json is {"urlSearch":"http://HOST/search"},
the address BonBon adds ?q=WORDS to. Both use the Host of the request.

## Host check

Every request, to every route, is answered only when its Host header names the server: an IP
address (but not 0.0.0.0 or ::), localhost, or, while sharing, the machine's own hostname and
HOSTNAME.local, each with the port the server listens on, or httpsPort for an HTTPS request
(403 "host not allowed" otherwise).
This keeps a web page that makes the browser reach the server through a name it controls
(DNS rebinding) from using it. A shared audiobox can be reached by IP address or by hostname.

## Requests from other web sites

POST, PUT, PATCH and DELETE requests sent by a web page on another site are refused (403
"cross-site request refused"), even though the browser reaches the server from 127.0.0.1. A
request is refused when its Origin header is not the address it was made to, or its
Sec-Fetch-Site header is cross-site or same-site. A request with neither header (curl, a
script, the launcher) is accepted. To let a page on one other origin write, set corsOrigin in
audio.yaml to that origin; "*" does not allow writes from other sites.

## CORS

No Access-Control-* header is sent by default, so a web page on another site can send a
request but cannot read the answer, and a preflight is not approved. The player is served by
this server and needs none. To let an application on another origin use the API, set
corsOrigin in audio.yaml to that origin (to "*" for any site, for reading only).

## Shutdown

` + "```" + `
POST /api/shutdown
` + "```" + `

Gracefully stops the server. Returns ` + "`{\"status\":\"shutting down\"}`" + ` before exiting.

## Help

` + "```" + `
GET /api/help
` + "```" + `

Returns this document as ` + "`text/markdown`" + `.
`

func handleAPIHelp() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		fmt.Fprint(w, apiHelpMarkdown)
	}
}

// Go's built-in MIME table lacks .webmanifest and a host's /etc/mime.types may
// too; the browser expects application/manifest+json for the PWA manifest.
func init() {
	_ = mime.AddExtensionType(".webmanifest", "application/manifest+json")
}
