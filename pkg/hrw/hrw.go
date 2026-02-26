package hrw

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
)

var (
	ErrNoNodes       = errors.New("hrw: no nodes provided")
	ErrInvalidWeight = errors.New("hrw: node weight must be > 0")
)

// Node represents a candidate target for rendezvous hashing.
type Node struct {
	ID     string
	Data   any
	Weight float64
}

// Picker selects a node for a key using weighted HRW (rendezvous hashing).
type Picker struct {
	nodes []Node
}

// NewPicker validates and builds a weighted HRW picker.
func NewPicker(nodes []Node) (*Picker, error) {
	if len(nodes) == 0 {
		return nil, ErrNoNodes
	}

	copied := make([]Node, len(nodes))
	for i, n := range nodes {
		if n.ID == "" {
			return nil, fmt.Errorf("hrw: node[%d] id is empty", i)
		}
		if n.Weight <= 0 {
			return nil, fmt.Errorf("hrw: node[%d] %w", i, ErrInvalidWeight)
		}
		copied[i] = n
	}

	return &Picker{nodes: copied}, nil
}

// Pick returns the highest-scoring node for key.
func (p *Picker) Pick(key string) Node {
	winner := p.nodes[0]
	bestScore := weightedScore(key, winner)

	for i := 1; i < len(p.nodes); i++ {
		n := p.nodes[i]
		score := weightedScore(key, n)
		if score > bestScore {
			bestScore = score
			winner = n
		}
	}

	return winner
}

func weightedScore(key string, node Node) float64 {
	u := hashToUnitInterval(key, node.ID)
	return node.Weight / (-math.Log(u))
}

func hashToUnitInterval(key, nodeID string) float64 {
	buf := make([]byte, 0, len(key)+1+len(nodeID))
	buf = append(buf, key...)
	buf = append(buf, 0)
	buf = append(buf, nodeID...)

	sum := sha256.Sum256(buf)
	v := binary.BigEndian.Uint64(sum[:8])

	den := float64(math.MaxUint64) + 1.0
	u := (float64(v) + 0.5) / den

	if u <= 0 {
		return math.SmallestNonzeroFloat64
	}
	if u >= 1 {
		return 1 - math.SmallestNonzeroFloat64
	}
	return u
}
