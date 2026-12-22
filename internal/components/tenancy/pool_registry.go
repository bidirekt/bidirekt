package tenancy

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	idlePoolLifetime  = 30 * time.Minute
	idlePoolSweep     = time.Minute
	invalidPassword   = "28P01"
	invalidAuthorizer = "28000"
)

type PrepareDatabase func(ctx context.Context, tenantID string, pool *pgxpool.Pool) (applied int, err error)

type tenantPool struct {
	connection connection
	opened     chan struct{}
	pool       *pgxpool.Pool
	err        error
	lastUsed   time.Time
}

type poolRegistry struct {
	clock           Clock
	prepareDatabase PrepareDatabase
	forget          func(tenantID string)
	evictStale      func(now time.Time)

	mutex   sync.Mutex
	current map[string]*tenantPool
	retired []*tenantPool

	stop    chan struct{}
	stopped chan struct{}
}

func newPoolRegistry(prepareDatabase PrepareDatabase, clock Clock, forget func(tenantID string), evictStale func(now time.Time)) *poolRegistry {
	registry := &poolRegistry{
		clock:           clock,
		prepareDatabase: prepareDatabase,
		forget:          forget,
		evictStale:      evictStale,
		current:         map[string]*tenantPool{},
		stop:            make(chan struct{}),
		stopped:         make(chan struct{}),
	}
	go registry.sweepEvery(idlePoolSweep)

	return registry
}

func (this *poolRegistry) poolFor(ctx context.Context, tenantID string, connection connection) (*pgxpool.Pool, error) {
	this.mutex.Lock()
	entry, found := this.current[tenantID]
	if found && entry.connection != connection {
		this.retireLocked(tenantID)
		found = false
	}
	if !found {
		entry = &tenantPool{connection: connection, opened: make(chan struct{})}
		this.current[tenantID] = entry
	}
	entry.lastUsed = this.clock.Now()
	this.mutex.Unlock()

	if !found {
		this.open(ctx, tenantID, entry)
	}

	select {
	case <-entry.opened:
		return entry.pool, entry.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (this *poolRegistry) open(ctx context.Context, tenantID string, entry *tenantPool) {
	pool, err := this.openPool(context.WithoutCancel(ctx), tenantID, entry)
	if err != nil {
		err = fmt.Errorf("failed to open the database of tenant %s: %w", tenantID, err)
	}

	this.mutex.Lock()
	entry.pool, entry.err = pool, err
	if err != nil && this.current[tenantID] == entry {
		delete(this.current, tenantID)
	}
	this.mutex.Unlock()

	close(entry.opened)
}

func (this *poolRegistry) openPool(ctx context.Context, tenantID string, entry *tenantPool) (*pgxpool.Pool, error) {
	poolConfig, err := entry.connection.toPoolConfig(func() { this.authFailed(tenantID, entry) })
	if err != nil {
		return nil, err
	}

	warm, err := pgxpool.NewWithConfig(ctx, poolConfig.Copy())
	if err != nil {
		return nil, err
	}

	if err := warm.Ping(ctx); err != nil {
		warm.Close()
		return nil, err
	}

	applied, err := this.prepareDatabase(ctx, tenantID, warm)
	if err != nil {
		warm.Close()
		return nil, err
	}

	if applied == 0 {
		return warm, nil
	}

	warm.Close()

	return pgxpool.NewWithConfig(ctx, poolConfig)
}

func (this *poolRegistry) retire(tenantID string) {
	this.mutex.Lock()
	defer this.mutex.Unlock()

	this.retireLocked(tenantID)
}

func (this *poolRegistry) authFailed(tenantID string, entry *tenantPool) {
	this.mutex.Lock()
	retiring := isOpened(entry) && this.current[tenantID] == entry
	if retiring {
		this.retireLocked(tenantID)
	}
	this.mutex.Unlock()

	if retiring {
		this.forget(tenantID)
	}
}

func (this *poolRegistry) retireLocked(tenantID string) {
	if entry, found := this.current[tenantID]; found {
		delete(this.current, tenantID)
		this.retired = append(this.retired, entry)
	}
}

func (this *poolRegistry) sweepEvery(interval time.Duration) {
	defer close(this.stopped)

	ticks, stop := this.clock.Every(interval)
	defer stop()

	for {
		select {
		case <-ticks:
			now := this.clock.Now()
			for _, pool := range this.takeIdle(now) {
				pool.Close()
			}
			this.evictStale(now)
		case <-this.stop:
			return
		}
	}
}

func (this *poolRegistry) takeIdle(now time.Time) (idle []*pgxpool.Pool) {
	this.mutex.Lock()
	defer this.mutex.Unlock()

	for tenantID, entry := range this.current {
		if isIdle(entry, now) {
			delete(this.current, tenantID)
			idle = append(idle, entry.pool)
		}
	}

	kept := this.retired[:0]
	for _, entry := range this.retired {
		switch {
		case !isOpened(entry):
			kept = append(kept, entry)
		case entry.pool == nil:
		case isIdle(entry, now):
			idle = append(idle, entry.pool)
		default:
			kept = append(kept, entry)
		}
	}
	this.retired = kept

	return idle
}

func isOpened(entry *tenantPool) bool {
	select {
	case <-entry.opened:
		return true
	default:
		return false
	}
}

func isIdle(entry *tenantPool, now time.Time) bool {
	return isOpened(entry) && entry.pool != nil && now.Sub(entry.lastUsed) >= idlePoolLifetime && entry.pool.Stat().AcquiredConns() == 0
}

func (this *poolRegistry) close() {
	close(this.stop)
	<-this.stopped

	this.mutex.Lock()
	defer this.mutex.Unlock()

	for _, entry := range append(this.retired, mapValues(this.current)...) {
		if isOpened(entry) && entry.pool != nil {
			entry.pool.Close()
		}
	}
	this.current = map[string]*tenantPool{}
	this.retired = nil
}

func mapValues(entries map[string]*tenantPool) (values []*tenantPool) {
	for _, entry := range entries {
		values = append(values, entry)
	}

	return values
}

func isAuthenticationFailure(err error) bool {
	var postgresErr *pgconn.PgError

	return errors.As(err, &postgresErr) && (postgresErr.Code == invalidPassword || postgresErr.Code == invalidAuthorizer)
}
