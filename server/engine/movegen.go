package engine

import "strings"

var knightDeltas = [8][2]int{{-2, -1}, {-2, 1}, {-1, -2}, {-1, 2}, {1, -2}, {1, 2}, {2, -1}, {2, 1}}
var kingDeltas = [8][2]int{{-1, -1}, {-1, 0}, {-1, 1}, {0, -1}, {0, 1}, {1, -1}, {1, 0}, {1, 1}}
var bishopDirs = [4][2]int{{-1, -1}, {-1, 1}, {1, -1}, {1, 1}}
var rookDirs = [4][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}}

// IsSquareAttacked reports whether sq is attacked by any piece of byColor.
func (p *Position) IsSquareAttacked(sq, byColor int) bool {
	r, f := sq/8, sq%8

	// pawns
	var pawn byte = 'P'
	pr := r + 1
	if byColor == Black {
		pawn = 'p'
		pr = r - 1
	}
	if pr >= 0 && pr < 8 {
		for _, df := range [2]int{-1, 1} {
			pf := f + df
			if pf >= 0 && pf < 8 && p.Board[pr*8+pf] == pawn {
				return true
			}
		}
	}

	// knights
	var knight byte = 'N'
	if byColor == Black {
		knight = 'n'
	}
	for _, d := range knightDeltas {
		nr, nf := r+d[0], f+d[1]
		if nr >= 0 && nr < 8 && nf >= 0 && nf < 8 && p.Board[nr*8+nf] == knight {
			return true
		}
	}

	// king
	var king byte = 'K'
	if byColor == Black {
		king = 'k'
	}
	for _, d := range kingDeltas {
		nr, nf := r+d[0], f+d[1]
		if nr >= 0 && nr < 8 && nf >= 0 && nf < 8 && p.Board[nr*8+nf] == king {
			return true
		}
	}

	// sliders
	var bishop, rook, queen byte = 'B', 'R', 'Q'
	if byColor == Black {
		bishop, rook, queen = 'b', 'r', 'q'
	}
	for _, d := range bishopDirs {
		nr, nf := r+d[0], f+d[1]
		for nr >= 0 && nr < 8 && nf >= 0 && nf < 8 {
			pc := p.Board[nr*8+nf]
			if pc != 0 {
				if pc == bishop || pc == queen {
					return true
				}
				break
			}
			nr += d[0]
			nf += d[1]
		}
	}
	for _, d := range rookDirs {
		nr, nf := r+d[0], f+d[1]
		for nr >= 0 && nr < 8 && nf >= 0 && nf < 8 {
			pc := p.Board[nr*8+nf]
			if pc != 0 {
				if pc == rook || pc == queen {
					return true
				}
				break
			}
			nr += d[0]
			nf += d[1]
		}
	}
	return false
}

// InCheck reports whether the given color's king is attacked.
func (p *Position) InCheck(color int) bool {
	k := p.SquareOf(color, 'K')
	if k < 0 {
		return false
	}
	return p.IsSquareAttacked(k, 1-color)
}

// GenerateMoves returns all pseudo-legal moves for the side to move.
func (p *Position) GenerateMoves() []Move {
	return p.generate(false)
}

// GenerateMovesCaptures returns pseudo-legal capture moves only (incl. en
// passant and queen promotions) — much cheaper for quiescence search.
func (p *Position) GenerateMovesCaptures() []Move {
	return p.generate(true)
}

