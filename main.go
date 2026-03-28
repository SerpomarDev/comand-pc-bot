package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/juangarcia/go-codeact-agent/agent"
)

var indexHTML []byte

type taskRequest struct {
	Task string `json:"task"`
}

func main() {
	loadEnv(".env")

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(indexHTML)
	})
	http.HandleFunc("/run", runHandler)

	addr := ":" + port
	fmt.Printf("go-codeact-agent running at http://localhost%s\n", addr)
	log.Fatal(http.ListenAndServe(addr, nil))
}

func runHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20) 
	var req taskRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Task == "" {
		http.Error(w, "missing task", http.StatusBadRequest)
		return
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming not supported", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("Access-Control-Allow-Origin", "*")

	send := func(event string, payload any) {
		data, _ := json.Marshal(payload)
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, data)
		flusher.Flush()
	}

	ag, err := agent.New()
	if err != nil {
		send("error", map[string]string{"message": err.Error()})
		return
	}

	answer, err := ag.RunTask(r.Context(), req.Task, agent.Callbacks{
		OnIteration: func(num, max int) {
			send("iteration", map[string]int{"num": num, "max": max})
		},
		OnCode: func(lang, code string) {
			send("code", map[string]string{"lang": lang, "code": code})
		},
		OnObservation: func(result agent.ExecutionResult) {
			send("observation", map[string]any{
				"lang":      result.Lang,
				"stdout":    result.Stdout,
				"stderr":    result.Stderr,
				"exit_code": result.ExitCode,
			})
		},
	})
	if err != nil {
		send("error", map[string]string{"message": err.Error()})
		return
	}

	send("answer", map[string]string{"text": answer})
}


func loadEnv(path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		if os.Getenv(key) == "" { 
			os.Setenv(key, val)
		}
	}
}
