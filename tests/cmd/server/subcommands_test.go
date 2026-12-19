package server_test

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"net"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bidirekt/bidirekt/internal/components/passwords"
	"github.com/bidirekt/bidirekt/internal/components/tokens"
	"github.com/bidirekt/bidirekt/migrations"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/suite"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

const (
	subcommandsAdminEmail    = "owner@acme.com"
	subcommandsAdminPassword = "owner-correct-horse"
	subcommandsExitLinkGone  = 3
)

func TestSubcommandsSuite(t *testing.T) {
	suite.Run(t, new(SubcommandsSuite))
}

type SubcommandsSuite struct {
	suite.Suite

	container   *postgres.PostgresContainer
	adminPool   *pgxpool.Pool
	binary      string
	testCount   int
	databaseURL string
	pool        *pgxpool.Pool
}

type subcommandResult struct {
	exitCode int
	stdout   string
	stderr   string
}

func (this *SubcommandsSuite) SetupSuite() {
	ctx := context.Background()

	this.binary = filepath.Join(this.T().TempDir(), "broker")
	build := exec.Command("go", "build", "-o", this.binary, "github.com/bidirekt/bidirekt/cmd/server")
	output, err := build.CombinedOutput()
	this.Require().NoError(err, string(output))

	container, err := postgres.Run(ctx,
		"postgres:18.6-alpine",
		postgres.WithDatabase("subcommands"),
		postgres.WithUsername("subcommands"),
		postgres.WithPassword("s3cr3t"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(60*time.Second),
		),
	)
	this.Require().NoError(err)
	this.container = container

	this.adminPool, err = pgxpool.New(ctx, this.urlOf("subcommands"))
	this.Require().NoError(err)
}

func (this *SubcommandsSuite) urlOf(database string) string {
	url, err := this.container.ConnectionString(context.Background(), "sslmode=disable")
	this.Require().NoError(err)

	return strings.Replace(url, "/subcommands?", "/"+database+"?", 1)
}

func (this *SubcommandsSuite) createDatabase(database string) (url string) {
	_, err := this.adminPool.Exec(context.Background(), `CREATE DATABASE `+database)
	this.Require().NoError(err)

	return this.urlOf(database)
}

func (this *SubcommandsSuite) TearDownSuite() {
	if this.adminPool != nil {
		this.adminPool.Close()
	}
	if this.container != nil {
		_ = this.container.Terminate(context.Background())
	}
}

func (this *SubcommandsSuite) SetupTest() {
	this.testCount++
	this.databaseURL = this.createDatabase(fmt.Sprintf("subcommands_%d", this.testCount))

	var err error
	this.pool, err = pgxpool.New(context.Background(), this.databaseURL)
	this.Require().NoError(err)
}

func (this *SubcommandsSuite) TearDownTest() {
	this.pool.Close()
}

func (this *SubcommandsSuite) run(environment []string, stdin string, arguments ...string) subcommandResult {
	var stdout, stderr bytes.Buffer
	command := exec.Command(this.binary, arguments...)
	command.Env = environment
	command.Stdin = strings.NewReader(stdin)
	command.Stdout = &stdout
	command.Stderr = &stderr

	err := command.Run()
	if err != nil {
		var exitError *exec.ExitError
		this.Require().ErrorAs(err, &exitError)
	}

	return subcommandResult{exitCode: command.ProcessState.ExitCode(), stdout: stdout.String(), stderr: stderr.String()}
}

func (this *SubcommandsSuite) databaseEnvironment() []string {
	return []string{"BIDIREKT_DATABASE_URL=" + this.databaseURL, "BIDIREKT_DATABASE_CONNECT_RETRIES=1"}
}

func (this *SubcommandsSuite) migrate() {
	result := this.run(this.databaseEnvironment(), "", "migrate")
	this.Require().Equal(0, result.exitCode, result.stderr)
}

func (this *SubcommandsSuite) closedPortURL() string {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	this.Require().NoError(err)
	address := listener.Addr().String()
	this.Require().NoError(listener.Close())

	return "postgres://broker:s3cr3t@" + address + "/broker?sslmode=disable"
}

func (this *SubcommandsSuite) embeddedMigrations() []string {
	names, err := fs.Glob(migrations.FS, "*.sql")
	this.Require().NoError(err)

	return names
}

func (this *SubcommandsSuite) appliedMigrations() []string {
	var applied []string
	rows, err := this.pool.Query(context.Background(), `SELECT migration FROM public.schema_migrations ORDER BY migration`)
	this.Require().NoError(err)
	defer rows.Close()
	for rows.Next() {
		var name string
		this.Require().NoError(rows.Scan(&name))
		applied = append(applied, name)
	}
	this.Require().NoError(rows.Err())

	return applied
}

