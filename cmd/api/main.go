package main

import (
	"crypto/rand"
	"log"
	"os"

	"ce-transactions/internal/access"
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
	return access.NewServer(service).App().Listen("127.0.0.1:3000")
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
