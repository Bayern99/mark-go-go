package genui

import (
	"reflect"

	"github.com/Bayern99/mark-go-go/internal/openuilang"
)

const (
	dagEdgeNode    uint8 = 0
	dagEdgeMark    uint8 = 1
	dagEdgeMarkAlt uint8 = 2
)

type submitSliceKey struct {
	ptr uintptr
	len int
}

func submitContainerKey(value any) (any, bool) {
	switch v := value.(type) {
	case *openuilang.Element:
		if v == nil || v.Props == nil || len(v.Props.Keys) == 0 {
			return nil, false
		}
		return v, true
	case *openuilang.Object:
		if v == nil || len(v.Keys) == 0 {
			return nil, false
		}
		return v, true
	case []any:
		if len(v) == 0 {
			return nil, false
		}
		return submitSliceKey{ptr: reflect.ValueOf(v).Pointer(), len: len(v)}, true
	}
	return nil, false
}

func eachSubmitChild(value any, visit func(any) bool) bool {
	switch v := value.(type) {
	case *openuilang.Element:
		if v.Props != nil {
			return visit(v.Props)
		}
	case *openuilang.Object:
		for _, k := range v.Keys {
			if !visit(v.Values[k]) {
				return false
			}
		}
	case []any:
		for _, item := range v {
			if !visit(item) {
				return false
			}
		}
	}
	return true
}

type elementDAGEdge struct {
	kind   uint8
	target int
}

type elementDAGNode struct {
	value    any
	ownStmt  string
	compType string
	isForm   bool
	edges    []elementDAGEdge
	parents  []int
}

type elementDAG struct {
	nodes     []elementDAGNode
	nodeIndex map[any]int
	stamps    []int
	work      int
	budget    int
}

func (d *elementDAG) chargeWork() bool {
	d.work++
	return d.work <= d.budget
}

func (d *elementDAG) internNode(value any) (int, bool, bool) {
	key, ok := submitContainerKey(value)
	if !ok {
		return -1, false, true
	}
	if id, exists := d.nodeIndex[key]; exists {
		return id, true, true
	}
	if !d.chargeWork() {
		return -1, false, false
	}
	id := len(d.nodes)
	d.nodeIndex[key] = id
	node := elementDAGNode{value: value}
	if el, isEl := value.(*openuilang.Element); isEl && el != nil {
		node.ownStmt = el.StatementID
		node.compType = el.Type
		node.isForm = el.Type == "Form"
	}
	d.nodes = append(d.nodes, node)
	d.stamps = append(d.stamps, 0)
	return id, true, true
}

func (d *elementDAG) addMarkEdge(id int, kind uint8) {
	d.nodes[id].edges = append(d.nodes[id].edges, elementDAGEdge{kind: kind})
}

func buildElementDAG(root *openuilang.Element, budget int, onNode func(*elementDAG, int), onChild func(*elementDAG, int, any) bool) (*elementDAG, int, bool) {
	d := &elementDAG{nodeIndex: map[any]int{}, budget: budget}
	rootID, ok, withinBudget := d.internNode(root)
	if !withinBudget {
		return nil, rootID, false
	}
	if !ok {
		return nil, rootID, true
	}
	for id := 0; id < len(d.nodes) && d.work <= d.budget; id++ {
		if onNode != nil {
			onNode(d, id)
		}
		stamp := id + 1
		eachSubmitChild(d.nodes[id].value, func(child any) bool {
			if !d.chargeWork() {
				return false
			}
			if onChild != nil && onChild(d, id, child) {
				return true
			}
			childID, isContainer, ok := d.internNode(child)
			if !ok {
				return false
			}
			if !isContainer || childID == id {
				return true
			}
			if d.stamps[childID] != stamp {
				d.stamps[childID] = stamp
				d.nodes[id].edges = append(d.nodes[id].edges, elementDAGEdge{kind: dagEdgeNode, target: childID})
				d.nodes[childID].parents = append(d.nodes[childID].parents, id)
			}
			return true
		})
	}
	if d.work > d.budget {
		return nil, rootID, false
	}
	return d, rootID, true
}

func (d *elementDAG) propagateReverse(seeds []int, allowNode, propagateFrom func(int) bool) []bool {
	if len(seeds) == 0 {
		return nil
	}
	marked := make([]bool, len(d.nodes))
	queue := make([]int, 0, len(seeds))
	for _, id := range seeds {
		if allowNode(id) && !marked[id] {
			marked[id] = true
			queue = append(queue, id)
		}
	}
	for head := 0; head < len(queue); head++ {
		cur := queue[head]
		if !propagateFrom(cur) {
			continue
		}
		for _, parent := range d.nodes[cur].parents {
			if allowNode(parent) && !marked[parent] {
				marked[parent] = true
				queue = append(queue, parent)
			}
		}
	}
	return marked
}

func dagBit(bits []bool, id int) bool {
	return bits != nil && bits[id]
}

type elementDAGWalkState struct {
	node   int
	inForm bool
	owner  string
}

type elementDAGFrame struct {
	state   elementDAGWalkState
	edgeIdx int
}

func (d *elementDAG) walk(start elementDAGWalkState, makeState func(int, elementDAGWalkState) (elementDAGWalkState, bool), keepTarget func(int) bool, onMark func(elementDAGWalkState, uint8, *elementDAGNode)) bool {
	seenState := map[elementDAGWalkState]bool{}
	filtered := make([]bool, len(d.nodes))
	var stack []elementDAGFrame

	pushState := func(state elementDAGWalkState) bool {
		if seenState[state] {
			return true
		}
		if !d.chargeWork() {
			return false
		}
		seenState[state] = true
		if !filtered[state.node] {
			filtered[state.node] = true
			edges := d.nodes[state.node].edges
			kept := edges[:0]
			for _, e := range edges {
				if e.kind != dagEdgeNode || keepTarget(e.target) {
					kept = append(kept, e)
				}
			}
			d.nodes[state.node].edges = kept
		}
		stack = append(stack, elementDAGFrame{state: state})
		return true
	}

	if !pushState(start) {
		return false
	}

	for len(stack) > 0 {
		frame := &stack[len(stack)-1]
		edges := d.nodes[frame.state.node].edges
		if frame.edgeIdx >= len(edges) {
			stack = stack[:len(stack)-1]
			continue
		}
		edge := edges[frame.edgeIdx]
		frame.edgeIdx++
		if !d.chargeWork() {
			return false
		}
		if edge.kind == dagEdgeNode {
			nextState, ok := makeState(edge.target, frame.state)
			if !ok {
				continue
			}
			if !pushState(nextState) {
				return false
			}
		} else {
			onMark(frame.state, edge.kind, &d.nodes[frame.state.node])
		}
	}
	return true
}
