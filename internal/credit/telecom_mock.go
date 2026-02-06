package credit

import (
	"context"
	"hash/fnv"
	"math/rand"
	"time"
)

// MockTelecomProvider simulates fetching data from a provider like Ethio-Telecom
type MockTelecomProvider struct{}

func (m *MockTelecomProvider) GetActivityHistory(ctx context.Context, faydaSub string) (float64, error) {
	// Create a deterministic seed based on the FaydaSub string
	h := fnv.New64a()
	h.Write([]byte(faydaSub))
	seed := int64(h.Sum64())

	// Use the deterministic seed
	r := rand.New(rand.NewSource(seed))

	// Simulate API latency
	time.Sleep(100 * time.Millisecond)

	// Return a simulated usage value between 0 and 500
	return float64(r.Intn(500)), nil
}
