package show_overview

import (
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/bidirekt/bidirekt/internal/components/breakreport"
	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	showOverviewTemplate = "show_overview.html"

	plotHeight     = 140.0
	barWidth       = 24.0
	barRadius      = 4.0
	segmentGap     = 2.0
	segmentFloor   = 2.0
	chartDayLayout = "Jan 2"

	namedBlockedLimit = 3
)

type ShowOverviewPage struct {
	Empty            bool
	HasHistory       bool
	Numbers          model.OverviewNumbers
	Published        bool
	Stuck            int
	Blocked          []BlockedLine
	Flow             []FlowCard
	Answers          Chart
	Deployments      Chart
	ChartDays        int
	DeployableTotal  string
	BlockedTotal     string
	DeploymentsTotal string
	Participants     string
	WouldBeBroken    string
}

type BlockedLine struct {
	Verdict        breakreport.Phrase
	CheckURL       string
	BlockedSummary breakreport.Phrase
}

type FlowCard struct {
	Environment model.Environment
	Running     string
	Blocked     int
	Ready       int
	BlockedURL  string
	ReadyURL    string
}

type Chart struct {
	Ticks []string
	Bars  []Bar
}

type Bar struct {
	Day       string
	AxisLabel string
	Tip       string
	Cells     []string
	Segments  []Segment
}

type Segment struct {
	Class string
	Path  string
}

type series struct {
	class string
	value func(model.OverviewDay) int
}

func newShowOverviewPage(output ShowOverviewOutput) ShowOverviewPage {
	page := ShowOverviewPage{
		Empty:         output.Status == BrokerEmpty,
		HasHistory:    output.HasHistory,
		Numbers:       output.Numbers,
		Published:     output.Published,
		Stuck:         output.Stuck,
		Participants:  formatCount(output.Numbers.Participants),
		WouldBeBroken: formatCount(output.WouldBeBroken),
	}
	if page.Empty {
		return page
	}

	if len(output.Blocked) <= namedBlockedLimit {
		for _, blocked := range output.Blocked {
			page.Blocked = append(page.Blocked, BlockedLine{
				Verdict:        breakreport.ToVerdict(blocked.Participant, blocked.Version, blocked.Environment, false),
				CheckURL:       "/checks/" + strconv.FormatInt(blocked.CheckID, 10),
				BlockedSummary: breakreport.ToBlockedSummary(blocked.Breaking),
			})
		}
	}

	for _, environment := range output.Flow {
		environmentID := strconv.FormatInt(environment.Environment.ID, 10)
		page.Flow = append(page.Flow, FlowCard{
			Environment: environment.Environment,
			Running:     formatCount(environment.Running),
			Blocked:     environment.Blocked,
			Ready:       environment.Ready,
			BlockedURL:  "/compatibility?tab=blocked&environment=" + environmentID,
			ReadyURL:    "/compatibility?tab=ready&environment=" + environmentID,
		})
	}

	deployable := func(day model.OverviewDay) int { return day.Deployable }
	blocked := func(day model.OverviewDay) int { return day.Blocked }
	deployments := func(day model.OverviewDay) int { return day.Deployments }

	page.Answers = toChart(output.Days, []series{{"yes", deployable}, {"no", blocked}}, func(day model.OverviewDay) string {
		return formatCount(day.Deployable) + " can deploy · " + formatCount(day.Blocked) + " blocked"
	})
	page.Deployments = toChart(output.Days, []series{{"yes", deployments}}, func(day model.OverviewDay) string {
		return plural(day.Deployments, "deployment")
	})

	page.ChartDays = len(output.Days)
	page.DeployableTotal = formatCount(sum(output.Days, deployable))
	page.BlockedTotal = formatCount(sum(output.Days, blocked))
	page.DeploymentsTotal = formatCount(sum(output.Days, deployments))

	return page
}

func toChart(days []model.OverviewDay, stack []series, tip func(model.OverviewDay) string) Chart {
	highest := 0
	for _, day := range days {
		total := 0
		for _, part := range stack {
			total += part.value(day)
		}
		highest = max(highest, total)
	}
	top := axisTop(highest)

	chart := Chart{Ticks: []string{formatCount(top), formatCount(top / 2), "0"}}
	for index, day := range days {
		bar := Bar{Day: day.Day.Format(chartDayLayout), Tip: tip(day)}
		if index == 0 || index == len(days)/2 || index == len(days)-1 {
			bar.AxisLabel = bar.Day
		}

		type block struct {
			class       string
			top, height float64
		}
		var blocks []block
		base := plotHeight
		for _, part := range stack {
			value := part.value(day)
			bar.Cells = append(bar.Cells, formatCount(value))
			if value == 0 {
				continue
			}
			if len(blocks) > 0 {
				base -= segmentGap
			}
			height := math.Min(math.Max(float64(value)*plotHeight/float64(top), segmentFloor), base)
			base -= height
			blocks = append(blocks, block{class: part.class, top: base, height: height})
		}
		for index, block := range blocks {
			path := squarePath(block.top, block.height)
			if index == len(blocks)-1 {
				path = roundedTopPath(block.top, block.height)
			}
			bar.Segments = append(bar.Segments, Segment{Class: block.class, Path: path})
		}
		chart.Bars = append(chart.Bars, bar)
	}

	return chart
}

func axisTop(highest int) int {
	for scale := 1; ; scale *= 10 {
		for _, step := range []int{2, 4, 6, 8, 10} {
			if step*scale >= highest {
				return step * scale
			}
		}
	}
}

