package main

import (
	"MODULE_PATH/internal/database"
	"database/sql"
	"fmt"
	"net/http"
	"os"

	"github.com/joho/godotenv"
	_ "github.com/lib/pq"
)

func main() {
	godotenv.Load()
	mux := http.NewServeMux()
	dbURL := os.Getenv("DB_URL")
	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		fmt.Println("Failed to connect to the database:", err)
		return
	}
	err = db.Ping()
	if err != nil {
		fmt.Println("Could not reach the database:", err)
		return
	}
	defer db.Close()
	dbQueries := database.New(db)
	var apiCfg apiConfig

	apiCfg.platform = os.Getenv("PLATFORM")

	apiCfg.polka = os.Getenv("POLKA_KEY")
	if apiCfg.polka == "" {
		fmt.Println("Missing Polka key")
		return
	}

	apiCfg.secret = os.Getenv("SECRET")
	if apiCfg.secret == "" {
		fmt.Println("Missing secret data")
		return
	}

	apiCfg.dbQueries = dbQueries
	mux.Handle("/app/", apiCfg.middlewareMetricsInc(http.StripPrefix("/app", http.FileServer(http.Dir(".")))))
	mux.HandleFunc("GET /api/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(http.StatusText(200)))
	})
	mux.HandleFunc("GET /admin/metrics", apiCfg.Metrics)
	mux.HandleFunc("POST /admin/reset", apiCfg.Reset)
	mux.HandleFunc("POST /api/users", apiCfg.CreateUser)
	mux.HandleFunc("POST /api/chirps", apiCfg.CreateChirp)
	mux.HandleFunc("GET /api/chirps", apiCfg.GetAllChirps)
	mux.HandleFunc("POST /api/login", apiCfg.Login)
	mux.HandleFunc("POST /api/refresh", apiCfg.Refresh)
	mux.HandleFunc("POST /api/revoke", apiCfg.handlerRevoke)
	mux.HandleFunc("PUT /api/users", apiCfg.UserUpdate)
	mux.HandleFunc("POST /api/validate_chirp", apiCfg.ValidateChirp)
	mux.HandleFunc("POST /api/polka/webhooks", apiCfg.Webhooks)
	mux.HandleFunc("DELETE /api/chirps/{chirpID}", apiCfg.DeleteChirp)
	mux.HandleFunc("GET /api/chirps/{chirpID}", apiCfg.GetChirpByID)
	server := http.Server{
		Handler: mux,
		Addr:    ":8080",
	}

	err = server.ListenAndServe()
	fmt.Println(err)
}
