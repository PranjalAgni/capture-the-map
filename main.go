package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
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

func readCoord(r *http.Request, name string) (int, error) {
	raw := r.URL.Query().Get(name)

	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("%s must be an integer", name)
	}
	if value < 0 || value > 255 {
		return 0, fmt.Errorf("%s must be between 0 and 255", name)
	}

	return value, nil
}

/**
query := "SELECT x, y, team FROM tiles"
var args []any

params := r.URL.Query()
if params.Has("minX") || params.Has("maxX") ||
	params.Has("minY") || params.Has("maxY") {
	// Read all four coordinates here.
	// Return HTTP 400 if a value is invalid or a minimum exceeds its maximum.

	query += " WHERE x BETWEEN $1 AND $2 AND y BETWEEN $3 AND $4"
	args = []any{minX, maxX, minY, maxY}
}

query += " ORDER BY x, y"
rows, err := pool.Query(r.Context(), query, args...)
**/

func tiles(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {

		query := "SELECT x, y, team FROM tiles"
		var args []any

		params := r.URL.Query()
		if params.Has("minX") || params.Has("maxX") ||
			params.Has("minY") || params.Has("maxY") {
			// Read all four coordinates here.
			// Return HTTP 400 if a value is invalid or a minimum exceeds its maximum.
			minX, err1 := readCoord(r, "minX")
			maxX, err2 := readCoord(r, "maxX")
			minY, err3 := readCoord(r, "minY")
			maxY, err4 := readCoord(r, "maxY")

			if err1 != nil || err2 != nil || err3 != nil || err4 != nil {
				http.Error(w, "Invalid coordinate parameters", http.StatusBadRequest)
				return
			}

			if minX > maxX || minY > maxY {
				http.Error(w, "Minimum coordinates cannot exceed maximum coordinates", http.StatusBadRequest)
				return
			}

			query += " WHERE x BETWEEN $1 AND $2 AND y BETWEEN $3 AND $4"
			args = []any{minX, maxX, minY, maxY}
		}

		query += " ORDER BY x, y"

		rows, err := pool.Query(r.Context(),
			query, args...)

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

func claim(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			http.Error(w, "Use POST to claim a tile", http.StatusMethodNotAllowed)
			return
		}

		var input struct {
			X    *int   `json:"x"`
			Y    *int   `json:"y"`
			Team string `json:"team"`
		}

		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			http.Error(w, "Expected a JSON object with x, y, and team", http.StatusBadRequest)
			return
		}

		if input.X == nil || input.Y == nil {
			http.Error(w, "Both x and y are required", http.StatusBadRequest)
			return
		}

		x, y := *input.X, *input.Y
		if x < 0 || x > 255 || y < 0 || y > 255 {
			http.Error(w, "Coordinates must be between 0 and 255", http.StatusBadRequest)
			return
		}
		if input.Team == "" {
			http.Error(w, "A team is required", http.StatusBadRequest)
			return
		}

		const query = `
			INSERT INTO tiles (x, y, team)
			VALUES ($1, $2, $3)
			ON CONFLICT (x, y) DO UPDATE
			SET team = EXCLUDED.team
		`

		_, err := pool.Exec(r.Context(), query, x, y, input.Team)
		if err != nil {
			log.Printf("claim tile (%d, %d): %v", x, y, err)
			http.Error(w, "Could not claim tile", http.StatusInternalServerError)
			return
		}

		w.WriteHeader(http.StatusNoContent)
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
	mux.Handle("/", http.FileServer(http.Dir("web")))
	mux.HandleFunc("/health", health)
	mux.HandleFunc("/tiles", tiles(pool))
	mux.HandleFunc("/claim", claim(pool))

	log.Println("Listening on http://localhost:7777")
	return http.ListenAndServe("localhost:7777", mux)
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
