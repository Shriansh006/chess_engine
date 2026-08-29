package engine

import (
	"sync/atomic"
	"time"
)

// Perft counts leaf nodes of the legal move tree to the given depth.
func Perft(p *Position, depth int) int {
	if depth == 0 {
		return 1
	}
	nodes := 0
	for _, m := range p.LegalMoves() {
		undo := p.MakeMove(m)
		nodes += Perft(p, depth-1)
		p.UnmakeMove(m, undo)
	}
	return nodes
}

// SearchResult describes the engine's choice.
type SearchResult struct {
	Move      Move
	Score     int       // centipawns from the side-to-move's perspective
	Depth     int       // completed depth
	Nodes     int       // nodes searched
	Duration  time.Duration
	Principal []Move    // principal variation (best line)
}

// AllocateTime picks a per-move budget from chess clocks.
// Snappy for blitz: ~1/60 of remaining plus half the increment, hard-capped
// so a burst of hard moves can't flag us. Tuned to feel fast online.
func AllocateTime(remaining, increment time.Duration) time.Duration {
	if remaining <= 0 {
		return 2 * time.Second
	}
	budget := remaining/60 + increment/2
	if cap := remaining * 2 / 10; budget > cap {
		budget = cap
	}
	if budget > 3*time.Second {
		budget = 3 * time.Second
	}
	if budget < 20*time.Millisecond {
		budget = 20 * time.Millisecond
	}
	return budget
}

// FindBestMove runs iterative-deepening alpha-beta with quiescence search.
func FindBestMove(p *Position, maxDepth int, budget time.Duration) *SearchResult {
	if maxDepth <= 0 {
		maxDepth = 4
	}
	if budget <= 0 {
		budget = 2 * time.Second
	}
	start := time.Now()

	s := newSearcher(p, budget)
	best := s.run(maxDepth)
	if best == nil {
		// extremely small budget: fall back to first legal move
		moves := p.LegalMoves()
		if len(moves) == 0 {
			return nil
		}
		return &SearchResult{Move: moves[0], Depth: 0, Duration: time.Since(start)}
	}
	best.Nodes = int(s.nodes.Load())
	best.Duration = time.Since(start)
	return best
}

type searcher struct {
	pos      *Position
	start    time.Time
	deadline time.Time
	stop     atomic.Bool
	nodes    atomic.Int64
	// onIteration is invoked after each completed search depth (may be nil).
	onIteration func(*SearchResult)
}

func newSearcher(p *Position, budget time.Duration) *searcher {
	now := time.Now()
	return &searcher{pos: p, start: now, deadline: now.Add(budget)}
}

// Stop asks the search to finish its current iteration and stop ASAP.
func (s *searcher) Stop() { s.stop.Store(true) }

const mateScore = 100000

// run performs iterative deepening until maxDepth is reached or time runs out.
func (s *searcher) run(maxDepth int) *SearchResult {
	if maxDepth <= 0 {
		maxDepth = 255 // "infinite"
	}
	var best *SearchResult
	prevBest := Move{-1, -1, 0, 0, 0, false, -1, 0, false}

	for depth := 1; depth <= maxDepth; depth++ {
		move, score, pv := s.searchRoot(depth, prevBest)
		if move.From >= 0 {
			best = &SearchResult{
				Move:      move,
				Score:     score,
				Depth:     depth,
				Nodes:     int(s.nodes.Load()),
				Duration:  time.Since(s.start),
				Principal: pv,
			}
			prevBest = move
			if s.onIteration != nil {
				s.onIteration(best)
			}
		}
		if s.outOfTime() {
			break
		}
	}
	return best
}

func (s *searcher) outOfTime() bool {
	if s.stop.Load() {
		return true
	}
	if s.nodes.Load()%2048 == 0 && time.Now().After(s.deadline) {
		s.stop.Store(true)
	}
	return s.stop.Load()
}

