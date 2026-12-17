package integration_test

import (
	"net/http"
	"net/url"
	"strings"
)

const participantNameRuleConsumerYAML = `contract: bidirekt
consumes:
  payments-api:
    rest:
      /payments:
        get:
          responses:
            200: Payment
schemas:
  Payment:
    type: object
    properties:
      total:
        type: integer
`

const participantNameRuleInvalid = "participant name must be lowercase letters and digits, words joined by _ or -"

func (this *IntegrationSuite) TestParticipantNameRule_AHyphenatedParticipantPublishesAndHasItsPage() {
	status, body := this.post("/api/participants", `{"participant":"orders-api"}`)
	this.Require().Equal(http.StatusOK, status, body)
	this.JSONEq(`{"message":"participant created"}`, body)

	status, body = this.post("/api/contracts", this.publishBody("orders-api", "1.0.0", contractFragment{"api.yaml", participantNameRuleConsumerYAML}))
	this.Require().Equal(http.StatusOK, status, body)
	this.JSONEq(`{"message":"contract publish successful"}`, body)

	cookie := this.signInAsUser(suiteWriterEmail, suiteWriterPassword)
	status, _, page := this.getPage("/participants/orders-api/versions", cookie)

	this.Equal(http.StatusOK, status, page)
	this.Contains(page, `<h1 class="mono">orders-api</h1>`)
	this.Contains(page, "1.0.0")
}

func (this *IntegrationSuite) TestParticipantNameRule_TheCreatePageSegmentIsReserved() {
	status, body := this.post("/api/participants", `{"participant":"new-participant"}`)

	this.Equal(http.StatusConflict, status)
	this.JSONEq(`{"message":"\"new-participant\" is reserved for the create participant page; pick another participant name"}`, body)
	this.Equal(0, this.countRows("participants"))
}

func (this *IntegrationSuite) TestParticipantNameRule_TheCreatePageSegmentIsReservedOnTheForm() {
	cookie := this.signInAsUser(suiteWriterEmail, suiteWriterPassword)
	_, _, form := this.getPage("/participants", cookie)

	status, _, body := this.postForm("/participants/new-participant", cookie, this.csrfTokenFrom(form), url.Values{"name": {"new-participant"}})

	this.Equal(http.StatusConflict, status)
	this.Contains(body, `<span>&#34;new-participant&#34; is reserved for the create participant page; pick another participant name</span>`)
	this.Equal(0, this.countRows("participants"))
}

func (this *IntegrationSuite) TestParticipantNameRule_MoreThan42CharactersIsRejected() {
	status, body := this.post("/api/participants", `{"participant":"`+strings.Repeat("a", 43)+`"}`)

	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"participant name must be at most 42 characters"}`, body)
	this.Equal(0, this.countRows("participants"))
}

func (this *IntegrationSuite) TestParticipantNameRule_WordsNotJoinedBySingleUnderscoreOrHyphenAreRejected() {
	for _, name := range []string{"-orders", "orders-", "orders--api", "orders_-api"} {
		status, body := this.post("/api/participants", `{"participant":"`+name+`"}`)

		this.Equal(http.StatusBadRequest, status, name)
		this.JSONEq(`{"message":"`+participantNameRuleInvalid+`"}`, body, name)
	}

	this.Equal(0, this.countRows("participants"))
}
