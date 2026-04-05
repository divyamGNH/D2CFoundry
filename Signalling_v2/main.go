package main

import (
	"log"

	"github.com/joho/godotenv"
)

// main is a thin wrapper that loads .env (if present) and then runs the server.
func main() {
	// Load variables from .env in the current directory, if the file exists.
	// If it doesn't exist, we just continue with the process environment.
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found (using process environment only)")
	}

	// Delegate to the real entrypoint in server.go
	run()
}