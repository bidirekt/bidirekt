package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/bidirekt/bidirekt/internal/components/tokens"
	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	createAPIKeyApiPath     = "/api/create-api-key"
	createAPIKeyApiEmail    = "cora@x.com"
	createAPIKeyApiPassword = "cora-correct-horse-battery"
)

type createAPIKeyApiCreated struct {
	Message string `json:"message"`
	Key     string `json:"key"`
	APIKey  struct {
		ID            int64      `json:"id"`
		Name          string     `json:"name"`
		DisplayPrefix string     `json:"displayPrefix"`
		Permission    string     `json:"permission"`
		CreatedAt     time.Time  `json:"createdAt"`
		ExpiresAt     *time.Time `json:"expiresAt"`
	} `json:"apiKey"`
}

func (this *IntegrationSuite) TestCreateAPIKeyApi_CreatesAKeyShownOnceThatOpensTheApi() {
	status, body := this.post(createAPIKeyApiPath, `{"name":"writer-ci","permission":"write","expiresInDays":30}`)
	this.Require().Equal(http.StatusOK, status, body)

	var created createAPIKeyApiCreated
	this.Require().NoError(json.Unmarshal([]byte(body), &created))
	this.Equal("API key created", created.Message)
	this.True(strings.HasPrefix(created.Key, "bdk_"), created.Key)
	this.Equal("writer-ci", created.APIKey.Name)
	this.Equal(created.Key[:12], created.APIKey.DisplayPrefix)
	this.Equal("write", created.APIKey.Permission)
	this.Require().NotNil(created.APIKey.ExpiresAt)
	this.WithinDuration(time.Now().Add(30*24*time.Hour), *created.APIKey.ExpiresAt, time.Minute)
	var storedID int64
	this.Require().NoError(this.Pool.QueryRow(context.Background(), `SELECT id FROM api_keys WHERE key_hash = $1`, tokens.Hash(created.Key)).Scan(&storedID))
	this.Equal(created.APIKey.ID, storedID)

	status, _, body = this.getWithToken("/api/participants", created.Key)
	this.Equal(http.StatusOK, status, body)
}

func (this *IntegrationSuite) TestCreateAPIKeyApi_NullOrMissingExpirationNeverExpires() {
	for name, requestBody := range map[string]string{
		"null":    `{"name":"null-ci","permission":"read","expiresInDays":null}`,
		"missing": `{"name":"missing-ci","permission":"read"}`,
	} {
		this.Run(name, func() {
			status, body := this.post(createAPIKeyApiPath, requestBody)
			this.Require().Equal(http.StatusOK, status, body)

			var created createAPIKeyApiCreated
			this.Require().NoError(json.Unmarshal([]byte(body), &created))
			this.Nil(created.APIKey.ExpiresAt)
		})
	}
}

func (this *IntegrationSuite) TestCreateAPIKeyApi_RefusesWhatThePageRefuses() {
	this.createActiveUser(createAPIKeyApiEmail, model.PermissionRead, createAPIKeyApiPassword)
	readerToken := this.signInToApi(createAPIKeyApiEmail, createAPIKeyApiPassword)

	for name, refused := range map[string]struct{ body, response string }{
		"malformed":         {`{"name":`, `{"message":"create API key invalid input"}`},
		"days as text":      {`{"name":"ci","permission":"read","expiresInDays":"30"}`, `{"message":"create API key invalid input"}`},
		"missing name":      {`{"permission":"read"}`, `{"message":"name is required"}`},
		"long name":         {`{"name":"` + strings.Repeat("n", 101) + `","permission":"read"}`, `{"message":"name has at most 100 characters"}`},
		"admin permission":  {`{"name":"ci","permission":"admin"}`, `{"message":"choose read or write"}`},
		"above own":         {`{"name":"ci","permission":"write"}`, `{"message":"you can't give more than your own permission"}`},
		"unlisted duration": {`{"name":"ci","permission":"read","expiresInDays":7}`, `{"message":"expiresInDays must be 30, 90, 365 or null for never"}`},
	} {
		this.Run(name, func() {
			status, _, body := this.postWithToken(createAPIKeyApiPath, readerToken, refused.body)

			this.Equal(http.StatusBadRequest, status)
			this.JSONEq(refused.response, body)
		})
	}
	this.Equal(0, this.countRows("api_keys"))
}

func (this *IntegrationSuite) TestCreateAPIKeyApi_NeedsAToken() {
	status, _, body := this.postWithToken(createAPIKeyApiPath, "", `{"name":"ci","permission":"read"}`)

	this.Equal(http.StatusUnauthorized, status)
	this.JSONEq(`{"message":"unauthenticated"}`, body)
}

func (this *IntegrationSuite) TestCreateAPIKeyApi_AnAPIKeyCannotCreateAnother() {
	status, body := this.post(createAPIKeyApiPath, `{"name":"writer-ci","permission":"write"}`)
	this.Require().Equal(http.StatusOK, status, body)
	var created createAPIKeyApiCreated
	this.Require().NoError(json.Unmarshal([]byte(body), &created))

	status, _, body = this.postWithToken(createAPIKeyApiPath, created.Key, `{"name":"key-made-ci","permission":"read"}`)

	this.Equal(http.StatusForbidden, status)
	this.JSONEq(`{"message":"forbidden"}`, body)
	this.Equal(1, this.countRows("api_keys"))
}
