package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/jackc/pgx/v5"
)

const (
	insertInvitedUserQuery = `
		INSERT INTO users
			(email, permission)
		VALUES
			($1, $2)
		RETURNING id, uuid, active, created_at, updated_at
	`

	insertTenantQuery = `
		INSERT INTO tenant
			(uuid)
		VALUES
			($1)
		ON CONFLICT DO NOTHING
	`

	insertAdminWithoutPasswordQuery = `
		INSERT INTO users
			(email, permission)
		VALUES
			($1, 'admin')
		RETURNING id, uuid, permission, password_hash, active, created_at, updated_at
	`

	setMissingPasswordHashQuery = `
		UPDATE users
		SET
			password_hash = $2,
			updated_at = now()
		WHERE
			id = $1 AND password_hash IS NULL
	`

	insertAdminQuery = `
		INSERT INTO users
			(email, permission, password_hash)
		VALUES
			($1, 'admin', $2)
		RETURNING id, uuid, permission, password_hash, active, created_at, updated_at
	`

	findUserByIDQuery = `
		SELECT
			id, uuid, email, permission, password_hash, active, created_at, updated_at
		FROM
			users
		WHERE
			id = $1
	`

	findUserByUUIDQuery = `
		SELECT
			id, uuid, email, permission, password_hash, active, created_at, updated_at
		FROM
			users
		WHERE
			uuid = $1
	`

	findUserByEmailQuery = `
		SELECT
			id, uuid, email, permission, password_hash, active, created_at, updated_at
		FROM
			users
		WHERE
			lower(email) = lower($1)
	`

	adminExistsQuery = `
		SELECT EXISTS (
			SELECT
				1
			FROM
				users
			WHERE
				permission = 'admin'
		)
	`

	listUsersQuery = `
		SELECT
			id, uuid, email, permission, password_hash, active, created_at, updated_at
		FROM
			users
		ORDER BY
			email COLLATE "C"
		LIMIT $1 OFFSET $2
	`

	countUsersQuery = `
		SELECT
			count(*)
		FROM
			users
	`

	lockUserToEditQuery = `
		SELECT
			uuid, email
		FROM
			users
		WHERE
			id = $1
		FOR UPDATE
	`

	updateUserEmailAndPermissionQuery = `
		UPDATE users
		SET
			email = $2,
			permission = $3,
			updated_at = now()
		WHERE
			id = $1
	`

	deactivateUserQuery = `
		UPDATE users
		SET
			active = false,
			updated_at = now()
		WHERE
			id = $1 AND active
		RETURNING uuid, email
	`

	reactivateUserQuery = `
		UPDATE users
		SET
			active = true,
			updated_at = now()
		WHERE
			id = $1 AND NOT active
		RETURNING uuid, email
	`

	lockUserByLinkQuery = `
		SELECT
			u.id
		FROM
			users u
		JOIN
			one_time_links l ON l.user_id = u.id
		WHERE
			l.token_hash = $1
		FOR UPDATE OF u
	`

	useLinkQuery = `
		UPDATE one_time_links
		SET
			used_at = now()
		FROM
			users
		WHERE
			one_time_links.token_hash = $1
			AND one_time_links.used_at IS NULL
			AND one_time_links.expires_at > now()
			AND users.id = one_time_links.user_id
			AND users.active
		RETURNING one_time_links.user_id
	`

	setUserPasswordHashQuery = `
		UPDATE users
		SET
			password_hash = $2,
			updated_at = now()
		WHERE
			id = $1
	`

	changeVerifiedPasswordHashQuery = `
		UPDATE users
		SET
			password_hash = $3,
			updated_at = now()
		WHERE
			id = $1 AND active AND password_hash = $2
	`

	deleteUserSessionsQuery = `
		DELETE FROM sessions
		WHERE
			user_id = $1
	`

	deleteUserAPIKeysQuery = `
		DELETE FROM api_keys
		WHERE
			user_id = $1
	`

	deleteUserOtherSessionsQuery = `
		DELETE FROM sessions
		WHERE
			user_id = $1 AND id_hash IS DISTINCT FROM $2
	`
)

type UserRepository struct {
	databases Databases
}

func NewUserRepository(databases Databases) *UserRepository {
	return &UserRepository{databases: databases}
}

