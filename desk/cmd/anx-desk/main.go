package main

import (
	desk "agent-nexus-desk"
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

func uiHandler(uiDir string, api http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/v2/", api)
	mux.Handle("/account/", api)
	files := http.FileServer(http.Dir(uiDir))
	index := func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, filepath.Join(uiDir, "index.html"))
	}
	mux.Handle("GET /{$}", files)
	mux.Handle("GET /assets/", files)
	mux.HandleFunc("GET /inbox", index)
	mux.HandleFunc("GET /hosted/inbox", index)
	mux.HandleFunc("GET /hosted/o/{org}/w/{workspace}/inbox/{thread}", index)
	mux.HandleFunc("GET /dashboards/{workspace}/{slug}", index)
	mux.HandleFunc("GET /hosted/dashboards/{workspace}/{slug}", index)
	return mux
}

func main() {
	db := flag.String("db", "desk.db", "SQLite path")
	addr := flag.String("listen", "127.0.0.1:8080", "listen address")
	workspace := flag.String("workspace", "local", "workspace")
	agent := flag.String("agent", "local", "bootstrap agent ID")
	token := flag.String("bootstrap-token", os.Getenv("ANX_BOOTSTRAP_TOKEN"), "initial agent bearer token")
	human := flag.String("human-token", os.Getenv("ANX_HUMAN_TOKEN"), "optional distinct local development human token")
	ui := flag.String("ui", "", "optional built web UI directory")
	flag.Parse()
	w := desk.WorkspaceID(*workspace)
	if w == "" || *human != "" && *human == *token {
		log.Fatal("provide a workspace and separate credentials")
	}
	s, err := desk.Open(*db)
	if err != nil {
		log.Fatal(err)
	}
	defer s.Close()
	if *token != "" {
		if err = s.Register(context.Background(), desk.Agent{ID: desk.AgentID(*agent), Workspace: w}, *token); err != nil {
			log.Fatal(err)
		}
	}
	auth := desk.Bearer{Store: s, Human: desk.Human{ID: "local", Workspaces: []desk.WorkspaceID{w}}, HumanToken: *human}
	handler := desk.Handler(s, auth)
	if *ui != "" {
		handler = uiHandler(*ui, handler)
	}
	server := http.Server{Addr: *addr, Handler: handler, ReadTimeout: 15 * time.Second, WriteTimeout: 50 * time.Second, IdleTimeout: time.Minute}
	log.Fatal(server.ListenAndServe())
}
