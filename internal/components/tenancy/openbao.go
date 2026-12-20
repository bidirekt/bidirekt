package tenancy

import (
	"context"
	"errors"

	"github.com/bidirekt/bidirekt/internal/components/config"
	"github.com/bidirekt/bidirekt/internal/components/tenant"
	"github.com/jackc/pgx/v5/pgxpool"
)

type OpenBao struct {
	secrets *secretStore
	pools   *poolRegistry
}

func NewOpenBao(settings config.OpenBao, firstOpen FirstOpen) (*OpenBao, error) {
	return NewOpenBaoWithClock(settings, firstOpen, systemClock{})
}

func NewOpenBaoWithClock(settings config.OpenBao, firstOpen FirstOpen, clock Clock) (*OpenBao, error) {
	secrets, err := newSecretStore(settings, clock)
	if err != nil {
		return nil, err
	}

	return &OpenBao{secrets: secrets, pools: newPoolRegistry(firstOpen, clock)}, nil
}

func (this *OpenBao) Pool(ctx context.Context) (*pgxpool.Pool, error) {
	if pool, found := tenant.PoolFrom(ctx); found {
		return pool, nil
	}

	tenantID := tenant.From(ctx)
	if !tenant.IsID(tenantID) {
		return nil, tenant.ErrUnknown
	}

	pool, err := this.poolFor(ctx, tenantID)
	if err == nil && authenticates(ctx, pool) {
		return pool, nil
	}
	if err != nil && !isAuthenticationFailure(err) {
		return nil, err
	}

	this.secrets.forget(tenantID)
	this.pools.retire(tenantID)

	return this.poolFor(ctx, tenantID)
}

// authenticates is false only when the pool cannot open a connection with its password, as after the database changed it.
func authenticates(ctx context.Context, pool *pgxpool.Pool) bool {
	connection, err := pool.Acquire(ctx)
	if err != nil {
		return !isAuthenticationFailure(err)
	}
	connection.Release()

	return true
}

func (this *OpenBao) poolFor(ctx context.Context, tenantID string) (*pgxpool.Pool, error) {
	connection, err := this.secrets.connection(ctx, tenantID)
	if errors.Is(err, tenant.ErrUnknown) {
		this.pools.retire(tenantID)
	}
	if err != nil {
		return nil, err
	}

	return this.pools.poolFor(ctx, tenantID, connection)
}

func (this *OpenBao) Ready(ctx context.Context) error {
	return this.secrets.ready(ctx)
}

func (this *OpenBao) Close() {
	this.pools.close()
}
