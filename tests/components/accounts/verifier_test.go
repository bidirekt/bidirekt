package accounts_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bidirekt/bidirekt/internal/components/accounts"
	"github.com/bidirekt/bidirekt/internal/components/config"
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	verifierIssuer   = "https://accounts.example.com"
	verifierAudience = "https://broker.example.com"
	verifierTenant   = "0b6f1e9c-6d2a-4c8e-9f3b-7a1d2e3f4a5b"
	verifierKeyID    = "accounts-key"
	verifierEmail    = "owner@acme.com"
)

type verifierKeySet struct {
	mutex   sync.Mutex
	keys    map[string]ed25519.PublicKey
	fetches atomic.Int32
	failing atomic.Bool
}

func (this *verifierKeySet) put(keyID string, key ed25519.PublicKey) {
	this.mutex.Lock()
	defer this.mutex.Unlock()

	this.keys[keyID] = key
}

func (this *verifierKeySet) ServeHTTP(writer http.ResponseWriter, _ *http.Request) {
	this.fetches.Add(1)
	if this.failing.Load() {
		writer.WriteHeader(http.StatusInternalServerError)
		return
	}

	this.mutex.Lock()
	defer this.mutex.Unlock()

	keys := []map[string]string{}
	for keyID, key := range this.keys {
		keys = append(keys, map[string]string{
			"kty": "OKP", "crv": "Ed25519", "x": base64.RawURLEncoding.EncodeToString(key), "kid": keyID, "alg": "EdDSA", "use": "sig",
		})
	}
	_ = json.NewEncoder(writer).Encode(map[string]any{"keys": keys})
}

type verifierClock struct {
	mutex sync.Mutex
	now   time.Time
}

func (this *verifierClock) Now() time.Time {
	this.mutex.Lock()
	defer this.mutex.Unlock()

	return this.now
}

func (this *verifierClock) advance(duration time.Duration) {
	this.mutex.Lock()
	defer this.mutex.Unlock()

	this.now = this.now.Add(duration)
}

type verifierFixture struct {
	verifier   *accounts.Verifier
	keySet     *verifierKeySet
	clock      *verifierClock
	privateKey ed25519.PrivateKey
}

func newVerifierFixture(t *testing.T) verifierFixture {
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)

	keySet := &verifierKeySet{keys: map[string]ed25519.PublicKey{verifierKeyID: publicKey}}
	server := httptest.NewServer(keySet)
	t.Cleanup(server.Close)

	clock := &verifierClock{now: time.Now()}
	verifier := accounts.NewVerifier(config.Accounts{Issuer: verifierIssuer, JWKSURL: server.URL}, verifierAudience, clock.Now)

	return verifierFixture{verifier: verifier, keySet: keySet, clock: clock, privateKey: privateKey}
}

func verifierClaims() jwt.MapClaims {
	return jwt.MapClaims{
		"iss":     verifierIssuer,
		"aud":     []string{verifierAudience},
		"tenant":  verifierTenant,
		"purpose": "initial-password",
		"email":   verifierEmail,
		"iat":     time.Now().Unix(),
		"exp":     time.Now().Add(5 * time.Minute).Unix(),
	}
}

func signVerifierToken(t *testing.T, key ed25519.PrivateKey, keyID string, claims jwt.MapClaims) string {
	unsigned := jwt.NewWithClaims(jwt.SigningMethodEdDSA, claims)
	unsigned.Header["kid"] = keyID

	token, err := unsigned.SignedString(key)
	require.NoError(t, err)

	return token
}

func TestVerify_AcceptsAnAccountsTokenAndReadsItsPrincipal(t *testing.T) {
	fixture := newVerifierFixture(t)

	principal, err := fixture.verifier.Verify(context.Background(), signVerifierToken(t, fixture.privateKey, verifierKeyID, verifierClaims()))

	require.NoError(t, err)
	assert.Equal(t, accounts.Principal{Tenant: verifierTenant, Purpose: accounts.PurposeInitialPassword, Email: verifierEmail}, principal)
}

func TestVerify_AcceptsTheAudienceAsAString(t *testing.T) {
	fixture := newVerifierFixture(t)
	claims := verifierClaims()
	claims["aud"] = verifierAudience

	_, err := fixture.verifier.Verify(context.Background(), signVerifierToken(t, fixture.privateKey, verifierKeyID, claims))

	assert.NoError(t, err)
}

func TestVerify_RefusesATokenWithAWrongClaim(t *testing.T) {
	for name, change := range map[string]func(jwt.MapClaims){
		"issuer":               func(claims jwt.MapClaims) { claims["iss"] = "https://other.example.com" },
		"audience":             func(claims jwt.MapClaims) { claims["aud"] = []string{verifierAudience + "/api"} },
		"expired":              func(claims jwt.MapClaims) { claims["exp"] = time.Now().Add(-time.Minute).Unix() },
		"no expiry":            func(claims jwt.MapClaims) { delete(claims, "exp") },
		"tenant not a UUID":    func(claims jwt.MapClaims) { claims["tenant"] = "acme" },
		"no tenant":            func(claims jwt.MapClaims) { delete(claims, "tenant") },
		"tenant not a string":  func(claims jwt.MapClaims) { claims["tenant"] = 42 },
		"purpose not a string": func(claims jwt.MapClaims) { claims["purpose"] = true },
	} {
		t.Run(name, func(t *testing.T) {
			fixture := newVerifierFixture(t)
			claims := verifierClaims()
			change(claims)

			_, err := fixture.verifier.Verify(context.Background(), signVerifierToken(t, fixture.privateKey, verifierKeyID, claims))

			assert.Error(t, err)
		})
	}
}

