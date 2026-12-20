// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package font

import "encoding/binary"

// Type 2 charstring operator codes (Adobe Tech Note #5177 §3 and §4).
// Only the operators that affect reachability — control flow, hint
// counting, and operand width — need explicit handles here; every
// other operator is treated as "consume the operand stack and
// continue" because charstring drawing semantics do not influence
// which subroutines are called.
const (
	t2OpHstem     = 1
	t2OpVstem     = 3
	t2OpCallsubr  = 10
	t2OpReturn    = 11
	t2OpEscape    = 12
	t2OpEndchar   = 14
	t2OpHstemhm   = 18
	t2OpHintmask  = 19
	t2OpCntrmask  = 20
	t2OpVstemhm   = 23
	t2OpCallgsubr = 29

	// Two-byte (escape) operators that clear the operand stack. Every
	// other escape operator is arithmetic, storage or conditional and
	// leaves results on the stack.
	t2EscHflex  = 34
	t2EscFlex   = 35
	t2EscHflex1 = 36
	t2EscFlex1  = 37
)

// maxCharstringWalkTokens bounds the work of tracing one charstring.
// Subroutines are walked again on every call (see charstringWalker), so
// a hostile font could otherwise fan ten levels of calls out into an
// exponential number of walks.
const maxCharstringWalkTokens = 1 << 20

// subrBias returns the offset added to a biased subroutine index per
// TN #5177 §4.7. The Type 2 spec stores subr references as a single
// integer that has already been shifted by this bias; the actual
// INDEX position is `bias + biasedIndex`.
func subrBias(numSubrs int) int {
	switch {
	case numSubrs < 1240:
		return 107
	case numSubrs < 33900:
		return 1131
	default:
		return 32768
	}
}

// charstringWalker discovers the set of global and per-FD local
// subroutines that are transitively reachable from a set of starting
// charstrings. Phase 3 subsetting uses the result to decide which
// subroutines must survive verbatim and which can be replaced with a
// single `return` byte (0x0B).
//
// The walker is a partial Type 2 interpreter: it ignores drawing
// semantics but keeps the two pieces of state that decide where the
// next operator starts and which subroutine a call names. Both are
// state of the whole charstring, not of one subroutine body (TN #5177
// §4.7): the operand stack, which a caller may fill for a subroutine
// and a subroutine may leave for its caller, and the count of stem
// hints, which sets how many mask bytes follow hintmask and cntrmask.
// A subroutine is therefore walked on every call, with the state its
// caller has reached, never once in isolation: a stem declared inside
// a subroutine widens the masks of the charstring that called it.
//
// When the walker cannot follow a charstring exactly — a call whose
// operand it cannot read, recursion, truncated or oversized input — it
// stops tracing and marks every subroutine the charstring could reach
// as reachable. The subset stays correct in that case; it merely fails
// to shrink as far as a perfect analysis would.
type charstringWalker struct {
	gsubr  *cffIndex
	lsubrs []*cffIndex // per-FD; entries may be nil for FDs with no local subrs

	gReached []bool   // size == gsubr.count (nil when gsubr is empty)
	lReached [][]bool // per FD; nil entries when no local subrs

	// Pessimistic-fallback flags. When set, every subroutine in the
	// scope is treated as reachable regardless of the per-index slice.
	allGReached bool
	allLReached []bool // per FD

	// Recursion depth guard. TN #5177 specifies a max subr nesting
	// depth of 10 levels.
	maxDepth int

	// walkCalls counts every entry into walk(). Tests that would
	// otherwise hang on a regression check this counter directly;
	// subsetting does not consult it.
	walkCalls int
}

// charstringState is the interpreter state shared by a charstring and
// every subroutine it calls.
type charstringState struct {
	stack []int64
	// unknown reports that the stack holds values the walker did not
	// compute (results of arithmetic operators), so a call cannot read
	// its operand from it.
	unknown bool
	stems   int
	// done stops the walk in every frame: endchar was reached, or the
	// walker gave up and fell back to pessimistic reachability.
	done   bool
	tokens int
	// Subroutines being walked, to detect recursion.
	activeG map[int]bool
	activeL map[int]bool
}

