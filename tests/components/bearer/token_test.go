package bearer_test

import (
	"testing"
	"time"

	"github.com/bidirekt/bidirekt/internal/components/bearer"
	"github.com/bidirekt/bidirekt/internal/components/config"
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	jwtPublicURL = "http://localhost:8080"
	jwtAudience  = "http://localhost:8080/api"
	jwtUserID    = int64(42)
	jwtSubject   = "42"
	jwtSID       = "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"
)

var jwtSessionIDHash = []byte{
	0x9f, 0x86, 0xd0, 0x81, 0x88, 0x4c, 0x7d, 0x65, 0x9a, 0x2f, 0xea, 0xa0, 0xc5, 0x5a, 0xd0, 0x15,
	0xa3, 0xbf, 0x4f, 0x1b, 0x2b, 0x0b, 0x82, 0x2c, 0xd1, 0x5d, 0x6c, 0x15, 0xb0, 0xf0, 0x0a, 0x08,
}

var jwtSettings = config.Settings{PublicURL: jwtPublicURL, TokenSigningKey: []byte("test-token-signing-key-32-bytes!")}

func validJWTClaims() jwt.MapClaims {
	now := time.Now()
	return jwt.MapClaims{
		"iss": jwtPublicURL,
		"aud": jwtAudience,
		"sub": jwtSubject,
		"sid": jwtSID,
		"iat": now.Unix(),
		"exp": now.Add(15 * time.Minute).Unix(),
	}
}

func signJWT(t *testing.T, method jwt.SigningMethod, header map[string]any, claims jwt.MapClaims, key any) string {
	t.Helper()
	token := jwt.NewWithClaims(method, claims)
	token.Header = header
	token.Header["alg"] = method.Alg()

	signed, err := token.SignedString(key)
	require.NoError(t, err)

	return signed
}

func TestIssueTokenThenUserIDFromTokenReturnsTheUser(t *testing.T) {
	issuedAt := time.Now()

	token, expiresAt, err := bearer.Issue(jwtSettings, "", jwtUserID, jwtSessionIDHash, issuedAt)
	require.NoError(t, err)

	_, userID, sessionIDHash, valid := bearer.UserIDFrom(jwtSettings, token)
	assert.True(t, valid)
	assert.Equal(t, jwtUserID, userID)
	assert.Equal(t, jwtSessionIDHash, sessionIDHash)
	assert.Equal(t, issuedAt.Add(15*time.Minute).Unix(), expiresAt.Unix())
}

func TestIssueTokenWritesTheExpectedHeaderAndClaims(t *testing.T) {
	issuedAt := time.Now()

	token, _, err := bearer.Issue(jwtSettings, "", jwtUserID, jwtSessionIDHash, issuedAt)
	require.NoError(t, err)

	claims := jwt.MapClaims{}
	parsed, _, err := jwt.NewParser().ParseUnverified(token, claims)
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"alg": "HS256", "typ": "at+jwt"}, parsed.Header)
	assert.Equal(t, jwt.MapClaims{
		"iss": jwtPublicURL,
		"aud": []any{jwtAudience},
		"sub": jwtSubject,
		"sid": jwtSID,
		"iat": float64(issuedAt.Unix()),
		"exp": float64(issuedAt.Add(15 * time.Minute).Unix()),
	}, claims)
}

func TestUserIDFromTokenRefusesAnExpiredToken(t *testing.T) {
	token, _, err := bearer.Issue(jwtSettings, "", jwtUserID, jwtSessionIDHash, time.Now().Add(-16*time.Minute))
	require.NoError(t, err)

	_, _, _, valid := bearer.UserIDFrom(jwtSettings, token)
	assert.False(t, valid)
}

func TestUserIDFromTokenRefusesATokenIssuedWithAnotherKey(t *testing.T) {
	anotherKeySettings := config.Settings{PublicURL: jwtPublicURL, TokenSigningKey: []byte("another-signing-key-of-32-bytes!")}
	token, _, err := bearer.Issue(anotherKeySettings, "", jwtUserID, jwtSessionIDHash, time.Now())
	require.NoError(t, err)

	_, _, _, valid := bearer.UserIDFrom(jwtSettings, token)
	assert.False(t, valid)
}