func (p *Position) generate(capturesOnly bool) []Move {
	moves := make([]Move, 0, 48)
	us := p.Side
	them := 1 - us

	for sq := 0; sq < 64; sq++ {
		pc := p.Board[sq]
		if pc == 0 || ColorOf(pc) != us {
			continue
		}
		pt := TypeOf(pc)
		r, f := sq/8, sq%8

		switch pt {
		case 'P':
			dir := -1
			startRank, promoRank := 6, 0
			if us == Black {
				dir, startRank, promoRank = 1, 1, 7
			}
			// pushes
			if nr := r + dir; nr >= 0 && nr < 8 {
				one := nr*8 + f
				if !capturesOnly && p.Board[one] == 0 {
					if nr == promoRank {
						for _, promo := range []byte{'Q', 'R', 'B', 'N'} {
							moves = append(moves, Move{From: sq, To: one, Piece: pc, Promo: promo})
						}
					} else {
						moves = append(moves, Move{From: sq, To: one, Piece: pc})
						if r == startRank {
							two := (r+2*dir)*8 + f
							if p.Board[two] == 0 {
								moves = append(moves, Move{From: sq, To: two, Piece: pc, Double: true})
							}
						}
					}
				}
				// captures
				for _, df := range [2]int{-1, 1} {
					nf := f + df
					if nf < 0 || nf > 7 {
						continue
					}
					target := nr*8 + nf
					tp := p.Board[target]
					if tp != 0 && ColorOf(tp) == them {
						if nr == promoRank {
							for _, promo := range []byte{'Q', 'R', 'B', 'N'} {
								moves = append(moves, Move{From: sq, To: target, Piece: pc, Captured: tp, Promo: promo})
							}
						} else {
							moves = append(moves, Move{From: sq, To: target, Piece: pc, Captured: tp})
						}
					} else if p.EP >= 0 && target == p.EP {
						capSq := r*8 + nf // enemy pawn is beside us, same rank
						moves = append(moves, Move{From: sq, To: target, Piece: pc, Captured: p.Board[capSq], EP: true, EPCapSq: capSq})
					}
				}
			}

		case 'N', 'K':
			deltas := knightDeltas
			if pt == 'K' {
				deltas = kingDeltas
			}
			for _, d := range deltas {
				nr, nf := r+d[0], f+d[1]
				if nr < 0 || nr > 7 || nf < 0 || nf > 7 {
					continue
				}
				target := nr*8 + nf
				tp := p.Board[target]
				if capturesOnly {
					if tp != 0 && ColorOf(tp) == them {
						moves = append(moves, Move{From: sq, To: target, Piece: pc, Captured: tp})
					}
				} else if tp == 0 || ColorOf(tp) == them {
					moves = append(moves, Move{From: sq, To: target, Piece: pc, Captured: tp})
				}
			}
			if pt == 'K' && !capturesOnly {
				moves = append(moves, p.castleMoves(sq, us, them)...)
			}

		default: // sliders: B, R, Q
			var dirs [8][2]int
			nDirs := 0
			switch pt {
			case 'B':
				dirs, nDirs = [8][2]int{{-1, -1}, {-1, 1}, {1, -1}, {1, 1}}, 4
			case 'R':
				dirs, nDirs = [8][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}}, 4
			default:
				dirs = [8][2]int{{-1, -1}, {-1, 1}, {1, -1}, {1, 1}, {-1, 0}, {1, 0}, {0, -1}, {0, 1}}
				nDirs = 8
			}
			for di := 0; di < nDirs; di++ {
				d := dirs[di]
				nr, nf := r+d[0], f+d[1]
				for nr >= 0 && nr < 8 && nf >= 0 && nf < 8 {
					target := nr*8 + nf
					tp := p.Board[target]
					if tp == 0 {
						if !capturesOnly {
							moves = append(moves, Move{From: sq, To: target, Piece: pc})
						}
					} else {
						if ColorOf(tp) == them {
							moves = append(moves, Move{From: sq, To: target, Piece: pc, Captured: tp})
						}
						break
					}
					nr += d[0]
					nf += d[1]
				}
			}
		}
	}
	return moves
}

