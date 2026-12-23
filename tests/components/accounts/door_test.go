package accounts_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/bidirekt/bidirekt/internal/components/accounts"
	"github.com/bidirekt/bidirekt/internal/components/config"
	"github.com/gofiber/fiber/v3"
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	doorIssuer   = "https://accounts.example.com"
	doorAudience = "https://broker.example.com"
	doorTenant   = "0b6f1e9c-6d2a-4c8e-9f3b-7a1d2e3f4a5b"
	doorKeyID    = "accounts-key"
)

func TestRequire_AnswersServiceUnavailableWhenTheKeySetCannotBeFetched(t *testing.T) {
	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	unsigned := jwt.NewWithClaims(jwt.SigningMethodEdDSA, jwt.MapClaims{
		"iss":     doorIssuer,
		"aud":     []string{doorAudience},
		"tenant":  doorTenant,
		"purpose": "setup-tenant",
		"exp":     time.Now().Add(5 * time.Minute).Unix(),
	})
	unsigned.Header["kid"] = doorKeyID
	token, err := unsigned.SignedString(privateKey)
	require.NoError(t, err)

	verifier := accounts.NewVerifier(config.Accounts{Issuer: doorIssuer, JWKSURL: "http://127.0.0.1:1/jwks.json"}, doorAudience, time.Now)
	app := fiber.New()
	app.Post("/", accounts.NewDoor(verifier, nil).Require(accounts.PurposeSetupTenant), func(ctx fiber.Ctx) error {
		return ctx.SendStatus(fiber.StatusNoContent)
	})

	request := httptest.NewRequest(http.MethodPost, "/", nil)
	request.Header.Set("Authorization", "Bearer "+token)
	response, err := app.Test(request)
	require.NoError(t, err)
	body, err := io.ReadAll(response.Body)
	require.NoError(t, err)

	assert.Equal(t, http.StatusServiceUnavailable, response.StatusCode)
	assert.JSONEq(t, `{"message":"service unavailable"}`, string(body))
}
