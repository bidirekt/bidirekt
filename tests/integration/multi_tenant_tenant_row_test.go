package integration_test

import (
	"context"
	"net/http"

	"github.com/bidirekt/bidirekt/internal"
	"github.com/bidirekt/bidirekt/internal/components/database"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	tenantRowMismatched = "2b3c4d5e-6f70-4812-9a3b-4c5d6e7f8091"
	tenantRowEmpty      = "3c4d5e6f-7081-4923-8b4c-5d6e7f809102"
	tenantRowOther      = "4d5e6f70-8192-4a34-9c5d-6e7f80910213"
)

func (this *MultiTenantSuite) tenantRowMigrate(tenantID string, recorded string) {
	ctx := context.Background()
	this.createTenantDatabase(tenantID)
	pool, err := pgxpool.New(ctx, this.tenantDatabaseURL(tenantID))
	this.Require().NoError(err)
	defer pool.Close()

	_, err = database.Migrate(ctx, pool)
	this.Require().NoError(err)
	if recorded != "" {
		_, err = pool.Exec(ctx, `INSERT INTO tenant (uuid) VALUES ($1)`, recorded)
		this.Require().NoError(err)
	}
}

func (this *MultiTenantSuite) TestTenantRow_ADatabaseRecordedForAnotherTenantIsRefused() {
	this.tenantRowMigrate(tenantRowMismatched, tenantRowOther)

	for name, request := range map[string]func() (int, string){
		"sign-in": func() (int, string) {
			status, _, body := this.post(this.Components, "/api/sign-in", "", this.signInBody(tenantRowMismatched, "nobody@example.com", "nobody-correct-horse"))
			return status, body
		},
		"setup-tenant": func() (int, string) {
			status, _, body := this.post(this.Components, "/api/setup-tenant", this.accountsToken(tenantRowMismatched, "setup-tenant"), `{"email":"owner@acme.com"}`)
			return status, body
		},
	} {
		this.Run(name, func() {
			status, body := request()

			this.Equal(http.StatusServiceUnavailable, status, body)
			this.JSONEq(`{"message":"service unavailable"}`, body)
		})
	}
}

func (this *MultiTenantSuite) TestTenantRow_AnEmptyTableIsAccepted() {
	this.tenantRowMigrate(tenantRowEmpty, "")

	status, _, body := this.post(this.Components, "/api/sign-in", "", this.signInBody(tenantRowEmpty, "nobody@example.com", "nobody-correct-horse"))

	this.Equal(http.StatusUnauthorized, status, body)
	this.JSONEq(multiTenantInvalidCredentials, body)
}

func (this *MultiTenantSuite) TestTenantRow_TheRecordedTenantIsAccepted() {
	status, body := this.setupTenant(multiTenantGlobex, "owner@globex.com")
	this.Require().Equal(http.StatusCreated, status, body)

	reopened, err := internal.Run()
	this.Require().NoError(err)
	defer reopened.Databases.Close()

	status, _, body = this.post(reopened, "/api/setup-tenant", this.accountsToken(multiTenantGlobex, "setup-tenant"), `{"email":"owner@globex.com"}`)

	this.Equal(http.StatusOK, status, body)
}
