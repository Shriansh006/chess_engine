package engine

import "fmt"

// UCI returns the move in UCI long algebraic notation (e.g. "e2e4", "e7e8q").
func UCI(p *Position, m Move) string {
	s := SquareToAlgebraic(m.From) + SquareToAlgebraic(m.To)
	if m.Promo != 0 {
		s += string(m.Promo | 32) // lowercase
	}
	return s
}

// ParseUCI finds the legal move matching a UCI string.
func ParseUCI(p *Position, uci string) (Move, error) {
	if len(uci) < 4 {
		return Move{}, fmt.Errorf("bad UCI move %q", uci)
	}
	for _, m := range p.LegalMoves() {
		if UCI(p, m) == uci {
			return m, nil
		}
	}
	return Move{}, fmt.Errorf("illegal or unknown move %q", uci)
}

// MoveInfo is the JSON-friendly description of a move.
type MoveInfo struct {
	From     string `json:"from"`
	To       string `json:"to"`
	Piece    string `json:"piece"`
	Captured string `json:"captured,omitempty"`
	Promo    string `json:"promo,omitempty"`
	IsCastle bool   `json:"isCastle"`
	IsEP     bool   `json:"isEnPassant"`
	UCI      string `json:"uci"`
}

// MoveToInfo converts a move to its JSON-friendly form.
func MoveToInfo(p *Position, m Move) MoveInfo {
	info := MoveInfo{
		From:     SquareToAlgebraic(m.From),
		To:       SquareToAlgebraic(m.To),
		Piece:    string(m.Piece),
		IsCastle: m.Castle != 0,
		IsEP:     m.EP,
		UCI:      UCI(p, m),
	}
	if m.Captured != 0 {
		info.Captured = string(m.Captured)
	}
	if m.Promo != 0 {
		info.Promo = string(m.Promo | 32)
	}
	return info
}

// SAN returns the move in Standard Algebraic Notation (best effort: no
// disambiguation of identical pieces that can both reach the square is NOT
// fully implemented — this is for display only).
func SAN(p *Position, m Move) string {
	if m.Castle == 'K' {
		return "O-O"
	}
	if m.Castle == 'Q' {
		return "O-O-O"
	}
	pt := TypeOf(m.Piece)
	s := ""
	if pt != 'P' {
		s = string(pt)
	}
	if m.Captured != 0 {
		if pt == 'P' {
			s += SquareToAlgebraic(m.From)[:1]
		}
		s += "x"
	}
	s += SquareToAlgebraic(m.To)
	if m.Promo != 0 {
		s += "=" + string(m.Promo)
	}
	// check/checkmate suffix
	undo := p.MakeMove(m)
	if p.InCheck(p.Side) {
		if len(p.LegalMoves()) == 0 {
			s += "#"
		} else {
			s += "+"
		}
	}
	p.UnmakeMove(m, undo)
	return s
}
