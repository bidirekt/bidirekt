package onetimelinks

import (
	"time"

	"github.com/bidirekt/bidirekt/internal/components/tokens"
	"github.com/bidirekt/bidirekt/internal/model"
)

const (
	lifetime        = 24 * time.Hour
	setPasswordPath = "/set-password?token="
)

func New(publicURL string, now time.Time) (link *model.OneTimeLink, url string, err error) {
	token, err := tokens.Random()
	if err != nil {
		return nil, "", err
	}

	return &model.OneTimeLink{TokenHash: tokens.Hash(token), ExpiresAt: now.Add(lifetime)}, publicURL + setPasswordPath + token, nil
}
