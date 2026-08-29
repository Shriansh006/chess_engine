package engine

import (
	"math/rand"
	"testing"
	"time"
)

func mustPos(t *testing.T, fen string) *Position {
	t.Helper()
	p, err := NewPosition(fen)
	if err != nil {
		t.Fatalf("NewPosition(%q): %v", fen, err)
	}
	return p
}

func TestFENRoundTrip(t *testing.T) {
	fens := []string{
		StartFEN,
		"r3k2r/p1ppqpb1/bn2pnp1/3PN3/1p2P3/2N2Q1p/PPPBBPPP/R3K2R w KQkq - 0 1",
		"rnbq1k1r/pp1Pbppp/2p5/8/2B5/8/PPP1NnPP/RNBQK2R w KQ - 1 8",
		"8/2p5/3p4/KP5r/1R3p1k/8/4P1P1/8 b - - 3 42",
	}
	for _, fen := range fens {
		if got := mustPos(t, fen).ToFEN(); got != fen {
			t.Errorf("round-trip: got %q want %q", got, fen)
		}
	}
}

// The movegen gate: perft must match published values exactly.
func TestPerft(t *testing.T) {
	cases := []struct {
		fen      string
		expected []int // expected[d-1] = perft(d)
	}{
		{"rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1", []int{20, 400, 8902, 197281}},
		{"r3k2r/p1ppqpb1/bn2pnp1/3PN3/1p2P3/2N2Q1p/PPPBBPPP/R3K2R w KQkq - 0 1", []int{48, 2039, 97862}},
		{"8/2p5/3p4/KP5r/1R3p1k/8/4P1P1/8 w - - 0 1", []int{14, 191, 2812, 43238, 674624}},
		{"r3k2r/Pppp1ppp/1b3nbN/nP6/BBP1P3/q4N2/Pp1P2PP/R2Q1RK1 w kq - 0 1", []int{6, 264, 9467, 422333}},
		{"rnbq1k1r/pp1Pbppp/2p5/8/2B5/8/PPP1NnPP/RNBQK2R w KQ - 1 8", []int{44, 1486, 62379, 2103487}},
		{"r4rk1/1pp1qppp/p1np1n2/2b1p1B1/2B1P1b1/P1NP1N2/1PP1QPPP/R4RK1 w - - 0 10", []int{46, 2079, 89890}},
	}
	for _, tc := range cases {
		p := mustPos(t, tc.fen)
		for d, want := range tc.expected {
			if got := Perft(p, d+1); got != want {
				t.Errorf("perft(%q, %d) = %d, want %d", tc.fen, d+1, got, want)
			}
		}
	}
}

func TestMakeUnmakeIntegrity(t *testing.T) {
	rng := rand.New(rand.NewSource(12345))
	for g := 0; g < 200; g++ {
		p := mustPos(t, StartFEN)
		for ply := 0; ply < 120; ply++ {
			moves := p.LegalMoves()
			if len(moves) == 0 {
				break
			}
			before := p.ToFEN()
			m := moves[rng.Intn(len(moves))]
			undo := p.MakeMove(m)
			if p.InCheck(1 - p.Side) {
				t.Fatalf("mover left in check after %v (fen %s)", m, before)
			}
			p.UnmakeMove(m, undo)
			if got := p.ToFEN(); got != before {
				t.Fatalf("unmake mismatch: got %q want %q (move %v)", got, before, m)
			}
			p.MakeMove(m)
		}
	}
}

func TestGameStatus(t *testing.T) {
	// fool's mate
	p := mustPos(t, StartFEN)
	for _, uci := range []string{"f2f3", "e7e5", "g2g4", "d8h4"} {
		m, ok := findUCI(p, uci)
		if !ok {
			t.Fatalf("move %s not found", uci)
		}
		p.MakeMove(m)
	}
	if p.Status() != StatusCheckmate {
		t.Errorf("fool's mate: got %q want checkmate", p.Status())
	}

	// stalemate
	p = mustPos(t, "7k/5Q2/6K1/8/8/8/8/8 b - - 0 1")
	if p.Status() != StatusStalemate {
		t.Errorf("stalemate: got %q want stalemate", p.Status())
	}
}

func TestFindBestMove(t *testing.T) {
	t.Run("mate in 1", func(t *testing.T) {
		p := mustPos(t, "6k1/5ppp/8/8/8/8/8/R5K1 w - - 0 1")
		r := FindBestMove(p, 3, time.Second)
		if r == nil || SquareToAlgebraic(r.Move.To) != "a8" {
			t.Errorf("expected Ra8#, got %+v", r)
		}
	})
	t.Run("takes hanging queen", func(t *testing.T) {
		// black queen on e5 is attacked by the f3 knight and defended by nothing
		p := mustPos(t, "rnb1kbnr/pppp1ppp/8/4q3/8/5N2/PPPPPPPP/RNBQKB1R w KQkq - 0 1")
		r := FindBestMove(p, 3, 2*time.Second)
		if r == nil || TypeOf(r.Move.Captured) != 'Q' {
			t.Errorf("expected Nxe5 (queen capture), got %+v", r)
		}
	})
	t.Run("returns legal move", func(t *testing.T) {
		p := mustPos(t, "r1bqkb1r/pppp1ppp/2n2n2/4p3/2B1P3/5Q2/PPPP1PPP/RNB1K1NR w KQkq - 4 4")
		r := FindBestMove(p, 4, 1500*time.Millisecond)
		if r == nil {
			t.Fatal("no move returned")
		}
		for _, m := range p.LegalMoves() {
			if EqualMoves(m, r.Move) {
				return
			}
		}
		t.Errorf("illegal move returned: %+v", r.Move)
	})
}

func findUCI(p *Position, uci string) (Move, bool) {
	for _, m := range p.LegalMoves() {
		if UCI(p, m) == uci {
			return m, true
		}
	}
	return Move{}, false
}
