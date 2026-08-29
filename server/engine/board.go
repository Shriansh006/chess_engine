// Package engine implements the izana chess engine: a mailbox board with
// FEN handling, legal move generation, alpha-beta search and evaluation.
package engine

import (
	"fmt"
	"strings"
)

const (
	White = 0
	Black = 1
)

const StartFEN = "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1"

// Move encodes a single chess move. Piece codes are FEN-style bytes:
// 'P','N','B','R','Q','K' for white, lowercase for black, 0 for empty.
type Move struct {
	From     int
	To       int
	Piece    byte
	Captured byte
	Promo    byte // 0, or 'Q','R','B','N'
	EP       bool // en passant capture
	EPCapSq  int  // square of the captured pawn (EP only)
	Castle   byte // 0, 'K' (king side) or 'Q' (queen side)
	Double   bool // double pawn push
}

// Undo holds the minimal state needed to reverse a move.
type Undo struct {
	Castling string
	EP       int
	Halfmove int
	Captured byte
	EPCapSq  int
	Hash     uint64 // position hash before the move
}

// Position is a mailbox chess position.
type Position struct {
	Board    [64]byte
	Side     int
	Castling string
	EP       int // en passant target square, -1 if none
	Halfmove int
	Fullmove int

	hash uint64    // incrementally-maintained Zobrist hash of this position
	hist []uint64  // hashes of positions since game start (for repetition)
}

// NewPosition returns the position described by fen.
func NewPosition(fen string) (*Position, error) {
	p := &Position{}
	if fen == "" {
		fen = StartFEN
	}
	if err := p.LoadFEN(fen); err != nil {
		return nil, err
	}
	return p, nil
}

// LoadFEN parses a FEN string into the position.
func (p *Position) LoadFEN(fen string) error {
	parts := strings.Fields(fen)
	if len(parts) < 2 {
		return fmt.Errorf("invalid FEN %q: need at least piece placement and side", fen)
	}
	for i := range p.Board {
		p.Board[i] = 0
	}
	sq := 0
	for _, ch := range parts[0] {
		if ch == '/' {
			continue
		}
		if ch >= '1' && ch <= '8' {
			sq += int(ch - '0')
		} else if isPieceByte(byte(ch)) {
			if sq > 63 {
				return fmt.Errorf("invalid FEN %q: too many squares", fen)
			}
			p.Board[sq] = byte(ch)
			sq++
		} else {
			return fmt.Errorf("invalid FEN %q: bad piece %q", fen, ch)
		}
	}
	if sq != 64 {
		return fmt.Errorf("invalid FEN %q: got %d squares", fen, sq)
	}
	switch parts[1] {
	case "w":
		p.Side = White
	case "b":
		p.Side = Black
	default:
		return fmt.Errorf("invalid FEN %q: bad side %q", fen, parts[1])
	}
	p.Castling = ""
	if len(parts) > 2 && parts[2] != "-" {
		for _, ch := range parts[2] {
			if !strings.ContainsRune("KQkq", ch) {
				return fmt.Errorf("invalid FEN %q: bad castling %q", fen, parts[2])
			}
		}
		p.Castling = parts[2]
	}
	p.EP = -1
	if len(parts) > 3 && parts[3] != "-" {
		ep, err := AlgebraicToSquare(parts[3])
		if err != nil {
			return fmt.Errorf("invalid FEN %q: bad ep square: %w", fen, err)
		}
		p.EP = ep
	}
	p.Halfmove = 0
	if len(parts) > 4 && parts[4] != "-" {
		if _, err := fmt.Sscanf(parts[4], "%d", &p.Halfmove); err != nil {
			return fmt.Errorf("invalid FEN %q: bad halfmove clock", fen)
		}
	}
	p.Fullmove = 1
	if len(parts) > 5 {
		if _, err := fmt.Sscanf(parts[5], "%d", &p.Fullmove); err != nil {
			return fmt.Errorf("invalid FEN %q: bad fullmove number", fen)
		}
	}
	p.hash = p.ComputeHash()
	p.hist = p.hist[:0]
	return nil
}

// ToFEN serializes the position to FEN.
func (p *Position) ToFEN() string {
	var b strings.Builder
	for r := 0; r < 8; r++ {
		empty := 0
		for f := 0; f < 8; f++ {
			pc := p.Board[r*8+f]
			if pc == 0 {
				empty++
			} else {
				if empty > 0 {
					fmt.Fprintf(&b, "%d", empty)
					empty = 0
				}
				b.WriteByte(pc)
			}
		}
		if empty > 0 {
			fmt.Fprintf(&b, "%d", empty)
		}
		if r < 7 {
			b.WriteByte('/')
		}
	}
	side := "w"
	if p.Side == Black {
		side = "b"
	}
	castling := p.Castling
	if castling == "" {
		castling = "-"
	}
	ep := "-"
	if p.EP >= 0 {
		ep = SquareToAlgebraic(p.EP)
	}
	return fmt.Sprintf("%s %s %s %s %d %d", b.String(), side, castling, ep, p.Halfmove, p.Fullmove)
}

// String implements fmt.Stringer.
func (p *Position) String() string { return p.ToFEN() }

// SquareToAlgebraic converts a 0..63 square index (a8=0..h1=63) to algebraic.
func SquareToAlgebraic(sq int) string {
	return string(rune('a'+sq%8)) + string(rune('8'-sq/8))
}

// AlgebraicToSquare converts algebraic notation ("e4") to a square index.
func AlgebraicToSquare(s string) (int, error) {
	if len(s) != 2 || s[0] < 'a' || s[0] > 'h' || s[1] < '1' || s[1] > '8' {
		return -1, fmt.Errorf("bad square %q", s)
	}
	return int('8'-s[1])*8 + int(s[0]-'a'), nil
}

func isPieceByte(b byte) bool {
	switch b {
	case 'P', 'N', 'B', 'R', 'Q', 'K', 'p', 'n', 'b', 'r', 'q', 'k':
		return true
	}
	return false
}

// ColorOf returns White or Black for a piece byte (0 for empty).
func ColorOf(b byte) int {
	if b == 0 {
		return -1
	}
	if b >= 'A' && b <= 'Z' {
		return White
	}
	return Black
}

// TypeOf returns the uppercase piece type for a piece byte (0 for empty).
func TypeOf(b byte) byte {
	if b == 0 {
		return 0
	}
	if b >= 'a' && b <= 'z' {
		return b - 32
	}
	return b
}

// SquareOf returns the square index of the first piece of the given color/type,
// or -1. Used for king lookup.
func (p *Position) SquareOf(color int, pieceType byte) int {
	var target byte
	if color == White {
		target = pieceType
	} else {
		target = pieceType + 32
	}
	for i, pc := range p.Board {
		if pc == target {
			return i
		}
	}
	return -1
}

// Clone returns a deep copy of the position.
func (p *Position) Clone() *Position {
	q := *p
	return &q
}
