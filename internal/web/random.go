package web

import "math/rand/v2"

// randIntn returns a pseudo-random int in [0,n). n must be > 0.
func randIntn(n int) int {
	if n <= 0 {
		return 0
	}
	return rand.IntN(n)
}
