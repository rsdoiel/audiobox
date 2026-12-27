package audiobox

import (
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

// HomeEnv is the environment variable that names an audiobox home.
const HomeEnv = "AUDIOBOX_HOME"

/** ErrNoAudioFolder reports that the folder audioDir names is not there, as
 * when a drive is not mounted. Its message is followed by the folder.
 *
 * Example:
 *   if errors.Is(err, audiobox.ErrNoAudioFolder) { fmt.Println("mount the drive") }
 */
var ErrNoAudioFolder = errors.New("audio folder not found")

/** AudioboxHome returns the folder that holds this audiobox's audio.yaml and
 * database: AUDIOBOX_HOME when it is set, else ~/Audio.
 *
 * Returns:
 *   string — an absolute path; the folder need not exist
 *   error  — the user's home directory, or the value, cannot be resolved
 *
 * Example:
 *   home, err := audiobox.AudioboxHome() // "/home/alice/Audio"
 */
func AudioboxHome() (string, error) {
	if dir := os.Getenv(HomeEnv); dir != "" {
		expanded, err := expandHome(dir)
		if err != nil {
			return "", err
		}
		return filepath.Abs(expanded)
	}
	user, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolving home directory: %w", err)
	}
	return filepath.Join(user, "Audio"), nil
}

// resolveFrom expands ~ and makes a path from audio.yaml relative to the
// folder that holds it.
func resolveFrom(dir, p string) (string, error) {
	p, err := expandHome(p)
	if err != nil || p == "" || filepath.IsAbs(p) {
		return p, err
	}
	return filepath.Join(dir, p), nil
}

// existingDir returns dir as an absolute path, refusing one that is not a
// folder.
func existingDir(dir string) (string, error) {
	expanded, err := expandHome(dir)
	if err != nil {
		return "", err
	}
	abs, err := filepath.Abs(expanded)
	if err != nil {
		return "", err
	}
	if info, err := os.Stat(abs); err != nil || !info.IsDir() {
		return "", fmt.Errorf("%w: %s", ErrNoAudioFolder, abs)
	}
	return abs, nil
}

