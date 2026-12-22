package integration_test

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
)

func (this *MultiTenantSuite) createMultiTenantKey(tenantID string) (key, displayPrefix string) {
	this.createTenantUser(tenantID, multiTenantWriterEmail, "write", multiTenantWriterPassword)
	token := this.signIn(tenantID, multiTenantWriterEmail, multiTenantWriterPassword).Token

	status, _, body := this.post(this.Components, "/api/create-api-key", token, `{"name":"ci","permission":"write","expiresInDays":30}`)
	this.Require().Equal(http.StatusOK, status, body)

	var created struct {
		Key    string `json:"key"`
		APIKey struct {
			DisplayPrefix string `json:"displayPrefix"`
		} `json:"apiKey"`
	}
	this.Require().NoError(json.Unmarshal([]byte(body), &created))

	return created.Key, created.APIKey.DisplayPrefix
}

func (this *MultiTenantSuite) TestMultiTenant_CreatesKeysThatCarryTheTenant() {
	key, displayPrefix := this.createMultiTenantKey(multiTenantAcme)

	acmeHex := strings.ReplaceAll(multiTenantAcme, "-", "")
	this.Regexp(regexp.MustCompile(`^bdk_`+acmeHex+`_[A-Za-z0-9_-]{43}$`), key)
	this.Equal("bdk_…_"+key[len("bdk_"+acmeHex+"_"):][:8], displayPrefix)
	this.Equal(1, this.countTenantRows(multiTenantAcme, `SELECT count(*) FROM api_keys WHERE display_prefix = $1`, displayPrefix))
}

func (this *MultiTenantSuite) TestMultiTenant_AuthenticatesAKeyInItsTenant() {
	key, _ := this.createMultiTenantKey(multiTenantAcme)

	status, _, body := this.post(this.Components, "/api/participants", key, `{"participant":"billing"}`)

	this.Require().Equal(http.StatusOK, status, body)
	this.Equal(1, this.countTenantRows(multiTenantAcme, `SELECT count(*) FROM participants`))
	this.Equal(0, this.countTenantRows(multiTenantGlobex, `SELECT count(*) FROM participants`))
}

func (this *MultiTenantSuite) TestMultiTenant_RefusesAKeyWithoutAUsableTenant() {
	key, _ := this.createMultiTenantKey(multiTenantAcme)
	this.createTenantUser(multiTenantGlobex, multiTenantWriterEmail, "write", multiTenantWriterPassword)
	acmeHex := strings.ReplaceAll(multiTenantAcme, "-", "")
	secret := strings.TrimPrefix(key, "bdk_"+acmeHex+"_")

	for name, credential := range map[string]string{
		"another tenant":          "bdk_" + strings.ReplaceAll(multiTenantGlobex, "-", "") + "_" + secret,
		"tenant without database": "bdk_" + strings.ReplaceAll(multiTenantWithoutDatabase, "-", "") + "_" + secret,
		"upper-case tenant":       "bdk_" + strings.ToUpper(acmeHex) + "_" + secret,
		"short tenant":            "bdk_" + acmeHex[1:] + "_" + secret,
		"hyphenated tenant":       "bdk_" + multiTenantAcme + "_" + secret,
		"single-tenant format":    "bdk_" + secret,
		"unknown secret":          "bdk_" + acmeHex + "_" + strings.Repeat("A", 43),
	} {
		this.Run(name, func() {
			status, _, body := this.get(this.Components, "/api/participants", credential)

			this.Equal(http.StatusUnauthorized, status)
			this.JSONEq(`{"message":"unauthenticated"}`, body)
		})
	}
}