func (this *UserRepository) CreateInvited(ctx context.Context, user *model.User, link *model.OneTimeLink) (created bool) {
	inTransaction(ctx, this.databases, pgx.TxOptions{}, func(tx pgx.Tx) bool {
		err := tx.QueryRow(ctx, insertInvitedUserQuery, user.Email, user.Permission).
			Scan(&user.ID, &user.UUID, &user.Active, &user.CreatedAt, &user.UpdatedAt)
		if isUniqueViolation(err) {
			return false
		}

		if err != nil {
			panic(fmt.Errorf("error inserting invited user: %w", err))
		}

		insertOutboxEvent(ctx, tx, userInvitedEvent, userEventPayload{UserUUID: user.UUID, Email: user.Email})
		insertInviteLink(ctx, tx, user, link, InviteKindInvite)

		created = true

		return true
	})

	return created
}

func (this *UserRepository) CreateAdmin(ctx context.Context, admin *model.User, passwordHash string) (created bool) {
	inTransaction(ctx, this.databases, pgx.TxOptions{}, func(tx pgx.Tx) bool {
		err := tx.QueryRow(ctx, insertAdminQuery, admin.Email, passwordHash).
			Scan(&admin.ID, &admin.UUID, &admin.Permission, &admin.PasswordHash, &admin.Active, &admin.CreatedAt, &admin.UpdatedAt)
		if isUniqueViolation(err) {
			return false
		}

		if err != nil {
			panic(fmt.Errorf("error inserting the admin: %w", err))
		}

		insertOutboxEvent(ctx, tx, userCreatedEvent, userCreatedEventPayload{
			UserUUID:   admin.UUID,
			Email:      admin.Email,
			Permission: admin.Permission,
		})

		created = true

		return true
	})

	return created
}

// CreateTenantAdmin records the tenant when its table is empty and creates its admin without a password, with the
// admin's invite link, in one transaction.
func (this *UserRepository) CreateTenantAdmin(ctx context.Context, tenantID string, admin *model.User, link *model.OneTimeLink) (created bool) {
	inTransaction(ctx, this.databases, pgx.TxOptions{}, func(tx pgx.Tx) bool {
		if _, err := tx.Exec(ctx, insertTenantQuery, tenantID); err != nil {
			panic(fmt.Errorf("error recording the tenant: %w", err))
		}

		err := tx.QueryRow(ctx, insertAdminWithoutPasswordQuery, admin.Email).
			Scan(&admin.ID, &admin.UUID, &admin.Permission, &admin.PasswordHash, &admin.Active, &admin.CreatedAt, &admin.UpdatedAt)
		if isUniqueViolation(err) {
			return false
		}

		if err != nil {
			panic(fmt.Errorf("error inserting the tenant admin: %w", err))
		}

		insertOutboxEvent(ctx, tx, userCreatedEvent, userCreatedEventPayload{
			UserUUID:   admin.UUID,
			Email:      admin.Email,
			Permission: admin.Permission,
		})
		insertInviteLink(ctx, tx, admin, link, InviteKindAccountReady)

		created = true

		return true
	})

	return created
}

func insertInviteLink(ctx context.Context, tx pgx.Tx, user *model.User, link *model.OneTimeLink, kind InviteKind) {
	link.UserID = user.ID
	if err := tx.QueryRow(ctx, insertLinkQuery, link.TokenHash, link.UserID, link.Purpose, link.ExpiresAt).Scan(&link.ID, &link.ExpiresAt); err != nil {
		panic(fmt.Errorf("error inserting invite link: %w", err))
	}

	insertOutboxEvent(ctx, tx, inviteEmailRequestedEvent, inviteEmailRequestedEventPayload{
		UserUUID: user.UUID,
		Email:    user.Email,
		LinkID:   link.ID,
		Kind:     kind,
	})
}

func (this *UserRepository) FindByID(ctx context.Context, id int64) (*model.User, bool) {
	return this.findOne(ctx, findUserByIDQuery, id)
}

func (this *UserRepository) FindByUUID(ctx context.Context, uuid string) (*model.User, bool) {
	return this.findOne(ctx, findUserByUUIDQuery, uuid)
}