// checkPodcastFolder accepts "Podcasts" or a folder inside it, written with
// forward slashes.
func checkPodcastFolder(v string) error {
	if v == path.Clean(v) && !strings.Contains(v, `\`) && (v == "Podcasts" || strings.HasPrefix(v, "Podcasts/")) {
		return nil
	}
	return fmt.Errorf("podcastFolder must be Podcasts or a folder inside it, such as Podcasts/lan (got %q)", v)
}

/** PodcastFolder is where this audiobox keeps its subscriptions and
 * downloads, relative to AudioDir: the config's podcastFolder, or "Podcasts".
 *
 * Returns:
 *   string — a slash-separated relative path
 *
 * Example:
 *   col.PodcastFolder() // "Podcasts/lan"
 */
func (c *Collection) PodcastFolder() string {
	if c.cfg.PodcastFolder == "" {
		return "Podcasts"
	}
	return c.cfg.PodcastFolder
}

// podcastDir is PodcastFolder as a path on disk.
func (c *Collection) podcastDir() string {
	return filepath.Join(c.cfg.AudioDir, filepath.FromSlash(c.PodcastFolder()))
}

/** OpensBrowser reports whether "server" opens a web browser: true unless the
 * config sets openBrowser to false, as for a service.
 *
 * Returns:
 *   bool
 *
 * Example:
 *   if cfg.OpensBrowser() { open(url) }
 */
func (cfg CollectionConfig) OpensBrowser() bool {
	return cfg.OpenBrowser == nil || *cfg.OpenBrowser
}

/** Setting is one line of an audiobox's configuration.
 *
 * Fields:
 *   Key   (string) — the name in audio.yaml
 *   Value (string) — the value in effect, defaults included
 *
 * Example:
 *   s := audiobox.Setting{Key: "port", Value: "8010"}
 */
type Setting struct {
	Key   string `json:"key" yaml:"key" xml:"key"`
	Value string `json:"value" yaml:"value" xml:"value"`
}

// homeConfig reads the home's audio.yaml as written, paths unresolved.
func homeConfig() (home, file string, cfg CollectionConfig, err error) {
	if home, err = AudioboxHome(); err != nil {
		return
	}
	file = filepath.Join(home, "audio.yaml")
	cfg, err = LoadConfig(file)
	if errors.Is(err, fs.ErrNotExist) {
		err = fmt.Errorf("no audiobox in %s; run \"audiobox init\": %w", home, err)
	}
	return
}

/** Settings returns the home folder and the settings that "config set" can
 * change, with the value in effect for each. It does not open the library, so
 * it works when the audio folder is missing.
 *
 * Returns:
 *   string    — the home folder
 *   []Setting — the settings, in a fixed order
 *   error     — the home has no audio.yaml, or it cannot be read
 *
 * Example:
 *   home, settings, err := audiobox.Settings()
 */
func Settings() (string, []Setting, error) {
	home, _, cfg, err := homeConfig()
	if err != nil {
		return "", nil, err
	}
	c := &Collection{cfg: cfg}
	port := cfg.Port
	if port == 0 {
		port = 8010
	}
	return home, []Setting{
		{"audioDir", cfg.AudioDir},
		{"port", strconv.Itoa(port)},
		{"httpsPort", strconv.Itoa(c.HTTPSPort())},
		{"podcastFolder", c.PodcastFolder()},
		{"openBrowser", strconv.FormatBool(cfg.OpensBrowser())},
		{"shareAddress", cfg.ShareAddress},
		{"corsOrigin", cfg.CORSOrigin},
		{"description", cfg.Description},
		{"podcastRetentionDays", strconv.Itoa(cfg.PodcastRetentionDays)},
		{"podcastAutoDownload", strconv.Itoa(c.PodcastAutoDownload())},
	}, nil
}

/** ChangeSetting checks value and writes it to the home's audio.yaml. Nothing
 * is written when the key or value is refused.
 *
 * Parameters:
 *   key   (string) — a key Settings lists
 *   value (string) — the new value
 *
 * Returns:
 *   error — an *ArgError for an unknown key or a bad value; else a failure to
 *           read or write audio.yaml
 *
 * Example:
 *   err := audiobox.ChangeSetting("port", "8011")
 */
func ChangeSetting(key, value string) error {
	_, file, cfg, err := homeConfig()
	if err != nil {
		return err
	}
	bad := func(format string, a ...any) error { return &ArgError{Err: fmt.Errorf(format, a...)} }
	number := func() (int, error) {
		n, err := strconv.Atoi(value)
		if err != nil {
			return 0, bad("%s must be a whole number (got %q)", key, value)
		}
		return n, nil
	}
	switch key {
	case "audioDir":
		dir, err := existingDir(value)
		if err != nil {
			return &ArgError{Err: err}
		}
		cfg.AudioDir = dir
	case "port":
		n, err := number()
		if err != nil {
			return err
		}
		if n < 1 || n > 65535 {
			return bad("port must be from 1 to 65535 (got %d)", n)
		}
		cfg.Port = n
	case "httpsPort":
		n, err := number()
		if err != nil {
			return err
		}
		if n < 1 || n > 65535 {
			return bad("httpsPort must be from 1 to 65535 (got %d)", n)
		}
		cfg.HTTPSPort = n
	case "podcastFolder":
		if err := checkPodcastFolder(value); err != nil {
			return &ArgError{Err: err}
		}
		cfg.PodcastFolder = value
	case "openBrowser":
		if value != "true" && value != "false" {
			return bad("openBrowser must be true or false (got %q)", value)
		}
		open := value == "true"
		cfg.OpenBrowser = &open
	case "shareAddress":
		if ip := net.ParseIP(value); value != "" && (ip == nil || ip.To4() == nil) {
			return bad("shareAddress must be an IPv4 address (got %q)", value)
		}
		cfg.ShareAddress = value
	case "corsOrigin":
		cfg.CORSOrigin = value
	case "description":
		cfg.Description = value
	case "podcastRetentionDays":
		if cfg.PodcastRetentionDays, err = number(); err != nil {
			return err
		}
	case "podcastAutoDownload":
		if cfg.PodcastAutoDownload, err = number(); err != nil {
			return err
		}
	default:
		return bad("unknown setting %q (\"audiobox config\" lists them)", key)
	}
	return SaveConfig(file, cfg)
}
