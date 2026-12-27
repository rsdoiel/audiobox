package audiobox

import (
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/user"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// expandHome replaces a leading "~/" (or bare "~") with the current user's home directory.
func expandHome(path string) (string, error) {
	if path != "~" && !strings.HasPrefix(path, "~/") {
		return path, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolving home directory: %w", err)
	}
	if path == "~" {
		return home, nil
	}
	return filepath.Join(home, path[2:]), nil
}

// resolveYAMLPath appends ".yaml" to path if it does not already end with ".yaml".
func resolveYAMLPath(path string) string {
	if strings.HasSuffix(path, ".yaml") {
		return path
	}
	return path + ".yaml"
}

/** CollectionConfig holds the persistent configuration for an audio collection.
 * It is serialised as YAML and stored alongside the SQLite3 database.
 *
 * Parameters:
 *   Name        (string) — short identifier for the collection (also the basename of the DB file)
 *   Description (string) — human-readable description of the collection
 *   Database    (string) — path to the SQLite3 database, relative to the YAML file's directory
 *   AudioDir    (string) — audio directory of the audio file tree to scan
 *   Htdocs      (string) — document root for the web server's static files (optional)
 *   Port        (int)    — port the web server listens on; 0 means default (8010)
 *   HTTPSPort   (int)    — port a shared server answers HTTPS on; 0 means default (8443)
 *   CORSOrigin  (string) — Access-Control-Allow-Origin value: one origin, or "*"; "" (the default), "off" and "none" send no CORS header
 *
 * Example:
 *   cfg := audiobox.CollectionConfig{
 *     Name:        "mymusic",
 *     Description: "My personal music archive",
 *     Database:    "mymusic.db",
 *     AudioDir:    "/home/alice/Music",
 *     Htdocs:      "/home/alice/music-ui",
 *     Port:        8010,
 *   }
 */
type CollectionConfig struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
	Database    string `yaml:"database"`
	AudioDir    string `yaml:"audioDir"`
	Htdocs      string `yaml:"htdocs,omitempty"`
	Port        int    `yaml:"port,omitempty"`
	CORSOrigin  string `yaml:"corsOrigin,omitempty"`
	// HTTPSPort is the port a shared server answers HTTPS on; 0 means 8443.
	HTTPSPort       int      `yaml:"httpsPort,omitempty"`
	ShareAddress    string   `yaml:"shareAddress,omitempty"`
	ExcludedFolders []string `yaml:"excludedFolders,omitempty"`
	// PodcastFolder is where subscriptions and downloads are kept, relative
	// to AudioDir; "" means "Podcasts". See Collection.PodcastFolder().
	PodcastFolder string `yaml:"podcastFolder,omitempty"`
	// OpenBrowser false stops "server" opening a web browser. See OpensBrowser().
	OpenBrowser *bool `yaml:"openBrowser,omitempty"`
	// PodcastRetentionDays is how many days a listened podcast episode is
	// kept before a sweep may delete it. 0 (unset) means no wait; a negative
	// value turns the sweep off. See PodcastRetentionDays().
	PodcastRetentionDays int `yaml:"podcastRetentionDays,omitempty"`
	// PodcastAutoDownload is how many of a subscription's newest episodes a
	// sync downloads automatically. 0 (unset) means the default of 3; a
	// negative value disables auto-download. See PodcastAutoDownload().
	PodcastAutoDownload int `yaml:"podcastAutoDownload,omitempty"`
}

/** LoadConfig reads a CollectionConfig from a YAML file on disk.
 *
 * Parameters:
 *   yamlPath (string) — path to the YAML configuration file
 *
 * Returns:
 *   CollectionConfig — the parsed configuration
 *   error            — non-nil if the file cannot be read or parsed
 *
 * Example:
 *   cfg, err := audiobox.LoadConfig("mymusic.yaml")
 */
