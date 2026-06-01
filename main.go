package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

var version string

func main() {
	version = os.Getenv("APP_VERSION")
	if version == "" {
		version = "v1"
	}

	// Main API server on :8080 (keploy intercepts this)
	mux := http.NewServeMux()
	mux.HandleFunc("/api/user", handleUser)
	mux.HandleFunc("/api/status", handleStatus)
	mux.HandleFunc("/api/product", handleProduct)
	mux.HandleFunc("/api/report", handleReport)
	mux.HandleFunc("/api/counter", handleCounter)
	mux.HandleFunc("/api/config", handleConfig)
	mux.HandleFunc("/api/header-change", handleHeaderChange)
	mux.HandleFunc("/api/enrich", handleEnrich)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, "ok")
	})

	log.Printf("Starting rejection-testapp (%s) on :8080", version)
	if err := http.ListenAndServe(":8080", mux); err != nil {
		log.Fatal(err)
	}
}

// --- 1. HIGH_RISK: removed field ---
// v1: returns id, name, email, role
// v2: returns id, name, role (email removed -> SCHEMA_BROKEN)
func handleUser(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	if version == "v2" {
		json.NewEncoder(w).Encode(map[string]interface{}{
			"id":   1,
			"name": "Alice",
			"role": "admin",
		})
		return
	}

	json.NewEncoder(w).Encode(map[string]interface{}{
		"id":    1,
		"name":  "Alice",
		"email": "alice@test.com",
		"role":  "admin",
	})
}

// --- 2. HIGH_RISK: status code changed ---
// v1: 200 OK with healthy status
// v2: 500 with degraded status (STATUS_CODE_CHANGED)
func handleStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	if version == "v2" {
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"status": "degraded",
			"error":  "db connection failed",
		})
		return
	}

	json.NewEncoder(w).Encode(map[string]interface{}{
		"status": "healthy",
		"uptime": "99.9%",
	})
}

// --- 3. HIGH_RISK: type change ---
// v1: price is a string "29.99"
// v2: price is a number 29.99 (SCHEMA_BROKEN, type change)
func handleProduct(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	if version == "v2" {
		json.NewEncoder(w).Encode(map[string]interface{}{
			"id":      1,
			"price":   29.99,
			"inStock": true,
		})
		return
	}

	json.NewEncoder(w).Encode(map[string]interface{}{
		"id":      1,
		"price":   "29.99",
		"inStock": true,
	})
}

// --- 4. LOW_RISK_NO_NOISE: non-JSON body ---
// v1: HTML report v1
// v2: HTML report v2 (body differs but not JSON -> noise extraction fails)
func handleReport(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html")

	if version == "v2" {
		fmt.Fprint(w, "<h1>Report v2</h1><p>Minor issues detected</p>")
		return
	}

	fmt.Fprint(w, "<h1>Report v1</h1><p>All systems operational</p>")
}

// --- 5. LOW_RISK_NO_NOISE: root-level JSON change ---
// v1: root-level JSON string "hello-v1"
// v2: root-level JSON string "hello-v2" (jsondiff produces empty paths -> ROOT_LEVEL_CHANGE)
func handleCounter(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	if version == "v2" {
		json.NewEncoder(w).Encode("hello-v2")
		return
	}

	json.NewEncoder(w).Encode("hello-v1")
}

// --- 6. Multiple external calls with some unmatched in v2 ---
// Calls 5 internal endpoints (simulating external services). Keploy mocks these outgoing HTTP calls.
// v1: calls with id=1 -> 5 mocks recorded
// v2: posts and users still use id=1 (matched), but comments/todos/albums use id=999 (unmatched)
func handleConfig(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	client := &http.Client{
		Timeout:   5 * time.Second,
		Transport: &http.Transport{DisableKeepAlives: true},
	}
	base := "http://dep-service:8080"

	type call struct {
		key    string
		method string
		url    string
		body   string
	}

	// v1 and v2 both call posts and users with GET (these will match)
	calls := []call{
		{"post", "GET", base + "/posts?id=1", ""},
		{"user", "GET", base + "/users?id=1", ""},
	}

	if version == "v2" {
		// Use POST with body — completely different method + payload = no fuzzy match possible
		calls = append(calls,
			call{"comments", "POST", base + "/comments", `{"action":"create","data":"new-comment"}`},
			call{"todo", "POST", base + "/todos", `{"action":"create","data":"new-todo"}`},
			call{"album", "POST", base + "/albums", `{"action":"create","data":"new-album"}`},
		)
	} else {
		// v1: GET requests — these get recorded as mocks
		calls = append(calls,
			call{"comments", "GET", base + "/comments?id=1", ""},
			call{"todo", "GET", base + "/todos?id=1", ""},
			call{"album", "GET", base + "/albums?id=1", ""},
		)
	}

	result := make(map[string]interface{})
	for _, c := range calls {
		var resp *http.Response
		var err error
		if c.method == "POST" {
			resp, err = client.Post(c.url, "application/json", strings.NewReader(c.body))
		} else {
			resp, err = client.Get(c.url)
		}
		if err != nil {
			result[c.key] = map[string]string{"error": err.Error()}
			continue
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		var parsed interface{}
		if json.Unmarshal(body, &parsed) == nil {
			result[c.key] = parsed
		} else {
			result[c.key] = string(body)
		}
	}

	json.NewEncoder(w).Encode(result)
}

// --- 7. HIGH_RISK: Content-Type header change ---
// v1: application/json response
// v2: text/plain response (HEADER_CHANGED on Content-Type -> HIGH risk)
func handleHeaderChange(w http.ResponseWriter, r *http.Request) {
	if version == "v2" {
		w.Header().Set("Content-Type", "text/plain")
		fmt.Fprint(w, "format=plain")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"format": "json"})
}

// --- 8. HIGH_RISK + MATCHING MOCKS -> RED bucket ("Likely app behavior change") ---
// This is the one scenario the other endpoints don't cover: a failure where the
// inputs were reproduced faithfully but the app's own response changed.
//
// The outgoing GET to dep-service is IDENTICAL in v1 and v2, so the recorded
// mock matches at replay (MatchedCalls > 0, zero UnmatchedCalls, no Generic
// mock, app answered). The app's OWN logic then diverges in v2 by dropping the
// `email` field (a HIGH_RISK schema break). Because every outgoing call matched
// yet the test still fails, classifyHighRiskFailure returns
// "keploy found matching mocks, please check your api behavior on this request"
// -> the recordings chart paints this RED. Contrast with /api/user (same diff,
// but no outgoing call -> FlakyAPIBehavior -> YELLOW) and /api/config
// (unmatched outgoing call -> UnrecognizedCall -> YELLOW).
func handleEnrich(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	client := &http.Client{
		Timeout:   5 * time.Second,
		Transport: &http.Transport{DisableKeepAlives: true},
	}

	// Identical request in v1 and v2 -> matches the recorded mock at replay.
	upstream := map[string]interface{}{}
	if resp, err := client.Get("http://dep-service:8080/users?id=1"); err == nil {
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		_ = json.Unmarshal(body, &upstream)
	}

	out := map[string]interface{}{
		"id":    1,
		"name":  upstream["name"],
		"email": "alice@test.com",
		"tier":  "gold",
	}

	if version == "v2" {
		// App behavior change ONLY — the upstream call above was unchanged and
		// served from its mock. Dropping a field is a HIGH_RISK schema break.
		delete(out, "email")
	}

	json.NewEncoder(w).Encode(out)
}
