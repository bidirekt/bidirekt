package tenancy_test

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bidirekt/bidirekt/internal/components/config"
	"github.com/bidirekt/bidirekt/internal/components/tenancy"
	"github.com/bidirekt/bidirekt/internal/components/tenant"
	"github.com/jackc/pgx/v5/pgconn"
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
	cachedTenant     = "2c3d4e5f-6a7b-4c8d-9e0f-1a2b3c4d5e6f"
	rotatingTenant   = "7e6d5c4b-3a29-4180-9f7e-6d5c4b3a2918"
	lateTenant       = "3f2e1d0c-9b8a-4766-8554-4433221100ff"
	rotatingUser     = "rotating"
	rotatingFirst    = "rotating-first-s3cr3t"
	rotatingSecond   = "rotating-second-s3cr3t"
	loginUses        = 10
)

type fakeClock struct {
	mutex sync.Mutex
	now   time.Time
	ticks chan time.Time
}

func newFakeClock() *fakeClock {
	return &fakeClock{now: time.Now(), ticks: make(chan time.Time)}
}

func (this *fakeClock) Now() time.Time {
	this.mutex.Lock()
	defer this.mutex.Unlock()

	return this.now
}

func (this *fakeClock) Every(time.Duration) (<-chan time.Time, func()) {
	return this.ticks, func() {}
}

func (this *fakeClock) advance(by time.Duration) {
	this.mutex.Lock()
	defer this.mutex.Unlock()

	this.now = this.now.Add(by)
}

// sweep returns once the registry has swept at the current time: the second tick is only taken after the first sweep.
func (this *fakeClock) sweep() {
	this.ticks <- this.Now()
	this.ticks <- this.Now()
}

func TestOpenBaoSuite(t *testing.T) {
	suite.Run(t, new(OpenBaoSuite))
}

