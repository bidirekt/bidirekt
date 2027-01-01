package breakreport

import (
	"strconv"

	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	canDeployLabel = "Can deploy"
	blockedLabel   = "Blocked"
)

var cellLabels = map[model.CellState]string{
	model.CellUpToDate:       "Deployed",
	model.CellBlocked:        blockedLabel,
	model.CellReady:          canDeployLabel,
	model.CellNotAsked:       "Not checked yet",
	model.CellDecommissioned: "Decommissioned",
}

var versionLabels = map[model.VersionPageState]string{
	model.VersionDeployedNow:    "Deployed",
	model.VersionBlocked:        blockedLabel,
	model.VersionReady:          canDeployLabel,
	model.VersionNotDeployed:    "Not deployed",
	model.VersionNotAsked:       "Not checked yet",
	model.VersionDecommissioned: "Decommissioned",
}

func ToCellLabel(state model.CellState) string {
	return cellLabels[state]
}

func ToVersionLabel(state model.VersionPageState) string {
	return versionLabels[state]
}

func ToCheckLabel(deployable bool) string {
	if deployable {
		return canDeployLabel
	}

	return blockedLabel
}

func ToCounterpartLabel(deployable bool, breaks int) string {
	switch {
	case deployable || breaks == 0:
		return ToCheckLabel(deployable)
	case breaks == 1:
		return "1 break"
	}

	return strconv.Itoa(breaks) + " breaks"
}

// ToVerdict takes as contract the version under check, or LocalContract.
func ToVerdict(participant, contract, environment string, deployable bool) Phrase {
	return Phrase{Name(participant), Plain(" " + contract + " " + ToVerdictWords(deployable) + " "), Name(environment)}
}

// ToVerdictWords is what the verdict says between the version and the environment.
func ToVerdictWords(deployable bool) string {
	if deployable {
		return "can be deployed to"
	}

	return "cannot be deployed to"
}

func ToNothingToCompare(environment string) Phrase {
	return Phrase{Plain("nothing deployed in "), Name(environment), Plain(" to compare with")}
}

func ToBlockedSummary(blocking model.BlockingCounterparts) Phrase {
	var summary Phrase
	if len(blocking.Breaks) > 0 {
		summary = append(summary, Plain("breaks "))
		summary = append(summary, toNames(blocking.Breaks)...)
	}
	if len(blocking.NeedsDeployed) > 0 {
		needs := "needs "
		if len(summary) > 0 {
			needs = " · " + needs
		}
		summary = append(summary, Plain(needs))
		summary = append(summary, toNames(blocking.NeedsDeployed)...)
		summary = append(summary, Plain(" deployed"))
	}

	return summary
}

func toNames(names []string) Phrase {
	var listed Phrase
	for i, name := range names {
		if i > 0 {
			listed = append(listed, Plain(", "))
		}
		listed = append(listed, Name(name))
	}

	return listed
}
