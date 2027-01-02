package model

import "time"

type OverviewNumbers struct {
	Participants      int
	NeverPublished    int
	Environments      int
	VersionsPublished int
	ChecksThisMonth   int
}

type Overview struct {
	Numbers OverviewNumbers
	// HasHistory is whether Activity has anything to show.
	HasHistory   bool
	Recorded     OverviewRecorded
	Environments []OverviewEnvironment
	Days         []OverviewDay
}

// OverviewRecorded is whether any check and any deployment was ever recorded.
type OverviewRecorded struct {
	Checks      bool
	Deployments bool
}

type OverviewEnvironment struct {
	Environment Environment
	Running     int
}

type OverviewDay struct {
	Day         time.Time
	Deployable  int
	Blocked     int
	Deployments int
}
