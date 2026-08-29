package engine

import "math/rand/v2"

// zobrist holds the random 64-bit keys used to hash a position.
// The table is deterministic (fixed seed) so hashes are stable across runs.
type zobrist struct {
	ps       [12][64]uint64 // piece index (color*6 + type) -> square
	side     uint64         // XORed when black is to move
	castling [16]uint64     // 4-bit rights mask -> key
	ep       [8]uint64      // en passant file -> key
}

var zob = initZobrist()

func initZobrist() zobrist {
	rng := rand.New(rand.NewPCG(0x9E3779B97F4A7C15, 0xBF58476D1CE4E5B9))
	var z zobrist
	for i := range z.ps {
		for j := range z.ps[i] {
			z.ps[i][j] = rng.Uint64()
		}
	}
	z.side = rng.Uint64()
	for i := range z.castling {
		z.castling[i] = rng.Uint64()
	}
	for i := range z.ep {
		z.ep[i] = rng.Uint64()
	}
	return z
}

// pieceIdx maps a piece byte to a zobrist index: 0..5 white, 6..11 black.
func pieceIdx(b byte) int {
	var ti int
	switch TypeOf(b) {
	case 'P':
		ti = 0
	case 'N':
		ti = 1
	case 'B':
		ti = 2
	case 'R':
		ti = 3
	case 'Q':
		ti = 4
	case 'K':
		ti = 5
	}
	if ColorOf(b) == Black {
		ti += 6
	}
	return ti
}

// castlingMask converts the "KQkq" string into a 4-bit mask (0..15).
func castlingMask(c string) int {
	m := 0
	for i := 0; i < len(c); i++ {
		switch c[i] {
		case 'K':
			m |= 1
		case 'Q':
			m |= 2
		case 'k':
			m |= 4
		case 'q':
			m |= 8
		}
	}
	return m
}

// ComputeHash builds the position hash from scratch.
func (p *Position) ComputeHash() uint64 {
	var h uint64
	for sq, pc := range p.Board {
		if pc != 0 {
			h ^= zob.ps[pieceIdx(pc)][sq]
		}
	}
	if p.Side == Black {
		h ^= zob.side
	}
	h ^= zob.castling[castlingMask(p.Castling)]
	if p.EP >= 0 {
		h ^= zob.ep[p.EP%8]
	}
	return h
}

// Hash returns the incrementally-maintained position hash.
func (p *Position) Hash() uint64 { return p.hash }

// IsRepetition reports whether the current position has occurred at least once
// before since the last irreversible move (capture/pawn move). This is the
// engine's draw-by-repetition detector — a position that recurs once more is
// scored as a draw in search so the engine never shuffles into a threefold.
func (p *Position) IsRepetition() bool {
	n := p.Halfmove // number of reversible plies since the last irreversible move
	if n <= 0 || len(p.hist) == 0 {
		return false
	}
	start := len(p.hist) - n
	if start < 0 {
		start = 0
	}
	for i := start; i < len(p.hist); i++ {
		if p.hist[i] == p.hash {
			return true
		}
	}
	return false
}