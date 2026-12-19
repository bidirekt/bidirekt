package integration_test

import (
	"context"
	"fmt"
	"github.com/bidirekt/bidirekt/internal/components/database"
	"strings"
	"sync"
	"time"

	"github.com/bidirekt/bidirekt/internal/model"
	"github.com/bidirekt/bidirekt/internal/repository"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/tracelog"
)

const duplicatedEnvironmentName = "sandbox"

func (this *IntegrationSuite) TestEnvironmentRepository_CreateWithAnExistingName_ReturnsExistsLeavesOneRowAndRaisesNoError() {
	ctx := context.Background()

	var queryErrors []any
	config := this.Pool.Config()
	config.ConnConfig.Tracer = &tracelog.TraceLog{
		LogLevel: tracelog.LogLevelError,
		Logger: tracelog.LoggerFunc(func(_ context.Context, _ tracelog.LogLevel, _ string, data map[string]any) {
			queryErrors = append(queryErrors, data["err"])
		}),
	}
	pool, err := pgxpool.NewWithConfig(ctx, config)
	this.Require().NoError(err)
	defer pool.Close()

	repo := repository.NewEnvironmentRepository(database.NewSingle(pool))

	outcome := repo.Create(ctx, model.NewEnvironment(duplicatedEnvironmentName), "")
	this.Require().Equal(repository.EnvironmentCreated, outcome)

	outcome = repo.Create(ctx, model.NewEnvironment(duplicatedEnvironmentName), "")
	this.Equal(repository.EnvironmentExists, outcome)

	this.Equal(1, this.countRows("environments"))
	this.Empty(queryErrors)
}

type environmentRepositoryLastPositionRead struct{}

// environmentRepositoryMeeting holds each create right after it read the last position until the other create read it too, or a second passed.
type environmentRepositoryMeeting struct {
	mutex    sync.Mutex
	arrivals int
	all      chan struct{}
}

func (this *environmentRepositoryMeeting) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	if strings.Contains(data.SQL, "MAX(position)") {
		return context.WithValue(ctx, environmentRepositoryLastPositionRead{}, true)
	}

	return ctx
}

func (this *environmentRepositoryMeeting) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryEndData) {
	if ctx.Value(environmentRepositoryLastPositionRead{}) == nil {
		return
	}

	this.mutex.Lock()
	this.arrivals++
	if this.arrivals == 2 {
		close(this.all)
	}
	this.mutex.Unlock()

	select {
	case <-this.all:
	case <-time.After(time.Second):
	}
}

func (this *IntegrationSuite) TestEnvironmentRepository_ConcurrentCreatesOnAnEmptyTable_BothSucceedWithDistinctPositions() {
	ctx := context.Background()

	config := this.Pool.Config()
	config.ConnConfig.Tracer = &environmentRepositoryMeeting{all: make(chan struct{})}
	pool, err := pgxpool.NewWithConfig(ctx, config)
	this.Require().NoError(err)
	defer pool.Close()

	repo := repository.NewEnvironmentRepository(database.NewSingle(pool))

	names := []string{"dev", "staging"}
	outcomes := make([]any, len(names))
	var done sync.WaitGroup
	for index, name := range names {
		done.Go(func() {
			defer func() {
				if failure := recover(); failure != nil {
					outcomes[index] = fmt.Sprint(failure)
				}
			}()
			outcomes[index] = repo.Create(ctx, model.NewEnvironment(name), "")
		})
	}
	done.Wait()

	this.Equal([]any{repository.EnvironmentCreated, repository.EnvironmentCreated}, outcomes)

	rows, err := this.Pool.Query(ctx, `SELECT position FROM environments ORDER BY position`)
	this.Require().NoError(err)
	positions, err := pgx.CollectRows(rows, pgx.RowTo[int])
	this.Require().NoError(err)
	this.Equal([]int{1, 2}, positions)
}