func (this *UserRepository) FindByEmail(ctx context.Context, email string) (*model.User, bool) {
	return this.findOne(ctx, findUserByEmailQuery, email)
}

func (this *UserRepository) findOne(ctx context.Context, query string, arg any) (*model.User, bool) {
	rows, err := PoolOf(ctx, this.databases).Query(ctx, query, arg)
	if err != nil {
		panic(fmt.Errorf("error finding user: %w", err))
	}

	user, err := pgx.CollectExactlyOneRow(rows, scanUser)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false
	}

	if err != nil {
		panic(fmt.Errorf("error finding user: %w", err))
	}

	return user, true
}

func (this *UserRepository) AdminExists(ctx context.Context) bool {
	var exists bool
	if err := PoolOf(ctx, this.databases).QueryRow(ctx, adminExistsQuery).Scan(&exists); err != nil {
		panic(fmt.Errorf("error checking whether the admin exists: %w", err))
	}

	return exists
}

func (this *UserRepository) List(ctx context.Context, limit, offset int) (users []*model.User, total int) {
	inTransaction(ctx, this.databases, readOnlySnapshot, func(tx pgx.Tx) bool {
		if err := tx.QueryRow(ctx, countUsersQuery).Scan(&total); err != nil {
			panic(fmt.Errorf("error counting users: %w", err))
		}

		rows, err := tx.Query(ctx, listUsersQuery, limit, offset)
		if err != nil {
			panic(fmt.Errorf("error listing users: %w", err))
		}

		users, err = pgx.AppendRows(make([]*model.User, 0), rows, scanUser)
		if err != nil {
			panic(fmt.Errorf("error listing users: %w", err))
		}

		return true
	})

	return users, total
}

func (this *UserRepository) UpdateEmailAndPermission(
	ctx context.Context,
	id int64,
	email string,
	permission model.Permission,
) (updated, conflict bool) {
	inTransaction(ctx, this.databases, pgx.TxOptions{}, func(tx pgx.Tx) bool {
		var userUUID, previousEmail string
		err := tx.QueryRow(ctx, lockUserToEditQuery, id).Scan(&userUUID, &previousEmail)
		if errors.Is(err, pgx.ErrNoRows) {
			return false
		}

		if err != nil {
			panic(fmt.Errorf("error locking user: %w", err))
		}

		_, err = tx.Exec(ctx, updateUserEmailAndPermissionQuery, id, email, permission)
		if isUniqueViolation(err) {
			conflict = true
			return false
		}

		if err != nil {
			panic(fmt.Errorf("error updating user: %w", err))
		}

		if email != previousEmail {
			insertOutboxEvent(ctx, tx, userEmailChangedEvent, userEmailChangedEventPayload{
				UserUUID:      userUUID,
				Email:         email,
				PreviousEmail: previousEmail,
			})
		}

		updated = true

		return true
	})

	return updated, conflict
}

func (this *UserRepository) Deactivate(ctx context.Context, id int64) (changed bool) {
	inTransaction(ctx, this.databases, pgx.TxOptions{}, func(tx pgx.Tx) bool {
		var event userEventPayload
		err := tx.QueryRow(ctx, deactivateUserQuery, id).Scan(&event.UserUUID, &event.Email)
		if errors.Is(err, pgx.ErrNoRows) {
			return false
		}

		if err != nil {
			panic(fmt.Errorf("error deactivating user: %w", err))
		}

		if _, err := tx.Exec(ctx, deleteUserSessionsQuery, id); err != nil {
			panic(fmt.Errorf("error deleting user sessions: %w", err))
		}

		if _, err := tx.Exec(ctx, deleteUserAPIKeysQuery, id); err != nil {
			panic(fmt.Errorf("error deleting user API keys: %w", err))
		}

		if _, err := tx.Exec(ctx, deleteOpenLinkQuery, id); err != nil {
			panic(fmt.Errorf("error deleting user open link: %w", err))
		}

		insertOutboxEvent(ctx, tx, userDeactivatedEvent, event)

		changed = true

		return true
	})

	return changed
}