func TestUserIDFromTokenRefusesDefectiveTokens(t *testing.T) {
	typHeader := func() map[string]any { return map[string]any{"typ": "at+jwt"} }
	withClaim := func(name string, value any) jwt.MapClaims {
		claims := validJWTClaims()
		claims[name] = value
		return claims
	}
	withoutClaim := func(name string) jwt.MapClaims {
		claims := validJWTClaims()
		delete(claims, name)
		return claims
	}

	defective := map[string]string{
		"HS512":           signJWT(t, jwt.SigningMethodHS512, typHeader(), validJWTClaims(), jwtSettings.TokenSigningKey),
		"none":            signJWT(t, jwt.SigningMethodNone, typHeader(), validJWTClaims(), jwt.UnsafeAllowNoneSignatureType),
		"wrong aud":       signJWT(t, jwt.SigningMethodHS256, typHeader(), withClaim("aud", jwtPublicURL), jwtSettings.TokenSigningKey),
		"wrong iss":       signJWT(t, jwt.SigningMethodHS256, typHeader(), withClaim("iss", "http://localhost:9090"), jwtSettings.TokenSigningKey),
		"missing typ":     signJWT(t, jwt.SigningMethodHS256, map[string]any{}, validJWTClaims(), jwtSettings.TokenSigningKey),
		"wrong typ":       signJWT(t, jwt.SigningMethodHS256, map[string]any{"typ": "JWT"}, validJWTClaims(), jwtSettings.TokenSigningKey),
		"missing exp":     signJWT(t, jwt.SigningMethodHS256, typHeader(), withoutClaim("exp"), jwtSettings.TokenSigningKey),
		"non-numeric sub": signJWT(t, jwt.SigningMethodHS256, typHeader(), withClaim("sub", "ana"), jwtSettings.TokenSigningKey),
		"padded sub":      signJWT(t, jwt.SigningMethodHS256, typHeader(), withClaim("sub", "042"), jwtSettings.TokenSigningKey),
		"missing sid":     signJWT(t, jwt.SigningMethodHS256, typHeader(), withoutClaim("sid"), jwtSettings.TokenSigningKey),
		"short sid":       signJWT(t, jwt.SigningMethodHS256, typHeader(), withClaim("sid", jwtSID[:62]), jwtSettings.TokenSigningKey),
		"non-hex sid":     signJWT(t, jwt.SigningMethodHS256, typHeader(), withClaim("sid", "zz"+jwtSID[2:]), jwtSettings.TokenSigningKey),
		"uppercase sid":   signJWT(t, jwt.SigningMethodHS256, typHeader(), withClaim("sid", "9F"+jwtSID[2:]), jwtSettings.TokenSigningKey),
		"another key":     signJWT(t, jwt.SigningMethodHS256, typHeader(), validJWTClaims(), []byte("another-signing-key-of-32-bytes!")),
	}

	for name, token := range defective {
		t.Run(name, func(t *testing.T) {
			_, _, _, valid := bearer.UserIDFrom(jwtSettings, token)
			assert.False(t, valid)
		})
	}
}

func TestUserIDFromTokenAcceptsAHandBuiltValidToken(t *testing.T) {
	token := signJWT(t, jwt.SigningMethodHS256, map[string]any{"typ": "at+jwt"}, validJWTClaims(), jwtSettings.TokenSigningKey)

	_, userID, sessionIDHash, valid := bearer.UserIDFrom(jwtSettings, token)
	assert.True(t, valid)
	assert.Equal(t, jwtUserID, userID)
	assert.Equal(t, jwtSessionIDHash, sessionIDHash)
}

const jwtTenant = "0b6f1e9c-6d2a-4c8e-9f3b-7a1d2e3f4a5b"