func LoadConfig(yamlPath string) (CollectionConfig, error) {
	data, err := os.ReadFile(yamlPath)
	if err != nil {
		return CollectionConfig{}, fmt.Errorf("reading config %s: %w", yamlPath, err)
	}
	var cfg CollectionConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return CollectionConfig{}, &ConfigError{Path: yamlPath, Err: err}
	}
	return cfg, nil
}

/** ConfigError reports a configuration file that is present but cannot be
 * parsed. Its message reads "parsing config PATH: CAUSE"; Unwrap returns the
 * cause, and a caller finds the kind of failure with errors.As.
 *
 * Fields:
 *   Path (string) — the configuration file.
 *   Err  (error)  — the parser's error.
 *
 * Example:
 *   var ce *audiobox.ConfigError
 *   if errors.As(err, &ce) { fmt.Println(ce.Path) }
 */
type ConfigError struct {
	Path string
	Err  error
}

// Error returns "parsing config PATH: CAUSE".
func (e *ConfigError) Error() string { return fmt.Sprintf("parsing config %s: %v", e.Path, e.Err) }

// Unwrap returns the parser's error.
func (e *ConfigError) Unwrap() error { return e.Err }

/** SaveConfig writes a CollectionConfig to a YAML file on disk, creating or overwriting it.
 *
 * Parameters:
 *   yamlPath (string)          — destination path for the YAML file
 *   cfg      (CollectionConfig) — configuration to serialise
 *
 * Returns:
 *   error — non-nil if the file cannot be written
 *
 * Example:
 *   err := audiobox.SaveConfig("mymusic.yaml", cfg)
 */
func SaveConfig(yamlPath string, cfg CollectionConfig) error {
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("serialising config: %w", err)
	}
	if err := os.WriteFile(yamlPath, data, 0644); err != nil {
		return fmt.Errorf("writing config %s: %w", yamlPath, err)
	}
	return nil
}

/** SetShareAddress saves addr to the collection's YAML config and updates the in-memory
 * configuration. Pass an empty string to clear the saved share address.
 *
 * Parameters:
 *   addr (string) — IPv4 address to share on, or "" to clear
 *
 * Returns:
 *   error — non-nil if the config file cannot be written
 *
 * Example:
 *   if err := col.SetShareAddress("192.168.1.5"); err != nil { log.Fatal(err) }
 */
func (c *Collection) SetShareAddress(addr string) error {
	c.cfg.ShareAddress = addr
	return SaveConfig(c.cfgPath, c.cfg)
}

/** SetExcludedFolders saves the list of disabled folder paths to the collection config.
 * Pass nil or an empty slice to clear all exclusions.
 *
 * Parameters:
 *   paths ([]string) — folder paths (relative to AudioDir) that should be excluded
 *
 * Returns:
 *   error — non-nil if the config file cannot be written
 *
 * Example:
 *   if err := col.SetExcludedFolders([]string{"Music/Seasonal"}); err != nil { log.Fatal(err) }
 */
func (c *Collection) SetExcludedFolders(paths []string) error {
	if len(paths) == 0 {
		c.cfg.ExcludedFolders = nil
	} else {
		c.cfg.ExcludedFolders = paths
	}
	return SaveConfig(c.cfgPath, c.cfg)
}

/** NewCollection creates a new audio collection: it writes a YAML config file and initialises
 * the SQLite3 database in the current working directory.
 *
 * The YAML file is named <name>.yaml and the database <name>.db, both placed in the
 * current working directory.  The database path stored in the YAML is relative to the
 * YAML file's location so the pair can be moved together.
 *
 * Parameters:
 *   name        (string) — short collection identifier; used as the basename for both files
 *   audioDir     (string) — audio directory of the audio file tree
 *   description (string) — human-readable description of the collection
 *
 * Returns:
 *   *Collection — open, ready-to-use collection
 *   error       — non-nil on any failure; partial files are cleaned up before returning
 *
 * Example:
 *   col, err := audiobox.NewCollection("mymusic", "/home/alice/Music", "Alice's archive")
 *   if err != nil { log.Fatal(err) }
 *   defer col.Close()
 */
