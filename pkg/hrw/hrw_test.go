package hrw

import (
	"fmt"
	"math"
	"testing"
)

func TestNewPicker_Validation(t *testing.T) {
	t.Parallel()

	_, err := NewPicker(nil)
	if err == nil {
		t.Fatalf("expected error for empty node list")
	}

	_, err = NewPicker([]Node{{ID: "n1", Weight: 0}})
	if err == nil {
		t.Fatalf("expected error for zero weight")
	}

	_, err = NewPicker([]Node{{ID: "", Weight: 1}})
	if err == nil {
		t.Fatalf("expected error for empty id")
	}
}

func TestPick_Distribution_EqualWeights(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name      string
		nodeCount int
		keys      int
		tolerance float64
	}{
		{name: "3-nodes", nodeCount: 3, keys: 300_000, tolerance: 0.02},
		{name: "5-nodes", nodeCount: 5, keys: 500_000, tolerance: 0.02},
		{name: "10-nodes", nodeCount: 10, keys: 1_000_000, tolerance: 0.025},
	}

	for _, tc := range testCases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			nodes := make([]Node, tc.nodeCount)
			for i := 0; i < tc.nodeCount; i++ {
				nodes[i] = Node{
					ID:     fmt.Sprintf("node-%d", i+1),
					Weight: 1,
				}
			}

			picker, err := NewPicker(nodes)
			if err != nil {
				t.Fatalf("NewPicker() error = %v", err)
			}

			counts := map[string]int{}
			for i := 0; i < tc.keys; i++ {
				key := fmt.Sprintf("key-%d", i)
				chosen := picker.Pick(key)
				counts[chosen.ID]++
			}

			expected := 1.0 / float64(tc.nodeCount)
			for _, n := range nodes {
				actual := float64(counts[n.ID]) / float64(tc.keys)
				diff := math.Abs(actual - expected)
				if diff > tc.tolerance {
					t.Fatalf(
						"node=%s distribution out of range: got=%.5f expected=%.5f diff=%.5f tolerance=%.5f",
						n.ID, actual, expected, diff, tc.tolerance,
					)
				}
			}
		})
	}
}

func TestPick_Distribution_Weighted(t *testing.T) {
	t.Parallel()

	nodes := []Node{
		{ID: "n1", Weight: 2},
		{ID: "n2", Weight: 3},
		{ID: "n3", Weight: 5},
	}

	picker, err := NewPicker(nodes)
	if err != nil {
		t.Fatalf("NewPicker() error = %v", err)
	}

	const keys = 600_000
	counts := map[string]int{}
	for i := 0; i < keys; i++ {
		key := fmt.Sprintf("key-%d", i)
		chosen := picker.Pick(key)
		counts[chosen.ID]++
	}

	totalWeight := 0.0
	for _, n := range nodes {
		totalWeight += n.Weight
	}

	const tolerance = 0.02
	for _, n := range nodes {
		expected := n.Weight / totalWeight
		actual := float64(counts[n.ID]) / float64(keys)
		diff := math.Abs(actual - expected)
		t.Logf(
			"node=%s weighted distribution out of range: got=%.5f expected=%.5f diff=%.5f tolerance=%.5f",
			n.ID, actual, expected, diff, tolerance,
		)
		if diff > tolerance {
			t.Fatalf(
				"node=%s weighted distribution out of range: got=%.5f expected=%.5f diff=%.5f tolerance=%.5f",
				n.ID, actual, expected, diff, tolerance,
			)
		}
	}
}
