package pages

import (
	"fmt"
	"html/template"
	"time"
)

const (
	minuteLayout     = "2006-01-02 15:04 UTC"
	day              = 24 * time.Hour
	monthlyAfterDays = 30
	monthsInYear     = 12
)

func RelativeTime(at, now time.Time) string {
	age := now.Sub(at)
	days := calendarDays(at, now)

	switch {
	case days < 0, days == 0 && age < time.Minute:
		return "just now"
	case days == 0 && age < time.Hour:
		return ago(int(age/time.Minute), "minute")
	case days == 0:
		return ago(int(age/time.Hour), "hour")
	case days == 1:
		return "yesterday"
	case days <= monthlyAfterDays:
		return ago(days, "day")
	}

	months := calendarMonths(at, now)
	if months < monthsInYear {
		return ago(months, "month")
	}

	return ago(months/monthsInYear, "year")
}

func calendarDays(at, now time.Time) int {
	return int(utcDate(now).Sub(utcDate(at)) / day)
}

func calendarMonths(at, now time.Time) int {
	at, now = at.UTC(), now.UTC()
	months := (now.Year()-at.Year())*monthsInYear + int(now.Month()) - int(at.Month())
	if now.Day() < at.Day() {
		months--
	}

	return months
}

func utcDate(at time.Time) time.Time {
	year, month, date := at.UTC().Date()

	return time.Date(year, month, date, 0, 0, 0, 0, time.UTC)
}

func ago(count int, unit string) string {
	if count == 1 {
		return "1 " + unit + " ago"
	}

	return fmt.Sprintf("%d %ss ago", count, unit)
}

func ExpiryTime(at time.Time) string {
	return at.UTC().Format(minuteLayout)
}

func MachineTime(at time.Time) string {
	return at.UTC().Format(time.RFC3339Nano)
}

func timeFuncs(now func() time.Time) template.FuncMap {
	return template.FuncMap{
		"listTime":   func(at time.Time) template.HTML { return timeElement(at, RelativeTime(at, now())) },
		"detailTime": func(at time.Time) template.HTML { return detailTimeElements(at, now()) },
		"expiryTime": func(at time.Time) template.HTML { return timeElement(at, ExpiryTime(at)) },
	}
}

func detailTimeElements(at, now time.Time) template.HTML {
	return timeElement(at, at.UTC().Format(minuteLayout)) + template.HTML(` <span class="time">· `+RelativeTime(at, now)+`</span>`)
}

func timeElement(at time.Time, text string) template.HTML {
	return template.HTML(`<time class="time" datetime="` + MachineTime(at) + `" title="` + at.UTC().Format(minuteLayout) + `">` + text + `</time>`)
}
