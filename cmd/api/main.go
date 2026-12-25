package main

import (
	"ce-transactions/internal/access"
	"crypto/rand"
	"log"
	"os"
	"strings"
)

func required(key string) string {
	v := os.Getenv(key)
	if strings.TrimSpace(v) == "" {
		log.Fatalf("Missing %s", key)
	}
	return v
}
func main() {
	repo := access.NewMemoryUserRepository(nil, access.BootstrapAdmin{Name: required("ADMIN_NAME"), Email: required("ADMIN_EMAIL"), Phone: required("ADMIN_PHONE"), Password: required("ADMIN_PASSWORD")})
	secret := make([]byte, 32)
	rand.Read(secret)
	signer := access.NewTokenSigner(secret, nil)
	service := access.NewService(repo, signer, "http://127.0.0.1:3000", nil)
	log.Fatal(access.NewServer(service).App().Listen("127.0.0.1:3000"))
}