func (p *Position) castleMoves(sq, us, them int) []Move {
	var moves []Move
	r := sq / 8
	f := sq % 8
	homeRank := 7
	if us == Black {
		homeRank = 0
	}
	if r != homeRank || f != 4 || p.InCheck(us) {
		return nil
	}
	rights := "KQ"
	rook := byte('R')
	if us == Black {
		rights = "kq"
		rook = 'r'
	}
	// king side
	if strings.Contains(p.Castling, string(rights[0])) &&
		p.Board[sq+1] == 0 && p.Board[sq+2] == 0 &&
		!p.IsSquareAttacked(sq+1, them) && !p.IsSquareAttacked(sq+2, them) &&
		p.Board[sq+3] == rook {
		moves = append(moves, Move{From: sq, To: sq + 2, Piece: p.Board[sq], Castle: 'K'})
	}
	// queen side
	if strings.Contains(p.Castling, string(rights[1])) &&
		p.Board[sq-1] == 0 && p.Board[sq-2] == 0 && p.Board[sq-3] == 0 &&
		!p.IsSquareAttacked(sq-1, them) && !p.IsSquareAttacked(sq-2, them) &&
		p.Board[sq-4] == rook {
		moves = append(moves, Move{From: sq, To: sq - 2, Piece: p.Board[sq], Castle: 'Q'})
	}
	return moves
}

// LegalMoves returns all fully legal moves for the side to move.
func (p *Position) LegalMoves() []Move {
	pseudo := p.GenerateMoves()
	legal := make([]Move, 0, len(pseudo))
	for _, m := range pseudo {
		undo := p.MakeMove(m)
		if !p.InCheck(1 - p.Side) { // mover's king safe
			legal = append(legal, m)
		}
		p.UnmakeMove(m, undo)
	}
	return legal
}

// LegalCaptures returns fully legal capture moves only (for quiescence).
func (p *Position) LegalCaptures() []Move {
	pseudo := p.GenerateMovesCaptures()
	legal := make([]Move, 0, len(pseudo))
	for _, m := range pseudo {
		undo := p.MakeMove(m)
		if !p.InCheck(1 - p.Side) {
			legal = append(legal, m)
		}
		p.UnmakeMove(m, undo)
	}
	return legal
}

// MakeMove applies move m and returns the undo record.
func (p *Position) MakeMove(m Move) Undo {
	undo := Undo{
		Castling: p.Castling,
		EP:       p.EP,
		Halfmove: p.Halfmove,
		Captured: m.Captured,
		EPCapSq:  -1,
		Hash:     p.hash,
	}
	if m.EP {
		undo.EPCapSq = m.EPCapSq
	}
	us := p.Side
	p.hist = append(p.hist, p.hash) // current position becomes an ancestor

	p.Board[m.From] = 0
	if m.EP {
		p.Board[m.EPCapSq] = 0
	}
	placed := m.Piece
	if m.Promo != 0 {
		placed = m.Promo
		if us == Black {
			placed = m.Promo + 32
		}
	}
	p.Board[m.To] = placed

	if m.Castle != 0 {
		rank := 7
		if us == Black {
			rank = 0
		}
		if m.Castle == 'K' {
			p.Board[rank*8+7] = 0
			p.Board[rank*8+5] = rookFor(us)
		} else {
			p.Board[rank*8+0] = 0
			p.Board[rank*8+3] = rookFor(us)
		}
	}

	c := p.Castling
	if m.Piece == 'K' {
		c = strip(c, "KQ")
	}
	if m.Piece == 'k' {
		c = strip(c, "kq")
	}
	c = stripRookRights(c, m.From)
	c = stripRookRights(c, m.To)
	p.Castling = c

	if m.Double {
		p.EP = (m.From + m.To) / 2
	} else {
		p.EP = -1
	}
	if TypeOf(m.Piece) == 'P' || m.Captured != 0 {
		p.Halfmove = 0
	} else {
		p.Halfmove++
	}
	if us == Black {
		p.Fullmove++
	}
	p.Side = 1 - us

	// incrementally update the Zobrist hash from the pre-move hash
	h := undo.Hash
	h ^= zob.ps[pieceIdx(m.Piece)][m.From]
	if m.EP {
		h ^= zob.ps[pieceIdx(undo.Captured)][m.EPCapSq]
	} else if undo.Captured != 0 {
		h ^= zob.ps[pieceIdx(undo.Captured)][m.To]
	}
	h ^= zob.ps[pieceIdx(placed)][m.To]
	if m.Castle == 'K' {
		crank := 7
		if us == Black {
			crank = 0
		}
		h ^= zob.ps[pieceIdx(rookFor(us))][crank*8+7]
		h ^= zob.ps[pieceIdx(rookFor(us))][crank*8+5]
	} else if m.Castle == 'Q' {
		crank := 7
		if us == Black {
			crank = 0
		}
		h ^= zob.ps[pieceIdx(rookFor(us))][crank*8+0]
		h ^= zob.ps[pieceIdx(rookFor(us))][crank*8+3]
	}
	h ^= zob.castling[castlingMask(undo.Castling)]
	h ^= zob.castling[castlingMask(p.Castling)]
	if undo.EP >= 0 {
		h ^= zob.ep[undo.EP%8]
	}
	if p.EP >= 0 {
		h ^= zob.ep[p.EP%8]
	}
	h ^= zob.side
	p.hash = h

	return undo
}

