package integration_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// wholeResource stands for the interaction of a break that is about the whole resource.
const wholeResource = "resource"

// checkAnswer reads the breaks out of an answer of can-i-deploy or validate. An answer of another
// shape is an error, so a test that expects no breaks never passes for having read nothing.
type checkAnswer struct {
	Message     string       `json:"message"`
	Participant string       `json:"participant"`
	Version     string       `json:"version,omitempty"`
	Environment string       `json:"environment"`
	Deployable  bool         `json:"deployable"`
	Results     checkResults `json:"results"`
}

// checkResults holds pointers, so reading a counterpart the answer doesn't have panics.
type checkResults map[string]*counterpartBreaks

type counterpartBreaks struct {
	Deployable         bool
	ParticipantVersion *string
	Members            map[string]string
	Breaks             breaksByPlace
}

// breaksByPlace is the title of a resource, as "GET /pets", then the interaction, then its breaks.
type breaksByPlace map[string]map[string][]breakJSON

type breakJSON struct {
	Reason  string            `json:"reason"`
	Role    string            `json:"role"`
	Details map[string]string `json:"details,omitempty"`
}

type phraseJSON []map[string]string

func (this phraseJSON) String() string {
	var text strings.Builder
	for _, segment := range this {
		for _, part := range segment {
			text.WriteString(part)
		}
	}

	return text.String()
}

type fixJSON struct {
	Participant   string `json:"participant"`
	BeingDeployed bool   `json:"beingDeployed"`
	Action        string `json:"action"`
}

type lineJSON struct {
	Text   phraseJSON   `json:"text"`
	Causes []phraseJSON `json:"causes"`
	Fixes  []fixJSON    `json:"fixes"`
	Graph  *string      `json:"graph"`
	Breaks []breakJSON  `json:"breaks"`
}

type counterpartJSON struct {
	Deployable         *bool             `json:"deployable"`
	ParticipantVersion json.RawMessage   `json:"participantVersion"`
	Members            map[string]string `json:"members"`
	Header             phraseJSON        `json:"header"`
	Resources          []struct {
		Resource     map[string]string `json:"resource"`
		Title        phraseJSON        `json:"title"`
		Lines        []lineJSON        `json:"lines"`
		Interactions []struct {
			Interaction string     `json:"interaction"`
			Lines       []lineJSON `json:"lines"`
		} `json:"interactions"`
	} `json:"resources"`
	Fields []struct {
		Field  phraseJSON `json:"field"`
		Text   phraseJSON `json:"text"`
		Fixes  []fixJSON  `json:"fixes"`
		Graph  *string    `json:"graph"`
		Places []struct {
			At     phraseJSON  `json:"at"`
			Breaks []breakJSON `json:"breaks"`
		} `json:"places"`
	} `json:"fields"`
}

func (this *checkAnswer) UnmarshalJSON(data []byte) error {
	var answer struct {
		Message     string       `json:"message"`
		Participant string       `json:"participant"`
		Version     string       `json:"version"`
		Environment string       `json:"environment"`
		Deployable  *bool        `json:"deployable"`
		Verdict     phraseJSON   `json:"verdict"`
		Compared    phraseJSON   `json:"compared"`
		Results     checkResults `json:"results"`
	}
	if err := decodeStrictly(data, &answer); err != nil {
		return err
	}
	if answer.Deployable == nil || len(answer.Verdict) == 0 || answer.Compared == nil || answer.Results == nil {
		return fmt.Errorf("not the answer of a check: %s", data)
	}

	*this = checkAnswer{
		Message:     answer.Message,
		Participant: answer.Participant,
		Version:     answer.Version,
		Environment: answer.Environment,
		Deployable:  *answer.Deployable,
		Results:     answer.Results,
	}

	return nil
}

