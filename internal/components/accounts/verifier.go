package accounts

import (
	"context"
	"errors"
	"log"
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

func (this *Verifier) Verify(ctx context.Context, token string) (Principal, bool) {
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
	if err != nil {
		logKeySetFailure(err)
		return Principal{}, false
	}

	if !tenant.IsID(claims.Tenant) {
		return Principal{}, false
	}

	return Principal{Tenant: claims.Tenant, Purpose: claims.Purpose, Email: claims.Email}, true
}

func logKeySetFailure(err error) {
	var keySetErr *keySetError
	if errors.As(err, &keySetErr) {
		log.Printf("accounts token refused: %v", keySetErr)
	}
}
