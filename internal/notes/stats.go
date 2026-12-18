package notes

import (
	"context"

	"joria-cli/internal/notetext"
)

type Counts struct {
	NoteCount int `json:"note_count"`
	WordCount int `json:"word_count"`
}

func (c *Counts) add(words int) {
	c.NoteCount++
	c.WordCount += words
}

type DayCounts struct {
	Date string `json:"date"`
	Counts
}

type Statistics struct {
	Counts
	TimeZone string       `json:"time_zone"`
	Days     *[]DayCounts `json:"days,omitempty"`
}

func (s *Store) Stats(ctx context.Context, dates DateRange, groupByDay bool) (Statistics, error) {
	conditions, args := dates.filters()
	rows, err := s.db.QueryContext(ctx,
		"SELECT n.created_at, n.content FROM notes n"+where(conditions)+" ORDER BY n.created_at", args...)
	if err != nil {
		return Statistics{}, err
	}
	defer rows.Close()

	result := Statistics{TimeZone: dates.Location.String()}
	days := []DayCounts{}
	if groupByDay {
		result.Days = &days
	}
	for rows.Next() {
		var createdAt, content string
		if err := rows.Scan(&createdAt, &content); err != nil {
			return Statistics{}, err
		}
		timestamp, err := parseDBTime(createdAt)
		if err != nil {
			return Statistics{}, err
		}
		words := notetext.WordCount(content)
		result.Counts.add(words)
		if groupByDay {
			day := timestamp.In(dates.Location).Format(dayLayout)
			if len(days) == 0 || days[len(days)-1].Date != day {
				days = append(days, DayCounts{Date: day})
			}
			days[len(days)-1].Counts.add(words)
		}
	}
	return result, rows.Err()
}