func (this *counterpartBreaks) UnmarshalJSON(data []byte) error {
	var counterpart counterpartJSON
	if err := decodeStrictly(data, &counterpart); err != nil {
		return err
	}
	if counterpart.Deployable == nil || len(counterpart.Header) == 0 || counterpart.Resources == nil || counterpart.Fields == nil {
		return fmt.Errorf("not the result of a counterpart: %s", data)
	}
	if (counterpart.ParticipantVersion == nil) == (counterpart.Members == nil) {
		return fmt.Errorf("a counterpart has either a version or members: %s", data)
	}

	breaks, err := counterpart.toBreaks()
	if err != nil {
		return err
	}
	if *counterpart.Deployable != (len(breaks) == 0) {
		return fmt.Errorf("a counterpart is blocked when it has breaks, and only then: %s", data)
	}

	*this = counterpartBreaks{Deployable: *counterpart.Deployable, Members: counterpart.Members, Breaks: breaks}
	if counterpart.ParticipantVersion != nil {
		return json.Unmarshal(counterpart.ParticipantVersion, &this.ParticipantVersion)
	}

	return nil
}

func (this counterpartJSON) toBreaks() (breaksByPlace, error) {
	breaks := breaksByPlace{}
	add := func(resource, interaction string, reported []breakJSON) error {
		if resource == "" || interaction == "" || len(reported) == 0 {
			return errors.New("something is drawn without its place or its breaks")
		}
		if breaks[resource] == nil {
			breaks[resource] = map[string][]breakJSON{}
		}
		breaks[resource][interaction] = append(breaks[resource][interaction], reported...)

		return nil
	}

	var errs []error
	for _, resource := range this.Resources {
		for _, line := range resource.Lines {
			errs = append(errs, line.check(), add(resource.Title.String(), wholeResource, line.Breaks))
		}
		for _, interaction := range resource.Interactions {
			for _, line := range interaction.Lines {
				errs = append(errs, line.check(), add(resource.Title.String(), interaction.Interaction, line.Breaks))
			}
		}
	}
	for _, block := range this.Fields {
		if len(block.Field) == 0 || len(block.Text) == 0 || len(block.Fixes) == 0 || len(block.Places) == 0 {
			errs = append(errs, errors.New("a field block misses a part"))
		}
		for _, place := range block.Places {
			if len(place.At) < 2 {
				errs = append(errs, errors.New("a place doesn't name its resource and interaction"))
				continue
			}
			interaction := strings.TrimSpace(strings.TrimSuffix(place.At[1]["plain"], " at "))
			errs = append(errs, add(place.At[0]["code"], interaction, place.Breaks))
		}
	}

	return breaks, errors.Join(errs...)
}

func (this lineJSON) check() error {
	if len(this.Text) == 0 || this.Causes == nil || this.Fixes == nil {
		return errors.New("a line misses a part")
	}

	return nil
}

func (this counterpartBreaks) MarshalJSON() ([]byte, error) {
	written := map[string]any{"deployable": this.Deployable}
	if this.Members != nil {
		written["members"] = this.Members
	} else {
		written["participantVersion"] = this.ParticipantVersion
	}
	if len(this.Breaks) > 0 {
		written["breaks"] = this.Breaks
	}

	return json.Marshal(written)
}

// breaksJSON writes an answer, or a part of it, as the tests compare it: each counterpart with its
// breaks by place, which are left out when there is none.
func breaksJSON(read any) string {
	written, err := json.Marshal(read)
	if err != nil {
		panic(err)
	}

	return string(written)
}

func (this *IntegrationSuite) readCheckAnswer(body string) checkAnswer {
	var answer checkAnswer
	this.Require().NoError(json.Unmarshal([]byte(body), &answer), body)

	return answer
}

func decodeStrictly(data []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()

	return decoder.Decode(target)
}

