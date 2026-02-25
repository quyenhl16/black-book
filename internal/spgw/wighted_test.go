package spgw

import (
	"fmt"
	"math"
	"testing"
)

// helper: produce deterministic IMSI-like keys
func imsi(i int) string {
	// 15 digits-ish, deterministic
	return fmt.Sprintf("00101%010d", i)
}

func TestLoadShare_ByPreference_TwoPairs(t *testing.T) {
	// Pair A: pref=0 => weight=1.0
	// Pair B: pref=3 => weight=1/4=0.25
	// Expected ratio A:B = 1 : 0.25 => 4:1 => A~80%, B~20%
	pairs := []Pair{
		{
			SGW: Candidate{ID: "SGW1"},
			PGW: Candidate{ID: "PGW_A", Preference: 0},
		},
		{
			SGW: Candidate{ID: "SGW1"},
			PGW: Candidate{ID: "PGW_B", Preference: 3},
		},
	}

	const N = 200000
	count := map[string]int{"PGW_A": 0, "PGW_B": 0}
	for i := 0; i < N; i++ {
		p := PickPairForUE(imsi(i), pairs)
		count[p.PGW.ID]++
	}

	a := float64(count["PGW_A"]) / float64(N)
	b := float64(count["PGW_B"]) / float64(N)

	// Expected shares
	wa := 1.0 / float64(0+1)
	wb := 1.0 / float64(3+1)
	expA := wa / (wa + wb)
	expB := wb / (wa + wb)

	// Tolerance: 1.2% absolute is typically safe for N=200k
	const tol = 0.012

	if math.Abs(a-expA) > tol {
		t.Fatalf("PGW_A share=%.4f expected=%.4f (count=%d/%d)", a, expA, count["PGW_A"], N)
	}
	if math.Abs(b-expB) > tol {
		t.Fatalf("PGW_B share=%.4f expected=%.4f (count=%d/%d)", b, expB, count["PGW_B"], N)
	}
}

func TestLoadShare_ByPreference_ThreePairs(t *testing.T) {
	// weights:
	// pref 0 => 1.0
	// pref 1 => 0.5
	// pref 3 => 0.25
	// sum=1.75 => expected:
	// A: 1/1.75=0.5714
	// B: 0.5/1.75=0.2857
	// C: 0.25/1.75=0.1429
	pairs := []Pair{
		{
			SGW: Candidate{ID: "SGW1"},
			PGW: Candidate{ID: "PGW_A", Preference: 0},
		},
		{
			SGW: Candidate{ID: "SGW1"},
			PGW: Candidate{ID: "PGW_B", Preference: 1},
		},
		{
			SGW: Candidate{ID: "SGW1"},
			PGW: Candidate{ID: "PGW_C", Preference: 3},
		},
	}

	const N = 300000
	count := map[string]int{"PGW_A": 0, "PGW_B": 0, "PGW_C": 0}
	for i := 0; i < N; i++ {
		p := PickPairForUE(imsi(i), pairs)
		count[p.PGW.ID]++
	}

	wa := 1.0 / float64(0+1)
	wb := 1.0 / float64(1+1)
	wc := 1.0 / float64(3+1)
	sum := wa + wb + wc
	exp := map[string]float64{
		"PGW_A": wa / sum,
		"PGW_B": wb / sum,
		"PGW_C": wc / sum,
	}

	const tol = 0.012 // 1.2% absolute

	for id, expShare := range exp {
		gotShare := float64(count[id]) / float64(N)
		t.Logf("%s share=%.4f expected=%.4f (count=%d/%d)", id, gotShare, expShare, count[id], N)
		if math.Abs(gotShare-expShare) > tol {
			t.Fatalf("%s share=%.4f expected=%.4f (count=%d/%d)", id, gotShare, expShare, count[id], N)
		}
	}
}

func TestLoadShare_Monotonicity_Preference(t *testing.T) {
	// A has lower preference than B => A should be chosen more often.
	pairs := []Pair{
		{SGW: Candidate{ID: "SGW1"}, PGW: Candidate{ID: "A", Preference: 0}},
		{SGW: Candidate{ID: "SGW1"}, PGW: Candidate{ID: "B", Preference: 10}},
	}

	const N = 100000
	var a, b int
	for i := 0; i < N; i++ {
		p := PickPairForUE(imsi(i), pairs)
		if p.PGW.ID == "A" {
			a++
		} else if p.PGW.ID == "B" {
			b++
		}
	}
	if a <= b {
		t.Fatalf("expected A(pref=0) > B(pref=10), got A=%d B=%d", a, b)
	}
}

func genIMSI(i int) string {
	return fmt.Sprintf("00101%010d", i)
}

func TestLoadShare_With10Pairs(t *testing.T) {

	// 10 PGW với preference tăng dần
	// pref 0 → weight 1.0
	// pref 1 → 0.5
	// pref 2 → 0.333
	// ...
	// pref 9 → 0.1
	pairs := make([]Pair, 0, 10)
	for i := 0; i < 10; i++ {
		pairs = append(pairs, Pair{
			SGW: Candidate{ID: "SGW1"},
			PGW: Candidate{
				ID:         fmt.Sprintf("PGW_%d", i),
				Preference: i,
			},
		})
	}

	const N = 500000

	count := make(map[string]int)
	for i := 0; i < N; i++ {
		p := PickPairForUE(genIMSI(i), pairs)
		count[p.PGW.ID]++
	}

	// Compute expected share
	totalWeight := 0.0
	weights := make(map[string]float64)
	for i := 0; i < 10; i++ {
		w := 1.0 / float64(i+1)
		id := fmt.Sprintf("PGW_%d", i)
		weights[id] = w
		totalWeight += w
	}

	const tol = 0.01 // 1% tolerance

	for i := 0; i < 10; i++ {
		id := fmt.Sprintf("PGW_%d", i)
		expected := weights[id] / totalWeight
		actual := float64(count[id]) / float64(N)
		t.Logf(
			"%s share=%.4f expected=%.4f (count=%d/%d)",
			id, actual, expected, count[id], N,
		)
		if math.Abs(actual-expected) > tol {
			t.Fatalf(
				"%s share=%.4f expected=%.4f (count=%d/%d)",
				id, actual, expected, count[id], N,
			)
		}
	}

	// Monotonicity check:
	// lower preference must have >= share than higher preference
	for i := 0; i < 9; i++ {
		idA := fmt.Sprintf("PGW_%d", i)
		idB := fmt.Sprintf("PGW_%d", i+1)

		if count[idA] < count[idB] {
			t.Fatalf(
				"Monotonicity violated: %s(pref=%d) < %s(pref=%d)",
				idA, i, idB, i+1,
			)
		}
	}
}
