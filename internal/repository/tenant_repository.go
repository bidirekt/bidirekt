package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

const findTenantQuery = `
	SELECT
		uuid::text
	FROM
		tenant
`

type TenantRepository struct {
	databases Databases
}

func NewTenantRepository(databases Databases) *TenantRepository {
	return &TenantRepository{databases: databases}
}

func (this *TenantRepository) Find(ctx context.Context) (tenantID string, found bool) {
	err := PoolOf(ctx, this.databases).QueryRow(ctx, findTenantQuery).Scan(&tenantID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false
	}

	if err != nil {
		panic(fmt.Errorf("error reading the tenant: %w", err))
	}

	return tenantID, true
}