func (this *SubcommandsSuite) count(query string, arguments ...any) int {
	var count int
	this.Require().NoError(this.pool.QueryRow(context.Background(), query, arguments...).Scan(&count))

	return count
}

func (this *SubcommandsSuite) passwordHash() string {
	hash, err := passwords.Hash(subcommandsAdminPassword)
	this.Require().NoError(err)

	return hash
}

func (this *SubcommandsSuite) createAdmin(email string) subcommandResult {
	return this.run(this.databaseEnvironment(), this.passwordHash()+"\n", "create-admin", "--email", email)
}

func (this *SubcommandsSuite) insertLink(tokenHash []byte, expiresAt time.Time) (linkID int64) {
	ctx := context.Background()

	var userID int64
	this.Require().NoError(this.pool.QueryRow(ctx,
		`INSERT INTO users (email, permission) VALUES ($1, 'read') RETURNING id`, fmt.Sprintf("%x@acme.com", tokenHash[:4]),
	).Scan(&userID))
	this.Require().NoError(this.pool.QueryRow(ctx,
		`INSERT INTO one_time_links (token_hash, user_id, purpose, expires_at) VALUES ($1, $2, 'invite', $3) RETURNING id`,
		tokenHash, userID, expiresAt,
	).Scan(&linkID))

	return linkID
}

func (this *SubcommandsSuite) TestMigrate_AppliesEveryEmbeddedMigrationWithOnlyTheDatabaseVariables() {
	result := this.run(this.databaseEnvironment(), "", "migrate")

	this.Equal(0, result.exitCode, result.stderr)
	this.Empty(result.stdout)
	this.Equal(this.embeddedMigrations(), this.appliedMigrations())
}

func (this *SubcommandsSuite) TestMigrate_IgnoresTheTenancyMode() {
	result := this.run(append(this.databaseEnvironment(), "BIDIREKT_TENANCY=multi"), "", "migrate")

	this.Equal(0, result.exitCode, result.stderr)
	this.Equal(this.embeddedMigrations(), this.appliedMigrations())
}

func (this *SubcommandsSuite) TestMigrate_RunsAgainWithoutChanges() {
	this.migrate()

	result := this.run(this.databaseEnvironment(), "", "migrate")

	this.Equal(0, result.exitCode, result.stderr)
	this.Equal(this.embeddedMigrations(), this.appliedMigrations())
}

func (this *SubcommandsSuite) TestMigrate_WithoutTheDatabaseURLFails() {
	result := this.run(nil, "", "migrate")

	this.NotEqual(0, result.exitCode)
	this.Contains(result.stderr, "BIDIREKT_DATABASE_URL is required")
}

func (this *SubcommandsSuite) TestMigrate_InvalidConnectRetriesFails() {
	result := this.run([]string{"BIDIREKT_DATABASE_URL=" + this.databaseURL, "BIDIREKT_DATABASE_CONNECT_RETRIES=0"}, "", "migrate")

	this.NotEqual(0, result.exitCode)
	this.Contains(result.stderr, "BIDIREKT_DATABASE_CONNECT_RETRIES must be a positive integer")
}

func (this *SubcommandsSuite) TestMigrate_UnreachableDatabaseFails() {
	result := this.run([]string{"BIDIREKT_DATABASE_URL=" + this.closedPortURL(), "BIDIREKT_DATABASE_CONNECT_RETRIES=1"}, "", "migrate")

	this.NotEqual(0, result.exitCode)
	this.Contains(result.stderr, "database not ready")
}

func (this *SubcommandsSuite) TestCreateAdmin_CreatesTheAdminWithANewUUIDAndAUserCreatedEvent() {
	this.migrate()
	hash := this.passwordHash()

	result := this.run(this.databaseEnvironment(), hash+"\n", "create-admin", "--email", subcommandsAdminEmail)

	this.Require().Equal(0, result.exitCode, result.stderr)
	var uuid, permission, storedHash string
	this.Require().NoError(this.pool.QueryRow(context.Background(),
		`SELECT uuid::text, permission, password_hash FROM users WHERE email = $1`, subcommandsAdminEmail,
	).Scan(&uuid, &permission, &storedHash))
	this.Equal("admin", permission)
	this.Equal(hash, storedHash)
	this.True(passwords.Verify(subcommandsAdminPassword, storedHash))

	var eventType string
	var payload []byte
	this.Require().NoError(this.pool.QueryRow(context.Background(),
		`SELECT type, payload FROM outbox_events`,
	).Scan(&eventType, &payload))
	this.Equal("user_created", eventType)
	this.JSONEq(fmt.Sprintf(`{"userUuid":%q,"email":%q,"permission":"admin"}`, uuid, subcommandsAdminEmail), string(payload))
}

