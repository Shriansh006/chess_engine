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

// diverseFENs covers castling variants, en-passant squares, promotions,
// black-to-move, endgames, and odd clocks — the Phase-1 round-trip gate.
var diverseFENs = []string{
	StartFEN,
	"r3k2r/p1ppqpb1/bn2pnp1/3PN3/1p2P3/2N2Q1p/PPPBBPPP/R3K2R w KQkq - 0 1", // kiwipete
	"8/2p5/3p4/KP5r/1R3p1k/8/4P1P1/8 w - - 0 1",                          // en-passant discovered check
	"r3k2r/Pppp1ppp/1b3nbN/nP6/BBP1P3/q4N2/Pp1P2PP/R2Q1RK1 w kq - 0 1",   // promotions/underpromotion
	"rnbq1k1r/pp1Pbppp/2p5/8/2B5/8/PPP1NnPP/RNBQK2R w KQ - 1 8",          // pinned bishop, KQ rights
	"r4rk1/1pp1qppp/p1np1n2/2b1p1B1/2B1P1b1/P1NP1N2/1PP1QPPP/R4RK1 w - - 0 10",
	"r1bqkbnr/pppp1ppp/2n5/4p3/4P3/5N2/PPPP1PPP/RNBQKB1R w KQkq - 2 3", // black knight developed
	"4k3/8/8/8/8/8/4P3/4K3 w - - 0 1",                                  // K+P endgame
	"8/8/8/8/8/5k2/8/4K3 w - - 0 1",                                    // bare kings
	"8/5p2/8/8/8/8/7K/4k3 w - - 0 1",                                   // K+p
	"6k1/8/5K2/8/8/8/8/6Q1 b - - 0 1",                                  // K+Q, black to move
	"2k5/8/8/8/8/8/4B3/4K2B w - - 0 1",                                 // bishop pair endgame
	"7k/8/8/8/8/8/4N3/4K2N w - - 0 1",                                  // two knights
	"8/3p4/8/8/8/8/4P3/4K3 b - - 3 12",                                 // black to move, clocks
	"rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR b KQkq - 0 1",         // start, black to move
	"4k3/8/8/8/8/8/8/4K2R w K - 0 1",                                   // kingside only
	"4k3/8/8/8/8/8/8/R3K3 w Q - 0 1",                                   // queenside only
	"4k3/8/8/8/8/8/8/R3K2R b KQ - 0 1",                                 // white both, black to move
	"4k3/8/8/8/8/8/8/4K2R w Kq - 0 1",                                  // white K + black q rights
	"rnbqkbnr/ppp1pppp/8/3p4/3PP3/8/PPP2PPP/RNBQKBNR b KQkq e3 0 2",    // ep target e3
	"rnbqkbnr/ppp1p1pp/8/3p1p2/3P4/2N5/PPP1PPPP/R1BQKBNR w KQkq f6 0 4",// ep target f6
	"8/8/8/2k5/8/4K3/8/8 w - - 0 1",                                    // kings center
	"8/8/4k3/8/8/3K4/8/8 b - - 99 80",                                  // high clocks
	"8/8/8/8/8/8/5PPP/6K1 w - - 0 1",                                   // triple pawns
}

func TestFENRoundTrip(t *testing.T) {
	if len(diverseFENs) < 20 {
		t.Fatalf("need 20+ diverse FENs, have %d", len(diverseFENs))
	}
	for _, fen := range diverseFENs {
		p := mustPos(t, fen)
		if got := p.ToFEN(); got != fen {
			t.Errorf("round-trip: got %q want %q", got, fen)
		}
	}
}

func TestZobristHash(t *testing.T) {
	for _, fen := range diverseFENs {
		p := mustPos(t, fen)
		if p.Hash() != p.ComputeHash() {
			t.Errorf("incremental hash != from-scratch for %q", fen)
		}
	}
}

