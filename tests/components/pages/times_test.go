package pages_test

import (
	"io"
	"net/http/httptest"
	"testing"
	"testing/fstest"
	"time"

	"github.com/bidirekt/bidirekt/internal/components/pages"
	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var referenceNow = time.Date(2026, 11, 4, 15, 30, 0, 0, time.UTC)

func TestRelativeTimeCountsMinutesAndHoursWithinTheSameUTCDay(t *testing.T) {
	cases := map[time.Duration]string{
		-2 * time.Hour:                  "just now",
		0:                               "just now",
		59 * time.Second:                "just now",
		time.Minute:                     "1 minute ago",
		59*time.Minute + 59*time.Second: "59 minutes ago",
		time.Hour:                       "1 hour ago",
		2*time.Hour - time.Second:       "1 hour ago",
		2 * time.Hour:                   "2 hours ago",
		15*time.Hour + 30*time.Minute:   "15 hours ago",
	}

	for age, expected := range cases {
		assert.Equal(t, expected, pages.RelativeTime(referenceNow.Add(-age), referenceNow), "age %s", age)
	}
}

func TestRelativeTimeCountsUTCCalendarDaysNotPeriodsOf24Hours(t *testing.T) {
	justAfterMidnight := time.Date(2026, 11, 4, 0, 10, 0, 0, time.UTC)

	assert.Equal(t, "10 minutes ago", pages.RelativeTime(time.Date(2026, 11, 4, 0, 0, 0, 0, time.UTC), justAfterMidnight))
	assert.Equal(t, "yesterday", pages.RelativeTime(time.Date(2026, 11, 3, 23, 59, 0, 0, time.UTC), justAfterMidnight))
	assert.Equal(t, "yesterday", pages.RelativeTime(time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC), referenceNow))
	assert.Equal(t, "2 days ago", pages.RelativeTime(time.Date(2026, 11, 2, 23, 59, 0, 0, time.UTC), referenceNow))
	assert.Equal(t, "3 days ago", pages.RelativeTime(time.Date(2026, 11, 1, 23, 59, 0, 0, time.UTC), justAfterMidnight))
}

func TestRelativeTimeCountsTheUTCDayWhateverTheZoneOfTheTimes(t *testing.T) {
	saoPaulo := time.FixedZone("BRT", -3*60*60)

	assert.Equal(t, "14 hours ago", pages.RelativeTime(time.Date(2026, 11, 3, 22, 0, 0, 0, saoPaulo), referenceNow.In(saoPaulo)))
	assert.Equal(t, "yesterday", pages.RelativeTime(time.Date(2026, 11, 3, 20, 0, 0, 0, saoPaulo), time.Date(2026, 11, 3, 22, 0, 0, 0, saoPaulo)))
}

func TestRelativeTimeCountsDaysUpToThirtyThenMonthsThenYears(t *testing.T) {
	cases := map[time.Time]string{
		time.Date(2026, 10, 5, 23, 0, 0, 0, time.UTC): "30 days ago",
		time.Date(2026, 10, 4, 23, 0, 0, 0, time.UTC): "1 month ago",
		time.Date(2026, 9, 5, 0, 0, 0, 0, time.UTC):   "1 month ago",
		time.Date(2026, 9, 4, 0, 0, 0, 0, time.UTC):   "2 months ago",
		time.Date(2025, 11, 5, 0, 0, 0, 0, time.UTC):  "11 months ago",
		time.Date(2025, 11, 4, 0, 0, 0, 0, time.UTC):  "1 year ago",
		time.Date(2024, 11, 5, 0, 0, 0, 0, time.UTC):  "1 year ago",
		time.Date(2024, 11, 4, 0, 0, 0, 0, time.UTC):  "2 years ago",
		time.Date(2016, 1, 1, 0, 0, 0, 0, time.UTC):   "10 years ago",
	}

	for at, expected := range cases {
		assert.Equal(t, expected, pages.RelativeTime(at, referenceNow), "at %s", at)
	}
}

func TestExpiryTimeShowsTheMinuteInUTCWithoutTheRelative(t *testing.T) {
	saoPaulo := time.FixedZone("BRT", -3*60*60)

	assert.Equal(t, "2026-11-05 15:30 UTC", pages.ExpiryTime(referenceNow.Add(24*time.Hour).In(saoPaulo)))
}

func TestMachineTimeIsTheExactInstantInUTCWithZ(t *testing.T) {
	saoPaulo := time.FixedZone("BRT", -3*60*60)
	at := time.Date(2026, 11, 4, 12, 30, 0, 123456000, saoPaulo)

	assert.Equal(t, "2026-11-04T15:30:00.123456Z", pages.MachineTime(at))
}

func TestRenderedPagesFormatTimesAsTimeElements(t *testing.T) {
	at := time.Now()
	expiry := time.Date(2026, 11, 5, 15, 30, 0, 0, time.UTC)
	page := fstest.MapFS{"page.html": {Data: []byte(
		`{{define "title"}}Times{{end}}{{define "content"}}{{listTime .Page.At}}|{{detailTime .Page.At}}|{{expiryTime .Page.Expiry}}{{end}}`,
	)}}

	app := fiber.New()
	app.Get("/", func(ctx fiber.Ctx) error {
		return pages.Render(ctx, fiber.StatusOK, page, "page.html", struct{ At, Expiry time.Time }{at, expiry})
	})

	response, err := app.Test(httptest.NewRequest(fiber.MethodGet, "/", nil))
	require.NoError(t, err)
	body, err := io.ReadAll(response.Body)
	require.NoError(t, err)

	open := `<time class="time" datetime="` + pages.MachineTime(at) + `" title="` + pages.ExpiryTime(at) + `">`
	assert.Contains(t, string(body), open+`just now</time>|`+open+pages.ExpiryTime(at)+`</time> <span class="time">· just now</span>|`)
	assert.Contains(t, string(body), `<time class="time" datetime="2026-11-05T15:30:00Z" title="2026-11-05 15:30 UTC">2026-11-05 15:30 UTC</time>`)
}

func TestDetailTimeShowsTheMinuteInUTCAndTheRelativeAtAnyAgeAsTwoUnitsThatWrapApart(t *testing.T) {
	saoPaulo := time.FixedZone("BRT", -3*60*60)
	at := time.Now().Add(-400 * 24 * time.Hour).In(saoPaulo)
	page := fstest.MapFS{"page.html": {Data: []byte(
		`{{define "title"}}Times{{end}}{{define "content"}}{{detailTime .Page}}{{end}}`,
	)}}

	app := fiber.New()
	app.Get("/", func(ctx fiber.Ctx) error {
		return pages.Render(ctx, fiber.StatusOK, page, "page.html", at)
	})

	response, err := app.Test(httptest.NewRequest(fiber.MethodGet, "/", nil))
	require.NoError(t, err)
	body, err := io.ReadAll(response.Body)
	require.NoError(t, err)

	minute := pages.ExpiryTime(at)
	assert.Contains(t, string(body), `<time class="time" datetime="`+pages.MachineTime(at)+`" title="`+minute+`">`+minute+`</time> <span class="time">· 1 year ago</span>`)
}