func NewCollection(name, audioDir, description string) (*Collection, error) {
	expanded, err := expandHome(audioDir)
	if err != nil {
		return nil, err
	}
	absRoot, err := filepath.Abs(expanded)
	if err != nil {
		return nil, fmt.Errorf("resolving audioDir %q: %w", audioDir, err)
	}

	dbFile := name + ".db"
	yamlFile := name + ".yaml"

	cfg := CollectionConfig{
		Name:        name,
		Description: description,
		Database:    dbFile,
		AudioDir:    absRoot,
	}

	db, err := openDB(dbFile)
	if err != nil {
		return nil, err
	}
	if err := initSchema(db); err != nil {
		db.Close()
		return nil, err
	}
	if err := migrateContentURLs(db, cfg.AudioDir); err != nil {
		db.Close()
		return nil, err
	}

	if err := SaveConfig(yamlFile, cfg); err != nil {
		db.Close()
		return nil, err
	}

	return &Collection{db: db, cfg: cfg, cfgPath: yamlFile, isOpen: true}, nil
}

/** LoadCollection opens an existing audio collection from its YAML configuration file.
 * The database path in the YAML is resolved relative to the YAML file's directory.
 *
 * Parameters:
 *   yamlPath (string) — path to the collection's YAML configuration file
 *
 * Returns:
 *   *Collection — open, ready-to-use collection
 *   error       — non-nil if the config cannot be read or the database cannot be opened
 *
 * Example:
 *   col, err := audiobox.LoadCollection("mymusic.yaml")
 *   if err != nil { log.Fatal(err) }
 *   defer col.Close()
 */
func LoadCollection(yamlPath string) (*Collection, error) {
	absYAML, err := filepath.Abs(resolveYAMLPath(yamlPath))
	if err != nil {
		return nil, fmt.Errorf("resolving yaml path %q: %w", yamlPath, err)
	}

	cfg, err := LoadConfig(absYAML)
	if err != nil {
		return nil, err
	}

	// Resolve audioDir: expand tilde, then treat relative paths as relative to the YAML file.
	cfg.AudioDir, err = expandHome(cfg.AudioDir)
	if err != nil {
		return nil, err
	}
	if !filepath.IsAbs(cfg.AudioDir) {
		cfg.AudioDir = filepath.Join(filepath.Dir(absYAML), cfg.AudioDir)
	}

	// Resolve htdocs the same way.
	if cfg.Htdocs != "" {
		cfg.Htdocs, err = expandHome(cfg.Htdocs)
		if err != nil {
			return nil, err
		}
		if !filepath.IsAbs(cfg.Htdocs) {
			cfg.Htdocs = filepath.Join(filepath.Dir(absYAML), cfg.Htdocs)
		}
	}

	dbPath := cfg.Database
	if !filepath.IsAbs(dbPath) {
		dbPath = filepath.Join(filepath.Dir(absYAML), dbPath)
	}

	db, err := openDB(dbPath)
	if err != nil {
		return nil, err
	}
	if err := initSchema(db); err != nil {
		db.Close()
		return nil, err
	}
	if err := migrateContentURLs(db, cfg.AudioDir); err != nil {
		db.Close()
		return nil, err
	}

	return &Collection{db: db, cfg: cfg, cfgPath: absYAML, isOpen: true}, nil
}

/** ConfigPath returns the absolute path to the YAML configuration file for this Collection.
 *
 * Returns:
 *   string — absolute path to the collection's YAML file
 *
 * Example:
 *   fmt.Println(col.ConfigPath()) // "/home/alice/Audio/audio.yaml"
 */
func (c *Collection) ConfigPath() string {
	return c.cfgPath
}