// TestMakeUnmakeBitExact: make/unmake must restore the position bit-exactly
// (FEN, Zobrist hash, and repetition history) after random move sequences,
// and the incremental hash must match a from-scratch recompute at every step.
func TestMakeUnmakeBitExact(t *testing.T) {
	rng := rand.New(rand.NewSource(12345))
	for g := 0; g < 200; g++ {
		p := mustPos(t, StartFEN)
		for ply := 0; ply < 120; ply++ {
			moves := p.LegalMoves()
			if len(moves) == 0 {
				break
			}
			beforeFEN := p.ToFEN()
			beforeHash := p.Hash()
			beforeHist := len(p.hist)
			m := moves[rng.Intn(len(moves))]

			undo := p.MakeMove(m)
			if p.InCheck(1-p.Side) {
				t.Fatalf("mover left in check after %v (fen %s)", m, beforeFEN)
			}
			if p.Hash() != p.ComputeHash() {
				t.Fatalf("hash mismatch after make %v: inc=%x compute=%x", m, p.Hash(), p.ComputeHash())
			}

			p.UnmakeMove(m, undo)
			if got := p.ToFEN(); got != beforeFEN {
				t.Fatalf("unmake fen mismatch: got %q want %q (move %v)", got, beforeFEN, m)
			}
			if p.Hash() != beforeHash {
				t.Fatalf("unmake hash mismatch: got %x want %x (move %v)", p.Hash(), beforeHash, m)
			}
			if len(p.hist) != beforeHist {
				t.Fatalf("unmake hist mismatch: got %d want %d (move %v)", len(p.hist), beforeHist, m)
			}
			if p.Hash() != p.ComputeHash() {
				t.Fatalf("hash != from-scratch after unmake (move %v)", m)
			}

			p.MakeMove(m)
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

// TestRepetitionDetection: the starting position must be flagged once it
// recurs, i.e. after 1.Nf3 Nf6 2.Ng1 Ng8. A capture breaks the chain.
func TestRepetitionDetection(t *testing.T) {
	apply := func(p *Position, ucis ...string) {
		t.Helper()
		for _, u := range ucis {
			m, ok := findUCI(p, u)
			if !ok {
				t.Fatalf("move %s not legal in %s", u, p.ToFEN())
			}
			p.MakeMove(m)
		}
	}

	t.Run("flags start after Nf3 Nf6 Ng1 Ng8", func(t *testing.T) {
		p := mustPos(t, StartFEN)
		if p.IsRepetition() {
			t.Fatal("fresh position must not be a repetition")
		}
		apply(p, "g1f3", "g8f6", "f3g1", "f6g8")
		if !p.IsRepetition() {
			t.Fatalf("expected repetition after knight shuffle, fen=%s", p.ToFEN())
		}
	})

	t.Run("recurring rook shuffle", func(t *testing.T) {
		// Rh4-h5 Kg7 Rh4 Kg8 → the start position recurs (white to move again)
		p := mustPos(t, "6k1/8/8/8/7R/8/8/K7 w - - 0 1")
		apply(p, "h4h5", "g8g7", "h5h4", "g7g8")
		if !p.IsRepetition() {
			t.Fatalf("expected repetition after Rh5 Kg7 Rh4 Kg8, fen=%s", p.ToFEN())
		}
	})

	t.Run("pawn move resets the window", func(t *testing.T) {
		p := mustPos(t, StartFEN)
		apply(p, "g1f3", "g8f6", "f3g1", "f6g8") // start recurs → flagged
		if !p.IsRepetition() {
			t.Fatalf("expected repetition before pawn move, fen=%s", p.ToFEN())
		}
		apply(p, "e2e4") // white pawn move is irreversible → resets the window
		if p.IsRepetition() {
			t.Fatalf("pawn move must reset repetition, fen=%s", p.ToFEN())
		}
	})

	t.Run("capture resets the window", func(t *testing.T) {
		// Ra2 shuffle: 1.Ra6 Kg8 2.Ra2 Kh8 → start recurs (white to move)
		p := mustPos(t, "7k/8/8/8/8/8/R6p/K7 w - - 0 1")
		apply(p, "a2a6", "h8g8", "a6a2", "g8h8")
		if !p.IsRepetition() {
			t.Fatalf("expected repetition after rook shuffle, fen=%s", p.ToFEN())
		}
		apply(p, "a2h2") // Rxh2 capture → irreversible → resets the window
		if p.IsRepetition() {
			t.Fatalf("capture must reset repetition, fen=%s", p.ToFEN())
		}
	})

	t.Run("one occurrence is not a repetition", func(t *testing.T) {
		p := mustPos(t, StartFEN)
		apply(p, "g1f3", "g8f6") // start only occurs once (no return)
		if p.IsRepetition() {
			t.Fatalf("no repetition expected, fen=%s", p.ToFEN())
		}
	})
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
