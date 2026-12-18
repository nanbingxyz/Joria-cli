package notes

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"joria-cli/internal/notetext"

	"modernc.org/sqlite"
)

const dbTimeLayout = "2006-01-02T15:04:05.000"

var ErrNoteNotFound = errors.New("note not found")

type databaseError struct {
	code string
	err  error
}

func (e *databaseError) Error() string { return e.err.Error() }
func (e *databaseError) Unwrap() error { return e.err }

func ErrorCode(err error) string {
	var failure *databaseError
	switch {
	case errors.As(err, &failure):
		return failure.code
	case errors.Is(err, ErrNoteNotFound):
		return "note_not_found"
	case errors.Is(err, ErrInvalidCursor):
		return "invalid_cursor"
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return "interrupted"
	}
	var sqliteError *sqlite.Error
	if errors.As(err, &sqliteError) {
		switch sqliteError.Code() & 0xff {
		case 5, 6: // SQLITE_BUSY, SQLITE_LOCKED
			return "database_busy"
		case 3, 8, 14, 23: // SQLITE_PERM, SQLITE_READONLY, SQLITE_CANTOPEN, SQLITE_AUTH
			return "db_access_denied"
		case 11, 26: // SQLITE_CORRUPT, SQLITE_NOTADB
			return "schema_unsupported"
		case 9: // SQLITE_INTERRUPT
			return "interrupted"
		}
	}
	return "database_error"
}

type Store struct {
	db       *sql.DB
	path     string
	identity string
}

const noteColumns = "n.id, b.uuid, n.content, n.created_at, n.updated_at, n.is_pinned"
const fromNotes = " FROM notes n LEFT JOIN backup_entity_ids b ON b.kind = 'notes' AND b.local_id = n.id"

func Open(ctx context.Context, path string) (*Store, error) {
	info, err := os.Stat(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return nil, &databaseError{"db_not_found", err}
	case err != nil:
		return nil, &databaseError{"db_access_denied", err}
	case !info.Mode().IsRegular():
		return nil, &databaseError{"schema_unsupported", fmt.Errorf("%s is not a database file", path)}
	}

	slashPath := filepath.ToSlash(path)
	if !strings.HasPrefix(slashPath, "/") {
		slashPath = "/" + slashPath
	}
	address := url.URL{Scheme: "file", Path: slashPath, RawQuery: "mode=ro&_pragma=busy_timeout(3000)"}
	db, err := sql.Open("sqlite", address.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)

	var identity string
	err = db.QueryRowContext(ctx, "SELECT identity FROM backup_state WHERE singleton = 1").Scan(&identity)
	if err == nil && identity == "" {
		err = errors.New("empty database identity")
	}
	if err == nil {
		var shape *sql.Stmt
		shape, err = db.PrepareContext(ctx, "SELECT "+noteColumns+fromNotes+" LIMIT 0")
		if err == nil {
			err = shape.Close()
		}
	}
	if err != nil {
		_ = db.Close()
		if ErrorCode(err) == "database_error" {
			return nil, &databaseError{"schema_unsupported", fmt.Errorf("expected a Joria database with stable note IDs: %w", err)}
		}
		return nil, err
	}

	return &Store{db: db, path: path, identity: identity}, nil
}

func (s *Store) Close() error { return s.db.Close() }

type Summary struct {
	ID        string    `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Pinned    bool      `json:"pinned"`
	Preview   string    `json:"preview"`
}

type Note struct {
	ID        string    `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Pinned    bool      `json:"pinned"`
	Content   string    `json:"content"`
}

type noteRow struct {
	localID int64
	created string
	pinned  int64
	note    Note
}

type scanner interface {
	Scan(...any) error
}

func readNote(row scanner) (noteRow, error) {
	var n noteRow
	var uuid sql.NullString
	var updated string
	err := row.Scan(&n.localID, &uuid, &n.note.Content, &n.created, &updated, &n.pinned)
	if err != nil {
		return noteRow{}, err
	}
	if !uuid.Valid || !ValidNoteID(uuid.String) {
		return noteRow{}, &databaseError{"schema_unsupported", fmt.Errorf("missing or invalid stable ID for note %d", n.localID)}
	}
	n.note.ID = uuid.String
	n.note.Pinned = n.pinned != 0
	n.note.CreatedAt, err = parseDBTime(n.created)
	if err != nil {
		return noteRow{}, err
	}
	n.note.UpdatedAt, err = parseDBTime(updated)
	return n, err
}

func ValidNoteID(id string) bool {
	return len(id) == 32 && strings.IndexFunc(id, func(ch rune) bool {
		return !('0' <= ch && ch <= '9' || 'a' <= ch && ch <= 'f')
	}) == -1
}

func parseDBTime(value string) (time.Time, error) {
	timestamp, err := time.Parse(dbTimeLayout, value)
	if err != nil {
		return time.Time{}, &databaseError{"invalid_db_timestamp", fmt.Errorf("invalid Joria UTC timestamp %q", value)}
	}
	return timestamp, nil
}

func (s *Store) Show(ctx context.Context, id string) (Note, error) {
	row := s.db.QueryRowContext(ctx, "SELECT "+noteColumns+fromNotes+" WHERE b.uuid = ?", id)
	value, err := readNote(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Note{}, ErrNoteNotFound
	}
	return value.note, err
}

type Page struct {
	Items      []Summary `json:"items"`
	NextCursor *string   `json:"next_cursor"`
}

func (s *Store) List(ctx context.Context, term string, dates DateRange, limit int, after string) (Page, error) {
	scope := s.pageScope(term, dates)
	conditions, args := dates.filters()
	if term != "" {
		conditions = append(conditions, "instr(lower(n.content), lower(?)) > 0")
		args = append(args, term)
	}
	if after != "" {
		cursor, err := readCursor(after, scope)
		if err != nil {
			return Page{}, err
		}
		conditions = append(conditions, "(n.is_pinned, n.created_at, n.id) < (?, ?, ?)")
		args = append(args, cursor.Pinned, cursor.Created, cursor.ID)
	}

	query := "SELECT " + noteColumns + fromNotes + where(conditions) +
		" ORDER BY n.is_pinned DESC, n.created_at DESC, n.id DESC LIMIT ?"
	rows, err := s.db.QueryContext(ctx, query, append(args, limit+1)...)
	if err != nil {
		return Page{}, err
	}
	defer rows.Close()

	page := Page{Items: make([]Summary, 0, limit)}
	var last noteRow
	for rows.Next() {
		if len(page.Items) == limit {
			next := writeCursor(cursor{scope, last.pinned, last.created, last.localID})
			page.NextCursor = &next
			break
		}
		last, err = readNote(rows)
		if err != nil {
			return Page{}, err
		}
		note := last.note
		page.Items = append(page.Items, Summary{
			ID: note.ID, CreatedAt: note.CreatedAt, UpdatedAt: note.UpdatedAt,
			Pinned: note.Pinned, Preview: notetext.Preview(note.Content, 100),
		})
	}
	return page, rows.Err()
}

func where(conditions []string) string {
	if len(conditions) == 0 {
		return ""
	}
	return " WHERE " + strings.Join(conditions, " AND ")
}
