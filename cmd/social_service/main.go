package main

import (
	"context"
	"log/slog"
	"os"

	"2026_2_PinPals/pkg/server"
	social "2026_2_PinPals/social_service"
)

func main() {
	if err := server.RunGRPC(context.Background(), social.RegisterGRPC); err != nil {
		slog.Error("social service stopped", "error", err)
		os.Exit(1)
	}
}
