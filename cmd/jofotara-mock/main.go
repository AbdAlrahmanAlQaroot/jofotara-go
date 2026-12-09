package main

import (
	"flag"
	"log"
	"net/http"

	"github.com/AbdAlrahmanAlQaroot/jofotara-go/mock"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "listen address")
	clientID := flag.String("client-id", "", "accept only this client id")
	secret := flag.String("secret-key", "", "accept only this secret key")
	flag.Parse()
	m := mock.New(mock.Options{ClientID: *clientID, SecretKey: *secret})
	log.Printf("jofotara mock listening on %s", *addr)
	log.Fatal(http.ListenAndServe(*addr, m))
}
