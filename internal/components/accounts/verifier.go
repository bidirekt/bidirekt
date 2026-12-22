package accounts

import (
	"context"
	"errors"
	"time"

	"github.com/bidirekt/bidirekt/internal/components/config"
	"github.com/bidirekt/bidirekt/internal/components/tenant"
	"github.com/golang-jwt/jwt/v5"
)

type tokenClaims struct {
	jwt.RegisteredClaims
	Tenant  string  `json:"tenant"`
	Purpose Purpose `json:"purpose"`
	Email   string  `json:"email,omitempty"`
}

type Verifier struct {
	issuer   string
	audience string
	keys     *keySet
}

func NewVerifier(settings config.Accounts, audience string, now func() time.Time) *Verifier {
	return &Verifier{issuer: settings.Issuer, audience: audience, keys: newKeySet(settings.JWKSURL, now)}
}

var errInvalidToken = errors.New("invalid accounts token")

// Verify fails with ErrKeySetUnavailable when the token can't be checked because the key set couldn't be fetched.
func (this *Verifier) Verify(ctx context.Context, token string) (Principal, error) {
	claims := &tokenClaims{}
	_, err := jwt.ParseWithClaims(token, claims,
		func(parsed *jwt.Token) (any, error) {
			keyID, _ := parsed.Header["kid"].(string)
			return this.keys.key(ctx, keyID)
		},
		jwt.WithValidMethods([]string{jwt.SigningMethodEdDSA.Alg()}),
		jwt.WithIssuer(this.issuer),
		jwt.WithAudience(this.audience),
		jwt.WithExpirationRequired(),
	)
	if errors.Is(err, ErrKeySetUnavailable) {
		return Principal{}, err
	}
	if err != nil {
		return Principal{}, errInvalidToken
	}

	if !tenant.IsID(claims.Tenant) {
		return Principal{}, errInvalidToken
	}

	return Principal{Tenant: claims.Tenant, Purpose: claims.Purpose, Email: claims.Email}, nil
}
