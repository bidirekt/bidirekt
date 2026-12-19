package tenancy_test

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bidirekt/bidirekt/internal/components/config"
	"github.com/bidirekt/bidirekt/internal/components/tenancy"
	"github.com/bidirekt/bidirekt/internal/components/tenant"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/openbao/openbao/api/v2"
	"github.com/stretchr/testify/suite"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

const (
	openBaoRootToken = "tenancy-root-token"
	brokerPolicy     = `path "secret/data/tenants/*" { capabilities = ["read"] }`
	postgresUser     = "tenancy"
	postgresPassword = "tenancy-s3cr3t"
	acmeTenant       = "0b6f1e9c-6d2a-4c8e-9f3b-7a1d2e3f4a5b"
	globexTenant     = "9e8d7c6b-5a4f-4e3d-8c2b-1a0f9e8d7c6b"
	initechTenant    = "5d4c3b2a-1f0e-4d9c-8b7a-6f5e4d3c2b1a"
	unknownTenant    = "11111111-2222-4333-8444-555555555555"
)

func TestOpenBaoSuite(t *testing.T) {
	suite.Run(t, new(OpenBaoSuite))
}

type OpenBaoSuite struct {
	suite.Suite

	postgres     *postgres.PostgresContainer
	openBao      *testcontainers.DockerContainer
	postgresHost string
	postgresPort string
	settings     config.OpenBao
	root         *api.Client
}

func (this *OpenBaoSuite) SetupSuite() {
	ctx := context.Background()

	postgresContainer, err := postgres.Run(ctx,
		"postgres:18.6-alpine",
		postgres.WithDatabase("acme"),
		postgres.WithUsername(postgresUser),
		postgres.WithPassword(postgresPassword),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").WithOccurrence(2).WithStartupTimeout(60*time.Second),
		),
	)
	this.Require().NoError(err)
	this.postgres = postgresContainer

	this.postgresHost, err = postgresContainer.Host(ctx)
	this.Require().NoError(err)
	mappedPort, err := postgresContainer.MappedPort(ctx, "5432/tcp")
	this.Require().NoError(err)
	this.postgresPort = mappedPort.Port()

	adminURL, err := postgresContainer.ConnectionString(ctx, "sslmode=disable")
	this.Require().NoError(err)
	admin, err := pgxpool.New(ctx, adminURL)
	this.Require().NoError(err)
	defer admin.Close()
	for _, database := range []string{"globex", "initech"} {
		_, err = admin.Exec(ctx, "CREATE DATABASE "+database)
		this.Require().NoError(err)
	}

	openBaoContainer, err := testcontainers.Run(ctx,
		"openbao/openbao:2.7.4",
		testcontainers.WithEnv(map[string]string{
			"BAO_DEV_ROOT_TOKEN_ID":  openBaoRootToken,
			"BAO_DEV_LISTEN_ADDRESS": "0.0.0.0:8200",
		}),
		testcontainers.WithExposedPorts("8200/tcp"),
		testcontainers.WithWaitStrategy(
			wait.ForHTTP("/v1/sys/health").WithPort("8200/tcp").WithStartupTimeout(60*time.Second),
		),
	)
	this.Require().NoError(err)
	this.openBao = openBaoContainer

	address, err := openBaoContainer.PortEndpoint(ctx, "8200/tcp", "http")
	this.Require().NoError(err)

	rootConfig := api.DefaultConfig()
	rootConfig.Address = address
	this.root, err = api.NewClient(rootConfig)
	this.Require().NoError(err)
	this.root.SetToken(openBaoRootToken)

	this.Require().NoError(this.root.Sys().EnableAuthWithOptions("approle", &api.EnableAuthOptions{Type: "approle"}))
	this.Require().NoError(this.root.Sys().PutPolicy("broker-read", brokerPolicy))
	_, err = this.root.Logical().Write("auth/approle/role/broker", map[string]any{"token_policies": "broker-read", "token_ttl": "1h"})
	this.Require().NoError(err)
	role, err := this.root.Logical().Read("auth/approle/role/broker/role-id")
	this.Require().NoError(err)
	secret, err := this.root.Logical().Write("auth/approle/role/broker/secret-id", nil)
	this.Require().NoError(err)

	this.settings = config.OpenBao{Addr: address, RoleID: role.Data["role_id"].(string), SecretID: secret.Data["secret_id"].(string)}

	this.storeConnection(acmeTenant, "acme", this.postgresPort, postgresPassword)
	this.storeConnection(globexTenant, "globex", this.numericPort(), postgresPassword)
}

