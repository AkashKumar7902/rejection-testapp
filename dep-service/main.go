package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
)

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("/posts", handlePosts)
	mux.HandleFunc("/users", handleUsers)
	mux.HandleFunc("/comments", handleComments)
	mux.HandleFunc("/todos", handleTodos)
	mux.HandleFunc("/albums", handleAlbums)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "ok")
	})

	log.Println("Starting dep-service on :8080")
	if err := http.ListenAndServe(":8080", mux); err != nil {
		log.Fatal(err)
	}
}

func handlePosts(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	id := r.URL.Query().Get("id")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"id": id, "title": "Post " + id, "body": "Content of post " + id,
	})
}

func handleUsers(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	id := r.URL.Query().Get("id")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"id": id, "name": "User " + id, "email": "user" + id + "@test.com",
	})
}

func handleComments(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	id := r.URL.Query().Get("id")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"id": id, "text": "Comment for " + id, "author": "commenter-" + id,
	})
}

func handleTodos(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	id := r.URL.Query().Get("id")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"id": id, "task": "Todo " + id, "done": false,
	})
}

func handleAlbums(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	id := r.URL.Query().Get("id")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"id": id, "title": "Album " + id, "photoCount": 10,
	})
}
