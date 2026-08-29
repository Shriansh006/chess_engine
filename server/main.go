// Command server runs the izana chess engine HTTP API.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"chessengine/engine"
)

type moveRequest struct {
	FEN  string `json:"fen"`
	Move string `json:"move"` // UCI, e.g. "e2e4" / "e7e8q"
}

type bestMoveRequest struct {
	FEN       string `json:"fen"`
	Depth     int    `json:"depth,omitempty"`
	TimeLimit int    `json:"timeMs,omitempty"` // milliseconds
}

type bestMoveResponse struct {
	FEN     string              `json:"fen"`
	Move    engine.MoveInfo     `json:"move"`
	SAN     string              `json:"san"`
	Score   int                 `json:"score"`   // centipawns, side-to-move perspective
	Depth   int                 `json:"depth"`   // completed depth
	Nodes   int                 `json:"nodes"`   // nodes searched
	Ms      int64               `json:"ms"`      // think time
	PV      []string            `json:"pv"`      // principal variation (SAN-ish UCI)
	Status  string              `json:"status"`  // game status after the move
	Winner  string              `json:"winner"`  // "w"/"b" on checkmate, else ""
	Legal   []engine.MoveInfo   `json:"legalMoves"`
}

type positionResponse struct {
	FEN    string            `json:"fen"`
	Status string            `json:"status"`
	Turn   string            `json:"turn"`   // "w" or "b"
	InCheck bool             `json:"inCheck"`
	Eval   int               `json:"eval"`   // centipawns, white perspective
	Legal  []engine.MoveInfo `json:"legalMoves"`
}

// cors wraps the mux: answers preflight OPTIONS requests and tags every
// response with permissive CORS headers (the board UI runs on :4321).
func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, format string, args ...any) {
	writeJSON(w, code, map[string]string{"error": fmt.Sprintf(format, args...)})
}

func withPosition(w http.ResponseWriter, fen string) (*engine.Position, bool) {
	p, err := engine.NewPosition(fen)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid FEN: %v", err)
		return nil, false
	}
	return p, true
}

func statusPayload(p *engine.Position) (status string, winner string) {
	status = string(p.Status())
	if status == "checkmate" {
		if p.Side == engine.White {
			winner = "b" // white to move and mated → black won
		} else {
			winner = "w"
		}
	}
	return
}

func handleStatus(w http.ResponseWriter, r *http.Request) {
	fen := r.URL.Query().Get("fen")
	if fen == "" {
		fen = engine.StartFEN
	}
	p, ok := withPosition(w, fen)
	if !ok {
		return
	}
	status, _ := statusPayload(p)
	turn := "w"
	if p.Side == engine.Black {
		turn = "b"
	}
	legal := make([]engine.MoveInfo, 0, 40)
	for _, m := range p.LegalMoves() {
		legal = append(legal, engine.MoveToInfo(p, m))
	}
	writeJSON(w, http.StatusOK, positionResponse{
		FEN:     p.ToFEN(),
		Status:  status,
		Turn:    turn,
		InCheck: p.InCheck(p.Side),
		Eval:    p.Evaluate(),
		Legal:   legal,
	})
}

func handleMove(w http.ResponseWriter, r *http.Request) {
	var req moveRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad request body: %v", err)
		return
	}
	p, ok := withPosition(w, req.FEN)
	if !ok {
		return
	}
	m, err := engine.ParseUCI(p, req.Move)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "%v", err)
		return
	}
	p.MakeMove(m)
	status, winner := statusPayload(p)
	legal := make([]engine.MoveInfo, 0, 40)
	for _, lm := range p.LegalMoves() {
		legal = append(legal, engine.MoveToInfo(p, lm))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"fen":     p.ToFEN(),
		"move":    engine.MoveToInfo(p, m),
		"san":     engine.SAN(p, m),
		"status":  status,
		"winner":  winner,
		"legalMoves": legal,
	})
}

func handleBestMove(w http.ResponseWriter, r *http.Request) {
	var req bestMoveRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad request body: %v", err)
		return
	}
	p, ok := withPosition(w, req.FEN)
	if !ok {
		return
	}
	if p.Status() != engine.StatusOngoing {
		writeErr(w, http.StatusBadRequest, "game over: %s", p.Status())
		return
	}

	depth := req.Depth
	if depth <= 0 || depth > 12 {
		depth = 5
	}
	budget := time.Duration(req.TimeLimit) * time.Millisecond
	if budget <= 0 {
		budget = 2 * time.Second
	}

	res := engine.FindBestMove(p, depth, budget)
	if res == nil {
		writeErr(w, http.StatusInternalServerError, "no move found")
		return
	}

	san := engine.SAN(p, res.Move)
	p.MakeMove(res.Move)

	pv := make([]string, 0, len(res.Principal))
	{
		// replay PV for UCI strings
		q, err := engine.NewPosition(req.FEN)
		if err == nil {
			for _, m := range res.Principal {
				pv = append(pv, engine.UCI(q, m))
				q.MakeMove(m)
			}
		}
	}

	status, winner := statusPayload(p)
	legal := make([]engine.MoveInfo, 0, 40)
	for _, lm := range p.LegalMoves() {
		legal = append(legal, engine.MoveToInfo(p, lm))
	}
	writeJSON(w, http.StatusOK, bestMoveResponse{
		FEN:    p.ToFEN(),
		Move:   engine.MoveToInfo(p, res.Move),
		SAN:    san,
		Score:  res.Score,
		Depth:  res.Depth,
		Nodes:  res.Nodes,
		Ms:     res.Duration.Milliseconds(),
		PV:     pv,
		Status: status,
		Winner: winner,
		Legal:  legal,
	})
}

func handlePerft(w http.ResponseWriter, r *http.Request) {
	fen := r.URL.Query().Get("fen")
	if fen == "" {
		fen = engine.StartFEN
	}
	depth := 1
	fmt.Sscanf(r.URL.Query().Get("depth"), "%d", &depth)
	if depth < 0 || depth > 7 {
		writeErr(w, http.StatusBadRequest, "depth must be 0..7")
		return
	}
	p, ok := withPosition(w, fen)
	if !ok {
		return
	}
	start := time.Now()
	nodes := engine.Perft(p, depth)
	writeJSON(w, http.StatusOK, map[string]any{
		"fen":    p.ToFEN(),
		"depth":  depth,
		"nodes":  nodes,
		"ms":     time.Since(start).Milliseconds(),
	})
}

func main() {
	addr := flag.String("addr", "localhost:8080", "listen address")
	uciMode := flag.Bool("uci", false, "run as a UCI chess engine on stdin/stdout")
	flag.Parse()

	if *uciMode {
		engine.RunUCI(os.Stdin, os.Stdout)
		return
	}
	// Engine convention: when stdin is piped (a GUI/bridge launched us with no
	// arguments), behave as a UCI engine rather than an HTTP server.
	if fi, err := os.Stdin.Stat(); err == nil && fi.Mode()&os.ModeCharDevice == 0 {
		engine.RunUCI(os.Stdin, os.Stdout)
		return
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/status", handleStatus)
	mux.HandleFunc("POST /api/move", handleMove)
	mux.HandleFunc("POST /api/bestmove", handleBestMove)
	mux.HandleFunc("GET /api/perft", handlePerft)
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "engine": "izana 0.0.1"})
	})

	log.Printf("izana engine server listening on http://%s", *addr)
	if err := http.ListenAndServe(*addr, cors(mux)); err != nil {
		log.Fatal(err)
	}
}
