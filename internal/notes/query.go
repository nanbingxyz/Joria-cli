package notes

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

type DateRange struct {
	Start    string
	End      string
	Location *time.Location
}

const dayLayout = "2006-01-02"

func ParseDates(on, from, to, zone string) (DateRange, error) {
	location := time.Local
	if zone != "" {
		var err error
		location, err = time.LoadLocation(zone)
		if err != nil {
			return DateRange{}, fmt.Errorf("invalid time zone %q", zone)
		}
	}
	if on != "" {
		if from != "" || to != "" {
			return DateRange{}, errors.New("--on and --from/--to are mutually exclusive")
		}
		from, to = on, on
	}
	if from != "" && to != "" && from > to {
		return DateRange{}, errors.New("--from must be on or before --to")
	}

	dates := DateRange{Location: location}
	if from != "" {
		start, err := parseDay(from)
		if err != nil {
			return DateRange{}, err
		}
		dates.Start = dayBoundary(start, location).Format(dbTimeLayout)
	}
	if to != "" {
		end, err := parseDay(to)
		if err != nil {
			return DateRange{}, err
		}
		dates.End = dayBoundary(end.AddDate(0, 0, 1), location).Format(dbTimeLayout)
	}
	return dates, nil
}

func parseDay(value string) (time.Time, error) {
	timestamp, err := time.Parse(dayLayout, value)
	if err != nil || timestamp.Format(dayLayout) != value || timestamp.Year() == 0 || timestamp.Year() == 9999 {
		return time.Time{}, fmt.Errorf("invalid date %q, expected YYYY-MM-DD", value)
	}
	return timestamp, nil
}

// Find the first instant on the civil day, including in zones that advance
// their clocks at midnight. Each zone interval has a constant UTC offset.
func dayBoundary(civil time.Time, location *time.Location) time.Time {
	for probe := civil.Add(-48 * time.Hour).In(location); ; {
		_, offset := probe.Zone()
		_, next := probe.ZoneBounds()
		candidate := civil.Add(-time.Duration(offset) * time.Second)
		if candidate.Before(probe) {
			candidate = probe.UTC()
		}
		if next.IsZero() || candidate.Before(next) {
			return candidate
		}
		probe = next.In(location)
	}
}

func (d DateRange) filters() (conditions []string, args []any) {
	if d.Start != "" {
		conditions = append(conditions, "n.created_at >= ?")
		args = append(args, d.Start)
	}
	if d.End != "" {
		conditions = append(conditions, "n.created_at < ?")
		args = append(args, d.End)
	}
	return conditions, args
}

var ErrInvalidCursor = errors.New("invalid cursor or cursor from a different query")

type cursor struct {
	Scope   string `json:"scope"`
	Pinned  int64  `json:"pinned"`
	Created string `json:"created"`
	ID      int64  `json:"id"`
}

func (s *Store) pageScope(term string, dates DateRange) string {
	data, _ := json.Marshal([]string{"v1", s.path, s.identity, term, dates.Start, dates.End})
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:])
}

func writeCursor(cursor cursor) string {
	data, _ := json.Marshal(cursor)
	return base64.RawURLEncoding.EncodeToString(data)
}

func readCursor(value, scope string) (cursor, error) {
	if len(value) > 512 {
		return cursor{}, ErrInvalidCursor
	}
	data, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return cursor{}, ErrInvalidCursor
	}

	var after cursor
	if err := json.Unmarshal(data, &after); err != nil || after.Scope != scope {
		return cursor{}, ErrInvalidCursor
	}
	if _, err := parseDBTime(after.Created); err != nil {
		return cursor{}, ErrInvalidCursor
	}
	return after, nil
}