// newCharstringWalker prepares a walker for a CFF whose global subr
// INDEX is gsubr and whose per-FD local subr INDEXes are lsubrs
// (indexed by FD). Either argument may be nil or empty; the walker
// treats absent indexes as "no subroutines to mark".
func newCharstringWalker(gsubr *cffIndex, lsubrs []*cffIndex) *charstringWalker {
	w := &charstringWalker{
		gsubr:       gsubr,
		lsubrs:      lsubrs,
		allLReached: make([]bool, len(lsubrs)),
		lReached:    make([][]bool, len(lsubrs)),
		maxDepth:    10,
	}
	if gsubr != nil && gsubr.count > 0 {
		w.gReached = make([]bool, gsubr.count)
	}
	for i, ls := range lsubrs {
		if ls != nil && ls.count > 0 {
			w.lReached[i] = make([]bool, ls.count)
		}
	}
	return w
}

// Trace walks bytes (a charstring) in the context of FD fd,
// transitively marking every reachable subroutine.
func (w *charstringWalker) Trace(bytes []byte, fd int) {
	st := &charstringState{activeG: map[int]bool{}, activeL: map[int]bool{}}
	w.walk(bytes, fd, 0, st)
}

// GsubrReached reports whether global subr i should be retained.
func (w *charstringWalker) GsubrReached(i int) bool {
	if w.allGReached {
		return true
	}
	if i < 0 || i >= len(w.gReached) {
		return false
	}
	return w.gReached[i]
}

// LsubrReached reports whether local subr i in FD fd should be
// retained.
func (w *charstringWalker) LsubrReached(fd, i int) bool {
	if fd < 0 || fd >= len(w.lReached) {
		return false
	}
	if fd < len(w.allLReached) && w.allLReached[fd] {
		return true
	}
	if i < 0 || i >= len(w.lReached[fd]) {
		return false
	}
	return w.lReached[fd][i]
}

// giveUp stops tracing the current charstring and marks every
// subroutine it could reach — all global ones and all local ones of
// its FD — as reachable. A local subroutine can call global ones and
// the reverse, so both scopes are kept whichever call was lost.
func (w *charstringWalker) giveUp(fd int, st *charstringState) {
	w.allGReached = true
	if fd >= 0 && fd < len(w.allLReached) {
		w.allLReached[fd] = true
	}
	st.done = true
}