/** InitAudiobox initialises (or upgrades) the audiobox in AudioboxHome(). It
 * is idempotent: running it again fixes missing folders, files, or schema.
 *
 * Steps:
 *   1. Creates the home folder if it does not exist.
 *   2. Writes audio.yaml if it does not exist, with AudioDir set to audioDir,
 *      or to the home itself.
 *   3. In the audio folder, creates Music, Podcasts, Theater, Books, the
 *      podcast folder and a starter subscriptions.md. A configured audio
 *      folder that is missing (an unmounted drive) is left alone.
 *   4. Opens (or creates) the database and applies the schema.
 *
 * Parameters:
 *   audioDir (...string) — at most one: the folder to use for the audio. It
 *                          must exist. Without it the configured one is kept.
 *
 * Returns:
 *   *Collection — open, ready-to-use collection
 *   error       — ErrNoAudioFolder (wrapped) for an audioDir that is not a
 *                 folder; else a filesystem or database failure
 *
 * Example:
 *   col, err := audiobox.InitAudiobox("/media/alice/drive/Audio")
 *   if err != nil { log.Fatal(err) }
 *   defer col.Close()
 */
func InitAudiobox(audioDir ...string) (*Collection, error) {
	home, err := AudioboxHome()
	if err != nil {
		return nil, err
	}
	given := ""
	if len(audioDir) > 0 && audioDir[0] != "" {
		// Checked first, so a mistyped folder creates nothing.
		if given, err = existingDir(audioDir[0]); err != nil {
			return nil, err
		}
	}
	if err := os.MkdirAll(home, 0755); err != nil {
		return nil, fmt.Errorf("creating directory %s: %w", home, err)
	}

	yamlFile := filepath.Join(home, "audio.yaml")
	cfg, err := LoadConfig(yamlFile)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		userName := os.Getenv("USER")
		if userName == "" {
			if u, uerr := user.Current(); uerr == nil {
				userName = u.Username
			}
		}
		cfg = CollectionConfig{
			Name:        "audio",
			Description: "Audio collections for " + userName,
			Database:    "audio.db",
			AudioDir:    home,
		}
		if given != "" {
			cfg.AudioDir = given
		}
		if err := SaveConfig(yamlFile, cfg); err != nil {
			return nil, err
		}
	case err != nil:
		return nil, err
	case given != "":
		cfg.AudioDir = given
		if err := SaveConfig(yamlFile, cfg); err != nil {
			return nil, err
		}
	}
	if cfg.PodcastFolder != "" {
		if err := checkPodcastFolder(cfg.PodcastFolder); err != nil {
			return nil, &ConfigError{Path: yamlFile, Err: err}
		}
	}
	if cfg.AudioDir, err = resolveFrom(home, cfg.AudioDir); err != nil {
		return nil, err
	}

	if _, err := existingDir(cfg.AudioDir); err == nil {
		podcasts := (&Collection{cfg: cfg}).PodcastFolder()
		for _, sub := range []string{"Music", "Podcasts", "Theater", "Books", podcasts} {
			dir := filepath.Join(cfg.AudioDir, filepath.FromSlash(sub))
			if err := os.MkdirAll(dir, 0755); err != nil {
				return nil, fmt.Errorf("creating directory %s: %w", dir, err)
			}
		}
		if err := seedPodcastSubscriptions(filepath.Join(cfg.AudioDir, filepath.FromSlash(podcasts))); err != nil {
			return nil, err
		}
	}

	dbFile, err := resolveFrom(home, cfg.Database)
	if err != nil {
		return nil, err
	}
	db, err := openDB(dbFile)
	if err != nil {
		return nil, err
	}
	if err := initSchema(db); err != nil {
		db.Close()
		return nil, err
	}
	if err := migrateContentURLs(db, cfg.AudioDir); err != nil {
		db.Close()
		return nil, err
	}
	return &Collection{db: db, cfg: cfg, cfgPath: yamlFile, isOpen: true}, nil
}

