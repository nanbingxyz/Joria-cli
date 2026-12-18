package notes

import "testing"

func TestDateBoundsAreLocalAndIncludeEndDay(t *testing.T) {
	cases := []struct {
		name, date, zone, start, end string
	}{
		{"Shanghai", "2026-12-18", "Asia/Shanghai", "2026-12-17T16:00:00.000", "2026-12-18T16:00:00.000"},
		{"DST advance", "2026-03-08", "America/New_York", "2026-03-08T05:00:00.000", "2026-03-09T04:00:00.000"},
		{"DST retreat", "2026-11-01", "America/New_York", "2026-11-01T04:00:00.000", "2026-11-02T05:00:00.000"},
		{"skipped midnight", "2018-11-04", "America/Sao_Paulo", "2018-11-04T03:00:00.000", "2018-11-05T02:00:00.000"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dates, err := ParseDates(tc.date, "", "", tc.zone)
			if err != nil {
				t.Fatal(err)
			}
			if dates.Start != tc.start || dates.End != tc.end {
				t.Fatalf("bounds = %s and %s, want %s and %s", dates.Start, dates.End, tc.start, tc.end)
			}
		})
	}
}

func TestRejectsInvalidDateCombinations(t *testing.T) {
	cases := [][4]string{
		{"2026-02-30", "", "", "UTC"},
		{"2026-12-18", "", "2026-12-19", "UTC"},
		{"", "2026-12-19", "2026-12-18", "UTC"},
		{"2026-12-18", "", "", "Invalid/TimeZone"},
	}
	for _, tc := range cases {
		if _, err := ParseDates(tc[0], tc[1], tc[2], tc[3]); err == nil {
			t.Errorf("accepted invalid combination %v", tc)
		}
	}
}
