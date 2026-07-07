package main

import (
	"flag"
	"log"
	"net/http"
	"os/exec"
	"runtime"
	"strconv"

	"cartera/internal/db"
	"cartera/internal/server"
)

func main() {
	port := flag.Int("port", 8383, "HTTP port")
	dbPath := flag.String("db", "cartera.db", "path to SQLite database file")
	flag.Parse()

	database, err := db.Open(*dbPath)
	if err != nil {
		log.Fatalf("cartera: opening database: %v", err)
	}
	defer database.Close()

	handler, err := server.New(database)
	if err != nil {
		log.Fatalf("cartera: building server: %v", err)
	}

	addr := "localhost:" + strconv.Itoa(*port)
	url := "http://" + addr

	go openBrowser(url)

	log.Printf("cartera: listening on %s", url)
	if err := http.ListenAndServe(addr, handler); err != nil {
		log.Fatalf("cartera: server error: %v", err)
	}
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("cmd", "/c", "start", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}
