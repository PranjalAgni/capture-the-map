package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Tile struct {
	X    int    `json:"x"`
	Y    int    `json:"y"`
	Team string `json:"team"`
}

func health(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintln(w, "Capture the Map is running")
}

func tiles(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rows, err := pool.Query(r.Context(),
			"SELECT x, y, team FROM tiles ORDER BY x, y")
		if err != nil {
			log.Printf("query tiles: %v", err)
			http.Error(w, "Could not load tiles", http.StatusInternalServerError)
			return
		}
		defer rows.Close()

		board := []Tile{}
		for rows.Next() {
			var tile Tile
			if err := rows.Scan(&tile.X, &tile.Y, &tile.Team); err != nil {
				log.Printf("scan tile: %v", err)
				http.Error(w, "Could not read tile", http.StatusInternalServerError)
				return
			}
			board = append(board, tile)
		}
		if err := rows.Err(); err != nil {
			log.Printf("read tiles: %v", err)
			http.Error(w, "Could not finish loading tiles", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(board); err != nil {
			log.Printf("send tiles: %v", err)
		}
	}
}

func run() error {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return fmt.Errorf("DATABASE_URL is missing")
	}

	pool, err := pgxpool.New(context.Background(), databaseURL)
	if err != nil {
		return fmt.Errorf("create database pool: %w", err)
	}
	defer pool.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	err = pool.Ping(ctx)
	cancel()
	if err != nil {
		return fmt.Errorf("ping PostgreSQL: %w", err)
	}
	log.Println("Connected to PostgreSQL")

	mux := http.NewServeMux()
	mux.HandleFunc("/health", health)
	mux.HandleFunc("/tiles", tiles(pool))

	log.Println("Listening on http://localhost:7777")
	return http.ListenAndServe("localhost:7777", mux)
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
