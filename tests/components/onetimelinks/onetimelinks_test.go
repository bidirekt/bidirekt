package onetimelinks_test

import (
	"strings"
	"testing"
	"time"

	"github.com/bidirekt/bidirekt/internal/components/onetimelinks"
	"github.com/bidirekt/bidirekt/internal/components/tokens"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const oneTimeLinksPublicURL = "https://broker.example"

var oneTimeLinksNow = time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC)

func TestNew_ExpiresTwentyFourHoursLater(t *testing.T) {
	link, _, err := onetimelinks.New(oneTimeLinksPublicURL, oneTimeLinksNow)
	require.NoError(t, err)

	assert.Equal(t, oneTimeLinksNow.Add(24*time.Hour), link.ExpiresAt)
}

func TestNew_URLCarriesTheTokenWhoseHashIsStored(t *testing.T) {
	link, url, err := onetimelinks.New(oneTimeLinksPublicURL, oneTimeLinksNow)
	require.NoError(t, err)

	token, found := strings.CutPrefix(url, oneTimeLinksPublicURL+"/set-password?token=")
	require.True(t, found, url)
	assert.NotEmpty(t, token)
	assert.Equal(t, tokens.Hash(token), link.TokenHash)
}

func TestNew_EveryLinkGetsItsOwnToken(t *testing.T) {
	_, first, err := onetimelinks.New(oneTimeLinksPublicURL, oneTimeLinksNow)
	require.NoError(t, err)
	_, second, err := onetimelinks.New(oneTimeLinksPublicURL, oneTimeLinksNow)
	require.NoError(t, err)

	assert.NotEqual(t, first, second)
}

func TestNewToken_ReturnsTheTokenAndItsHash(t *testing.T) {
	token, tokenHash, err := onetimelinks.NewToken()
	require.NoError(t, err)

	assert.NotEmpty(t, token)
	assert.Equal(t, tokens.Hash(token), tokenHash)
}

func TestNewToken_EveryCallGetsItsOwnToken(t *testing.T) {
	first, _, err := onetimelinks.NewToken()
	require.NoError(t, err)
	second, _, err := onetimelinks.NewToken()
	require.NoError(t, err)

	assert.NotEqual(t, first, second)
}