func (this *OpenBaoSuite) TearDownSuite() {
	ctx := context.Background()
	if this.postgres != nil {
		_ = this.postgres.Terminate(ctx)
	}
	if this.openBao != nil {
		_ = this.openBao.Terminate(ctx)
	}
}

func (this *OpenBaoSuite) TestPool_GivesEachTenantItsOwnDatabaseAndPool() {
	databases := this.newOpenBao(noMigration)

	acme, err := databases.Pool(tenant.With(context.Background(), acmeTenant))
	this.Require().NoError(err)
	globex, err := databases.Pool(tenant.With(context.Background(), globexTenant))
	this.Require().NoError(err)

	this.NotSame(acme, globex)
	this.Equal("acme", this.currentDatabase(acme))
	this.Equal("globex", this.currentDatabase(globex))
	this.EqualValues(4, acme.Config().MaxConns)
	this.EqualValues(0, acme.Config().MinConns)
}

func (this *OpenBaoSuite) TestPool_ReusesTheTenantPool() {
	databases := this.newOpenBao(noMigration)

	first, err := databases.Pool(tenant.With(context.Background(), acmeTenant))
	this.Require().NoError(err)
	second, err := databases.Pool(tenant.With(context.Background(), acmeTenant))
	this.Require().NoError(err)

	this.Same(first, second)
}

func (this *OpenBaoSuite) TestPool_ReturnsThePoolBoundToTheRequest() {
	databases := this.newOpenBao(noMigration)
	bound, err := databases.Pool(tenant.With(context.Background(), acmeTenant))
	this.Require().NoError(err)

	pool, err := databases.Pool(tenant.WithPool(context.Background(), bound))

	this.Require().NoError(err)
	this.Same(bound, pool)
}

func (this *OpenBaoSuite) TestPool_RefusesATenantWithoutASecretAsUnknown() {
	databases := this.newOpenBao(noMigration)

	_, err := databases.Pool(tenant.With(context.Background(), unknownTenant))

	this.ErrorIs(err, tenant.ErrUnknown)
}

func (this *OpenBaoSuite) TestPool_RefusesARequestWithoutATenantAsUnknown() {
	databases := this.newOpenBao(noMigration)

	_, err := databases.Pool(context.Background())

	this.ErrorIs(err, tenant.ErrUnknown)
}

func (this *OpenBaoSuite) TestPool_FailsAsUnavailableWhenOpenBaoIsUnreachable() {
	databases, err := tenancy.NewOpenBao(config.OpenBao{Addr: "http://127.0.0.1:1", RoleID: "role", SecretID: "secret"}, noMigration)
	this.Require().NoError(err)
	defer databases.Close()

	_, err = databases.Pool(tenant.With(context.Background(), acmeTenant))

	this.Require().Error(err)
	this.NotErrorIs(err, tenant.ErrUnknown)
}

func (this *OpenBaoSuite) TestPool_RunsTheFirstOpenOnceForConcurrentFirstRequests() {
	var opens atomic.Int32
	databases := this.newOpenBao(func(context.Context, *pgxpool.Pool) (int, error) {
		opens.Add(1)
		time.Sleep(200 * time.Millisecond)
		return 0, nil
	})

	var waiting sync.WaitGroup
	pools := make([]*pgxpool.Pool, 10)
	for index := range pools {
		waiting.Go(func() {
			pool, err := databases.Pool(tenant.With(context.Background(), acmeTenant))
			this.NoError(err)
			pools[index] = pool
		})
	}
	waiting.Wait()

	this.EqualValues(1, opens.Load())
	for _, pool := range pools {
		this.Same(pools[0], pool)
	}
}