func TestVerify_RefusesABadSignature(t *testing.T) {
	fixture := newVerifierFixture(t)
	_, otherKey, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)

	_, err = fixture.verifier.Verify(context.Background(), signVerifierToken(t, otherKey, verifierKeyID, verifierClaims()))

	assert.Error(t, err)
}

func TestVerify_RefusesAnotherAlgorithm(t *testing.T) {
	fixture := newVerifierFixture(t)
	unsigned := jwt.NewWithClaims(jwt.SigningMethodHS256, verifierClaims())
	unsigned.Header["kid"] = verifierKeyID
	token, err := unsigned.SignedString([]byte("a-shared-secret-of-thirty-two-b!"))
	require.NoError(t, err)

	_, err = fixture.verifier.Verify(context.Background(), token)

	assert.Error(t, err)
}

func TestVerify_RefusesAnUnknownKeyID(t *testing.T) {
	fixture := newVerifierFixture(t)

	_, err := fixture.verifier.Verify(context.Background(), signVerifierToken(t, fixture.privateKey, "unknown-key", verifierClaims()))

	assert.Error(t, err)
}

func TestVerify_FetchesTheKeySetOnceForKnownKeys(t *testing.T) {
	fixture := newVerifierFixture(t)

	for range 3 {
		_, err := fixture.verifier.Verify(context.Background(), signVerifierToken(t, fixture.privateKey, verifierKeyID, verifierClaims()))
		require.NoError(t, err)
	}

	assert.EqualValues(t, 1, fixture.keySet.fetches.Load())
}

func TestVerify_FetchesTheKeySetAgainForAnUnknownKeyAtMostOnceAMinute(t *testing.T) {
	fixture := newVerifierFixture(t)
	_, err := fixture.verifier.Verify(context.Background(), signVerifierToken(t, fixture.privateKey, verifierKeyID, verifierClaims()))
	require.NoError(t, err)

	newPublicKey, newPrivateKey, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	fixture.keySet.put("new-key", newPublicKey)
	newToken := signVerifierToken(t, newPrivateKey, "new-key", verifierClaims())

	fixture.clock.advance(30 * time.Second)
	_, err = fixture.verifier.Verify(context.Background(), newToken)
	assert.Error(t, err)
	assert.EqualValues(t, 1, fixture.keySet.fetches.Load())

	fixture.clock.advance(30 * time.Second)
	_, err = fixture.verifier.Verify(context.Background(), newToken)
	assert.NoError(t, err)
	assert.EqualValues(t, 2, fixture.keySet.fetches.Load())

	_, err = fixture.verifier.Verify(context.Background(), signVerifierToken(t, newPrivateKey, "still-unknown", verifierClaims()))
	assert.Error(t, err)
	assert.EqualValues(t, 2, fixture.keySet.fetches.Load())
}

func TestVerify_RefusesEveryTokenWhileTheKeySetIsUnreachable(t *testing.T) {
	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	verifier := accounts.NewVerifier(config.Accounts{Issuer: verifierIssuer, JWKSURL: "http://127.0.0.1:1/jwks.json"}, verifierAudience, time.Now)

	_, err = verifier.Verify(context.Background(), signVerifierToken(t, privateKey, verifierKeyID, verifierClaims()))

	assert.ErrorIs(t, err, accounts.ErrKeySetUnavailable)
}

func TestVerify_FetchesAgainRightAfterAFailedFetch(t *testing.T) {
	fixture := newVerifierFixture(t)
	token := signVerifierToken(t, fixture.privateKey, verifierKeyID, verifierClaims())
	fixture.keySet.failing.Store(true)

	_, err := fixture.verifier.Verify(context.Background(), token)
	require.ErrorIs(t, err, accounts.ErrKeySetUnavailable)

	fixture.keySet.failing.Store(false)
	_, err = fixture.verifier.Verify(context.Background(), token)

	assert.NoError(t, err)
	assert.EqualValues(t, 2, fixture.keySet.fetches.Load())
}

func TestVerify_RefusesAnUnverifiableTokenWithoutBlamingTheKeySet(t *testing.T) {
	fixture := newVerifierFixture(t)
	_, otherKey, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)

	for name, token := range map[string]string{
		"unknown key id": signVerifierToken(t, fixture.privateKey, "unknown-key", verifierClaims()),
		"bad signature":  signVerifierToken(t, otherKey, verifierKeyID, verifierClaims()),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := fixture.verifier.Verify(context.Background(), token)

			assert.Error(t, err)
			assert.NotErrorIs(t, err, accounts.ErrKeySetUnavailable)
		})
	}
}
