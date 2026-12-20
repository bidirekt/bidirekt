package tenancy

import "time"

// Clock is the time the pool registry and the secret store go by.
type Clock interface {
	Now() time.Time
	// Every ticks at the interval until stop is called.
	Every(interval time.Duration) (ticks <-chan time.Time, stop func())
}

type systemClock struct{}

func (this systemClock) Now() time.Time {
	return time.Now()
}

func (this systemClock) Every(interval time.Duration) (<-chan time.Time, func()) {
	ticker := time.NewTicker(interval)

	return ticker.C, ticker.Stop
}
