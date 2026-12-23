package accounts

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

const (
	keySetRefetchInterval = time.Minute
	keySetFetchTimeout    = 5 * time.Second
	keySetMaxBytes        = 1 << 20
)

var ErrKeySetUnavailable = errors.New("the accounts key set is unavailable")

type keySetError struct {
	err error
}

func (this *keySetError) Error() string {
	return this.err.Error()
}

func (this *keySetError) Is(target error) bool {
	return target == ErrKeySetUnavailable
}

type jsonWebKey struct {
	KeyType string `json:"kty"`
	Curve   string `json:"crv"`
	X       string `json:"x"`
	KeyID   string `json:"kid"`
}

type keySet struct {
	url    string
	client *http.Client
	now    func() time.Time

	mutex     sync.Mutex
	keys      map[string]ed25519.PublicKey
	fetchedAt time.Time
	fetched   bool
}

func newKeySet(url string, now func() time.Time) *keySet {
	return &keySet{url: url, client: &http.Client{Timeout: keySetFetchTimeout}, now: now}
}

func (this *keySet) key(ctx context.Context, keyID string) (ed25519.PublicKey, error) {
	this.mutex.Lock()
	defer this.mutex.Unlock()

	if key, found := this.keys[keyID]; found {
		return key, nil
	}

	if this.fetched && this.now().Sub(this.fetchedAt) < keySetRefetchInterval {
		return nil, fmt.Errorf("unknown key id %q", keyID)
	}

	keys, err := this.fetch(ctx)
	if err != nil {
		return nil, &keySetError{err: err}
	}
	this.keys, this.fetched, this.fetchedAt = keys, true, this.now()

	if key, found := this.keys[keyID]; found {
		return key, nil
	}

	return nil, fmt.Errorf("unknown key id %q", keyID)
}

func (this *keySet) fetch(ctx context.Context) (map[string]ed25519.PublicKey, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, this.url, nil)
	if err != nil {
		return nil, err
	}

	response, err := this.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("fetching the accounts key set: %w", err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetching the accounts key set: status %d", response.StatusCode)
	}

	var document struct {
		Keys []jsonWebKey `json:"keys"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, keySetMaxBytes)).Decode(&document); err != nil {
		return nil, fmt.Errorf("reading the accounts key set: %w", err)
	}

	keys := map[string]ed25519.PublicKey{}
	for _, key := range document.Keys {
		if publicKey, ok := toPublicKey(key); ok {
			keys[key.KeyID] = publicKey
		}
	}

	return keys, nil
}

func toPublicKey(key jsonWebKey) (ed25519.PublicKey, bool) {
	if key.KeyType != "OKP" || key.Curve != "Ed25519" || key.KeyID == "" {
		return nil, false
	}

	x, err := base64.RawURLEncoding.DecodeString(key.X)
	if err != nil || len(x) != ed25519.PublicKeySize {
		return nil, false
	}

	return ed25519.PublicKey(x), true
}
