package bearer

import (
	"encoding/hex"
	"strconv"
	"time"

	"github.com/bidirekt/bidirekt/internal/components/config"
	"github.com/bidirekt/bidirekt/internal/components/tenant"
	"github.com/golang-jwt/jwt/v5"
)

const (
	tokenType           = "at+jwt"
	tokenLifetime       = 15 * time.Minute
	tokenAudienceSuffix = "/api"
	sessionIDHashLength = 32
)

type accessClaims struct {
	jwt.RegisteredClaims
	SessionID string  `json:"sid"`
	Tenant    *string `json:"tenant,omitempty"`
}

func Issue(settings config.Settings, tenantID string, userID int64, sessionIDHash []byte, issuedAt time.Time) (token string, expiresAt time.Time, err error) {
	claims := accessClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    settings.PublicURL,
			Audience:  jwt.ClaimStrings{settings.PublicURL + tokenAudienceSuffix},
			Subject:   strconv.FormatInt(userID, 10),
			IssuedAt:  jwt.NewNumericDate(issuedAt),
			ExpiresAt: jwt.NewNumericDate(issuedAt.Add(tokenLifetime)),
		},
		SessionID: hex.EncodeToString(sessionIDHash),
	}
	if tenantID != "" {
		claims.Tenant = &tenantID
	}

	unsigned := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	unsigned.Header["typ"] = tokenType

	token, err = unsigned.SignedString(settings.TokenSigningKey)
	if err != nil {
		return "", time.Time{}, err
	}

	return token, claims.ExpiresAt.Time, nil
}

func UserIDFrom(settings config.Settings, token string) (tenantID string, userID int64, sessionIDHash []byte, valid bool) {
	claims := &accessClaims{}
	parsed, err := jwt.ParseWithClaims(token, claims,
		func(*jwt.Token) (any, error) { return settings.TokenSigningKey, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(settings.PublicURL),
		jwt.WithAudience(settings.PublicURL+tokenAudienceSuffix),
		jwt.WithExpirationRequired(),
	)
	if err != nil || parsed.Header["typ"] != tokenType {
		return "", 0, nil, false
	}

	tenantID, valid = tenantFrom(settings, claims.Tenant)
	if !valid {
		return "", 0, nil, false
	}

	userID, err = strconv.ParseInt(claims.Subject, 10, 64)
	if err != nil || strconv.FormatInt(userID, 10) != claims.Subject {
		return "", 0, nil, false
	}

	sessionIDHash, err = hex.DecodeString(claims.SessionID)
	if err != nil || len(sessionIDHash) != sessionIDHashLength || hex.EncodeToString(sessionIDHash) != claims.SessionID {
		return "", 0, nil, false
	}

	return tenantID, userID, sessionIDHash, true
}

func tenantFrom(settings config.Settings, claimed *string) (tenantID string, valid bool) {
	if settings.Tenancy != config.TenancyMulti {
		return "", claimed == nil
	}

	if claimed == nil || !tenant.IsID(*claimed) {
		return "", false
	}

	return *claimed, true
}
