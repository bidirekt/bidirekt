package integration_test

import (
	"context"
	"io/fs"
	"time"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
	"github.com/bidirekt/bidirekt/migrations"
	"github.com/bidirekt/bidirekt/pkg/migrator"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	userUUIDDatabase        = "users_uuid_backfill"
	userUUIDMigration       = "20261219120000_users_uuid.sql"
	userUUIDMigrationsTable = "public.schema_migrations"
	userUUIDPasswordHash    = "$argon2id$v=19$m=19456,t=2,p=1$c2FsdA$a2V5"
)

type migrationsBeforeUserUUID struct {
	fs.FS
}

func (this migrationsBeforeUserUUID) Open(name string) (fs.File, error) {
	if name == userUUIDMigration {
		return nil, fs.ErrNotExist
	}

	return this.FS.Open(name)
}

func (this migrationsBeforeUserUUID) ReadDir(name string) ([]fs.DirEntry, error) {
	entries, err := fs.ReadDir(this.FS, name)
	if err != nil {
		return nil, err
	}

	visible := make([]fs.DirEntry, 0, len(entries))
	for _, entry := range entries {
		if entry.Name() < userUUIDMigration {
			visible = append(visible, entry)
		}
	}

	return visible, nil
}

func (this *IntegrationSuite) TestUserUUID_ExistingUsersGetDistinctUUIDs() {
	ctx := context.Background()

	_, err := this.Pool.Exec(ctx, `DROP DATABASE IF EXISTS `+userUUIDDatabase+` WITH (FORCE)`)
	this.Require().NoError(err)
	_, err = this.Pool.Exec(ctx, `CREATE DATABASE `+userUUIDDatabase)
	this.Require().NoError(err)

	config := this.Pool.Config()
	config.ConnConfig.Database = userUUIDDatabase
	pool, err := pgxpool.NewWithConfig(ctx, config)
	this.Require().NoError(err)
	defer func() {
		pool.Close()
		_, err := this.Pool.Exec(ctx, `DROP DATABASE `+userUUIDDatabase+` WITH (FORCE)`)
		this.Require().NoError(err)
	}()

	_, err = migrator.New(pool, migrationsBeforeUserUUID{FS: migrations.FS}, userUUIDMigrationsTable).MigrateContext(ctx)
	this.Require().NoError(err)
	_, err = pool.Exec(ctx, `INSERT INTO users (email, permission) VALUES ('ana@x.com', 'read'), ('bob@x.com', 'write')`)
	this.Require().NoError(err)

	_, err = migrator.New(pool, migrations.FS, userUUIDMigrationsTable).MigrateContext(ctx)
	this.Require().NoError(err)

	var users, distinct int
	this.Require().NoError(pool.QueryRow(ctx, `SELECT count(*), count(DISTINCT uuid) FROM users`).Scan(&users, &distinct))
	this.Equal(2, users)
	this.Equal(2, distinct)
}

func (this *IntegrationSuite) TestUserUUID_CreateInvitedStoresAUUIDEveryReadReturns() {
	ctx := context.Background()
	users := repository.NewUserRepository(this.Components.Databases)
	links := repository.NewOneTimeLinkRepository(this.Components.Databases)

	user := &model.User{Email: "ana@x.com", Permission: model.PermissionRead}
	this.Require().True(users.CreateInvited(ctx, user,
		&model.OneTimeLink{TokenHash: []byte("ana-invite"), Purpose: model.LinkPurposeInvite, ExpiresAt: time.Now().Add(24 * time.Hour)},
	))

	var stored string
	this.Require().NoError(this.Pool.QueryRow(ctx, `SELECT uuid::text FROM users WHERE id = $1`, user.ID).Scan(&stored))
	this.Equal(stored, user.UUID)

	byID, found := users.FindByID(ctx, user.ID)
	this.Require().True(found)
	this.Equal(stored, byID.UUID)

	byEmail, found := users.FindByEmail(ctx, "ANA@x.com")
	this.Require().True(found)
	this.Equal(stored, byEmail.UUID)

	byUUID, found := users.FindByUUID(ctx, stored)
	this.Require().True(found)
	this.Equal(user.ID, byUUID.ID)
	this.Equal("ana@x.com", byUUID.Email)

	listed, _ := users.List(ctx, 10, 0)
	uuids := map[string]string{}
	for _, each := range listed {
		uuids[each.Email] = each.UUID
	}
	this.Equal(stored, uuids["ana@x.com"])

	_, linkUser, usable := links.FindUsable(ctx, []byte("ana-invite"))
	this.Require().True(usable)
	this.Equal(stored, linkUser.UUID)
}

func (this *IntegrationSuite) TestUserUUID_CreateAdminStoresAUUID() {
	this.deleteSuiteAdmin()
	ctx := context.Background()
	users := repository.NewUserRepository(this.Components.Databases)

	admin := &model.User{Email: "first-admin@x.com"}
	this.Require().True(users.CreateAdmin(ctx, admin, userUUIDPasswordHash))

	this.NotEmpty(admin.UUID)
	found, ok := users.FindByUUID(ctx, admin.UUID)
	this.Require().True(ok)
	this.Equal(admin.ID, found.ID)
}

func (this *IntegrationSuite) TestUserUUID_EveryUserGetsItsOwnUUID() {
	ctx := context.Background()
	users := repository.NewUserRepository(this.Components.Databases)

	ana := &model.User{Email: "ana@x.com", Permission: model.PermissionRead}
	this.Require().True(users.CreateInvited(ctx, ana,
		&model.OneTimeLink{TokenHash: []byte("ana-invite"), Purpose: model.LinkPurposeInvite, ExpiresAt: time.Now().Add(24 * time.Hour)},
	))
	bob := &model.User{Email: "bob@x.com", Permission: model.PermissionRead}
	this.Require().True(users.CreateInvited(ctx, bob,
		&model.OneTimeLink{TokenHash: []byte("bob-invite"), Purpose: model.LinkPurposeInvite, ExpiresAt: time.Now().Add(24 * time.Hour)},
	))

	this.NotEmpty(ana.UUID)
	this.NotEqual(ana.UUID, bob.UUID)
}

func (this *IntegrationSuite) TestUserUUID_FindByUUIDOfNobodyFindsNothing() {
	_, found := repository.NewUserRepository(this.Components.Databases).FindByUUID(context.Background(), "00000000-0000-4000-8000-000000000000")

	this.False(found)
}

func (this *IntegrationSuite) TestUserUUID_TheAPIKeyOwnerCarriesItsUUID() {
	ctx := context.Background()
	userID := this.createActiveUser("ana@x.com", model.PermissionWrite, "ana-correct-horse")
	keys := repository.NewAPIKeyRepository(this.Components.Databases)
	this.Require().True(keys.Create(ctx, &model.APIKey{UserID: userID, KeyHash: []byte("ana-key"), DisplayPrefix: "bdk_anakey12", Name: "ci", Permission: model.PermissionRead}))

	_, owner, found := keys.FindByHash(ctx, []byte("ana-key"))
	this.Require().True(found)

	var stored string
	this.Require().NoError(this.Pool.QueryRow(ctx, `SELECT uuid::text FROM users WHERE id = $1`, userID).Scan(&stored))
	this.Equal(stored, owner.UUID)
}