type OpenBaoSuite struct {
	suite.Suite

	postgres     *postgres.PostgresContainer
	openBao      *testcontainers.DockerContainer
	postgresHost string
	postgresPort string
	adminURL     string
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

	this.adminURL, err = postgresContainer.ConnectionString(ctx, "sslmode=disable")
	this.Require().NoError(err)
	for _, statement := range []string{
		"CREATE DATABASE globex",
		"CREATE DATABASE initech",
		"CREATE ROLE " + rotatingUser + " LOGIN PASSWORD '" + rotatingFirst + "'",
		"CREATE DATABASE rotating OWNER " + rotatingUser,
	} {
		this.adminExec(statement)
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

	for name, options := range map[string]map[string]any{
		"renewing": {"token_policies": "broker-read", "token_ttl": "1h"},
		"batch":    {"token_policies": "broker-read", "token_ttl": "1h", "token_type": "batch"},
	} {
		_, err = this.root.Logical().Write("auth/approle/role/"+name, options)
		this.Require().NoError(err)
	}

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
	databases := this.newOpenBao(func(context.Context, string, *pgxpool.Pool) (int, error) {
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

func (this *OpenBaoSuite) TestPool_FinishesTheFirstOpenWhenTheRequestIsCancelled() {
	started, release := make(chan struct{}), make(chan struct{})
	var opens atomic.Int32
	var preparationErr error
	databases := this.newOpenBao(func(ctx context.Context, _ string, _ *pgxpool.Pool) (int, error) {
		opens.Add(1)
		close(started)
		<-release
		preparationErr = ctx.Err()
		return 0, preparationErr
	})

	requestCtx, cancel := context.WithCancel(tenant.With(context.Background(), acmeTenant))
	cancelled := make(chan error, 1)
	go func() {
		_, err := databases.Pool(requestCtx)
		cancelled <- err
	}()
	<-started
	cancel()
	close(release)
	<-cancelled

	pool, err := databases.Pool(tenant.With(context.Background(), acmeTenant))

	this.Require().NoError(err)
	this.NoError(preparationErr)
	this.NoError(pool.Ping(context.Background()))
	this.EqualValues(1, opens.Load())
}

func (this *OpenBaoSuite) TestPool_HandsTheTenantToTheDatabasePreparation() {
	var prepared string
	databases := this.newOpenBao(func(_ context.Context, tenantID string, _ *pgxpool.Pool) (int, error) {
		prepared = tenantID
		return 0, nil
	})

	_, err := databases.Pool(tenant.With(context.Background(), acmeTenant))

	this.Require().NoError(err)
	this.Equal(acmeTenant, prepared)
}

func (this *OpenBaoSuite) TestPool_SwapsTheWarmPoolWhenTheFirstOpenAppliedMigrations() {
	var warm *pgxpool.Pool
	databases := this.newOpenBao(func(_ context.Context, _ string, pool *pgxpool.Pool) (int, error) {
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
	databases := this.newOpenBao(func(_ context.Context, _ string, pool *pgxpool.Pool) (int, error) {
		warm = pool
		return 0, nil
	})

	pool, err := databases.Pool(tenant.With(context.Background(), acmeTenant))

	this.Require().NoError(err)
	this.Same(warm, pool)
}

func (this *OpenBaoSuite) TestPool_OpensAgainAfterAFailedFirstOpen() {
	var opens atomic.Int32
	databases := this.newOpenBao(func(context.Context, string, *pgxpool.Pool) (int, error) {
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

func (this *OpenBaoSuite) TestPool_ReadsNoOpenBaoEnvironmentVariable() {
	this.T().Setenv("BAO_AGENT_ADDR", "http://127.0.0.1:1")
	this.T().Setenv("VAULT_NAMESPACE", "elsewhere")
	databases := this.newOpenBao(noMigration)

	pool, err := databases.Pool(tenant.With(context.Background(), acmeTenant))

	this.Require().NoError(err)
	this.Equal("acme", this.currentDatabase(pool))
}

func (this *OpenBaoSuite) TestPool_OpensANewPoolWhenTheDatabaseChangedTheWarmPoolsPassword() {
	this.adminExec("ALTER ROLE " + rotatingUser + " PASSWORD '" + rotatingFirst + "'")
	this.storeConnectionAs(rotatingTenant, "rotating", this.postgresPort, rotatingUser, rotatingFirst)
	databases := this.newOpenBao(noMigration)
	warm, err := databases.Pool(tenant.With(context.Background(), rotatingTenant))
	this.Require().NoError(err)
	held, err := warm.Acquire(context.Background())
	this.Require().NoError(err)
	defer held.Release()

	this.adminExec("ALTER ROLE " + rotatingUser + " PASSWORD '" + rotatingSecond + "'")
	this.storeConnectionAs(rotatingTenant, "rotating", this.postgresPort, rotatingUser, rotatingSecond)
	_, err = warm.Exec(context.Background(), "SELECT 1")
	var postgresErr *pgconn.PgError
	this.Require().ErrorAs(err, &postgresErr)
	this.Equal("28P01", postgresErr.Code)

	pool, err := databases.Pool(tenant.With(context.Background(), rotatingTenant))

	this.Require().NoError(err)
	this.NotSame(warm, pool)
	this.Equal("rotating", this.currentDatabase(pool))
}

func (this *OpenBaoSuite) TestPool_ClosesAPoolIdleForThirtyMinutes() {
	clock := newFakeClock()
	databases := this.newOpenBaoOn(clock, this.settings)
	pool, err := databases.Pool(tenant.With(context.Background(), acmeTenant))
	this.Require().NoError(err)

	clock.advance(29 * time.Minute)
	clock.sweep()
	this.NoError(pool.Ping(context.Background()))

	clock.advance(time.Minute)
	clock.sweep()
	this.Error(pool.Ping(context.Background()))

	reopened, err := databases.Pool(tenant.With(context.Background(), acmeTenant))
	this.Require().NoError(err)
	this.NotSame(pool, reopened)
}

func (this *OpenBaoSuite) TestPool_KeepsAnIdlePoolThatHoldsAnAcquiredConnection() {
	clock := newFakeClock()
	databases := this.newOpenBaoOn(clock, this.settings)
	pool, err := databases.Pool(tenant.With(context.Background(), acmeTenant))
	this.Require().NoError(err)
	held, err := pool.Acquire(context.Background())
	this.Require().NoError(err)
	defer held.Release()

	clock.advance(31 * time.Minute)
	clock.sweep()

	this.NoError(held.Ping(context.Background()))
	this.NoError(pool.Ping(context.Background()))
	again, err := databases.Pool(tenant.With(context.Background(), acmeTenant))
	this.Require().NoError(err)
	this.Same(pool, again)
}

func (this *OpenBaoSuite) TestPool_ServesTheSecretFromCacheForFiveMinutes() {
	this.storeConnection(cachedTenant, "acme", this.postgresPort, postgresPassword)
	clock := newFakeClock()
	databases := this.newOpenBaoOn(clock, this.settings)
	first, err := databases.Pool(tenant.With(context.Background(), cachedTenant))
	this.Require().NoError(err)

	this.storeConnection(cachedTenant, "globex", this.postgresPort, postgresPassword)
	clock.advance(5*time.Minute - time.Second)
	cached, err := databases.Pool(tenant.With(context.Background(), cachedTenant))
	this.Require().NoError(err)
	this.Same(first, cached)
	this.Equal("acme", this.currentDatabase(cached))

	clock.advance(time.Second)
	read, err := databases.Pool(tenant.With(context.Background(), cachedTenant))
	this.Require().NoError(err)
	this.NotSame(first, read)
	this.Equal("globex", this.currentDatabase(read))
}

func (this *OpenBaoSuite) TestPool_RefusesAnUnknownTenantFromCacheForOneMinute() {
	clock := newFakeClock()
	databases := this.newOpenBaoOn(clock, this.settings)
	_, err := databases.Pool(tenant.With(context.Background(), lateTenant))
	this.Require().ErrorIs(err, tenant.ErrUnknown)

	this.storeConnection(lateTenant, "acme", this.postgresPort, postgresPassword)
	clock.advance(time.Minute - time.Second)
	_, err = databases.Pool(tenant.With(context.Background(), lateTenant))
	this.Require().ErrorIs(err, tenant.ErrUnknown)

	clock.advance(time.Second)
	pool, err := databases.Pool(tenant.With(context.Background(), lateTenant))
	this.Require().NoError(err)
	this.Equal("acme", this.currentDatabase(pool))
}

func (this *OpenBaoSuite) TestSecrets_TheSweepEvictsUnknownTenantsAfterAMinuteAndKnownOnesAfterFiveMinutes() {
	clock := newFakeClock()
	databases := this.newOpenBaoOn(clock, this.settings)
	_, err := databases.Pool(tenant.With(context.Background(), acmeTenant))
	this.Require().NoError(err)
	_, err = databases.Pool(tenant.With(context.Background(), unknownTenant))
	this.Require().ErrorIs(err, tenant.ErrUnknown)
	this.Require().Equal(2, databases.CachedTenants())

	clock.advance(time.Minute - time.Second)
	clock.sweep()
	this.Equal(2, databases.CachedTenants())

	clock.advance(time.Second)
	clock.sweep()
	this.Equal(1, databases.CachedTenants())

	clock.advance(4*time.Minute - time.Second)
	clock.sweep()
	this.Equal(1, databases.CachedTenants())

	clock.advance(time.Second)
	clock.sweep()
	this.Equal(0, databases.CachedTenants())
}

func (this *OpenBaoSuite) TestSecrets_RenewsTheAppRoleTokenHalfwayThroughItsLease() {
	settings := this.limitedLoginSettings("renewing")
	clock := newFakeClock()
	databases := this.newOpenBaoOn(clock, settings)
	_, err := databases.Pool(tenant.With(context.Background(), acmeTenant))
	this.Require().NoError(err)
	this.Equal(loginUses-1, this.loginUsesLeft("renewing", settings.SecretID))

	clock.advance(31 * time.Minute)
	_, err = databases.Pool(tenant.With(context.Background(), acmeTenant))
	this.Require().NoError(err)

	this.Equal(loginUses-1, this.loginUsesLeft("renewing", settings.SecretID))
	renewed := this.tokensOfRole("renewing")
	this.Require().Len(renewed, 1)
	this.NotNil(renewed[0]["last_renewal_time"])
}

func (this *OpenBaoSuite) TestSecrets_LogsInAgainHalfwayThroughTheLeaseOfATokenThatCannotBeRenewed() {
	settings := this.limitedLoginSettings("batch")
	clock := newFakeClock()
	databases := this.newOpenBaoOn(clock, settings)
	_, err := databases.Pool(tenant.With(context.Background(), acmeTenant))
	this.Require().NoError(err)

	clock.advance(6 * time.Minute)
	_, err = databases.Pool(tenant.With(context.Background(), acmeTenant))
	this.Require().NoError(err)
	this.Equal(loginUses-1, this.loginUsesLeft("batch", settings.SecretID))

	clock.advance(25 * time.Minute)
	_, err = databases.Pool(tenant.With(context.Background(), acmeTenant))
	this.Require().NoError(err)
	this.Equal(loginUses-2, this.loginUsesLeft("batch", settings.SecretID))
}

func (this *OpenBaoSuite) adminExec(statement string) {
	admin, err := pgxpool.New(context.Background(), this.adminURL)
	this.Require().NoError(err)
	defer admin.Close()

	_, err = admin.Exec(context.Background(), statement)
	this.Require().NoError(err)
}

func (this *OpenBaoSuite) limitedLoginSettings(role string) config.OpenBao {
	roleID, err := this.root.Logical().Read("auth/approle/role/" + role + "/role-id")
	this.Require().NoError(err)
	secretID, err := this.root.Logical().Write("auth/approle/role/"+role+"/secret-id", map[string]any{"num_uses": loginUses})
	this.Require().NoError(err)

	return config.OpenBao{Addr: this.settings.Addr, RoleID: roleID.Data["role_id"].(string), SecretID: secretID.Data["secret_id"].(string)}
}

func (this *OpenBaoSuite) loginUsesLeft(role, secretID string) int {
	lookup, err := this.root.Logical().Write("auth/approle/role/"+role+"/secret-id/lookup", map[string]any{"secret_id": secretID})
	this.Require().NoError(err)
	left, err := lookup.Data["secret_id_num_uses"].(json.Number).Int64()
	this.Require().NoError(err)

	return int(left)
}

func (this *OpenBaoSuite) tokensOfRole(role string) (tokens []map[string]any) {
	accessors, err := this.root.Logical().List("auth/token/accessors")
	this.Require().NoError(err)
	for _, accessor := range accessors.Data["keys"].([]any) {
		lookup, err := this.root.Logical().Write("auth/token/lookup-accessor", map[string]any{"accessor": accessor})
		this.Require().NoError(err)
		if meta, _ := lookup.Data["meta"].(map[string]any); meta["role_name"] == role {
			tokens = append(tokens, lookup.Data)
		}
	}

	return tokens
}

func noMigration(context.Context, string, *pgxpool.Pool) (int, error) {
	return 0, nil
}

func (this *OpenBaoSuite) newOpenBaoOn(clock tenancy.Clock, settings config.OpenBao) *tenancy.OpenBao {
	databases, err := tenancy.NewOpenBaoWithClock(settings, noMigration, clock)
	this.Require().NoError(err)
	this.T().Cleanup(databases.Close)

	return databases
}

func (this *OpenBaoSuite) newOpenBao(prepareDatabase tenancy.PrepareDatabase) *tenancy.OpenBao {
	databases, err := tenancy.NewOpenBao(this.settings, prepareDatabase)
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
	this.storeConnectionAs(tenantID, database, port, postgresUser, password)
}

func (this *OpenBaoSuite) storeConnectionAs(tenantID, database string, port any, user, password string) {
	_, err := this.root.KVv2("secret").Put(context.Background(), "tenants/"+tenantID, map[string]any{
		"host":     this.postgresHost,
		"port":     port,
		"database": database,
		"user":     user,
		"password": password,
		"sslmode":  "disable",
	})
	this.Require().NoError(err)
}

func (this *OpenBaoSuite) currentDatabase(pool *pgxpool.Pool) (database string) {
	this.Require().NoError(pool.QueryRow(context.Background(), "SELECT current_database()").Scan(&database))
	return database
}