func squarePath(top, height float64) string {
	return fmt.Sprintf("M0 %s H%s V%s H0 Z", coordinate(top), coordinate(barWidth), coordinate(top+height))
}

func roundedTopPath(top, height float64) string {
	radius := math.Min(barRadius, height)
	bottom := top + height

	return fmt.Sprintf("M0 %s V%s Q0 %s %s %s H%s Q%s %s %s %s V%s Z",
		coordinate(bottom), coordinate(top+radius),
		coordinate(top), coordinate(radius), coordinate(top),
		coordinate(barWidth-radius),
		coordinate(barWidth), coordinate(top), coordinate(barWidth), coordinate(top+radius),
		coordinate(bottom))
}

func coordinate(value float64) string {
	return strconv.FormatFloat(math.Round(value*100)/100, 'f', -1, 64)
}

func sum(days []model.OverviewDay, value func(model.OverviewDay) int) int {
	total := 0
	for _, day := range days {
		total += value(day)
	}

	return total
}

func plural(count int, noun string) string {
	if count == 1 {
		return "1 " + noun
	}

	return formatCount(count) + " " + noun + "s"
}

func formatCount(count int) string {
	digits := strconv.Itoa(count)
	for index := len(digits) - 3; index > 0; index -= 3 {
		digits = digits[:index] + "," + digits[index:]
	}

	return digits
}

const OverviewShownMessage = "overview shown"

type ShowOverviewResponseBody struct {
	Message       string                `json:"message"`
	Empty         bool                  `json:"empty"`
	HasHistory    bool                  `json:"hasHistory"`
	Numbers       OverviewNumbersBody   `json:"numbers"`
	Published     bool                  `json:"published"`
	Stuck         int                   `json:"stuck"`
	Blocked       []BlockedVersionBody  `json:"blocked"`
	Flow          []FlowEnvironmentBody `json:"flow"`
	Days          []OverviewDayBody     `json:"days"`
	WouldBeBroken int                   `json:"wouldBeBroken"`
	Recorded      RecordedBody          `json:"recorded"`
}

type OverviewNumbersBody struct {
	Participants      int `json:"participants"`
	NeverPublished    int `json:"neverPublished"`
	Environments      int `json:"environments"`
	VersionsPublished int `json:"versionsPublished"`
	ChecksThisMonth   int `json:"checksThisMonth"`
}

type BlockedVersionBody struct {
	Participant string                   `json:"participant"`
	Version     string                   `json:"version"`
	Environment string                   `json:"environment"`
	CheckID     int64                    `json:"checkId"`
	Verdict     breakreport.Phrase       `json:"verdict"`
	Breaking    breakreport.BreakingBody `json:"breaking"`
}

type FlowEnvironmentBody struct {
	Environment EnvironmentBody `json:"environment"`
	Running     int             `json:"running"`
	Blocked     int             `json:"blocked"`
	Ready       int             `json:"ready"`
}

type EnvironmentBody struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type OverviewDayBody struct {
	Day         time.Time `json:"day"`
	Deployable  int       `json:"deployable"`
	Blocked     int       `json:"blocked"`
	Deployments int       `json:"deployments"`
}

type RecordedBody struct {
	Checks      bool `json:"checks"`
	Deployments bool `json:"deployments"`
}

func toShowOverviewResponseBody(output ShowOverviewOutput) ShowOverviewResponseBody {
	body := ShowOverviewResponseBody{
		Message:    OverviewShownMessage,
		Empty:      output.Status == BrokerEmpty,
		HasHistory: output.HasHistory,
		Numbers: OverviewNumbersBody{
			Participants:      output.Numbers.Participants,
			NeverPublished:    output.Numbers.NeverPublished,
			Environments:      output.Numbers.Environments,
			VersionsPublished: output.Numbers.VersionsPublished,
			ChecksThisMonth:   output.Numbers.ChecksThisMonth,
		},
		Published:     output.Published,
		Stuck:         output.Stuck,
		Blocked:       make([]BlockedVersionBody, 0, len(output.Blocked)),
		Flow:          make([]FlowEnvironmentBody, 0, len(output.Flow)),
		Days:          make([]OverviewDayBody, 0, len(output.Days)),
		WouldBeBroken: output.WouldBeBroken,
		Recorded:      RecordedBody{Checks: output.Recorded.Checks, Deployments: output.Recorded.Deployments},
	}
	for _, blocked := range output.Blocked {
		body.Blocked = append(body.Blocked, BlockedVersionBody{
			Participant: blocked.Participant,
			Version:     blocked.Version,
			Environment: blocked.Environment,
			CheckID:     blocked.CheckID,
			Verdict:     breakreport.ToVerdict(blocked.Participant, blocked.Version, blocked.Environment, false),
			Breaking:    breakreport.ToBreakingBody(blocked.Breaking),
		})
	}
	for _, environment := range output.Flow {
		body.Flow = append(body.Flow, FlowEnvironmentBody{
			Environment: EnvironmentBody{ID: environment.Environment.ID, Name: environment.Environment.Name},
			Running:     environment.Running,
			Blocked:     environment.Blocked,
			Ready:       environment.Ready,
		})
	}
	for _, day := range output.Days {
		body.Days = append(body.Days, OverviewDayBody{Day: day.Day, Deployable: day.Deployable, Blocked: day.Blocked, Deployments: day.Deployments})
	}

	return body
}
