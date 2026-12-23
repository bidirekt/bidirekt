package database

import (
	"context"
	"fmt"
	"time"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
)

const expiredCredentialsCleanupTimeout = 5 * time.Second

func DeleteExpiredCredentials(databases repository.Databases) (err error) {
	ctx, cancel := context.WithTimeout(context.Background(), expiredCredentialsCleanupTimeout)
	defer cancel()

	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("failed to delete expired credentials: %v", recovered)
		}
	}()

	repository.NewSessionRepository(databases).DeleteExpired(ctx, model.SessionIdleLimit, model.SessionAbsoluteLimit)
	repository.NewOneTimeLinkRepository(databases).DeleteUsedAndExpired(ctx)
	repository.NewAPIKeyRepository(databases).DeleteExpired(ctx)

	return nil
}
