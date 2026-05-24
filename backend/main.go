package main

import (
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"m365dev-keepalive-ng/internal/api"
	"m365dev-keepalive-ng/internal/auth"
	"m365dev-keepalive-ng/internal/db"
	"m365dev-keepalive-ng/internal/graph"
	"m365dev-keepalive-ng/internal/logger"
	"m365dev-keepalive-ng/internal/oauth"
	"m365dev-keepalive-ng/internal/scheduler"

	"github.com/go-chi/chi/v5"
)

//go:embed all:static
var staticFiles embed.FS

var version = "dev"

func main() {
	listen := flag.String("listen", "127.0.0.1:18080", "HTTP listen address, for example 127.0.0.1:18080 or 0.0.0.0:18080")
	dbPath := flag.String("db", defaultDBPath(), "SQLite database path")
	noBrowser := flag.Bool("no-browser", false, "Do not open the default browser on startup")
	showVersion := flag.Bool("version", false, "Print version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Println(version)
		return
	}

	database, err := db.Open(*dbPath)
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	defer database.Close()

	authSvc := auth.New(database)
	if err := authSvc.ClearAllSessions(); err != nil {
		log.Fatalf("clear stale sessions: %v", err)
	}

	appLogger := logger.New(database)
	oauthSvc := oauth.New(database)
	graphClient := graph.New(oauthSvc, database, appLogger)
	sched := scheduler.New(graphClient, database, appLogger)

	if err := sched.Start(); err != nil {
		appLogger.Error("startup", "scheduler start failed", map[string]any{"error": err.Error()})
	}
	defer sched.Stop()

	srv := api.NewServer(database, authSvc, oauthSvc, graphClient, sched, appLogger)

	r := chi.NewRouter()
	r.Mount("/api", srv.Router())

	// Serve embedded frontend for all non-API routes
	staticFS, err := fs.Sub(staticFiles, "static")
	if err != nil {
		appLogger.Error("startup", "embed static files", map[string]any{"error": err.Error()})
		os.Exit(1)
	}
	fileServer := http.FileServer(http.FS(staticFS))
	r.Get("/*", func(w http.ResponseWriter, req *http.Request) {
		// SPA fallback: serve index.html for unknown paths
		_, statErr := fs.Stat(staticFS, req.URL.Path[1:])
		if req.URL.Path != "/" && statErr != nil {
			req.URL.Path = "/"
		}
		fileServer.ServeHTTP(w, req)
	})

	appURL := browserURL(*listen)

	fmt.Printf("m365keepalive version %s\n", version)
	fmt.Printf("m365keepalive listening on http://%s\n", *listen)
	fmt.Printf("m365keepalive local URL: %s\n", appURL)

	if !*noBrowser {
		// Open browser after a short delay to let the server start
		go func() {
			time.Sleep(500 * time.Millisecond)
			openBrowser(appURL)
		}()
	}

	if err := http.ListenAndServe(*listen, r); err != nil {
		appLogger.Error("startup", "server error", map[string]any{"error": err.Error()})
		os.Exit(1)
	}
}

func defaultDBPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "m365keepalive.db"
	}
	return filepath.Join(home, ".m365keepalive", "data.db")
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("cmd", "/c", "start", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}

func browserURL(listen string) string {
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		return "http://" + listen
	}
	if host == "" || host == "0.0.0.0" || host == "::" || host == "[::]" {
		host = "localhost"
	}
	return "http://" + net.JoinHostPort(host, port)
}
