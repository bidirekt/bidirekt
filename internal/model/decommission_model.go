package model

import (
	"time"

	"github.com/guregu/null"
)

// Decommission says that a participant was turned off in an environment. EnvironmentID is null once the environment
// was deleted.
type Decommission struct {
	ID               int64
	EnvironmentID    null.Int
	EnvironmentName  string
	DecommissionedAt time.Time
}
