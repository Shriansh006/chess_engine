package engine

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func runUCI(t *testing.T, input string) string {
	t.Helper()
	var out bytes.Buffer
	done := make(chan struct{})
	go func() {
		defer close(done)
		RunUCI(strings.NewReader(input), &out)
	}()
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("UCI session did not finish")
	}
	return out.String()
}

func TestUCIHandshake(t *testing.T) {
	out := runUCI(t, "uci\nisready\nquit\n")
	if !strings.Contains(out, "id name izana") || !strings.Contains(out, "uciok") {
		t.Errorf("missing handshake, got:\n%s", out)
	}
	if !strings.Contains(out, "readyok") {
		t.Errorf("isready not answered, got:\n%s", out)
	}
}

func TestUCIBestMove(t *testing.T) {
	out := runUCI(t, "position startpos\ngo movetime 400 depth 4\nquit\n")
	if !strings.Contains(out, "bestmove ") {
		t.Fatalf("no bestmove, got:\n%s", out)
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "bestmove ") {
			move := strings.Fields(line)[1]
			p := mustPos(t, StartFEN)
			if _, err := ParseUCI(p, move); err != nil {
				t.Errorf("bestmove %q is not legal: %v", move, err)
			}
		}
	}
}

func TestUCIPositionMoves(t *testing.T) {
	// after 1.e4 e5, bestmove must be legal for black
	out := runUCI(t, "position startpos moves e2e4 e7e5\ngo movetime 400 depth 4\nquit\n")
	best := bestmoveFrom(t, out)
	if best == "" {
		t.Fatalf("no bestmove, got:\n%s", out)
	}
	p := mustPos(t, StartFEN)
	for _, u := range []string{"e2e4", "e7e5"} {
		m, err := ParseUCI(p, u)
		if err != nil {
			t.Fatalf("setup move %s illegal: %v", u, err)
		}
		p.MakeMove(m)
	}
	if _, err := ParseUCI(p, best); err != nil {
		t.Errorf("bestmove %q not legal after 1.e4 e5: %v", best, err)
	}
}

func TestUCIStopReturnsBestMove(t *testing.T) {
	out := runUCI(t, "position startpos\ngo movetime 5000 depth 20\nstop\nquit\n")
	// even when stopped, a bestmove must be produced
	if best := bestmoveFrom(t, out); best == "" {
		t.Errorf("stop did not yield bestmove, got:\n%s", out)
	}
}

func TestUCIInfoLines(t *testing.T) {
	out := runUCI(t, "position startpos\ngo movetime 400 depth 4\nquit\n")
	if !strings.Contains(out, "info depth") {
		t.Errorf("no info lines, got:\n%s", out)
	}
}

func bestmoveFrom(t *testing.T, out string) string {
	t.Helper()
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "bestmove ") {
			return strings.Fields(line)[1]
		}
	}
	return ""
}