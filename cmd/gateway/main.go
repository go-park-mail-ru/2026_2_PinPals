package main

import (
	"context"
	"log"
	"os"

	"2026_2_PinPals/gateway"
)

func main() {
	if err := gateway.Run(context.Background()); err != nil {
		log.Print(err)
		os.Exit(1)
	}
}
