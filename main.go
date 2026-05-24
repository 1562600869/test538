package main

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

type Card struct {
	ID        int64     `json:"id"`
	Title     string    `json:"title"`
	Content   string    `json:"content"`
	Tags      string    `json:"tags"`
	TagsArr   []string  `json:"tags_arr"`
	Likes     int       `json:"likes"`
	CreatedAt time.Time `json:"created_at"`
}

type CreateCardRequest struct {
	Title   string `json:"title"`
	Content string `json:"content"`
	Tags    string `json:"tags"`
}

type CreateCardResponse struct {
	ID       int64  `json:"id"`
	EditCode string `json:"edit_code"`
}

type DeleteCardRequest struct {
	EditCode string `json:"edit_code"`
}

var db *sql.DB

func main() {
	var err error
	db, err = sql.Open("sqlite3", "./cards.db")
	if err != nil {
		panic(err)
	}
	defer db.Close()

	_, err = db.Exec(`
		CREATE TABLE IF NOT EXISTS cards (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			title TEXT NOT NULL,
			content TEXT NOT NULL,
			tags TEXT NOT NULL,
			likes INTEGER DEFAULT 0,
			edit_code TEXT NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)
	`)
	if err != nil {
		panic(err)
	}

	http.HandleFunc("/api/cards", handleCards)
	http.HandleFunc("/api/cards/", handleCardByID)
	http.HandleFunc("/api/tags", handleTags)
	http.Handle("/", http.FileServer(http.Dir("./static")))

	fmt.Println("Server running on http://localhost:8080")
	http.ListenAndServe(":8080", nil)
}

func generateEditCode() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func handleCards(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")

	if r.Method == "OPTIONS" {
		w.WriteHeader(http.StatusOK)
		return
	}

	switch r.Method {
	case "GET":
		getCards(w, r)
	case "POST":
		createCard(w, r)
	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

func handleCardByID(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "POST, DELETE, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")

	if r.Method == "OPTIONS" {
		w.WriteHeader(http.StatusOK)
		return
	}

	pathParts := strings.Split(r.URL.Path, "/")
	if len(pathParts) < 4 {
		http.Error(w, "Invalid path", http.StatusBadRequest)
		return
	}

	id, err := strconv.ParseInt(pathParts[3], 10, 64)
	if err != nil {
		http.Error(w, "Invalid card ID", http.StatusBadRequest)
		return
	}

	if len(pathParts) == 5 && pathParts[4] == "like" {
		if r.Method == "POST" {
			likeCard(w, r, id)
			return
		}
		if r.Method == "DELETE" {
			unlikeCard(w, r, id)
			return
		}
	}

	if r.Method == "DELETE" && len(pathParts) == 4 {
		deleteCard(w, r, id)
		return
	}

	http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
}

func getCards(w http.ResponseWriter, r *http.Request) {
	tag := r.URL.Query().Get("tag")
	sort := r.URL.Query().Get("sort")

	query := "SELECT id, title, content, tags, likes, created_at FROM cards"
	args := []interface{}{}

	if tag != "" {
		query += " WHERE ',' || tags || ',' LIKE ?"
		args = append(args, "%,"+tag+",%")
	}

	if sort == "likes" {
		query += " ORDER BY likes DESC, created_at DESC"
	} else {
		query += " ORDER BY created_at DESC"
	}

	rows, err := db.Query(query, args...)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	cards := []Card{}
	for rows.Next() {
		var card Card
		var tagsStr string
		err := rows.Scan(&card.ID, &card.Title, &card.Content, &tagsStr, &card.Likes, &card.CreatedAt)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		card.Tags = tagsStr
		card.TagsArr = splitAndTrim(tagsStr)
		cards = append(cards, card)
	}

	json.NewEncoder(w).Encode(cards)
}

func createCard(w http.ResponseWriter, r *http.Request) {
	var req CreateCardRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	req.Title = strings.TrimSpace(req.Title)
	req.Content = strings.TrimSpace(req.Content)
	req.Tags = cleanTags(req.Tags)

	if req.Title == "" || req.Content == "" {
		http.Error(w, "Title and content are required", http.StatusBadRequest)
		return
	}

	editCode := generateEditCode()

	result, err := db.Exec(
		"INSERT INTO cards (title, content, tags, edit_code) VALUES (?, ?, ?, ?)",
		req.Title, req.Content, req.Tags, editCode,
	)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	id, _ := result.LastInsertId()

	json.NewEncoder(w).Encode(CreateCardResponse{ID: id, EditCode: editCode})
}

func likeCard(w http.ResponseWriter, r *http.Request, id int64) {
	result, err := db.Exec("UPDATE cards SET likes = likes + 1 WHERE id = ?", id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	rowsAffected, _ := result.RowsAffected()
	if rowsAffected == 0 {
		http.Error(w, "Card not found", http.StatusNotFound)
		return
	}

	var likes int
	db.QueryRow("SELECT likes FROM cards WHERE id = ?", id).Scan(&likes)
	json.NewEncoder(w).Encode(map[string]int{"likes": likes})
}

func unlikeCard(w http.ResponseWriter, r *http.Request, id int64) {
	result, err := db.Exec("UPDATE cards SET likes = likes - 1 WHERE id = ? AND likes > 0", id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	rowsAffected, _ := result.RowsAffected()
	if rowsAffected == 0 {
		http.Error(w, "Card not found", http.StatusNotFound)
		return
	}

	var likes int
	db.QueryRow("SELECT likes FROM cards WHERE id = ?", id).Scan(&likes)
	json.NewEncoder(w).Encode(map[string]int{"likes": likes})
}

func deleteCard(w http.ResponseWriter, r *http.Request, id int64) {
	var req DeleteCardRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	var editCode string
	err := db.QueryRow("SELECT edit_code FROM cards WHERE id = ?", id).Scan(&editCode)
	if err == sql.ErrNoRows {
		http.Error(w, "Card not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	if req.EditCode != editCode {
		http.Error(w, "Invalid edit code", http.StatusForbidden)
		return
	}

	_, err = db.Exec("DELETE FROM cards WHERE id = ?", id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	json.NewEncoder(w).Encode(map[string]string{"status": "success"})
}

func handleTags(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")

	rows, err := db.Query("SELECT tags FROM cards")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	tagSet := make(map[string]bool)
	for rows.Next() {
		var tagsStr string
		rows.Scan(&tagsStr)
		for _, tag := range splitAndTrim(tagsStr) {
			if tag != "" {
				tagSet[tag] = true
			}
		}
	}

	tags := []string{}
	for tag := range tagSet {
		tags = append(tags, tag)
	}

	json.NewEncoder(w).Encode(tags)
}

func splitAndTrim(s string) []string {
	parts := strings.Split(s, ",")
	result := []string{}
	for _, p := range parts {
		trimmed := strings.TrimSpace(p)
		if trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}

func cleanTags(s string) string {
	parts := splitAndTrim(s)
	return strings.Join(parts, ",")
}