func (this *UserRepository) Reactivate(ctx context.Context, id int64) (changed bool) {
	inTransaction(ctx, this.databases, pgx.TxOptions{}, func(tx pgx.Tx) bool {
		var event userEventPayload
		err := tx.QueryRow(ctx, reactivateUserQuery, id).Scan(&event.UserUUID, &event.Email)
		if errors.Is(err, pgx.ErrNoRows) {
			return false
		}

		if err != nil {
			panic(fmt.Errorf("error reactivating user: %w", err))
		}

		insertOutboxEvent(ctx, tx, userReactivatedEvent, event)

		changed = true

		return true
	})

	return changed
}

func (this *UserRepository) SetPasswordWithLink(ctx context.Context, tokenHash []byte, passwordHash string) (set bool) {
	inTransaction(ctx, this.databases, pgx.TxOptions{}, func(tx pgx.Tx) bool {
		// the user row is locked before the link, as every writer of users, sessions and links does, so they never deadlock
		var userID int64
		err := tx.QueryRow(ctx, lockUserByLinkQuery, tokenHash).Scan(&userID)
		if errors.Is(err, pgx.ErrNoRows) {
			return false
		}

		if err != nil {
			panic(fmt.Errorf("error locking link user: %w", err))
		}

		err = tx.QueryRow(ctx, useLinkQuery, tokenHash).Scan(&userID)
		if errors.Is(err, pgx.ErrNoRows) {
			return false
		}

		if err != nil {
			panic(fmt.Errorf("error using link: %w", err))
		}

		if _, err := tx.Exec(ctx, setUserPasswordHashQuery, userID, passwordHash); err != nil {
			panic(fmt.Errorf("error setting user password: %w", err))
		}

		if _, err := tx.Exec(ctx, deleteUserSessionsQuery, userID); err != nil {
			panic(fmt.Errorf("error deleting user sessions: %w", err))
		}

		set = true

		return true
	})

	return set
}

// SetInitialPassword sets the password of a user who has none and deletes the user's open links.
func (this *UserRepository) SetInitialPassword(ctx context.Context, userID int64, passwordHash string) (set bool) {
	inTransaction(ctx, this.databases, pgx.TxOptions{}, func(tx pgx.Tx) bool {
		tag, err := tx.Exec(ctx, setMissingPasswordHashQuery, userID, passwordHash)
		if err != nil {
			panic(fmt.Errorf("error setting the initial password: %w", err))
		}

		if tag.RowsAffected() == 0 {
			return false
		}

		var deletedUsable bool
		if err := tx.QueryRow(ctx, deleteOpenLinkQuery, userID).Scan(&deletedUsable); err != nil {
			panic(fmt.Errorf("error deleting user open links: %w", err))
		}

		set = true

		return true
	})

	return set
}

// ChangePasswordKeepingSession ends every session of the user but keptSessionIDHash; a nil one keeps none.
func (this *UserRepository) ChangePasswordKeepingSession(
	ctx context.Context,
	userID int64,
	verifiedPasswordHash string,
	newPasswordHash string,
	keptSessionIDHash []byte,
) (changed bool) {
	inTransaction(ctx, this.databases, pgx.TxOptions{}, func(tx pgx.Tx) bool {
		tag, err := tx.Exec(ctx, changeVerifiedPasswordHashQuery, userID, verifiedPasswordHash, newPasswordHash)
		if err != nil {
			panic(fmt.Errorf("error changing user password: %w", err))
		}

		if tag.RowsAffected() == 0 {
			return false
		}

		if _, err := tx.Exec(ctx, deleteUserOtherSessionsQuery, userID, keptSessionIDHash); err != nil {
			panic(fmt.Errorf("error deleting user other sessions: %w", err))
		}

		if _, err := tx.Exec(ctx, deleteOpenLinkQuery, userID); err != nil {
			panic(fmt.Errorf("error deleting user open link: %w", err))
		}

		changed = true

		return true
	})

	return changed
}

func scanUser(row pgx.CollectableRow) (*model.User, error) {
	user := &model.User{}
	err := row.Scan(userScanTargets(user)...)
	return user, err
}

func userScanTargets(user *model.User) []any {
	return []any{
		&user.ID,
		&user.UUID,
		&user.Email,
		&user.Permission,
		&user.PasswordHash,
		&user.Active,
		&user.CreatedAt,
		&user.UpdatedAt,
	}
}