func (this *OpenBaoSuite) TestPool_SwapsTheWarmPoolWhenTheFirstOpenAppliedMigrations() {
	var warm *pgxpool.Pool
	databases := this.newOpenBao(func(_ context.Context, pool *pgxpool.Pool) (int, error) {
		warm = pool
		return 3, nil
	})

	pool, err := databases.Pool(tenant.With(context.Background(), acmeTenant))

	this.Require().NoError(err)
	this.NotSame(warm, pool)
	this.Error(warm.Ping(context.Background()))
	this.NoError(pool.Ping(context.Background()))
}

func (this *OpenBaoSuite) TestPool_KeepsTheWarmPoolWhenTheFirstOpenAppliedNothing() {
	var warm *pgxpool.Pool
	databases := this.newOpenBao(func(_ context.Context, pool *pgxpool.Pool) (int, error) {
		warm = pool
		return 0, nil
	})

	pool, err := databases.Pool(tenant.With(context.Background(), acmeTenant))

	this.Require().NoError(err)
	this.Same(warm, pool)
}

func (this *OpenBaoSuite) TestPool_OpensAgainAfterAFailedFirstOpen() {
	var opens atomic.Int32
	databases := this.newOpenBao(func(context.Context, *pgxpool.Pool) (int, error) {
		if opens.Add(1) == 1 {
			return 0, errors.New("migration failed")
		}
		return 0, nil
	})

	_, err := databases.Pool(tenant.With(context.Background(), acmeTenant))
	this.Require().ErrorContains(err, "migration failed")
	this.NotErrorIs(err, tenant.ErrUnknown)

	_, err = databases.Pool(tenant.With(context.Background(), acmeTenant))
	this.NoError(err)
	this.EqualValues(2, opens.Load())
}

func (this *OpenBaoSuite) TestPool_ReadsTheSecretAgainWhenTheDatabaseRefusesThePassword() {
	this.storeConnection(initechTenant, "initech", this.postgresPort, "a-stale-password")
	databases := this.newOpenBao(noMigration)

	_, err := databases.Pool(tenant.With(context.Background(), initechTenant))
	this.Require().Error(err)

	this.storeConnection(initechTenant, "initech", this.postgresPort, postgresPassword)
	pool, err := databases.Pool(tenant.With(context.Background(), initechTenant))

	this.Require().NoError(err)
	this.Equal("initech", this.currentDatabase(pool))
}

func (this *OpenBaoSuite) TestReady_AnswersWhileOpenBaoIsUp() {
	databases := this.newOpenBao(noMigration)

	this.NoError(databases.Ready(context.Background()))
}

func (this *OpenBaoSuite) TestReady_FailsWhenOpenBaoIsUnreachable() {
	databases, err := tenancy.NewOpenBao(config.OpenBao{Addr: "http://127.0.0.1:1", RoleID: "role", SecretID: "secret"}, noMigration)
	this.Require().NoError(err)
	defer databases.Close()

	this.Error(databases.Ready(context.Background()))
}

func noMigration(context.Context, *pgxpool.Pool) (int, error) {
	return 0, nil
}

func (this *OpenBaoSuite) newOpenBao(firstOpen tenancy.FirstOpen) *tenancy.OpenBao {
	databases, err := tenancy.NewOpenBao(this.settings, firstOpen)
	this.Require().NoError(err)
	this.T().Cleanup(databases.Close)

	return databases
}

func (this *OpenBaoSuite) numericPort() any {
	port, err := strconv.Atoi(this.postgresPort)
	this.Require().NoError(err)

	return port
}

func (this *OpenBaoSuite) storeConnection(tenantID, database string, port any, password string) {
	_, err := this.root.KVv2("secret").Put(context.Background(), "tenants/"+tenantID, map[string]any{
		"host":     this.postgresHost,
		"port":     port,
		"database": database,
		"user":     postgresUser,
		"password": password,
		"sslmode":  "disable",
	})
	this.Require().NoError(err)
}

func (this *OpenBaoSuite) currentDatabase(pool *pgxpool.Pool) (database string) {
	this.Require().NoError(pool.QueryRow(context.Background(), "SELECT current_database()").Scan(&database))
	return database
}