// UnmakeMove reverses a move previously applied with MakeMove.
func (p *Position) UnmakeMove(m Move, undo Undo) {
	us := 1 - p.Side // the side that made the move
	p.Side = us
	if us == Black {
		p.Fullmove--
	}
	p.Castling = undo.Castling
	p.EP = undo.EP
	p.Halfmove = undo.Halfmove
	p.hash = undo.Hash
	p.hist = p.hist[:len(p.hist)-1] // pop the ancestor hash this move pushed

	p.Board[m.From] = m.Piece
	p.Board[m.To] = 0
	if m.EP && undo.EPCapSq >= 0 {
		p.Board[undo.EPCapSq] = undo.Captured
	} else if undo.Captured != 0 {
		p.Board[m.To] = undo.Captured
	}

	if m.Castle != 0 {
		rank := 7
		if us == Black {
			rank = 0
		}
		if m.Castle == 'K' {
			p.Board[rank*8+5] = 0
			p.Board[rank*8+7] = rookFor(us)
		} else {
			p.Board[rank*8+3] = 0
			p.Board[rank*8+0] = rookFor(us)
		}
	}
}

func rookFor(color int) byte {
	if color == White {
		return 'R'
	}
	return 'r'
}

func strip(s, chars string) string {
	var b []byte
	for i := 0; i < len(s); i++ {
		if !strings.ContainsRune(chars, rune(s[i])) {
			b = append(b, s[i])
		}
	}
	return string(b)
}

func stripRookRights(c string, sq int) string {
	switch sq {
	case 63:
		return strip(c, "K")
	case 56:
		return strip(c, "Q")
	case 7:
		return strip(c, "k")
	case 0:
		return strip(c, "q")
	}
	return c
}

// GameStatus describes the state of the game.
type GameStatus string

const (
	StatusOngoing              GameStatus = "ongoing"
	StatusCheckmate            GameStatus = "checkmate"
	StatusStalemate            GameStatus = "stalemate"
	StatusFiftyMove            GameStatus = "fifty-move"
	StatusInsufficientMaterial GameStatus = "insufficient-material"
)

// Status returns the current game status.
func (p *Position) Status() GameStatus {
	if len(p.LegalMoves()) == 0 {
		if p.InCheck(p.Side) {
			return StatusCheckmate
		}
		return StatusStalemate
	}
	if p.Halfmove >= 100 {
		return StatusFiftyMove
	}
	if p.IsInsufficientMaterial() {
		return StatusInsufficientMaterial
	}
	return StatusOngoing
}

// IsInsufficientMaterial reports K vs K, K+minor vs K, etc.
func (p *Position) IsInsufficientMaterial() bool {
	minors := 0
	for _, pc := range p.Board {
		switch TypeOf(pc) {
		case 'P', 'R', 'Q':
			return false
		case 'N', 'B':
			minors++
		}
	}
	return minors <= 1
}

// EqualMoves reports whether two moves match (ignoring bookkeeping fields).
func EqualMoves(a, b Move) bool {
	return a.From == b.From && a.To == b.To && a.Promo == b.Promo
}
