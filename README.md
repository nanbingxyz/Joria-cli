# Joria CLI

[简体中文](README.zh-CN.md)

Joria CLI gives agents read-only access to a local [Joria](https://joria.app) notebook. List notes, read their full Markdown, search by keyword and date, or count notes and words. It runs on macOS 14 or later on Apple Silicon and Intel Macs.

## Install and configure

Run this command to install the latest GitHub release.

```sh
curl -fsSL https://raw.githubusercontent.com/nanbingxyz/Joria-cli/main/install.sh | sh
```

The installer selects the binary for your Mac, verifies its SHA-256 checksum, and installs it in `~/.local/bin`. Add that directory to your shell's `PATH` if needed, then run `joria --version`. To use a different directory, run the installer with `JORIA_INSTALL_DIR` set.

If you prefer a manual installation, extract the archive for your Mac and place `joria` in a directory on your `PATH`.

While Joria is running, the CLI can find the database it has open. You can also find the location of `joria.db` in Joria's storage settings.

```sh
joria config detect-db --json
joria config set db-path "/path/to/joria.db"
joria config show --json
```

Review the detected candidates, then use `config set` to validate and save the selected path. The CLI checks `--db` first, then `JORIA_DB`, then the saved path. On macOS it stores its configuration in `~/Library/Application Support/Joria CLI/config.json`. A configured database can be read while Joria is closed. If you move the database, set the new path. Use `joria config unset db-path` to clear the saved path.

## Use from agents

```sh
joria list --json --limit 20
joria list --json --limit 20 --cursor "<next_cursor>"
joria show "<id>" --json
joria show "<id>" --format markdown
joria search "project retrospective" --from 2026-12-01 --to 2026-12-18 --tz Asia/Shanghai --json
joria search --on 2026-12-18 --tz Asia/Shanghai --json
joria stats --group-by day --tz Asia/Shanghai --json
```

- `list` and `search` return `items` and `next_cursor`. Each item contains `id`, `created_at`, `updated_at`, `pinned`, and `preview`. The ID comes from Joria's stable Git Backup mapping. A preview contains the first 100 visible characters after Markdown formatting is removed. Pinned notes come first, followed by descending creation time and internal ID. Use the same database and filters when continuing with a cursor.
- `show --json` returns `content` and the note's metadata. `--format markdown` writes the original Markdown.
- Keyword search matches literal substrings in the original note body and ignores ASCII letter case. Date filters use the creation date. Both `--from` and `--to` include their respective local calendar days. The time zone defaults to the system time zone. JSON timestamps use UTC.
- `stats` returns `note_count`, `word_count`, and `time_zone`. Add `--group-by day` for `days`. Totals and daily counts use the same date filters. Word counts use the full plain text of each note. Each Han character counts as one, and other letters and numbers are counted by Unicode word segment.
- With `--json`, successful commands write JSON to stdout. A search with no matches returns an empty `items` array and a `null` cursor. Errors are written to stderr as JSON, for example `{"error":{"code":"note_not_found","message":"note not found"}}`. Exit status `0` means success, `2` means an invalid argument or cursor, and `1` means an operation failed. Common error codes include `db_not_configured`, `db_not_found`, `db_access_denied`, `schema_unsupported`, and `database_busy`.

The database must have the notes table and stable ID mapping used by current versions of Joria. For an older schema, open the database in a compatible Joria App to let it migrate.

## Build from source

Use Go 1.27 or later.

```sh
go test ./...
go build -o joria ./cmd/joria
./scripts/package-macos.sh v0.1.0
```

The packaging script writes the archives for both architectures and `SHA256SUMS` to `dist/`.
