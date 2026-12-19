package starmap

import (
	"container/heap"
	"math"
	"strings"
	"sync"
)

// JumpLY is the farthest one jump reaches: a JumpShip's 30 light years.
const JumpLY = 30

// Route is a trip between two systems in jumps of at most JumpLY: the systems on the way, both ends included (star map names), its jumps and its length in
// light years.
type Route struct {
	Path  []string `json:"path"`
	Jumps int      `json:"jumps"`
	LY    float64  `json:"ly"`
}

// shown reports whether the map shows a system in an era: it has an owner then (the star map's own rule; what it leaves out can't be jumped through).
func (m *Map) shown(s System, era int) bool { return s.OwnerAt(era).Faction != "" }

// jumpGraph is an era's systems on a grid of JumpLY cells, so a system's neighbours within a jump are in the 3 × 3 cells around it.
type jumpGraph struct {
	shown []bool
	cells map[[2]int][]int
}

func cell(x, y float64) [2]int {
	return [2]int{int(math.Floor(x / JumpLY)), int(math.Floor(y / JumpLY))}
}

var graphs sync.Map // era index → *jumpGraph

func (m *Map) graph(era int) *jumpGraph {
	if g, ok := graphs.Load(era); ok {
		return g.(*jumpGraph)
	}
	g := &jumpGraph{shown: make([]bool, len(m.Systems)), cells: map[[2]int][]int{}}
	for i, s := range m.Systems {
		if m.shown(s, era) {
			g.shown[i] = true
			c := cell(s.X, s.Y)
			g.cells[c] = append(g.cells[c], i)
		}
	}
	graphs.Store(era, g)
	return g
}

func (m *Map) index(name string) int {
	for i, s := range m.Systems {
		if strings.EqualFold(s.Name, strings.TrimSpace(name)) {
			return i
		}
	}
	return -1
}

// Shown reports whether a system (by name, case ignored) is on the map in an era.
func (m *Map) Shown(name string, era int) bool {
	i := m.index(name)
	return i >= 0 && m.shown(m.Systems[i], era)
}

type queued struct {
	cost float64
	i    int
}
type queue []queued

func (q queue) Len() int           { return len(q) }
func (q queue) Less(a, b int) bool { return q[a].cost < q[b].cost }
func (q queue) Swap(a, b int)      { q[a], q[b] = q[b], q[a] }
func (q *queue) Push(x any)        { *q = append(*q, x.(queued)) }
func (q *queue) Pop() any          { o := *q; x := o[len(o)-1]; *q = o[:len(o)-1]; return x }

func dist(a, b System) float64 { return math.Hypot(a.X-b.X, a.Y-b.Y) }

// RouteIn is the trip from one system to another in an era, as the star map plots it: the fewest jumps of at most JumpLY between the systems the map shows
// then, the shortest of those. false if either system isn't on the map in that era or the other can't be reached.
func (m *Map) RouteIn(era int, from, to string) (Route, bool) {
	a, b := m.index(from), m.index(to)
	g := m.graph(era)
	if a < 0 || b < 0 || !g.shown[a] || !g.shown[b] {
		return Route{}, false
	}
	if a == b {
		return Route{Path: []string{m.Systems[a].Name}}, true
	}
	const jumpCost = 1e5 // a jump outweighs any distance: fewer jumps always win, distance breaks ties
	cost := make([]float64, len(m.Systems))
	prev := make([]int, len(m.Systems))
	for i := range cost {
		cost[i], prev[i] = math.Inf(1), -1
	}
	cost[a] = 0
	q := &queue{{0, a}}
	for q.Len() > 0 {
		top := heap.Pop(q).(queued)
		if top.cost > cost[top.i] {
			continue
		}
		if top.i == b {
			break
		}
		s := m.Systems[top.i]
		c := cell(s.X, s.Y)
		for dx := -1; dx <= 1; dx++ {
			for dy := -1; dy <= 1; dy++ {
				for _, j := range g.cells[[2]int{c[0] + dx, c[1] + dy}] {
					d := dist(s, m.Systems[j])
					if j == top.i || d > JumpLY {
						continue
					}
					if nc := top.cost + jumpCost + d; nc < cost[j] {
						cost[j], prev[j] = nc, top.i
						heap.Push(q, queued{nc, j})
					}
				}
			}
		}
	}
	if prev[b] < 0 {
		return Route{}, false
	}
	var path []int
	for i := b; i >= 0; i = prev[i] {
		path = append([]int{i}, path...)
		if i == a {
			break
		}
	}
	r := Route{Jumps: len(path) - 1}
	for k, i := range path {
		r.Path = append(r.Path, m.Systems[i].Name)
		if k > 0 {
			r.LY += dist(m.Systems[path[k-1]], m.Systems[i])
		}
	}
	return r, true
}
