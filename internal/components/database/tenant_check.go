package database

import (
	"context"
	"fmt"

	"github.com/bidirekt/bidirekt/internal/repository"
)

func CheckTenant(ctx context.Context, databases repository.Databases, tenantID string) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("failed to read the tenant: %v", recovered)
		}
	}()

	recorded, found := repository.NewTenantRepository(databases).Find(ctx)
	if found && recorded != tenantID {
		return fmt.Errorf("the database of tenant %s belongs to tenant %s", tenantID, recorded)
	}

	return nil
}
