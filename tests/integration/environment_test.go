package integration_test

import (
	"net/http"
)

const productionEnvironmentBody = `{"environment":"production"}`

func (this *IntegrationSuite) TestHappyPath_CreateEnvironment() {
	status, body := this.post("/api/environments", productionEnvironmentBody)
	this.Equal(http.StatusOK, status)
	this.JSONEq(`{"message":"environment created"}`, body)

	this.Equal(1, this.countRows("environments"))
}

func (this *IntegrationSuite) TestIdempotent_DuplicateEnvironmentName() {
	status, _ := this.post("/api/environments", productionEnvironmentBody)
	this.Equal(http.StatusOK, status)

	status, body := this.post("/api/environments", productionEnvironmentBody)
	this.Equal(http.StatusOK, status)
	this.JSONEq(`{"message":"environment already exists"}`, body)

	this.Equal(1, this.countRows("environments"))
}

func (this *IntegrationSuite) createEnvironmentsForEnvironmentTest(names ...string) {
	for _, name := range names {
		status, body := this.post("/api/environments", `{"environment":"`+name+`"}`)
		this.Require().Equal(http.StatusOK, status, body)
	}
}

func (this *IntegrationSuite) environmentOrderForEnvironmentTest() string {
	status, body := this.get("/api/environments")
	this.Require().Equal(http.StatusOK, status, body)

	return body
}

func (this *IntegrationSuite) TestCreateEnvironment_GoesToTheEndWithoutAfter() {
	this.createEnvironmentsForEnvironmentTest("staging", "dev", "production")

	this.JSONEq(`{"message":"environments listed successfully","environments":["staging","dev","production"]}`, this.environmentOrderForEnvironmentTest())
}

func (this *IntegrationSuite) TestCreateEnvironment_AfterANamedOneGoesRightBehindItAndMovesTheRestDown() {
	this.createEnvironmentsForEnvironmentTest("dev", "production")

	status, body := this.post("/api/environments", `{"environment":"staging","after":"dev"}`)

	this.Equal(http.StatusOK, status)
	this.JSONEq(`{"message":"environment created"}`, body)
	this.JSONEq(`{"message":"environments listed successfully","environments":["dev","staging","production"]}`, this.environmentOrderForEnvironmentTest())
}

func (this *IntegrationSuite) TestCreateEnvironment_AfterTheLastOneGoesToTheEnd() {
	this.createEnvironmentsForEnvironmentTest("dev", "staging")

	status, body := this.post("/api/environments", `{"environment":"production","after":"staging"}`)

	this.Equal(http.StatusOK, status, body)
	this.JSONEq(`{"message":"environments listed successfully","environments":["dev","staging","production"]}`, this.environmentOrderForEnvironmentTest())
}

func (this *IntegrationSuite) TestCreateEnvironment_AfterAnUnknownEnvironmentIsNotFoundAndCreatesNothing() {
	this.createEnvironmentsForEnvironmentTest("dev")

	status, body := this.post("/api/environments", `{"environment":"production","after":"staging"}`)

	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"environment staging not found"}`, body)
	this.Equal(1, this.countRows("environments"))
}

func (this *IntegrationSuite) TestCreateEnvironment_AnExistingNameWithAfterMovesNothing() {
	this.createEnvironmentsForEnvironmentTest("dev", "staging", "production")

	status, body := this.post("/api/environments", `{"environment":"production","after":"dev"}`)

	this.Equal(http.StatusOK, status)
	this.JSONEq(`{"message":"environment already exists"}`, body)
	this.JSONEq(`{"message":"environments listed successfully","environments":["dev","staging","production"]}`, this.environmentOrderForEnvironmentTest())
}

func (this *IntegrationSuite) TestUnhappyPath_MissingEnvironmentName() {
	status, body := this.post("/api/environments", `{}`)
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"environment invalid input"}`, body)

	this.Equal(0, this.countRows("environments"))
}

func (this *IntegrationSuite) TestUnhappyPath_EnvironmentNameUnderParticipantKey() {
	status, body := this.post("/api/environments", `{"participant":"production"}`)
	this.Equal(http.StatusBadRequest, status)
	this.JSONEq(`{"message":"environment invalid input"}`, body)

	this.Equal(0, this.countRows("environments"))
}

func (this *IntegrationSuite) TestUnhappyPath_PaddedEnvironmentName() {
	cases := map[string]string{
		"leading space":    `{"environment":" production"}`,
		"trailing space":   `{"environment":"production "}`,
		"trailing newline": `{"environment":"production\n"}`,
		"only spaces":      `{"environment":"   "}`,
	}

	for name, body := range cases {
		status, response := this.post("/api/environments", body)
		this.Equal(http.StatusBadRequest, status, name)
		this.JSONEq(`{"message":"environment invalid input"}`, response, name)
	}

	this.Equal(0, this.countRows("environments"))
}
