package integration_test

import (
	"context"
	"net/http"
	"strconv"

	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	moveEnvironmentApiPath           = "/api/move-environment"
	moveEnvironmentApiReaderEmail    = "move-environment-api-reader@x.com"
	moveEnvironmentApiReaderPassword = "move-environment-api-reader-correct-horse"
)

func (this *IntegrationSuite) moveEnvironmentApiCreate(names ...string) (ids map[string]int64) {
	ids = map[string]int64{}
	for _, name := range names {
		status, body := this.post("/api/environments", `{"environment":"`+name+`"}`)
		this.Require().Equal(http.StatusOK, status, body)

		var id int64
		this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT id FROM environments WHERE name = $1`, name).Scan(&id))
		ids[name] = id
	}

	return ids
}

func (this *IntegrationSuite) moveEnvironmentApiOrder() string {
	status, body := this.get("/api/environments")
	this.Require().Equal(http.StatusOK, status, body)

	return body
}

func (this *IntegrationSuite) TestMoveEnvironmentApi_MovesUpAndDown() {
	ids := this.moveEnvironmentApiCreate("dev", "staging", "production")

	status, body := this.post(moveEnvironmentApiPath, `{"id":`+strconv.FormatInt(ids["production"], 10)+`,"direction":"up"}`)

	this.Equal(http.StatusOK, status)
	this.JSONEq(`{"message":"environment moved"}`, body)
	this.JSONEq(`{"message":"environments listed successfully","environments":["dev","production","staging"]}`, this.moveEnvironmentApiOrder())

	status, body = this.post(moveEnvironmentApiPath, `{"id":`+strconv.FormatInt(ids["dev"], 10)+`,"direction":"down"}`)

	this.Equal(http.StatusOK, status)
	this.JSONEq(`{"message":"environment moved"}`, body)
	this.JSONEq(`{"message":"environments listed successfully","environments":["production","dev","staging"]}`, this.moveEnvironmentApiOrder())
}

func (this *IntegrationSuite) TestMoveEnvironmentApi_ReadTokenIsForbiddenAndMovesNothing() {
	ids := this.moveEnvironmentApiCreate("dev", "production")
	this.createActiveUser(moveEnvironmentApiReaderEmail, model.PermissionRead, moveEnvironmentApiReaderPassword)
	token := this.signInToApi(moveEnvironmentApiReaderEmail, moveEnvironmentApiReaderPassword)

	status, _, body := this.postWithToken(moveEnvironmentApiPath, token, `{"id":`+strconv.FormatInt(ids["production"], 10)+`,"direction":"up"}`)

	this.Equal(http.StatusForbidden, status)
	this.JSONEq(`{"message":"forbidden"}`, body)
	this.JSONEq(`{"message":"environments listed successfully","environments":["dev","production"]}`, this.moveEnvironmentApiOrder())
}

func (this *IntegrationSuite) TestMoveEnvironmentApi_InvalidBodyIsBadRequest() {
	ids := this.moveEnvironmentApiCreate("dev", "production")

	for name, requestBody := range map[string]string{
		"malformed":         `{"id":`,
		"missing id":        `{"direction":"up"}`,
		"zero id":           `{"id":0,"direction":"up"}`,
		"text id":           `{"id":"1","direction":"up"}`,
		"missing direction": `{"id":` + strconv.FormatInt(ids["production"], 10) + `}`,
		"unknown direction": `{"id":` + strconv.FormatInt(ids["production"], 10) + `,"direction":"left"}`,
	} {
		this.Run(name, func() {
			status, body := this.post(moveEnvironmentApiPath, requestBody)

			this.Equal(http.StatusBadRequest, status)
			this.JSONEq(`{"message":"move environment invalid input"}`, body)
		})
	}
	this.JSONEq(`{"message":"environments listed successfully","environments":["dev","production"]}`, this.moveEnvironmentApiOrder())
}

func (this *IntegrationSuite) TestMoveEnvironmentApi_UnknownEnvironmentIsNotFound() {
	status, body := this.post(moveEnvironmentApiPath, `{"id":99,"direction":"down"}`)

	this.Equal(http.StatusNotFound, status)
	this.JSONEq(`{"message":"environment not found"}`, body)
}

func (this *IntegrationSuite) TestMoveEnvironmentApi_NeedsAToken() {
	status, _, body := this.postWithToken(moveEnvironmentApiPath, "", `{"id":1,"direction":"up"}`)

	this.Equal(http.StatusUnauthorized, status)
	this.JSONEq(`{"message":"unauthenticated"}`, body)
}
