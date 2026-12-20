package integration_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"

	"github.com/bidirekt/bidirekt/internal"
	"github.com/bidirekt/bidirekt/internal/components/database"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	multiTenantFirstOpen  = "5d4c3b2a-1f0e-4d9c-8b7a-6f5e4d3c2b1a"
	multiTenantExpired    = "6e5d4c3b-2a1f-4e0d-9c8b-7a6f5e4d3c2b"
	multiTenantConcurrent = "7f6e5d4c-3b2a-4f1e-8d9c-8b7a6f5e4d3c"
)

func (this *MultiTenantSuite) tableExists(tenantID, table string) (exists bool) {
	pool, err := pgxpool.New(context.Background(), this.tenantDatabaseURL(tenantID))
	this.Require().NoError(err)
	defer pool.Close()

	this.Require().NoError(pool.QueryRow(context.Background(), `SELECT to_regclass($1) IS NOT NULL`, "public."+table).Scan(&exists))
	return exists
}

func (this *MultiTenantSuite) TestMultiTenant_MigratesATenantOnItsFirstRequestAndNotAtBoot() {
	this.createTenantDatabase(multiTenantFirstOpen)
	this.Require().False(this.tableExists(multiTenantFirstOpen, "users"))

	status, _, body := this.post(this.Components, "/api/sign-in", "", this.signInBody(multiTenantFirstOpen, "nobody@example.com", "nobody-correct-horse"))

	this.Equal(http.StatusUnauthorized, status, body)
	this.True(this.tableExists(multiTenantFirstOpen, "users"))
	this.True(this.tableExists(multiTenantFirstOpen, "outbox_events"))
}

func (this *MultiTenantSuite) TestMultiTenant_DeletesExpiredCredentialsWhenATenantIsFirstOpened() {
	ctx := context.Background()
	this.createTenantDatabase(multiTenantExpired)
	pool, err := pgxpool.New(ctx, this.tenantDatabaseURL(multiTenantExpired))
	this.Require().NoError(err)
	defer pool.Close()
	_, err = database.Migrate(ctx, pool)
	this.Require().NoError(err)

	var userID int64
	this.Require().NoError(pool.QueryRow(ctx, `INSERT INTO users (email, permission) VALUES ('ana@x.com', 'write') RETURNING id`).Scan(&userID))
	_, err = pool.Exec(ctx, `INSERT INTO sessions (id_hash, user_id, csrf_token, created_at) VALUES ('old-session', $1, 'csrf', now() - interval '8 days')`, userID)
	this.Require().NoError(err)
	_, err = pool.Exec(ctx, `INSERT INTO one_time_links (token_hash, user_id, purpose, expires_at) VALUES ('expired-link', $1, 'invite', now() - interval '1 minute')`, userID)
	this.Require().NoError(err)
	_, err = pool.Exec(ctx,
		`INSERT INTO api_keys (user_id, key_hash, display_prefix, name, permission, expires_at) VALUES ($1, 'expired-key', 'bdk_expired0', 'expired', 'read', now() - interval '1 minute')`,
		userID)
	this.Require().NoError(err)

	status, _, body := this.post(this.Components, "/api/request-password-reset", "", `{"tenant":"`+multiTenantExpired+`","email":"nobody@example.com"}`)
	this.Require().Equal(http.StatusAccepted, status, body)

	for _, table := range []string{"sessions", "one_time_links", "api_keys"} {
		var count int
		this.Require().NoError(pool.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&count))
		this.Zero(count, table)
	}
}

func (this *MultiTenantSuite) TestMultiTenant_ConcurrentFirstRequestsAllGetTheMigratedDatabase() {
	this.createTenantDatabase(multiTenantConcurrent)

	var waiting sync.WaitGroup
	statuses := make([]int, 8)
	for index := range statuses {
		waiting.Go(func() {
			status, _, _ := this.post(this.Components, "/api/request-password-reset", "", `{"tenant":"`+multiTenantConcurrent+`","email":"nobody@example.com"}`)
			statuses[index] = status
		})
	}
	waiting.Wait()

	for _, status := range statuses {
		this.Equal(http.StatusAccepted, status)
	}
	this.True(this.tableExists(multiTenantConcurrent, "users"))
}

