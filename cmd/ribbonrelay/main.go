package main

import (
	"flag"
	"log"
	"net/http"
	"time"

	"ribbonrelay/internal/catalog"
	"ribbonrelay/internal/httpapi"
	"ribbonrelay/internal/workroom"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "HTTP listen address")
	catalogPath := flag.String("catalog", "", "optional local file for saving draft catalog cards")
	flag.Parse()
	library, err := catalog.Open(*catalogPath)
	if err != nil {
		log.Fatal(err)
	}
	server := &http.Server{
		Addr: *addr, Handler: httpapi.NewStudio(workroom.New(), library),
		ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: 15 * time.Second, IdleTimeout: 30 * time.Second,
	}
	log.Printf("RibbonRelay listening on %s", *addr)
	log.Fatal(server.ListenAndServe())
}
