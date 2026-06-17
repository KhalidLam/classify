package api

import (
	"context"
	"encoding/json"
	"net/http"
	"time"
)

type classifyRequest struct {
	Text   string   `json:"text"`
	Labels []string `json:"labels"`
}

type classifyResponse struct {
	Label      string  `json:"label"`
	Confidence float64 `json:"confidence"`
	Provider   string  `json:"provider"`
	Cached     bool    `json:"cached"`
	LatencyMS  int64   `json:"latency_ms"`
}

type errResponse struct {
	Error string `json:"error"`
}

func (s *Server) handleClassify(w http.ResponseWriter, r *http.Request) {
	var req classifyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, errResponse{Error: "invalid JSON body"})
		return
	}

	if l := len(req.Text); l < 1 || l > 4000 {
		writeJSON(w, http.StatusBadRequest, errResponse{Error: "text must be between 1 and 4000 characters"})
		return
	}
	if n := len(req.Labels); n < 2 || n > 20 {
		writeJSON(w, http.StatusBadRequest, errResponse{Error: "labels must contain between 2 and 20 items"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	result, err := s.classifier.Classify(ctx, req.Text, req.Labels)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, errResponse{Error: "all providers failed; try again later"})
		return
	}

	writeJSON(w, http.StatusOK, classifyResponse{
		Label:      result.Label,
		Confidence: result.Confidence,
		Provider:   result.Provider,
		Cached:     result.Cached,
		LatencyMS:  result.LatencyMS,
	})
}

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	if err := s.cache.Ping(ctx); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, errResponse{Error: "redis unavailable: " + err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
