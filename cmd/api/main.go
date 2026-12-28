package main

import (
	"context"
	"crypto/rand"
	"errors"
	"log"
	"os"
	"time"

	"ce-transactions/internal/adapter/inbound/accesshttp"
	"ce-transactions/internal/adapter/inbound/financialhttp"
	"ce-transactions/internal/adapter/outbound/accesscrypto"
	"ce-transactions/internal/adapter/outbound/accesssqlite"
	"ce-transactions/internal/adapter/outbound/financialsqlite"
	access "ce-transactions/internal/application/access"
	financial "ce-transactions/internal/application/financial"
	sqliteinfra "ce-transactions/internal/infrastructure/sqlite"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

func run() error {
	path := os.Getenv("ACCESS_DB_PATH")
	if path == "" {
		path = "ce-transactions.db"
	}
	ctx := context.Background()
	accessDB, err := sqliteinfra.OpenSQLite(path)
	if err != nil {
		return err
	}
	defer accessDB.Close()
	repo, err := accesssqlite.New(ctx, accessDB)
	if err != nil {
		return err
	}
	secret := make([]byte, 32)
	rand.Read(secret)
	signer := accesscrypto.NewTokenSigner(secret, time.Now)
	service := access.NewService(repo, accesscrypto.Passwords{}, signer, "http://127.0.0.1:3000", time.Now,
		func() string { return "usr_" + uuid.NewString() })
	created, err := service.Bootstrap(ctx, access.BootstrapAdmin{
		Name:     os.Getenv("ADMIN_NAME"),
		Email:    os.Getenv("ADMIN_EMAIL"),
		Phone:    os.Getenv("ADMIN_PHONE"),
		Password: os.Getenv("ADMIN_PASSWORD"),
	})
	if errors.Is(err, access.ErrBootstrapConfig) {
		return errors.New("set ADMIN_NAME, ADMIN_EMAIL, ADMIN_PHONE and ADMIN_PASSWORD to initialize an empty database")
	}
	if err != nil {
		return err
	}
	if created {
		log.Print("Created initial administrator")
	}

	financialDB, err := sqliteinfra.OpenSQLite(path)
	if err != nil {
		return err
	}
	defer financialDB.Close()
	store, err := financialsqlite.New(ctx, financialDB)
	if err != nil {
		return err
	}
	requests := financial.NewService(store, time.Now, func() string { return "req_" + uuid.NewString() })
	actor := func(ctx context.Context) financial.Actor {
		if user := accesshttp.UserFromContext(ctx); user != nil {
			return financial.Actor{ID: user.ID, Profiles: user.Profiles}
		}
		return financial.Actor{}
	}
	handler := financialhttp.New(requests, actor)
	queries := financialhttp.NewQueryHandler(financial.NewQueries(store), actor)
	router := fiber.New()
	server := accesshttp.NewServer(router, service)
	router.Post("/requests", server.RequireAuthentication, handler.Create)
	router.Post("/requests/:id/approve", server.RequireAuthentication, handler.Approve)
	router.Post("/requests/:id/reject", server.RequireAuthentication, handler.Reject)
	router.Get("/requests", server.RequireAuthentication, queries.List)
	router.Get("/requests/:id", server.RequireAuthentication, queries.Get)
	router.Get("/queues/approval", server.RequireAuthentication, queries.ApprovalQueue)
	router.Get("/queues/execution", server.RequireAuthentication, queries.ExecutionQueue)
	return router.Listen("127.0.0.1:3000")
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