func (this *SubcommandsSuite) TestCreateAdmin_SameEmailAgainExitsZeroWithoutChange() {
	this.migrate()
	this.Require().Equal(0, this.createAdmin(subcommandsAdminEmail).exitCode)
	var before string
	this.Require().NoError(this.pool.QueryRow(context.Background(),
		`SELECT row_to_json(users)::text FROM users`,
	).Scan(&before))

	result := this.createAdmin(subcommandsAdminEmail)

	this.Equal(0, result.exitCode, result.stderr)
	var after string
	this.Require().NoError(this.pool.QueryRow(context.Background(),
		`SELECT row_to_json(users)::text FROM users`,
	).Scan(&after))
	this.Equal(before, after)
	this.Equal(1, this.count(`SELECT count(*) FROM outbox_events`))
}

func (this *SubcommandsSuite) TestCreateAdmin_AnotherAdminFails() {
	this.migrate()
	this.Require().Equal(0, this.createAdmin(subcommandsAdminEmail).exitCode)

	result := this.createAdmin("other@acme.com")

	this.NotEqual(0, result.exitCode)
	this.Contains(result.stderr, "another admin already exists")
	this.Equal(1, this.count(`SELECT count(*) FROM users`))
	this.Equal(1, this.count(`SELECT count(*) FROM outbox_events`))
}

func (this *SubcommandsSuite) TestCreateAdmin_StdinThatIsNotAnArgon2idPHCStringFails() {
	this.migrate()

	for name, stdin := range map[string]string{
		"empty":       "",
		"plain text":  subcommandsAdminPassword,
		"bcrypt":      "$2a$12$R9h/cIPz0gi.URNNX3kh2OPST9/PgBkqquzi.Ss7KIUgO2t0jWMUW",
		"argon2i":     strings.Replace(this.passwordHash(), "$argon2id$", "$argon2i$", 1),
		"missing key": strings.Join(strings.Split(this.passwordHash(), "$")[:5], "$"),
	} {
		result := this.run(this.databaseEnvironment(), stdin, "create-admin", "--email", subcommandsAdminEmail)

		this.NotEqual(0, result.exitCode, name)
		this.Contains(result.stderr, "not an argon2id PHC string", name)
	}
	this.Equal(0, this.count(`SELECT count(*) FROM users`))
}

func (this *SubcommandsSuite) TestCreateAdmin_InvalidEmailFails() {
	this.migrate()

	result := this.createAdmin("not-an-email")

	this.NotEqual(0, result.exitCode)
	this.Contains(result.stderr, "--email is not a valid email address")
	this.Equal(0, this.count(`SELECT count(*) FROM users`))
}

func (this *SubcommandsSuite) TestCreateAdmin_WithoutEmailFails() {
	result := this.run(this.databaseEnvironment(), this.passwordHash(), "create-admin")

	this.NotEqual(0, result.exitCode)
	this.Contains(result.stderr, "--email is required")
}

func (this *SubcommandsSuite) TestCreateAdmin_UnreachableDatabaseFails() {
	environment := []string{"BIDIREKT_DATABASE_URL=" + this.closedPortURL(), "BIDIREKT_DATABASE_CONNECT_RETRIES=1"}

	result := this.run(environment, this.passwordHash(), "create-admin", "--email", subcommandsAdminEmail)

	this.NotEqual(0, result.exitCode)
	this.Contains(result.stderr, "database not ready")
}

func (this *SubcommandsSuite) TestIssueLink_UsableLinkPrintsOnlyANewTokenAndRetiresTheOldOne() {
	this.migrate()
	oldHash := tokens.Hash("old-token")
	expiresAt := time.Now().Add(time.Hour).Truncate(time.Microsecond)
	linkID := this.insertLink(oldHash, expiresAt)

	result := this.run(this.databaseEnvironment(), "", "issue-link", fmt.Sprint(linkID))

	this.Require().Equal(0, result.exitCode, result.stderr)
	token := strings.TrimSuffix(result.stdout, "\n")
	this.Regexp(`^[A-Za-z0-9_-]+$`, token)
	var storedHash []byte
	var storedExpiresAt time.Time
	this.Require().NoError(this.pool.QueryRow(context.Background(),
		`SELECT token_hash, expires_at FROM one_time_links WHERE id = $1`, linkID,
	).Scan(&storedHash, &storedExpiresAt))
	this.Equal(tokens.Hash(token), storedHash)
	this.True(expiresAt.Equal(storedExpiresAt))
	this.Equal(0, this.count(`SELECT count(*) FROM one_time_links WHERE token_hash = $1`, oldHash))
	this.Equal(0, this.count(`SELECT count(*) FROM outbox_events`))
}

