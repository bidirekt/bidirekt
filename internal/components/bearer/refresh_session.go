package bearer

import (
	"context"

	"github.com/bidirekt/bidirekt/internal/components/tokens"
	"github.com/bidirekt/bidirekt/internal/model"
)

func (this *Keeper) StartRefreshSession(ctx context.Context, userID int64, verifiedPasswordHash string) (refreshToken string, sessionIDHash []byte, started bool, err error) {
	refreshToken, err = tokens.Random()
	if err != nil {
		return "", nil, false, err
	}

	session := &model.Session{IDHash: tokens.Hash(refreshToken), UserID: userID}
	if !this.sessions.CreateRefresh(ctx, session, verifiedPasswordHash) {
		return "", nil, false, nil
	}

	return refreshToken, session.IDHash, true, nil
}
