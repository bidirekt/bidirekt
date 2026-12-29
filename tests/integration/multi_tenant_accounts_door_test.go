package integration_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"net/http"
	"time"

	"github.com/bidirekt/bidirekt/internal"
	"github.com/golang-jwt/jwt/v5"
)

var multiTenantAccountsRoutes = map[string]string{
	"/api/setup-tenant":         "setup-tenant",
	"/api/issue-link":           "issue-link",
	"/api/set-initial-password": "initial-password",
}

func (this *MultiTenantSuite) TestAccountsDoor_RefusesAnInvalidAccountsTokenAsUnauthenticated() {
	_, otherKey, err := ed25519.GenerateKey(rand.Reader)
	this.Require().NoError(err)

	for path, purpose := range multiTenantAccountsRoutes {
		for name, token := range map[string]string{
			"no token":        "",
			"wrong issuer":    this.accountsTokenWith(purpose, func(claims jwt.MapClaims) { claims["iss"] = "http://other.localhost" }),
			"wrong audience":  this.accountsTokenWith(purpose, func(claims jwt.MapClaims) { claims["aud"] = []string{multiTenantPublicURL + "/api"} }),
			"expired":         this.accountsTokenWith(purpose, func(claims jwt.MapClaims) { claims["exp"] = time.Now().Add(-time.Minute).Unix() }),
			"non-UUID tenant": this.accountsTokenWith(purpose, func(claims jwt.MapClaims) { claims["tenant"] = "acme" }),
			"unknown kid": func() string {
				unsigned := jwt.NewWithClaims(jwt.SigningMethodEdDSA, this.accountsClaims(multiTenantAcme, purpose))
				unsigned.Header["kid"] = "unknown-key"
				token, err := unsigned.SignedString(this.accountsKey)
				this.Require().NoError(err)
				return token
			}(),
			"bad signature": func() string {
				unsigned := jwt.NewWithClaims(jwt.SigningMethodEdDSA, this.accountsClaims(multiTenantAcme, purpose))
				unsigned.Header["kid"] = multiTenantAccountsKeyID
				token, err := unsigned.SignedString(otherKey)
				this.Require().NoError(err)
				return token
			}(),
		} {
			this.Run(path+" "+name, func() {
				status, header, body := this.post(this.Components, path, token, `{}`)

				this.Equal(http.StatusUnauthorized, status, body)
				this.JSONEq(`{"message":"unauthenticated"}`, body)
				this.Equal("Bearer", header.Get("WWW-Authenticate"))
			})
		}
	}
}

func (this *MultiTenantSuite) accountsTokenWith(purpose string, change func(claims jwt.MapClaims)) string {
	claims := this.accountsClaims(multiTenantAcme, purpose)
	change(claims)

	return this.signAccountsToken(claims)
}

func (this *MultiTenantSuite) TestAccountsDoor_RefusesATokenOfAnotherPurposeAsForbidden() {
	for path, purpose := range multiTenantAccountsRoutes {
		for _, other := range []string{"setup-tenant", "issue-link", "initial-password", "anything"} {
			if other == purpose {
				continue
			}

			this.Run(path+" "+other, func() {
				status, _, body := this.post(this.Components, path, this.accountsToken(multiTenantAcme, other), `{}`)

				this.Equal(http.StatusForbidden, status, body)
				this.JSONEq(`{"message":"forbidden"}`, body)
			})
		}
	}
}

func (this *MultiTenantSuite) TestAccountsDoor_RefusesABrokerUserToken() {
	this.createTenantUser(multiTenantAcme, multiTenantAdminEmail, "admin", multiTenantAdminPassword)
	token := this.signIn(multiTenantAcme, multiTenantAdminEmail, multiTenantAdminPassword).Token

	for path := range multiTenantAccountsRoutes {
		this.Run(path, func() {
			status, header, body := this.post(this.Components, path, token, `{}`)

			this.Equal(http.StatusUnauthorized, status, body)
			this.Equal("Bearer", header.Get("WWW-Authenticate"))
		})
	}
}

func (this *MultiTenantSuite) TestAccountsDoor_AccountsTokensOpenNoOtherRoute() {
	for _, purpose := range multiTenantAccountsRoutes {
		for _, request := range []struct{ method, path, body string }{
			{"GET", "/api/participants", ""},
			{"GET", "/api/list-users", ""},
			{"POST", "/api/invite-user", `{"email":"ana@x.com","permission":"read"}`},
			{"POST", "/api/create-api-key", `{"name":"ci","permission":"read","expiresInDays":30}`},
			{"POST", "/api/delete-participant", `{"participant":"petstore_api"}`},
		} {
			this.Run(request.path+" "+purpose, func() {
				token := this.accountsToken(multiTenantAcme, purpose)

				var status int
				var body string
				if request.method == "GET" {
					status, _, body = this.get(this.Components, request.path, token)
				} else {
					status, _, body = this.post(this.Components, request.path, token, request.body)
				}

				this.Equal(http.StatusUnauthorized, status, body)
			})
		}
	}
}

func (this *MultiTenantSuite) TestAccountsDoor_RefusesATenantWithoutADatabaseAsUnauthenticated() {
	for path, purpose := range multiTenantAccountsRoutes {
		this.Run(path, func() {
			token := this.accountsToken(multiTenantWithoutDatabase, purpose)

			status, header, body := this.post(this.Components, path, token, `{}`)

			this.Equal(http.StatusUnauthorized, status, body)
			this.Equal("Bearer", header.Get("WWW-Authenticate"))
		})
	}
}

func (this *MultiTenantSuite) TestAccountsDoor_AnswersServiceUnavailableWhenOpenBaoIsUnreachable() {
	this.T().Setenv("BIDIREKT_OPENBAO_ADDR", "http://127.0.0.1:1")
	unreachable, err := internal.Run()
	this.Require().NoError(err)
	defer unreachable.Databases.Close()

	for path, purpose := range multiTenantAccountsRoutes {
		this.Run(path, func() {
			status, _, body := this.post(unreachable, path, this.accountsToken(multiTenantAcme, purpose), `{}`)

			this.Equal(http.StatusServiceUnavailable, status, body)
			this.JSONEq(`{"message":"service unavailable"}`, body)
		})
	}
}
