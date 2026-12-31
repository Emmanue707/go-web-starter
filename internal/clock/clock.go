package clock

import (
	"sync"
	"time"

	_ "time/tzdata"
)

var (
	once sync.Once
	loc  *time.Location
)

func Location() *time.Location {
	once.Do(func() {
		var err error
		loc, err = time.LoadLocation("Pacific/Port_Moresby")
		if err != nil {
			loc = time.FixedZone("PGT", 10*60*60)
		}
	})
	return loc
}

func InitLocal() {
	time.Local = Location()
}

func Now() time.Time {
	return time.Now().In(Location())
}

func Format(t time.Time, layout string) string {
	return t.In(Location()).Format(layout)
}

func FormatDateTime(t time.Time) string {
	return Format(t, "2006-01-02 15:04:05 MST")
}

func SlogTimeFormat(t time.Time) string {
	return t.In(Location()).Format("2006-01-02T15:04:05-07:00")
}
