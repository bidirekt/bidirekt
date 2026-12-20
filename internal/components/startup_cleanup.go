package components

import (
	"context"
	"fmt"
	"time"

	"github.com/bidirekt/bidirekt/internal/components/sessions"
	"github.com/bidirekt/bidirekt/internal/repository"
)

const startupCleanupTimeout = 5 * time.Second

func deleteExpiredCredentials(databases repository.Databases) (err error) {
	ctx, cancel := context.WithTimeout(context.Background(), startupCleanupTimeout)
	defer cancel()

	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("failed to delete expired credentials: %v", recovered)
		}
	}()

	repository.NewSessionRepository(databases).DeleteExpired(ctx, sessions.IdleLimit, sessions.AbsoluteLimit)
	repository.NewOneTimeLinkRepository(databases).DeleteUsedAndExpired(ctx)
	repository.NewAPIKeyRepository(databases).DeleteExpired(ctx)

	return nil
}
