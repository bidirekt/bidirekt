package tenancy

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/bidirekt/bidirekt/internal/components/config"
	"github.com/bidirekt/bidirekt/internal/components/tenant"
	"github.com/openbao/openbao/api/v2"
)

const (
	kvMount              = "secret"
	tenantSecretPrefix   = "tenants/"
	appRoleLoginPath     = "auth/approle/login"
	openBaoTimeout       = 5 * time.Second
	openBaoMaxRetries    = 1
	secretCacheLifetime  = 5 * time.Minute
	unknownCacheLifetime = time.Minute
)

type cachedConnection struct {
	connection connection
	unknown    bool
	readAt     time.Time
}

func (this cachedConnection) isFreshAt(now time.Time) bool {
	lifetime := secretCacheLifetime
	if this.unknown {
		lifetime = unknownCacheLifetime
	}

	return now.Sub(this.readAt) < lifetime
}

type secretStore struct {
	clock    Clock
	client   *api.Client
	roleID   string
	secretID string

	loginMutex sync.Mutex
	loggedIn   bool
	loginLease time.Duration
	renewable  bool
	renewAt    time.Time

	cacheMutex sync.Mutex
	cache      map[string]cachedConnection
}

func newSecretStore(settings config.OpenBao, clock Clock) (*secretStore, error) {
	clientConfig := api.NewConfig()
	if clientConfig.Error != nil {
		return nil, fmt.Errorf("failed to configure the OpenBao client: %w", clientConfig.Error)
	}
	clientConfig.Address = settings.Addr
	clientConfig.Timeout = openBaoTimeout
	clientConfig.MaxRetries = openBaoMaxRetries

	client, err := api.NewClient(clientConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create the OpenBao client: %w", err)
	}
	client.ClearToken()

	return &secretStore{clock: clock, client: client, roleID: settings.RoleID, secretID: settings.SecretID, cache: map[string]cachedConnection{}}, nil
}

func (this *secretStore) connection(ctx context.Context, tenantID string) (connection, error) {
	this.cacheMutex.Lock()
	cached, found := this.cache[tenantID]
	this.cacheMutex.Unlock()
	if found && cached.isFreshAt(this.clock.Now()) {
		if cached.unknown {
			return connection{}, tenant.ErrUnknown
		}
		return cached.connection, nil
	}

	read, err := this.read(ctx, tenantID)
	unknown := errors.Is(err, tenant.ErrUnknown)
	if err != nil && !unknown {
		return connection{}, err
	}

	this.cacheMutex.Lock()
	this.cache[tenantID] = cachedConnection{connection: read, unknown: unknown, readAt: this.clock.Now()}
	this.cacheMutex.Unlock()

	return read, err
}

func (this *secretStore) forget(tenantID string) {
	this.cacheMutex.Lock()
	defer this.cacheMutex.Unlock()

	delete(this.cache, tenantID)
}

func (this *secretStore) cachedTenants() int {
	this.cacheMutex.Lock()
	defer this.cacheMutex.Unlock()

	return len(this.cache)
}

func (this *secretStore) evictStale(now time.Time) {
	this.cacheMutex.Lock()
	defer this.cacheMutex.Unlock()

	for tenantID, cached := range this.cache {
		if !cached.isFreshAt(now) {
			delete(this.cache, tenantID)
		}
	}
}

func (this *secretStore) read(ctx context.Context, tenantID string) (connection, error) {
	if err := this.logIn(ctx); err != nil {
		return connection{}, err
	}

	secret, err := this.client.KVv2(kvMount).Get(ctx, tenantSecretPrefix+tenantID)
	if errors.Is(err, api.ErrSecretNotFound) {
		return connection{}, tenant.ErrUnknown
	}
	if err != nil {
		this.logOut()
		return connection{}, fmt.Errorf("failed to read the database of tenant %s from OpenBao: %w", tenantID, err)
	}

	read, err := connectionFromSecretData(secret.Data)
	if err != nil {
		return connection{}, fmt.Errorf("the database of tenant %s in OpenBao: %w", tenantID, err)
	}

	return read, nil
}

func (this *secretStore) logIn(ctx context.Context) error {
	this.loginMutex.Lock()
	defer this.loginMutex.Unlock()

	if this.loggedIn && (this.renewAt.IsZero() || this.clock.Now().Before(this.renewAt)) {
		return nil
	}

	if this.loggedIn && this.renewable && this.renew(ctx) {
		return nil
	}

	this.client.ClearToken()
	this.loggedIn = false
	secret, err := this.client.Logical().WriteWithContext(ctx, appRoleLoginPath, map[string]any{
		"role_id":   this.roleID,
		"secret_id": this.secretID,
	})
	if err != nil {
		return fmt.Errorf("failed to log in to OpenBao with AppRole: %w", err)
	}
	if secret == nil || secret.Auth == nil || secret.Auth.ClientToken == "" {
		return errors.New("failed to log in to OpenBao with AppRole: the answer has no token")
	}

	this.client.SetToken(secret.Auth.ClientToken)
	this.loggedIn = true
	this.loginLease = time.Duration(secret.Auth.LeaseDuration) * time.Second
	this.schedule(secret.Auth)

	return nil
}

func (this *secretStore) renew(ctx context.Context) bool {
	secret, err := this.client.Auth().Token().RenewSelfWithContext(ctx, 0)
	if err != nil || secret == nil || secret.Auth == nil || time.Duration(secret.Auth.LeaseDuration)*time.Second < this.loginLease {
		return false
	}

	this.schedule(secret.Auth)

	return true
}

func (this *secretStore) schedule(auth *api.SecretAuth) {
	this.renewable = auth.Renewable
	this.renewAt = time.Time{}
	if lease := time.Duration(auth.LeaseDuration) * time.Second; lease > 0 {
		this.renewAt = this.clock.Now().Add(lease / 2)
	}
}

func (this *secretStore) logOut() {
	this.loginMutex.Lock()
	defer this.loginMutex.Unlock()

	this.loggedIn = false
}

func (this *secretStore) ready(ctx context.Context) error {
	health, err := this.client.Sys().HealthWithContext(ctx)
	if err != nil {
		return err
	}

	if !health.Initialized || health.Sealed {
		return errors.New("OpenBao is not initialized or sealed")
	}

	return nil
}
