package cli

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"joria-cli/internal/notes"
)

const (
	firstID  = "00000000000000000000000000000001"
	secondID = "00000000000000000000000000000002"
	thirdID  = "00000000000000000000000000000003"
	oldID    = "00000000000000000000000000000004"
)

func fixture(t *testing.T, path string) *sql.DB {
	t.Helper()
	url := url.URL{Scheme: "file", Path: filepath.ToSlash(path)}
	db, err := sql.Open("sqlite", url.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.Exec(`
		PRAGMA journal_mode = WAL;
		CREATE TABLE notes (
			id INTEGER PRIMARY KEY, content TEXT NOT NULL, created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL, is_pinned INTEGER NOT NULL DEFAULT 0
		);
		CREATE TABLE backup_state (singleton INTEGER PRIMARY KEY, identity TEXT NOT NULL, revision INTEGER NOT NULL);
		CREATE TABLE backup_entity_ids (
			kind TEXT NOT NULL, local_id INTEGER NOT NULL, uuid TEXT NOT NULL UNIQUE,
			PRIMARY KEY (kind, local_id)
		);
		INSERT INTO backup_state VALUES (1, 'test-database-id', 4);
		INSERT INTO notes VALUES
			(1, '# pinned', '2026-12-17T16:00:00.000', '2026-12-17T16:00:00.000', 1),
			(2, '# 会议复盘 100%_有效', '2026-12-18T15:59:59.999', '2026-12-18T15:59:59.999', 0),
			(3, '100xx only', '2026-12-18T15:59:59.999', '2026-12-18T15:59:59.999', 0),
			(4, 'older note', '2026-12-17T15:59:59.999', '2026-12-17T15:59:59.999', 0);
		INSERT INTO backup_entity_ids VALUES
			('notes', 1, ?), ('notes', 2, ?), ('notes', 3, ?), ('notes', 4, ?);
	`, firstID, secondID, thirdID, oldID)
	if err != nil {
		t.Fatal(err)
	}
	return db
}

type commandResult struct {
	status         int
	stdout, stderr string
}

func invoke(t *testing.T, configFile string, paths []string, args ...string) commandResult {
	t.Helper()
	app := application{
		configFile: func() (string, error) { return configFile, nil },
		discover:   func(context.Context) ([]string, error) { return paths, nil },
	}
	var out, err bytes.Buffer
	code := app.run(context.Background(), args, &out, &err, "test")
	return commandResult{code, out.String(), err.String()}
}

func success[T any](t *testing.T, result commandResult) T {
	t.Helper()
	if result.status != 0 || result.stderr != "" {
		t.Fatalf("status = %d, stderr = %q", result.status, result.stderr)
	}
	var value T
	if err := json.Unmarshal([]byte(result.stdout), &value); err != nil {
		t.Fatalf("invalid JSON %q: %v", result.stdout, err)
	}
	return value
}

func expectError(t *testing.T, result commandResult, code string) {
	t.Helper()
	if result.status == 0 || result.stdout != "" {
		t.Fatalf("expected failure, got status %d and stdout %q", result.status, result.stdout)
	}
	var value struct {
		Error commandError `json:"error"`
	}
	if err := json.Unmarshal([]byte(result.stderr), &value); err != nil || value.Error.Code != code {
		t.Fatalf("expected code %q, got %q (%v)", code, result.stderr, err)
	}
}

func ids(page notes.Page) []string {
	values := make([]string, 0, len(page.Items))
	for _, item := range page.Items {
		values = append(values, item.ID)
	}
	return values
}

func TestReadCommandsOnLiveWALDatabase(t *testing.T) {
	t.Setenv("JORIA_DB", "")
	root := t.TempDir()
	path := filepath.Join(root, "项目 #? notes.db")
	db := fixture(t, path)
	if _, err := os.Stat(path + "-wal"); err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(root, "config.json")

	run := func(args ...string) commandResult {
		return invoke(t, config, nil, append([]string{"--db", path}, args...)...)
	}
	first := success[notes.Page](t, run("list", "--json", "--limit", "2"))
	if !reflect.DeepEqual(ids(first), []string{firstID, thirdID}) || first.NextCursor == nil {
		t.Fatalf("unexpected first page: %#v", first)
	}
	next := success[notes.Page](t, run("list", "--json", "--cursor", *first.NextCursor))
	if !reflect.DeepEqual(ids(next), []string{secondID, oldID}) || next.NextCursor != nil {
		t.Fatalf("unexpected second page: %#v", next)
	}
	expectError(t, run("search", "other", "--json", "--cursor", *first.NextCursor), "invalid_cursor")

	note := success[notes.Note](t, run("show", secondID, "--json"))
	raw := run("show", secondID, "--format", "markdown")
	if note.Content != "# 会议复盘 100%_有效" || raw.status != 0 || raw.stdout != note.Content {
		t.Fatalf("note content changed: %q and %q", note.Content, raw.stdout)
	}
	expectError(t, run("show", strings.Repeat("f", 32), "--json"), "note_not_found")

	filter := []string{"--json", "--from", "2026-12-18", "--to", "2026-12-18", "--tz", "Asia/Shanghai"}
	for _, keyword := range []string{"复盘", "%_", "有"} {
		result := success[notes.Page](t, run(append([]string{"search", keyword}, filter...)...))
		if !reflect.DeepEqual(ids(result), []string{secondID}) || result.Items[0].Preview != "会议复盘 100%_有效" {
			t.Fatalf("search %q = %#v", keyword, result)
		}
	}
	empty := success[notes.Page](t, run("search", "not present", "--json"))
	if empty.Items == nil || len(empty.Items) != 0 || empty.NextCursor != nil {
		t.Fatalf("expected an empty JSON array and no cursor: %#v", empty)
	}
	result := success[notes.Page](t, run(append([]string{"search"}, filter...)...))
	stats := success[notes.Statistics](t, run(append([]string{"stats", "--group-by", "day"}, filter...)...))
	if stats.Days == nil || len(*stats.Days) != 1 || (*stats.Days)[0].Date != "2026-12-18" ||
		stats.NoteCount != len(result.Items) || stats.NoteCount != 3 || stats.WordCount != 10 {
		t.Fatalf("date results and counts differ: %#v / %#v", result, stats)
	}

	var revision, noteCount int
	if err := db.QueryRow("SELECT revision, (SELECT COUNT(*) FROM notes) FROM backup_state").Scan(&revision, &noteCount); err != nil || revision != 4 || noteCount != 4 {
		t.Fatalf("source changed: revision=%d notes=%d err=%v", revision, noteCount, err)
	}
}

func TestConfigurationAndPathOverrides(t *testing.T) {
	t.Setenv("JORIA_DB", "")
	root := t.TempDir()
	config := filepath.Join(root, "Configuration", "config.json")
	path := filepath.Join(root, "笔记 joria.db")
	secondPath := filepath.Join(root, "a second.db")
	fixture(t, path)
	fixture(t, secondPath)
	missing := filepath.Join(root, "missing.db")
	invalid := filepath.Join(root, "not joria.db")
	if err := os.WriteFile(invalid, []byte("not SQLite"), 0600); err != nil {
		t.Fatal(err)
	}

	run := func(args ...string) commandResult { return invoke(t, config, []string{path, path, missing}, args...) }
	expectError(t, run("list", "--json"), "db_not_configured")
	expectError(t, run("config", "set", "db-path", missing, "--json"), "db_not_found")
	expectError(t, run("config", "set", "db-path", invalid, "--json"), "schema_unsupported")
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatalf("a new database was created: %v", err)
	}

	discovered := success[struct {
		Candidates []struct {
			Path, Status string
		}
	}](t, run("config", "detect-db", "--json"))
	statusByFile := make(map[string]string)
	for _, candidate := range discovered.Candidates {
		statusByFile[filepath.Base(candidate.Path)] = candidate.Status
	}
	if len(discovered.Candidates) != 2 ||
		statusByFile["missing.db"] != "db_not_found" || statusByFile["笔记 joria.db"] != "ok" {
		t.Fatalf("discovery = %#v", discovered)
	}
	expectError(t, run("list", "--json"), "db_not_configured")

	success[map[string]string](t, run("config", "set", "db-path", path, "--json"))
	configured := success[map[string]string](t, run("config", "show", "--json"))
	if configured["source"] != "config" || configured["status"] != "ok" ||
		!strings.HasSuffix(configured["active_path"], "笔记 joria.db") ||
		configured["saved_path"] != configured["active_path"] {
		t.Fatalf("config = %v", configured)
	}
	success[notes.Page](t, invoke(t, config, nil, "list", "--json"))

	t.Setenv("JORIA_DB", secondPath)
	effective := success[map[string]string](t, run("config", "show", "--json"))
	if effective["source"] != "environment" || !strings.HasSuffix(effective["active_path"], "a second.db") {
		t.Fatalf("config = %v", effective)
	}
	effective = success[map[string]string](t, run("config", "show", "--db", path, "--json"))
	if effective["source"] != "flag" || effective["active_path"] != configured["active_path"] {
		t.Fatalf("config = %v", effective)
	}
	t.Setenv("JORIA_DB", missing)
	expectError(t, run("list", "--json"), "db_not_found")

	t.Setenv("JORIA_DB", "")
	success[map[string]string](t, run("config", "unset", "db-path", "--json"))
	expectError(t, run("list", "--json"), "db_not_configured")
}

func TestUnknownCommandHasMachineReadableError(t *testing.T) {
	result := invoke(t, "unused", nil, "unknown-command", "--json")
	expectError(t, result, "invalid_argument")
}