/** LoadAudiobox opens the audiobox in AudioboxHome(). Unlike InitAudiobox it
 * creates no files or folders, and it refuses when the audio folder is
 * missing.
 *
 * Returns:
 *   *Collection — open, ready-to-use collection
 *   error       — fs.ErrNotExist (wrapped) when the home has no audio.yaml;
 *                 ErrNoAudioFolder (wrapped); a *ConfigError; or a database
 *                 failure
 *
 * Example:
 *   col, err := audiobox.LoadAudiobox()
 *   if err != nil { log.Fatal(err) }
 *   defer col.Close()
 */
func LoadAudiobox() (*Collection, error) {
	home, yamlFile, cfg, err := homeConfig()
	if err != nil {
		return nil, err
	}
	if cfg.PodcastFolder != "" {
		if err := checkPodcastFolder(cfg.PodcastFolder); err != nil {
			return nil, &ConfigError{Path: yamlFile, Err: err}
		}
	}
	dir, err := resolveFrom(home, cfg.AudioDir)
	if err != nil {
		return nil, err
	}
	if _, err := existingDir(dir); err != nil {
		return nil, err
	}
	return LoadCollection(yamlFile)
}

// openDB opens (or creates) a SQLite3 database and sets the required pragmas.
func openDB(dbPath string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("opening database %s: %w", dbPath, err)
	}
	for _, pragma := range []string{
		"PRAGMA foreign_keys = ON",
		"PRAGMA journal_mode = WAL",
	} {
		if _, err := db.Exec(pragma); err != nil {
			db.Close()
			return nil, fmt.Errorf("setting %s: %w", pragma, err)
		}
	}
	return db, nil
}

