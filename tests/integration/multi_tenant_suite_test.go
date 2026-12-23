package integration_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bidirekt/bidirekt/internal"
	"github.com/bidirekt/bidirekt/internal/components"
	"github.com/bidirekt/bidirekt/internal/components/passwords"
	"github.com/bidirekt/bidirekt/internal/components/tenant"
	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/gofiber/fiber/v3"
	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/openbao/openbao/api/v2"
	"github.com/stretchr/testify/suite"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

const (
	multiTenantPublicURL       = "http://localhost:8080"
	multiTenantSigningKey      = "bXVsdGktdGVuYW50LXNpZ25pbmcta2V5LTMyLWJ5dGVz"
	multiTenantOpenBaoRoot     = "multi-tenant-root-token"
	multiTenantPostgresUser    = "tenants"
	multiTenantPostgresSecret  = "tenants-s3cr3t"
	multiTenantAcme            = "0b6f1e9c-6d2a-4c8e-9f3b-7a1d2e3f4a5b"
	multiTenantGlobex          = "9e8d7c6b-5a4f-4e3d-8c2b-1a0f9e8d7c6b"
	multiTenantWithoutDatabase = "11111111-2222-4333-8444-555555555555"
	multiTenantAdminEmail      = "admin@example.com"
	multiTenantAdminPassword   = "multi-tenant-admin-correct-horse"
	multiTenantWriterEmail     = "writer@example.com"
	multiTenantWriterPassword  = "multi-tenant-writer-correct-horse"
	multiTenantAccountsIssuer  = "http://accounts.localhost"
	multiTenantAccountsKeyID   = "multi-tenant-accounts-key"
)

func TestMultiTenantSuite(t *testing.T) {
	suite.Run(t, new(MultiTenantSuite))
}

type MultiTenantSuite struct {
	suite.Suite

	postgres     *postgres.PostgresContainer
	openBao      *testcontainers.DockerContainer
	postgresHost string
	postgresPort string
	adminURL     string
	openBaoRoot  *api.Client
	Components   *components.Components
	testCount    int
	clientIP     string
	accountsKey  ed25519.PrivateKey
	accountsKeys *httptest.Server
}

