// Package today is the Today view at /today (07#3.8, ERG-1628): what one local day finished and, on
// the current day, who is working, what waits or is blocked and what is pulled next. It only reads:
// task.list, attempt.list, attempt.get, question.list, queue.peek, run.list and meta.describe.
package today

import (
	"encoding/json"
	"fmt"
	"net/url"
	"time"

	"github.com/zbmowrey/ergon/internal/core/ops"
)

// The address's own names: the day (YYYY-MM-DD, today when absent) and the time zone it is read in
// (an IANA name, instance.time_zone when absent).
const (
	DateParam = "date"
	ZoneParam = "zone"
)

const zoneSetting = "instance.time_zone"

const dateLayout = "2006-01-02"

// Window is one local day, Date (at midnight UTC, a date only): From is its first instant and To the
// next day's, so a day the clocks change is 23 or 25 hours long.
type Window struct {
	Date     time.Time
	From, To time.Time
	Zone     string
	IsToday  bool
}

// WindowOf reads the day of the address at now. The zone given by the address wins over the
// instance's. The sentence says what is wrong with an address it cannot use, "" when nothing is; a
// day that has not begun is refused, as it can hold nothing.
func WindowOf(query url.Values, instanceZone string, now time.Time) (Window, string) {
	zone := query.Get(ZoneParam)
	if zone == "" {
		zone = instanceZone
	}
	loc, err := time.LoadLocation(zone)
	if err != nil || zone == "Local" {
		return Window{}, fmt.Sprintf("zone is an IANA time zone such as America/New_York, not %q.", zone)
	}
	y, m, d := now.In(loc).Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	date := today
	if asked := query.Get(DateParam); asked != "" {
		if date, err = time.Parse(dateLayout, asked); err != nil {
			return Window{}, fmt.Sprintf("date is a day (YYYY-MM-DD), not %q.", asked)
		}
	}
	if date.After(today) {
		return Window{}, fmt.Sprintf("%s has not begun in %s.", date.Format(dateLayout), zone)
	}
	return Window{
		Date: date, From: startOf(date, loc), To: startOf(date.AddDate(0, 0, 1), loc), Zone: zone, IsToday: date.Equal(today),
	}, ""
}

// startOf is the first instant of a date in a zone. Where the clocks go forward at midnight there is
// no 00:00, and time.Date may answer with the day before: the day then begins at the change.
func startOf(date time.Time, loc *time.Location) time.Time {
	y, m, d := date.Date()
	at := time.Date(y, m, d, 0, 0, 0, 0, loc)
	if at.Day() != d {
		_, at = at.ZoneBounds()
	}
	return at
}

// day is the window as the page shows it, with the days on either side; next is "" on today.
func (w Window) day() Day {
	out := Day{
		Date: w.Date.Format(dateLayout), Zone: w.Zone, IsToday: w.IsToday, Previous: w.Date.AddDate(0, 0, -1).Format(dateLayout),
	}
	if !w.IsToday {
		out.Next = w.Date.AddDate(0, 0, 1).Format(dateLayout)
	}
	return out
}

// instanceZone is instance.time_zone as meta.describe gives it, "" when it does not.
func instanceZone(settings []ops.SettingValue) string {
	zone := ""
	for _, s := range settings {
		if s.Key == zoneSetting {
			_ = json.Unmarshal(s.Value, &zone) // a stored setting passed CheckSetting
		}
	}
	return zone
}