func (s *searcher) searchRoot(depth int, prevBest Move) (Move, int, []Move) {
	p := s.pos
	moves := p.LegalMoves()
	if len(moves) == 0 {
		return Move{From: -1}, 0, nil
	}
	// previous iteration's best first
	for i, m := range moves {
		if EqualMoves(m, prevBest) && i > 0 {
			moves = append(moves[:i], moves[i+1:]...)
			moves = append([]Move{m}, moves...)
			break
		}
	}
	orderByScore(p, moves)

	alpha := -1 << 30
	bestMove := moves[0]
	var bestPV []Move
	scored := false
	for _, m := range moves {
		undo := p.MakeMove(m)
		score, pv := s.negamax(depth-1, -1<<30, -alpha, 1)
		score = -score
		p.UnmakeMove(m, undo)
		if s.stop.Load() {
			break
		}
		scored = true
		if score > alpha {
			alpha = score
			bestMove = m
			bestPV = append([]Move{m}, pv...)
		}
	}
	if !scored {
		// stopped before any root move was fully scored — signal "no result"
		return Move{From: -1}, alpha, nil
	}
	return bestMove, alpha, bestPV
}

// negamax returns (score, pv). pv is nil on cutoffs.
func (s *searcher) negamax(depth, alpha, beta, ply int) (int, []Move) {
	s.nodes.Add(1)
	if s.outOfTime() {
		return alpha, nil
	}
	p := s.pos

	if p.InCheck(p.Side) {
		depth++ // check extension
	}
	if depth <= 0 {
		return s.quiescence(alpha, beta), nil
	}

	moves := p.LegalMoves()
	if len(moves) == 0 {
		if p.InCheck(p.Side) {
			return -mateScore + ply, nil // prefer faster mates
		}
		return 0, nil // stalemate
	}
	orderByScore(p, moves)

	var bestPV []Move
	for _, m := range moves {
		undo := p.MakeMove(m)
		score, pv := s.negamax(depth-1, -beta, -alpha, ply+1)
		score = -score
		p.UnmakeMove(m, undo)
		if s.stop.Load() {
			return alpha, nil
		}
		if score >= beta {
			return beta, nil
		}
		if score > alpha {
			alpha = score
			bestPV = append([]Move{m}, pv...)
		}
	}
	return alpha, bestPV
}

func (s *searcher) quiescence(alpha, beta int) int {
	s.nodes.Add(1)
	if s.outOfTime() {
		return alpha
	}
	p := s.pos

	stand := p.Evaluate()
	if p.Side == Black {
		stand = -stand
	}
	if stand >= beta {
		return beta
	}
	if stand > alpha {
		alpha = stand
	}

	moves := p.LegalCaptures()
	captures := make([]Move, 0, len(moves))
	for _, m := range moves {
		if m.Captured != 0 || m.Promo == 'Q' {
			captures = append(captures, m)
		}
	}
	orderByScore(p, captures)

	for _, m := range captures {
		undo := p.MakeMove(m)
		score := -s.quiescence(-beta, -alpha)
		p.UnmakeMove(m, undo)
		if s.stop.Load() {
			return alpha
		}
		if score >= beta {
			return beta
		}
		if score > alpha {
			alpha = score
		}
	}
	return alpha
}

// orderByScore sorts moves by a cheap MVV-LVA-ish heuristic (best first).
func orderByScore(p *Position, moves []Move) {
	if len(moves) < 2 {
		return
	}
	scores := make([]int, len(moves))
	for i, m := range moves {
		sc := 0
		if m.Captured != 0 {
			sc = 10*PieceValues[TypeOf(m.Captured)] - PieceValues[TypeOf(m.Piece)]
		}
		if m.Promo == 'Q' {
			sc += 800
		}
		scores[i] = sc
	}
	// insertion sort (move lists are short)
	for i := 1; i < len(moves); i++ {
		m, sc := moves[i], scores[i]
		j := i - 1
		for j >= 0 && scores[j] < sc {
			moves[j+1], scores[j+1] = moves[j], scores[j]
			j--
		}
		moves[j+1], scores[j+1] = m, sc
	}
}