func (this *SubcommandsSuite) TestIssueLink_EachRunReplacesTheTokenAgain() {
	this.migrate()
	linkID := this.insertLink(tokens.Hash("old-token"), time.Now().Add(time.Hour))

	first := this.run(this.databaseEnvironment(), "", "issue-link", fmt.Sprint(linkID))
	second := this.run(this.databaseEnvironment(), "", "issue-link", fmt.Sprint(linkID))

	this.Require().Equal(0, first.exitCode, first.stderr)
	this.Require().Equal(0, second.exitCode, second.stderr)
	this.NotEqual(first.stdout, second.stdout)
	this.Equal(0, this.count(`SELECT count(*) FROM one_time_links WHERE token_hash = $1`, tokens.Hash(strings.TrimSpace(first.stdout))))
	this.Equal(1, this.count(`SELECT count(*) FROM one_time_links WHERE token_hash = $1`, tokens.Hash(strings.TrimSpace(second.stdout))))
}

func (this *SubcommandsSuite) TestIssueLink_GoneUsedOrExpiredLinkExitsThree() {
	this.migrate()
	usedID := this.insertLink(tokens.Hash("used-token"), time.Now().Add(time.Hour))
	_, err := this.pool.Exec(context.Background(), `UPDATE one_time_links SET used_at = now() WHERE id = $1`, usedID)
	this.Require().NoError(err)
	expiredID := this.insertLink(tokens.Hash("expired-token"), time.Now().Add(-time.Minute))

	for name, linkID := range map[string]int64{"gone": 999999, "used": usedID, "expired": expiredID} {
		result := this.run(this.databaseEnvironment(), "", "issue-link", fmt.Sprint(linkID))

		this.Equal(subcommandsExitLinkGone, result.exitCode, name)
		this.Empty(result.stdout, name)
		this.Contains(result.stderr, "gone, used or expired", name)
	}
	this.Equal(1, this.count(`SELECT count(*) FROM one_time_links WHERE token_hash = $1`, tokens.Hash("used-token")))
	this.Equal(1, this.count(`SELECT count(*) FROM one_time_links WHERE token_hash = $1`, tokens.Hash("expired-token")))
}

func (this *SubcommandsSuite) TestIssueLink_OtherFailuresExitOne() {
	this.migrate()

	for name, run := range map[string]func() subcommandResult{
		"no link id":      func() subcommandResult { return this.run(this.databaseEnvironment(), "", "issue-link") },
		"non-numeric id":  func() subcommandResult { return this.run(this.databaseEnvironment(), "", "issue-link", "abc") },
		"two link ids":    func() subcommandResult { return this.run(this.databaseEnvironment(), "", "issue-link", "1", "2") },
		"no database url": func() subcommandResult { return this.run(nil, "", "issue-link", "1") },
		"unreachable": func() subcommandResult {
			return this.run([]string{"BIDIREKT_DATABASE_URL=" + this.closedPortURL(), "BIDIREKT_DATABASE_CONNECT_RETRIES=1"}, "", "issue-link", "1")
		},
		"not migrated yet": func() subcommandResult { return this.runAgainstAnEmptyDatabase("issue-link", "1") },
	} {
		result := run()

		this.Equal(1, result.exitCode, name)
		this.Empty(result.stdout, name)
		this.NotEmpty(result.stderr, name)
	}
}

func (this *SubcommandsSuite) runAgainstAnEmptyDatabase(arguments ...string) subcommandResult {
	url := this.createDatabase(fmt.Sprintf("subcommands_%d_empty", this.testCount))

	return this.run([]string{"BIDIREKT_DATABASE_URL=" + url, "BIDIREKT_DATABASE_CONNECT_RETRIES=1"}, "", arguments...)
}

func (this *SubcommandsSuite) TestCreateAdmin_ConcurrentRunsWithDifferentEmailsCreateOneAdmin() {
	this.migrate()

	hash := this.passwordHash()
	environment := this.databaseEnvironment()
	results := make(chan int, 2)
	for _, email := range []string{subcommandsAdminEmail, "other@acme.com"} {
		go func() {
			command := exec.Command(this.binary, "create-admin", "--email", email)
			command.Env = environment
			command.Stdin = strings.NewReader(hash)
			_ = command.Run()
			results <- command.ProcessState.ExitCode()
		}()
	}
	exitCodes := []int{<-results, <-results}

	this.ElementsMatch([]int{0, 1}, exitCodes)
	this.Equal(1, this.count(`SELECT count(*) FROM users WHERE permission = 'admin'`))
	this.Equal(1, this.count(`SELECT count(*) FROM outbox_events`))
}
