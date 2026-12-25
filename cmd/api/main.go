package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"log"
	"os"

	"ce-transactions/internal/access"
	"ce-transactions/internal/financial"
)

func approvalLimits() (map[string]int64, error) {
	raw := os.Getenv("APPROVAL_LIMITS_BRL_CENTS")
	if raw == "" {
		return nil, nil
	}
	var limits map[string]int64
	if err := json.Unmarshal([]byte(raw), &limits); err != nil || limits == nil {
		return nil, errors.New("APPROVAL_LIMITS_BRL_CENTS must be a JSON object mapping user IDs to positive integer amounts")
	}
	for id, limit := range limits {
		if id == "" || limit <= 0 {
			return nil, errors.New("each approval limit needs a nonempty user ID and a positive amount")
		}
	}
	return limits, nil
}

func run() error {
	limits, err := approvalLimits()
	if err != nil {
		return err
	}
	path := os.Getenv("ACCESS_DB_PATH")
	if path == "" {
		path = "ce-transactions.db"
	}
	repo, err := access.OpenSQLiteUserRepository(path)
	if err != nil {
		return err
	}
	defer repo.Close()

	created, err := repo.Bootstrap(access.BootstrapAdmin{
		Name:     os.Getenv("ADMIN_NAME"),
		Email:    os.Getenv("ADMIN_EMAIL"),
		Phone:    os.Getenv("ADMIN_PHONE"),
		Password: os.Getenv("ADMIN_PASSWORD"),
	})
	if err != nil {
		return err
	}
	if created {
		log.Print("Created initial administrator")
	}

	secret := make([]byte, 32)
	rand.Read(secret)
	signer := access.NewTokenSigner(secret, nil)
	service := access.NewService(repo, signer, "http://127.0.0.1:3000", nil)
	requests, err := financial.Open(path)
	if err != nil {
		return err
	}
	defer requests.Close()
	server := access.NewServer(service)
	server.App().Post("/requests", server.RequireAuthentication, requests.HandleCreate)
	server.App().Post("/requests/:id/approve", server.RequireAuthentication, requests.Approve(limits))
	server.App().Post("/requests/:id/reject", server.RequireAuthentication, requests.Reject(limits))
	return server.App().Listen("127.0.0.1:3000")
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