// walk interprets a Type 2 charstring or subroutine body well enough
// to discover callsubr / callgsubr targets. depth is the current
// nesting level; the spec caps subr recursion at 10. st carries the
// operand stack and the stem count in from the caller and back out to
// it: stems counted by the hstem-family operators (and the implicit
// vstem before the first hintmask), wherever they were declared, tell
// hintmask / cntrmask how many mask bytes follow.
func (w *charstringWalker) walk(bytes []byte, fd int, depth int, st *charstringState) {
	w.walkCalls++
	if depth >= w.maxDepth {
		w.giveUp(fd, st)
		return
	}

	clear := func() {
		st.stack = st.stack[:0]
		st.unknown = false
	}
	pos := 0
	for pos < len(bytes) && !st.done {
		st.tokens++
		if st.tokens > maxCharstringWalkTokens {
			w.giveUp(fd, st)
			return
		}
		b := bytes[pos]
		switch {
		case b == 28:
			if pos+3 > len(bytes) {
				w.giveUp(fd, st)
				return
			}
			v := int64(int16(binary.BigEndian.Uint16(bytes[pos+1 : pos+3])))
			st.stack = append(st.stack, v)
			pos += 3
		case b == 255:
			// 5-byte fixed-point 16.16. We do not need the value
			// because callsubr/callgsubr operands must be integers
			// (TN #5177 §4.7), but we push a slot to keep stack
			// alignment correct for subsequent operators.
			if pos+5 > len(bytes) {
				w.giveUp(fd, st)
				return
			}
			st.stack = append(st.stack, 0)
			pos += 5
		case b >= 32 && b <= 246:
			st.stack = append(st.stack, int64(b)-139)
			pos++
		case b >= 247 && b <= 250:
			if pos+1 >= len(bytes) {
				w.giveUp(fd, st)
				return
			}
			st.stack = append(st.stack, int64(b-247)*256+int64(bytes[pos+1])+108)
			pos += 2
		case b >= 251 && b <= 254:
			if pos+1 >= len(bytes) {
				w.giveUp(fd, st)
				return
			}
			st.stack = append(st.stack, -int64(b-251)*256-int64(bytes[pos+1])-108)
			pos += 2
		case b == t2OpEscape:
			if pos+1 >= len(bytes) {
				w.giveUp(fd, st)
				return
			}
			switch bytes[pos+1] {
			case t2EscHflex, t2EscFlex, t2EscHflex1, t2EscFlex1:
				// The flex operators draw and clear the stack.
				clear()
			default:
				// Arithmetic, storage and conditional operators
				// replace operands with results the walker does not
				// compute. The stack no longer names a subroutine
				// until a stack-clearing operator empties it.
				st.stack = st.stack[:0]
				st.unknown = true
			}
			pos += 2
		case b == t2OpCallsubr:
			pos++
			w.handleCall(fd, false, depth, st)
		case b == t2OpCallgsubr:
			pos++
			w.handleCall(fd, true, depth, st)
		case b == t2OpReturn:
			// Back to the caller, which continues with the state this
			// subroutine leaves behind.
			return
		case b == t2OpEndchar:
			// The end of the whole charstring, in whichever
			// subroutine it appears.
			st.done = true
			return
		case b == t2OpHstem, b == t2OpVstem, b == t2OpHstemhm, b == t2OpVstemhm:
			// Each stem operator consumes pairs of coordinates. The
			// width-prefix rule (odd stack count → first operand is
			// width) cancels out for stem counting: floor(len/2)
			// gives the right number of stems either way.
			if st.unknown {
				w.giveUp(fd, st)
				return
			}
			st.stems += len(st.stack) / 2
			clear()
			pos++
		case b == t2OpHintmask, b == t2OpCntrmask:
			// Per TN #5177 §4.3, hintmask/cntrmask may carry the
			// vstem arguments on the operand stack if the explicit
			// vstem operator was omitted (shortcut form). We
			// therefore add half the remaining stack to the stem
			// count before computing mask-byte width.
			if st.unknown {
				w.giveUp(fd, st)
				return
			}
			st.stems += len(st.stack) / 2
			clear()
			maskBytes := (st.stems + 7) / 8
			if pos+1+maskBytes > len(bytes) {
				w.giveUp(fd, st)
				return
			}
			pos += 1 + maskBytes
		default:
			// Every other operator (moveto, lineto, curveto, ...)
			// consumes its operands and produces no subr calls.
			clear()
			pos++
		}
	}
}

// handleCall reads the biased subr index from the top of the stack and
// walks the target subr with the caller's state. When the operand is
// not on the stack as a value the walker computed, the call cannot be
// followed and the walker falls back to pessimistic reachability.
func (w *charstringWalker) handleCall(fd int, global bool, depth int, st *charstringState) {
	if st.unknown || len(st.stack) == 0 {
		w.giveUp(fd, st)
		return
	}
	biased := st.stack[len(st.stack)-1]
	st.stack = st.stack[:len(st.stack)-1]

	var idx *cffIndex
	if global {
		idx = w.gsubr
	} else if fd >= 0 && fd < len(w.lsubrs) {
		idx = w.lsubrs[fd]
	}
	if idx == nil || idx.count == 0 {
		return
	}
	realIdx := int(biased) + subrBias(idx.count)
	if realIdx < 0 || realIdx >= idx.count {
		// Out-of-range biased index. Spec-illegal; do not panic
		// downstream Phase 3 work by marking it.
		return
	}

	active := st.activeL
	if global {
		active = st.activeG
		w.gReached[realIdx] = true
	} else {
		w.lReached[fd][realIdx] = true
	}
	if active[realIdx] {
		// A subroutine that calls itself, directly or not, never
		// returns. Nothing after it can be trusted.
		w.giveUp(fd, st)
		return
	}
	active[realIdx] = true
	w.walk(idx.Object(realIdx), fd, depth+1, st)
	delete(active, realIdx)
}
