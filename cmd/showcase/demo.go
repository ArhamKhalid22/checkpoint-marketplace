//go:build showcase

package main

import (
	"checkpoint/internal/market"
	"context"
	"fmt"
	"os"
)

func newLab(ctx context.Context, socket, origin, assets, revision string) (labHandler, error) {
	for _, k := range []string{"GOOGLE_CLIENT_ID", "GOOGLE_CLIENT_SECRET", "STRIPE_TEST_KEY", "STRIPE_WEBHOOK_SECRET"} {
		if os.Getenv(k) != "" {
			return nil, fmt.Errorf("refusing %s in the simulation", k)
		}
	}
	return market.NewShowcase(ctx, socket, origin, assets, revision)
}
