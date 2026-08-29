package engine

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
	"time"
)

// uciSearch tracks a background search so stop/quit can await its bestmove.
type uciSearch struct {
	s    *searcher
	done chan struct{}
}

// RunUCI implements the UCI protocol over in/out until "quit".
// Standard usage: izana -uci or as a subprocess of lichess-bot.
func RunUCI(in io.Reader, out io.Writer) {
	scanner := bufio.NewScanner(in)
	w := bufio.NewWriter(out)
	defer w.Flush()

	var mu sync.Mutex // guards w (search goroutine + main loop both write)
	reply := func(format string, a ...any) {
		mu.Lock()
		defer mu.Unlock()
		fmt.Fprintf(w, format, a...)
		w.WriteByte('\n')
		_ = w.Flush()
	}

	var pos *Position
	var current *uciSearch

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		cmd := fields[0]

		switch cmd {
		case "uci":
			reply("id name izana 0.0.1")
			reply("id author izana")
			reply("uciok")

		case "isready":
			reply("readyok")

		case "ucinewgame":
			pos = nil

		case "position":
			p, err := parsePositionCommand(fields[1:])
			if err != nil {
				continue // ignore bad position, keep previous
			}
			pos = p

		case "go":
			if pos == nil {
				continue
			}
			tc := parseGoParams(fields[1:])
			if current != nil {
				current.s.Stop()
				<-current.done
			}
			current = startUCISearch(pos, tc, reply)

		case "stop":
			if current != nil {
				current.s.Stop()
				<-current.done
				current = nil
			}

		case "quit":
			if current != nil {
				current.s.Stop()
				<-current.done
			}
			return
		}
	}
}

// startUCISearch launches a search in the background and reports the result
// via "info" lines (per iteration) and a final "bestmove" line.
func startUCISearch(pos *Position, tc GoParams, reply func(string, ...any)) *uciSearch {
	budget, depth := tc.budget(pos.Side)
	if tc.Infinite {
		depth = 0 // unbounded — stopped via "stop"
	}
	s := newSearcher(pos, budget)
	s.onIteration = func(r *SearchResult) {
		reply(infoLine(pos, r))
	}
	search := &uciSearch{s: s, done: make(chan struct{})}
	go func() {
		defer close(search.done)
		res := s.run(depth)
		if res == nil {
			moves := pos.LegalMoves()
			if len(moves) == 0 {
				reply("bestmove 0000")
				return
			}
			res = &SearchResult{Move: moves[0]}
		}
		reply(infoLine(pos, res))
		reply("bestmove %s", UCI(pos, res.Move))
	}()
	return search
}

func infoLine(pos *Position, r *SearchResult) string {
	nps := int64(0)
	if ms := r.Duration.Milliseconds(); ms > 0 {
		nps = int64(r.Nodes) * 1000 / ms
	}
	var b strings.Builder
	b.WriteString("info depth ")
	b.WriteString(strconv.Itoa(r.Depth))
	b.WriteString(" score cp ")
	b.WriteString(strconv.Itoa(r.Score))
	b.WriteString(" nodes ")
	b.WriteString(strconv.Itoa(r.Nodes))
	b.WriteString(" nps ")
	b.WriteString(strconv.FormatInt(nps, 10))
	b.WriteString(" time ")
	b.WriteString(strconv.FormatInt(r.Duration.Milliseconds(), 10))
	if len(r.Principal) > 0 {
		b.WriteString(" pv")
		for _, m := range r.Principal {
			b.WriteString(" ")
			b.WriteString(UCI(pos, m))
		}
	}
	return b.String()
}

// GoParams holds a parsed "go" command.
type GoParams struct {
	WTime, BTime time.Duration
	WInc, BInc   time.Duration
	MoveTime     time.Duration
	Depth        int
	Infinite     bool
	hasClocks    bool
}

// budget returns the time to spend this move and the depth limit
// (depth 0 means "search until time/stop").
func (g GoParams) budget(side int) (time.Duration, int) {
	if g.MoveTime > 0 {
		return g.MoveTime, g.Depth
	}
	if g.hasClocks {
		var remaining, inc time.Duration
		if side == White {
			remaining, inc = g.WTime, g.WInc
		} else {
			remaining, inc = g.BTime, g.BInc
		}
		return AllocateTime(remaining, inc), g.Depth
	}
	return 2 * time.Second, g.Depth
}

func parsePositionCommand(fields []string) (*Position, error) {
	var pos *Position
	var err error

	i := 0
	if len(fields) > 0 && fields[0] == "startpos" {
		pos, err = NewPosition(StartFEN)
		i = 1
	} else if len(fields) > 0 && fields[0] == "fen" {
		j := 1
		for j < len(fields) && fields[j] != "moves" {
			j++
		}
		fen := strings.Join(fields[1:j], " ")
		pos, err = NewPosition(fen)
		i = j
	} else {
		return nil, fmt.Errorf("invalid position command")
	}
	if err != nil {
		return nil, err
	}

	if i < len(fields) && fields[i] == "moves" {
		for _, u := range fields[i+1:] {
			m, err := ParseUCI(pos, u)
			if err != nil {
				return nil, err
			}
			pos.MakeMove(m)
		}
	}
	return pos, nil
}

func parseGoParams(fields []string) GoParams {
	var g GoParams
	for i := 0; i < len(fields); i++ {
		switch fields[i] {
		case "wtime", "btime":
			if i+1 < len(fields) {
				if n, err := strconv.ParseInt(fields[i+1], 10, 64); err == nil {
					d := time.Duration(n) * time.Millisecond
					if fields[i] == "wtime" {
						g.WTime, g.hasClocks = d, true
					} else {
						g.BTime, g.hasClocks = d, true
					}
					i++
				}
			}
		case "winc", "binc":
			if i+1 < len(fields) {
				if n, err := strconv.ParseInt(fields[i+1], 10, 64); err == nil {
					d := time.Duration(n) * time.Millisecond
					if fields[i] == "winc" {
						g.WInc = d
					} else {
						g.BInc = d
					}
					i++
				}
			}
		case "movetime":
			if i+1 < len(fields) {
				if n, err := strconv.ParseInt(fields[i+1], 10, 64); err == nil {
					g.MoveTime = time.Duration(n) * time.Millisecond
					i++
				}
			}
		case "depth":
			if i+1 < len(fields) {
				if n, err := strconv.Atoi(fields[i+1]); err == nil {
					g.Depth = n
					i++
				}
			}
		case "infinite":
			g.Infinite = true
		}
	}
	return g
}