var multiTenantJWTSettings = config.Settings{Tenancy: config.TenancyMulti, PublicURL: jwtPublicURL, TokenSigningKey: []byte("test-token-signing-key-32-bytes!")}

func TestIssueTokenThenUserIDFromTokenReturnsTheTenantInMultiTenantMode(t *testing.T) {
	token, _, err := bearer.Issue(multiTenantJWTSettings, jwtTenant, jwtUserID, jwtSessionIDHash, time.Now())
	require.NoError(t, err)

	tenantID, userID, sessionIDHash, valid := bearer.UserIDFrom(multiTenantJWTSettings, token)
	assert.True(t, valid)
	assert.Equal(t, jwtTenant, tenantID)
	assert.Equal(t, jwtUserID, userID)
	assert.Equal(t, jwtSessionIDHash, sessionIDHash)
}

func TestUserIDFromTokenRefusesAMultiTenantTokenWithoutAUUIDTenant(t *testing.T) {
	withTenant := func(value any) jwt.MapClaims {
		claims := validJWTClaims()
		claims["tenant"] = value
		return claims
	}

	defective := map[string]string{
		"missing tenant":   signJWT(t, jwt.SigningMethodHS256, map[string]any{"typ": "at+jwt"}, validJWTClaims(), multiTenantJWTSettings.TokenSigningKey),
		"empty tenant":     signJWT(t, jwt.SigningMethodHS256, map[string]any{"typ": "at+jwt"}, withTenant(""), multiTenantJWTSettings.TokenSigningKey),
		"non-UUID tenant":  signJWT(t, jwt.SigningMethodHS256, map[string]any{"typ": "at+jwt"}, withTenant("acme"), multiTenantJWTSettings.TokenSigningKey),
		"uppercase tenant": signJWT(t, jwt.SigningMethodHS256, map[string]any{"typ": "at+jwt"}, withTenant("0B6F1E9C-6D2A-4C8E-9F3B-7A1D2E3F4A5B"), multiTenantJWTSettings.TokenSigningKey),
		"hex tenant":       signJWT(t, jwt.SigningMethodHS256, map[string]any{"typ": "at+jwt"}, withTenant("0b6f1e9c6d2a4c8e9f3b7a1d2e3f4a5b"), multiTenantJWTSettings.TokenSigningKey),
		"numeric tenant":   signJWT(t, jwt.SigningMethodHS256, map[string]any{"typ": "at+jwt"}, withTenant(42), multiTenantJWTSettings.TokenSigningKey),
	}

	for name, token := range defective {
		t.Run(name, func(t *testing.T) {
			_, _, _, valid := bearer.UserIDFrom(multiTenantJWTSettings, token)
			assert.False(t, valid)
		})
	}
}

func TestUserIDFromTokenRefusesASingleTenantTokenCarryingATenant(t *testing.T) {
	multiTenantToken, _, err := bearer.Issue(multiTenantJWTSettings, jwtTenant, jwtUserID, jwtSessionIDHash, time.Now())
	require.NoError(t, err)
	claims := validJWTClaims()
	claims["tenant"] = ""
	emptyTenantToken := signJWT(t, jwt.SigningMethodHS256, map[string]any{"typ": "at+jwt"}, claims, jwtSettings.TokenSigningKey)

	for name, token := range map[string]string{"multi-tenant token": multiTenantToken, "empty tenant": emptyTenantToken} {
		t.Run(name, func(t *testing.T) {
			_, _, _, valid := bearer.UserIDFrom(jwtSettings, token)
			assert.False(t, valid)
		})
	}
}

func TestUserIDFromTokenRefusesASingleTenantTokenInMultiTenantMode(t *testing.T) {
	token, _, err := bearer.Issue(jwtSettings, "", jwtUserID, jwtSessionIDHash, time.Now())
	require.NoError(t, err)

	_, _, _, valid := bearer.UserIDFrom(multiTenantJWTSettings, token)
	assert.False(t, valid)
}