// migrateContentURLs converts any absolute content_url values in the database to paths
// relative to audioDir. It is idempotent — already-relative paths are skipped.
func migrateContentURLs(db *sql.DB, audioDir string) error {
	rows, err := db.Query("SELECT id, content_url FROM audio_files WHERE content_url IS NOT NULL AND content_url != ''")
	if err != nil {
		return fmt.Errorf("migrate content_url: query: %w", err)
	}
	type rec struct{ id, url string }
	var toUpdate []rec
	for rows.Next() {
		var r rec
		if err := rows.Scan(&r.id, &r.url); err != nil {
			rows.Close()
			return fmt.Errorf("migrate content_url: scan: %w", err)
		}
		if filepath.IsAbs(r.url) {
			toUpdate = append(toUpdate, r)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("migrate content_url: iter: %w", err)
	}
	for _, r := range toUpdate {
		rel, err := filepath.Rel(audioDir, r.url)
		if err != nil {
			return fmt.Errorf("migrate content_url: rel path for %s: %w", r.url, err)
		}
		if _, err := db.Exec("UPDATE audio_files SET content_url = ? WHERE id = ?", rel, r.id); err != nil {
			return fmt.Errorf("migrate content_url: update %s: %w", r.id, err)
		}
	}
	return nil
}

// initSchema creates the audio_files table and FTS5 search_index if they do not already exist.
// It is safe to call on an existing database (all statements use IF NOT EXISTS).
// It also applies incremental column migrations for older databases.
func initSchema(db *sql.DB) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS audio_files (
			id                  TEXT PRIMARY KEY,
			schema_type         TEXT NOT NULL DEFAULT 'MusicRecording',
			name                TEXT,
			description         TEXT,
			content_url         TEXT UNIQUE,
			encoding_format     TEXT,
			duration            TEXT,
			date_published      TEXT,
			in_language         TEXT,
			genre               TEXT,
			identifiers         JSON,
			by_artist           JSON,
			in_album            TEXT,
			disc_number         INTEGER NOT NULL DEFAULT 0,
			track_number        INTEGER NOT NULL DEFAULT 0,
			isrc_code           TEXT,
			recording_of        TEXT,
			checksum            TEXT,
			checksum_algorithm  TEXT,
			created             TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			updated             TIMESTAMP DEFAULT CURRENT_TIMESTAMP
		)`,
		// FTS5 virtual table with unicode61 tokenizer and auto-fuzziness support.
		// remove_diacritics normalises accented characters so "Meklit" matches "Méklít".
		`CREATE VIRTUAL TABLE IF NOT EXISTS search_index USING fts5(
			audio_id     UNINDEXED,
			name,
			in_album,
			genre,
			recording_of,
			artist_names,
			tokenize='unicode61 remove_diacritics 1'
		)`,
		`CREATE TABLE IF NOT EXISTS playlists (
			id      TEXT PRIMARY KEY,
			name    TEXT NOT NULL,
			created TIMESTAMP DEFAULT CURRENT_TIMESTAMP
		)`,
		`CREATE TABLE IF NOT EXISTS playlist_tracks (
			playlist_id TEXT NOT NULL REFERENCES playlists(id) ON DELETE CASCADE,
			position    INTEGER NOT NULL,
			audio_id    TEXT NOT NULL REFERENCES audio_files(id) ON DELETE CASCADE,
			PRIMARY KEY (playlist_id, position)
		)`,
		`CREATE TABLE IF NOT EXISTS podcast_feeds (
			feed_url       TEXT PRIMARY KEY,
			show_label     TEXT NOT NULL,
			etag           TEXT,
			last_modified  TEXT,
			last_synced_at TIMESTAMP,
			last_error     TEXT
		)`,
		// feed_url is nullable: a manually-ingested episode (not sourced
		// from a subscribed feed) has no parent podcast_feeds row, and SQL
		// NULL is exempt from foreign-key checking so that's allowed
		// without a placeholder row.
		`CREATE TABLE IF NOT EXISTS podcast_episodes (
			id            TEXT PRIMARY KEY,
			feed_url      TEXT REFERENCES podcast_feeds(feed_url) ON DELETE CASCADE,
			show_label    TEXT NOT NULL,
			guid          TEXT,
			title         TEXT,
			published     TEXT,
			enclosure_url TEXT,
			content_url   TEXT,
			duration      TEXT,
			status        TEXT NOT NULL DEFAULT 'new',
			listened_at   TIMESTAMP,
			keep          INTEGER NOT NULL DEFAULT 0,
			created       TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
			updated       TIMESTAMP DEFAULT CURRENT_TIMESTAMP
		)`,
		// Partial unique index: only enforced for feed-sourced episodes
		// (feed_url and guid both non-null/non-empty), so a repeat sync
		// never duplicates an episode but manually-ingested rows (which
		// carry no feed_url) never collide with each other.
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_podcast_episodes_feed_guid
			ON podcast_episodes(feed_url, guid)
			WHERE feed_url IS NOT NULL AND guid IS NOT NULL AND guid != ''`,
		// Episodes removed from a feed's list (swept, deleted or moved into
		// the library), so a later sync does not list them again. It has no
		// foreign key: it must outlast the feed's podcast_feeds row.
		`CREATE TABLE IF NOT EXISTS podcast_gone (
			feed_url TEXT NOT NULL,
			guid     TEXT NOT NULL,
			PRIMARY KEY (feed_url, guid)
		)`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			return fmt.Errorf("initialising schema: %w", err)
		}
	}
	// Incremental migrations: add columns introduced after the initial schema.
	// ALTER TABLE ADD COLUMN fails with "duplicate column name" when already present;
	// that error is intentionally ignored so opening an existing database is always safe.
	for _, migration := range []string{
		`ALTER TABLE audio_files ADD COLUMN track_number INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE audio_files ADD COLUMN disc_number  INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE podcast_episodes ADD COLUMN length INTEGER`,
	} {
		if _, err := db.Exec(migration); err != nil {
			if !strings.Contains(err.Error(), "duplicate column name") {
				return fmt.Errorf("applying migration %q: %w", migration, err)
			}
		}
	}
	return nil
}