func (this *MultiTenantSuite) TestMultiTenant_ReadyzAnswersWhileOpenBaoAnswers() {
	status, _, body := this.get(this.Components, "/readyz", "")

	this.Equal(http.StatusOK, status)
	this.JSONEq(`{"status":"ok"}`, body)
}

func (this *MultiTenantSuite) TestMultiTenant_AnswersServiceUnavailableWhenOpenBaoIsUnreachable() {
	this.T().Setenv("BIDIREKT_OPENBAO_ADDR", "http://127.0.0.1:1")
	unreachable, err := internal.Run()
	this.Require().NoError(err)
	defer unreachable.Databases.Close()
	this.createTenantUser(multiTenantAcme, multiTenantWriterEmail, "write", multiTenantWriterPassword)
	signedIn := this.signIn(multiTenantAcme, multiTenantWriterEmail, multiTenantWriterPassword)
	status, _, body := this.post(this.Components, "/api/create-api-key", signedIn.Token, `{"name":"ci","permission":"read","expiresInDays":30}`)
	this.Require().Equal(http.StatusOK, status, body)
	key := this.jsonField(body, "key")

	for name, request := range map[string]func() (int, string){
		"sign-in": func() (int, string) {
			status, _, body := this.post(unreachable, "/api/sign-in", "", this.signInBody(multiTenantAcme, multiTenantWriterEmail, multiTenantWriterPassword))
			return status, body
		},
		"token": func() (int, string) {
			status, _, body := this.get(unreachable, "/api/participants", signedIn.Token)
			return status, body
		},
		"API key": func() (int, string) {
			status, _, body := this.get(unreachable, "/api/participants", key)
			return status, body
		},
		"readyz": func() (int, string) {
			status, _, body := this.get(unreachable, "/readyz", "")
			return status, body
		},
	} {
		this.Run(name, func() {
			status, body := request()

			this.Equal(http.StatusServiceUnavailable, status)
			if name == "readyz" {
				this.JSONEq(`{"message":"secret store unavailable"}`, body)
			} else {
				this.JSONEq(`{"message":"service unavailable"}`, body)
			}
		})
	}
}

func (this *MultiTenantSuite) TestMultiTenant_ServesNoPageNoAssetsAndNoPageSecurityHeaders() {
	for _, path := range []string{"/", "/sign-in", "/setup", "/set-password", "/users", "/profile", "/participants", "/assets/bundle.css", "/assets/app.js"} {
		this.Run(path, func() {
			req := httptest.NewRequest("GET", path, nil)
			req.Header.Set("Accept", "text/html")

			status, header, _ := this.send(this.Components, req, "")

			this.Equal(http.StatusNotFound, status)
			this.Empty(header.Get("Content-Security-Policy"))
			this.Empty(header.Get("Set-Cookie"))
			this.Empty(header.Get("Location"))
		})
	}
}

func (this *MultiTenantSuite) TestMultiTenant_RegistersNeitherSetupNorGenerateLink() {
	this.createTenantUser(multiTenantAcme, multiTenantAdminEmail, "admin", multiTenantAdminPassword)
	token := this.signIn(multiTenantAcme, multiTenantAdminEmail, multiTenantAdminPassword).Token

	for _, path := range []string{"/api/setup", "/api/generate-link"} {
		this.Run(path, func() {
			status, _, _ := this.post(this.Components, path, token, `{"email":"ana@x.com","password":"ana-correct-horse","uuid":"00000000-0000-0000-0000-000000000000"}`)

			this.Equal(http.StatusNotFound, status)
		})
	}
}

func (this *MultiTenantSuite) TestMultiTenant_RefusesAnonymousSetupAndGenerateLinkAsUnauthenticated() {
	for _, path := range []string{"/api/setup", "/api/generate-link"} {
		this.Run(path, func() {
			status, header, body := this.post(this.Components, path, "", `{"email":"ana@x.com","password":"ana-correct-horse","uuid":"00000000-0000-0000-0000-000000000000"}`)

			this.Equal(http.StatusUnauthorized, status, body)
			this.JSONEq(`{"message":"unauthenticated"}`, body)
			this.Equal("Bearer", header.Get("WWW-Authenticate"))
		})
	}
}

func (this *MultiTenantSuite) TestMultiTenant_KeepsTheLivenessCheck() {
	status, _, _ := this.get(this.Components, "/livez", "")

	this.Equal(http.StatusOK, status)
}