func TestCheckAnswer_ReadsEveryBreakWithItsPlace(t *testing.T) {
	var answer checkAnswer
	require.NoError(t, json.Unmarshal([]byte(`{
		"message": "contract checked successfully", "participant": "web", "version": "2", "environment": "production", "deployable": false,
		"verdict": [{"plain": "web 2 cannot be deployed to production"}], "compared": [],
		"results": {
			"api": {"deployable": false, "participantVersion": "1", "header": [{"name": "api"}],
				"resources": [
					{"resource": {}, "title": [{"code": "GET /a"}], "interactions": [],
						"lines": [{"text": [{"plain": "removed"}], "causes": [], "fixes": [], "graph": null, "breaks": [{"reason": "removed", "role": "provider"}]}]},
					{"resource": {}, "title": [{"code": "GET /b"}], "lines": [],
						"interactions": [{"interaction": "request", "lines": [{"text": [{"plain": "absent"}], "causes": [], "fixes": [], "graph": null, "breaks": [{"reason": "absent", "role": "consumer"}]}]}]}
				],
				"fields": [{"field": [{"code": "Pet.id"}], "text": [{"plain": "differs"}], "graph": null,
					"fixes": [{"participant": "web", "beingDeployed": true, "action": "read it"}],
					"places": [
						{"at": [{"code": "GET /b"}, {"plain": " response 200 at "}, {"code": "\"$.id\""}], "breaks": [{"reason": "type", "role": "consumer", "details": {"property": "$.id"}}]},
						{"at": [{"code": "query pet"}, {"plain": " arguments"}], "breaks": [{"reason": "type", "role": "consumer", "details": {"property": "$"}}]}
					]}]},
			"graph": {"deployable": true, "members": {"reviews": "1"}, "header": [{"name": "graph"}], "resources": [], "fields": []}
		}}`), &answer))

	assert.JSONEq(t, `{
		"api": {"deployable": false, "participantVersion": "1", "breaks": {
			"GET /a": {"resource": [{"reason": "removed", "role": "provider"}]},
			"GET /b": {
				"request": [{"reason": "absent", "role": "consumer"}],
				"response 200": [{"reason": "type", "role": "consumer", "details": {"property": "$.id"}}]
			},
			"query pet": {"arguments": [{"reason": "type", "role": "consumer", "details": {"property": "$"}}]}
		}},
		"graph": {"deployable": true, "members": {"reviews": "1"}}
	}`, breaksJSON(answer.Results))
}

func TestCheckAnswer_RefusesAnAnswerItCannotReadBreaksFrom(t *testing.T) {
	answerOf := func(counterpart string) string {
		return `{"deployable": true, "verdict": [{"plain": "yes"}], "compared": [], "results": {"api": ` + counterpart + `}}`
	}

	require.NoError(t, json.Unmarshal([]byte(answerOf(`{"deployable": true, "participantVersion": "1", "header": [{"name": "api"}], "resources": [], "fields": []}`)), &checkAnswer{}))

	for name, body := range map[string]string{
		"an error":                 `{"message": "contract not found"}`,
		"no results":               `{"deployable": true, "verdict": [{"plain": "yes"}], "compared": []}`,
		"no verdict":               `{"deployable": true, "compared": [], "results": {}}`,
		"the trees of codes":       answerOf(`{"deployable": false, "participantVersion": "1", "endpoints": {"/a": {"get": {"200": [{"reason": "r", "role": "consumer"}]}}}}`),
		"a counterpart of no list": answerOf(`{"deployable": true, "participantVersion": "1", "header": [{"name": "api"}]}`),
		"blocked without breaks":   answerOf(`{"deployable": false, "participantVersion": "1", "header": [{"name": "api"}], "resources": [], "fields": []}`),
		"a line without breaks": answerOf(`{"deployable": false, "participantVersion": "1", "header": [{"name": "api"}], "fields": [],
			"resources": [{"title": [{"code": "GET /a"}], "lines": [{"text": [{"plain": "removed"}], "causes": [], "fixes": [], "breaks": []}]}]}`),
	} {
		t.Run(name, func(t *testing.T) {
			assert.Error(t, json.Unmarshal([]byte(body), &checkAnswer{}))
		})
	}
}

func TestCheckAnswer_PanicsOnACounterpartTheAnswerDoesNotHave(t *testing.T) {
	var answer checkAnswer
	require.NoError(t, json.Unmarshal([]byte(`{"deployable": true, "verdict": [{"plain": "yes"}], "compared": [], "results": {}}`), &answer))

	assert.Panics(t, func() { assert.Empty(t, answer.Results["api"].Breaks) })
}
