package main

import (
	"context"
	"crypto/rand"
	"log"
	"os"
	"time"

	"ce-transactions/internal/access"
	"ce-transactions/internal/adapter/inbound/financialhttp"
	"ce-transactions/internal/adapter/outbound/financialsqlite"
	financial "ce-transactions/internal/application/financial"
	sqliteinfra "ce-transactions/internal/infrastructure/sqlite"

	"github.com/google/uuid"
)

func run() error {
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
	financialDB, err := sqliteinfra.OpenSQLite(path)
	if err != nil {
		return err
	}
	defer financialDB.Close()
	store, err := financialsqlite.New(context.Background(), financialDB)
	if err != nil {
		return err
	}
	requests := financial.NewService(store, time.Now, func() string { return "req_" + uuid.NewString() })
	handler := financialhttp.New(requests, func(ctx context.Context) financial.Actor {
		if user := access.UserFromContext(ctx); user != nil {
			return financial.Actor{ID: user.ID, Profiles: user.Profiles}
		}
		return financial.Actor{}
	})
	server := access.NewServer(service)
	server.App().Post("/requests", server.RequireAuthentication, handler.Create)
	server.App().Post("/requests/:id/approve", server.RequireAuthentication, handler.Approve)
	server.App().Post("/requests/:id/reject", server.RequireAuthentication, handler.Reject)
	return server.App().Listen("127.0.0.1:3000")
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