func (this *MultiTenantSuite) SetupSuite() {
	ctx := context.Background()

	postgresContainer, err := postgres.Run(ctx,
		"postgres:18.6-alpine",
		postgres.WithDatabase("tenants"),
		postgres.WithUsername(multiTenantPostgresUser),
		postgres.WithPassword(multiTenantPostgresSecret),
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

	openBaoContainer, err := testcontainers.Run(ctx,
		"openbao/openbao:2.7.4",
		testcontainers.WithEnv(map[string]string{
			"BAO_DEV_ROOT_TOKEN_ID":  multiTenantOpenBaoRoot,
			"BAO_DEV_LISTEN_ADDRESS": "0.0.0.0:8200",
		}),
		testcontainers.WithExposedPorts("8200/tcp"),
		testcontainers.WithWaitStrategy(
			wait.ForHTTP("/v1/sys/health").WithPort("8200/tcp").WithStartupTimeout(60*time.Second),
		),
	)
	this.Require().NoError(err)
	this.openBao = openBaoContainer

	openBaoAddress, err := openBaoContainer.PortEndpoint(ctx, "8200/tcp", "http")
	this.Require().NoError(err)
	rootConfig := api.DefaultConfig()
	rootConfig.Address = openBaoAddress
	this.openBaoRoot, err = api.NewClient(rootConfig)
	this.Require().NoError(err)
	this.openBaoRoot.SetToken(multiTenantOpenBaoRoot)

	this.Require().NoError(this.openBaoRoot.Sys().EnableAuthWithOptions("approle", &api.EnableAuthOptions{Type: "approle"}))
	this.Require().NoError(this.openBaoRoot.Sys().PutPolicy("broker-read", `path "secret/data/tenants/*" { capabilities = ["read"] }`))
	_, err = this.openBaoRoot.Logical().Write("auth/approle/role/broker", map[string]any{"token_policies": "broker-read", "token_ttl": "1h"})
	this.Require().NoError(err)
	role, err := this.openBaoRoot.Logical().Read("auth/approle/role/broker/role-id")
	this.Require().NoError(err)
	secret, err := this.openBaoRoot.Logical().Write("auth/approle/role/broker/secret-id", nil)
	this.Require().NoError(err)

	this.serveAccountsKeySet()

	this.createTenantDatabase(multiTenantAcme)
	this.createTenantDatabase(multiTenantGlobex)

	this.T().Setenv("BIDIREKT_TENANCY", "multi")
	this.T().Setenv("BIDIREKT_PUBLIC_URL", multiTenantPublicURL)
	this.T().Setenv("BIDIREKT_TOKEN_SIGNING_KEY", multiTenantSigningKey)
	this.T().Setenv("BIDIREKT_DATABASE_URL", "")
	this.T().Setenv("BIDIREKT_TRUSTED_PROXIES", "0.0.0.0")
	this.T().Setenv("BIDIREKT_OPENBAO_ADDR", openBaoAddress)
	this.T().Setenv("BIDIREKT_OPENBAO_ROLE_ID", role.Data["role_id"].(string))
	this.T().Setenv("BIDIREKT_OPENBAO_SECRET_ID", secret.Data["secret_id"].(string))
	this.T().Setenv("BIDIREKT_ACCOUNTS_ISSUER", multiTenantAccountsIssuer)
	this.T().Setenv("BIDIREKT_ACCOUNTS_JWKS_URL", this.accountsKeys.URL)

	this.Components, err = internal.Run()
	this.Require().NoError(err)
}

func (this *MultiTenantSuite) TearDownSuite() {
	ctx := context.Background()
	if this.Components != nil {
		this.Components.Databases.Close()
	}
	if this.accountsKeys != nil {
		this.accountsKeys.Close()
	}
	if this.postgres != nil {
		_ = this.postgres.Terminate(ctx)
	}
	if this.openBao != nil {
		_ = this.openBao.Terminate(ctx)
	}
}

func (this *MultiTenantSuite) SetupTest() {
	for _, tenantID := range []string{multiTenantAcme, multiTenantGlobex} {
		_, err := this.tenantPool(tenantID).Exec(context.Background(),
			`TRUNCATE participants, environments, contracts, sessions, one_time_links, api_keys, users, outbox_events, tenant RESTART IDENTITY CASCADE`,
		)
		this.Require().NoError(err)
	}

	this.testCount++
	this.clientIP = fmt.Sprintf("10.200.%d.%d", this.testCount>>8&255, this.testCount&255)
}

func (this *MultiTenantSuite) serveAccountsKeySet() {
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	this.Require().NoError(err)
	this.accountsKey = privateKey

	keySet, err := json.Marshal(map[string]any{"keys": []map[string]string{{
		"kty": "OKP",
		"crv": "Ed25519",
		"x":   base64.RawURLEncoding.EncodeToString(publicKey),
		"kid": multiTenantAccountsKeyID,
		"alg": "EdDSA",
		"use": "sig",
	}}})
	this.Require().NoError(err)

	this.accountsKeys = httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write(keySet)
	}))
}

func (this *MultiTenantSuite) accountsClaims(tenantID, purpose string) jwt.MapClaims {
	return jwt.MapClaims{
		"iss":     multiTenantAccountsIssuer,
		"aud":     []string{multiTenantPublicURL},
		"tenant":  tenantID,
		"purpose": purpose,
		"iat":     time.Now().Unix(),
		"exp":     time.Now().Add(5 * time.Minute).Unix(),
	}
}

func (this *MultiTenantSuite) signAccountsToken(claims jwt.MapClaims) string {
	unsigned := jwt.NewWithClaims(jwt.SigningMethodEdDSA, claims)
	unsigned.Header["kid"] = multiTenantAccountsKeyID

	token, err := unsigned.SignedString(this.accountsKey)
	this.Require().NoError(err)

	return token
}

func (this *MultiTenantSuite) accountsToken(tenantID, purpose string) string {
	return this.signAccountsToken(this.accountsClaims(tenantID, purpose))
}

func (this *MultiTenantSuite) initialPasswordToken(tenantID, email string) string {
	claims := this.accountsClaims(tenantID, "initial-password")
	claims["email"] = email

	return this.signAccountsToken(claims)
}

func tenantDatabaseName(tenantID string) string {
	return "t_" + strings.ReplaceAll(tenantID, "-", "")
}

