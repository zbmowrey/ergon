package feature_test

import (
	"net/url"
	"testing"
	"time"

	"github.com/zbmowrey/ergon/handlers/today"
)

// The Today page at /today (07#3.8, ERG-1628): the tasks one local day finished, each once.

const newYork = "America/New_York"

func instant(t *testing.T, s string) time.Time {
	t.Helper()
	at, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatal(err)
	}
	return at
}

func TestADayIsMidnightToMidnightInItsZoneAlsoWhenTheClocksChange(t *testing.T) {
	now := instant(t, "2026-12-22T03:30:00Z") // still the 21st in New York
	for _, c := range []struct {
		query    url.Values
		from, to string
		today    bool
	}{
		{url.Values{}, "2026-12-21T05:00:00Z", "2026-12-22T05:00:00Z", true},
		{url.Values{"zone": {"UTC"}}, "2026-12-22T00:00:00Z", "2026-12-23T00:00:00Z", true},
		{url.Values{"date": {"2026-03-08"}}, "2026-03-08T05:00:00Z", "2026-03-09T04:00:00Z", false}, // 23 hours
		{url.Values{"date": {"2026-11-01"}}, "2026-11-01T04:00:00Z", "2026-11-02T05:00:00Z", false}, // 25 hours
		// Past years: a zone's rules for a coming change differ between copies of the zone data.
		{url.Values{"date": {"2024-09-08"}, "zone": {"America/Santiago"}}, "2024-09-08T04:00:00Z", "2024-09-09T03:00:00Z", false}, // no midnight
		{url.Values{"date": {"2024-09-07"}, "zone": {"America/Santiago"}}, "2024-09-07T04:00:00Z", "2024-09-08T04:00:00Z", false},
		{url.Values{"date": {"2024-11-03"}, "zone": {"America/Havana"}}, "2024-11-03T04:00:00Z", "2024-11-04T05:00:00Z", false}, // two midnights
	} {
		w, problem := today.WindowOf(c.query, newYork, now)
		if problem != "" || !w.From.Equal(instant(t, c.from)) || !w.To.Equal(instant(t, c.to)) || w.IsToday != c.today {
			t.Errorf("%v: %+v %v", c.query, w, problem)
		}
	}
	for _, q := range []url.Values{{"date": {"2026-12-22"}}, {"date": {"yesterday"}}, {"zone": {"Mars/Base"}}, {"zone": {"Local"}}} {
		if _, problem := today.WindowOf(q, newYork, now); problem == "" {
			t.Errorf("%v was not refused", q)
		}
	}
}
