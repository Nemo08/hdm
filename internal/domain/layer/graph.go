package layer

import (
	"slices"
	"strings"
)

var directedRoles = []string{
	"parent", "member_of", "alias_of", "copy_of", "applies_to",
	"successor_of", "controlled_by", "claimed_by", "caused",
}

func edgeErr(msg string) error {
	return wrapErr(ErrInvalidEdge, msg)
}

func directedOrDefault(e *bool) bool {
	return e == nil || *e
}

func validateRelatedEdge(e Edge) error {
	if e.Role == "same_as" && e.From == e.To {
		return edgeErr("related/same_as: самоссылка запрещена")
	}
	if slices.Contains(directedRoles, e.Role) && !directedOrDefault(e.Directed) {
		return edgeErr("related: роль " + e.Role + " требует directed=true")
	}
	return nil
}

func validateEdge(e Edge, from, to Node) error {
	if e.Type == EdgeRelated {
		return validateRelatedEdge(e)
	}
	if e.From == e.To {
		return edgeErr(e.Type + ": самоссылка запрещена")
	}
	switch e.Type {
	case EdgeParticipated:
		if from.Kind != KindActor && from.Kind != KindObject {
			return edgeErr("participated: from должен быть actor или object")
		}
		if to.Kind != KindEvent {
			return edgeErr("participated: to должен быть event")
		}
	case EdgeAt:
		if from.Kind != KindEvent || to.Kind != KindPlace {
			return edgeErr("at: требуется event -> place")
		}
	case EdgePartOf:
		if from.Kind != to.Kind {
			return edgeErr("part_of: узлы должны иметь одинаковый kind")
		}
	default:
		return edgeErr("неизвестный тип ребра: " + e.Type)
	}
	return nil
}

func validateGraph(l *Layer, nodes map[string]Node) ([]error, []error) {
	adjacency := make(map[string][]string)
	partOfEdges := make(map[string][]Edge)
	var errs []error
	for _, e := range l.Edges {
		from, okFrom := nodes[e.From]
		to, okTo := nodes[e.To]
		if !okFrom || !okTo {
			continue
		}
		if err := validateEdge(e, from, to); err != nil {
			errs = append(errs, err)
		}
		if e.Type == EdgePartOf && e.From != e.To {
			adjacency[e.From] = append(adjacency[e.From], e.To)
			partOfEdges[e.From] = append(partOfEdges[e.From], e)
		}
	}
	cErrs, cWarns := validatePartOfCycles(l, nodes, adjacency, partOfEdges)
	errs = append(errs, cErrs...)
	warns := make([]error, 0, len(cWarns))
	return errs, append(warns, cWarns...)
}

func findCycles(adjacency map[string][]string) [][]string {
	keys := make([]string, 0, len(adjacency))
	for k := range adjacency {
		keys = append(keys, k)
	}
	slices.Sort(keys)

	index := make(map[string]int)
	low := make(map[string]int)
	onStack := make(map[string]bool)
	var stack []string
	counter := 0
	var cycles [][]string

	var strongConnect func(string)
	strongConnect = func(v string) {
		index[v], low[v] = counter, counter
		counter++
		stack = append(stack, v)
		onStack[v] = true
		for _, w := range adjacency[v] {
			if _, seen := index[w]; !seen {
				strongConnect(w)
				low[v] = min(low[v], low[w])
			} else if onStack[w] {
				low[v] = min(low[v], index[w])
			}
		}
		if low[v] == index[v] {
			var scc []string
			for {
				w := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				onStack[w] = false
				scc = append(scc, w)
				if w == v {
					break
				}
			}
			if len(scc) > 1 {
				slices.Sort(scc)
				cycles = append(cycles, scc)
			}
		}
	}
	for _, k := range keys {
		if _, seen := index[k]; !seen {
			strongConnect(k)
		}
	}
	return cycles
}

func cycleRanges(l *Layer, nodes map[string]Node, scc []string, partOfEdges map[string][]Edge) []temporalRange {
	inCycle := make(map[string]bool, len(scc))
	for _, id := range scc {
		inCycle[id] = true
	}
	var ranges []temporalRange
	for _, id := range scc {
		node := nodes[id]
		if idx := SelectWhen(node.Whens, l.CalendarDefault); idx >= 0 {
			ranges = append(ranges, timeValueRange(&node.Whens[idx].Value, l.CalendarDefault))
		}
		for _, e := range partOfEdges[id] {
			if inCycle[e.To] && e.When != nil {
				ranges = append(ranges, timeValueRange(e.When, l.CalendarDefault))
			}
		}
	}
	return ranges
}

func validatePartOfCycles(l *Layer, nodes map[string]Node, adjacency map[string][]string, partOfEdges map[string][]Edge) ([]error, []error) {
	var errs, warns []error
	for _, scc := range findCycles(adjacency) {
		ranges := cycleRanges(l, nodes, scc, partOfEdges)
		overlap, proven := rangesAllOverlap(ranges)
		switch {
		case overlap && proven:
			errs = append(errs, wrapErr(ErrCycle, "part_of: цикл на пересекающихся периодах: "+strings.Join(scc, ", ")))
		case !proven:
			warns = append(warns, wrapErr(ErrIncompleteCheck, "part_of: цикл с несопоставимыми или открытыми датами: "+strings.Join(scc, ", ")))
		}
	}
	return errs, warns
}