func (this *MultiTenantSuite) createTenantDatabase(tenantID string) {
	admin, err := pgxpool.New(context.Background(), this.adminURL)
	this.Require().NoError(err)
	defer admin.Close()

	_, err = admin.Exec(context.Background(), "CREATE DATABASE "+tenantDatabaseName(tenantID))
	this.Require().NoError(err)

	this.storeTenantSecret(tenantID)
}

func (this *MultiTenantSuite) storeTenantSecret(tenantID string) {
	_, err := this.openBaoRoot.KVv2("secret").Put(context.Background(), "tenants/"+tenantID, map[string]any{
		"host":     this.postgresHost,
		"port":     this.postgresPort,
		"database": tenantDatabaseName(tenantID),
		"user":     multiTenantPostgresUser,
		"password": multiTenantPostgresSecret,
		"sslmode":  "disable",
	})
	this.Require().NoError(err)
}

func (this *MultiTenantSuite) tenantDatabaseURL(tenantID string) string {
	return fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=disable",
		multiTenantPostgresUser, multiTenantPostgresSecret, this.postgresHost, this.postgresPort, tenantDatabaseName(tenantID))
}

func (this *MultiTenantSuite) tenantPool(tenantID string) *pgxpool.Pool {
	pool, err := this.Components.Databases.Pool(tenant.With(context.Background(), tenantID))
	this.Require().NoError(err)

	return pool
}

func (this *MultiTenantSuite) countTenantRows(tenantID, query string, arguments ...any) (count int) {
	this.Require().NoError(this.tenantPool(tenantID).QueryRow(context.Background(), query, arguments...).Scan(&count))
	return count
}

func (this *MultiTenantSuite) createTenantUser(tenantID, email string, permission model.Permission, password string) (userID int64) {
	passwordHash, err := passwords.Hash(password)
	this.Require().NoError(err)

	this.Require().NoError(this.tenantPool(tenantID).QueryRow(context.Background(),
		`INSERT INTO users (email, permission, password_hash) VALUES ($1, $2, $3) RETURNING id`,
		email, permission, passwordHash,
	).Scan(&userID))

	return userID
}

func (this *MultiTenantSuite) signInBody(tenantID, email, password string) string {
	body, err := json.Marshal(map[string]string{"tenant": tenantID, "email": email, "password": password})
	this.Require().NoError(err)

	return string(body)
}

type multiTenantSignedIn struct {
	Token        string `json:"token"`
	RefreshToken string `json:"refreshToken"`
}

func (this *MultiTenantSuite) signIn(tenantID, email, password string) multiTenantSignedIn {
	status, _, body := this.post(this.Components, "/api/sign-in", "", this.signInBody(tenantID, email, password))
	this.Require().Equal(http.StatusOK, status, body)

	var signedIn multiTenantSignedIn
	this.Require().NoError(json.Unmarshal([]byte(body), &signedIn))

	return signedIn
}

func (this *MultiTenantSuite) tokenClaims(token string) map[string]any {
	parts := strings.Split(token, ".")
	this.Require().Len(parts, 3)

	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	this.Require().NoError(err)

	var claims map[string]any
	this.Require().NoError(json.Unmarshal(payload, &claims))

	return claims
}

func (this *MultiTenantSuite) jsonField(body, field string) string {
	var fields map[string]any
	this.Require().NoError(json.Unmarshal([]byte(body), &fields))

	value, _ := fields[field].(string)
	return value
}

func (this *MultiTenantSuite) post(kernel *components.Components, path, credential, body string) (status int, header http.Header, response string) {
	req := httptest.NewRequest("POST", path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	return this.send(kernel, req, credential)
}

func (this *MultiTenantSuite) get(kernel *components.Components, path, credential string) (status int, header http.Header, response string) {
	return this.send(kernel, httptest.NewRequest("GET", path, nil), credential)
}

func (this *MultiTenantSuite) send(kernel *components.Components, req *http.Request, credential string) (status int, header http.Header, response string) {
	if credential != "" {
		req.Header.Set("Authorization", "Bearer "+credential)
	}
	if req.Header.Get("X-Forwarded-For") == "" {
		req.Header.Set("X-Forwarded-For", this.clientIP)
	}

	resp, err := kernel.Server.Test(req, fiber.TestConfig{Timeout: 30 * time.Second})
	this.Require().NoError(err)
	defer func() { _ = resp.Body.Close() }()

	bytes, err := io.ReadAll(resp.Body)
	this.Require().NoError(err)

	return resp.StatusCode, resp.Header, string(bytes)
}
