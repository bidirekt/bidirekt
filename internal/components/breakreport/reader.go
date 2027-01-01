package breakreport

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/guregu/null"
)

// LocalContract stands for the version of a contract that is checked without being published.
const LocalContract = "local contract"

type Check struct {
	Participant string
	// Contract is the version under check, or LocalContract.
	Contract    string
	Environment string
	Deployable  bool
	// Tree is the JSON a report is stored as, nil for a check stored without one: then Counterparts stand in for it.
	Tree         json.RawMessage
	Counterparts []ComparedCounterpart
}

type ComparedCounterpart struct {
	Name       string
	Version    null.String
	Deployable bool
}

type Reader struct {
	sections []ProtocolSection
}

func NewReader(sections []ProtocolSection) *Reader {
	return &Reader{sections: slices.SortedFunc(slices.Values(sections), func(a, b ProtocolSection) int {
		return strings.Compare(a.ReportKey(), b.ReportKey())
	})}
}

// ToReport panics on a tree the broker could not have written.
func (this *Reader) ToReport(check Check) Report {
	report := Report{
		Verdict: ToVerdict(check.Participant, check.Contract, check.Environment, check.Deployable),
		Results: this.toResults(check),
	}
	if check.Deployable {
		report.Compared = toCompared(check.Environment, slices.Sorted(maps.Keys(report.Results)))
	}

	return report
}

func toCompared(environment string, counterparts []string) Phrase {
	if len(counterparts) == 0 {
		return ToNothingToCompare(environment)
	}

	return append(Phrase{Plain("compared with: ")}, toNames(counterparts)...)
}

func (this *Reader) toResults(check Check) map[string]CounterpartResult {
	results := make(map[string]CounterpartResult)
	if check.Tree == nil {
		for _, counterpart := range check.Counterparts {
			results[counterpart.Name] = this.toResult(check, counterpart.Name, storedCounterpart{Deployable: counterpart.Deployable, ParticipantVersion: counterpart.Version})
		}

		return results
	}

	var stored map[string]storedCounterpart
	if err := json.Unmarshal(check.Tree, &stored); err != nil {
		panic(fmt.Errorf("error decoding a check report: %w", err))
	}
	for name, counterpart := range stored {
		results[name] = this.toResult(check, name, counterpart)
	}

	return results
}

type storedCounterpart struct {
	Deployable         bool              `json:"deployable"`
	ParticipantVersion null.String       `json:"participantVersion"`
	Members            map[string]string `json:"members"`
	// trees holds every key of the counterpart, its protocols' among them.
	trees map[string]json.RawMessage
}

func (this *storedCounterpart) UnmarshalJSON(data []byte) error {
	type header storedCounterpart
	if err := json.Unmarshal(data, (*header)(this)); err != nil {
		return err
	}

	return json.Unmarshal(data, &this.trees)
}

func (this *Reader) toResult(check Check, name string, counterpart storedCounterpart) CounterpartResult {
	result := CounterpartResult{
		Deployable: counterpart.Deployable,
		Members:    counterpart.Members,
		Header:     toHeader(name, check.Participant, counterpart),
	}
	isGraph := len(counterpart.Members) > 0
	if !isGraph {
		result.ParticipantVersion = &counterpart.ParticipantVersion
	}

	checked := CheckedCounterpart{Participant: check.Participant, Environment: check.Environment, Counterpart: name, IsGraph: isGraph}
	for _, section := range this.sections {
		tree, broken := counterpart.trees[section.ReportKey()]
		if !broken {
			continue
		}

		drawn, err := section.ToSection(checked, tree)
		if err != nil {
			panic(fmt.Errorf("error decoding the %s section of a check report: %w", section.Protocol(), err))
		}
		result.Resources = append(result.Resources, drawn.Resources...)
		result.Fields = append(result.Fields, toFieldBlocks(drawn.Fields)...)
	}
	result.Resources, result.Fields = withListsPresent(result.Resources), present(result.Fields)

	return result
}

func toHeader(name, checkedParticipant string, counterpart storedCounterpart) Phrase {
	switch {
	case len(counterpart.Members) > 0:
		members := make([]string, 0, len(counterpart.Members))
		for _, member := range slices.Sorted(maps.Keys(counterpart.Members)) {
			members = append(members, toMemberLabel(member, counterpart.Members[member], checkedParticipant))
		}

		return Phrase{Name(name), Plain(" (" + strings.Join(members, " + ") + ", deployed)")}
	case counterpart.ParticipantVersion.Valid:
		return Phrase{Name(name), Plain(" (" + counterpart.ParticipantVersion.String + ", deployed)")}
	}

	return Phrase{Name(name)}
}

// A local contract has no version, so as a member of its graph it comes with an empty one.
func toMemberLabel(member, version, checkedParticipant string) string {
	switch {
	case version == "":
		return member + " (local candidate)"
	case member == checkedParticipant:
		return member + " " + version + " candidate"
	}

	return member + " " + version
}
