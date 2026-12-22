//go:build !showcase

package main

import (
	"checkpoint/internal/market"
	"context"
	"os"
)

// This executable does not contain the simulated transport or event signer.
func newLab(ctx context.Context, socket, origin, assets, revision string) (labHandler, error) {
	return market.NewProviderLab(ctx, socket, origin, assets, revision, market.LabCredentials{
		GoogleID: os.Getenv("GOOGLE_CLIENT_ID"), GoogleSecret: os.Getenv("GOOGLE_CLIENT_SECRET"),
		StripeKey: os.Getenv("STRIPE_TEST_KEY"), WebhookSecret: os.Getenv("STRIPE_WEBHOOK_SECRET"),
	})
}
