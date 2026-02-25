package spgw

import (
	"fmt"
	"sort"
	"strings"
)

type NrActionForGwSelection string

const (
	NrPrioritized     NrActionForGwSelection = "nr_prioritized"
	NonNrPrioritized  NrActionForGwSelection = "non_nr_prioritized"
	NrPrioritizedHomo NrActionForGwSelection = "nr_prioritized_homo"
)

// Candidate represents a SGW/PGW candidate in the already "sorted list"
// from earlier steps (DNS/IMSI/policy). We keep Order & Preference because
// the pair sorting rule uses them as tie-breaks (per the document example).
type Candidate struct {
	ID         string // e.g., "SGW1", "PGW2"
	Order      int    // lower = higher priority
	Preference int    // lower = higher weight
	FQDN       string // e.g., "topon.sgw.gw1.cn.sh.com"

	SupportsNR bool //
	// (optional) keep original index for stable tie-breaks
	_idx int
}

// Pair is a SGW-PGW pair with topology metrics used for sorting.
type Pair struct {
	SGW Candidate
	PGW Candidate

	// Topology scoring
	Colocated            bool
	MatchedTopoLabelNums int
	NRRank               int // 1..4 for nr_prioritized
}

// SortPairsTopoPrioritized implements GwPairsSortingRule = topo_prioritized.
func SortPairsTopoPrioritized(sgws, pgws []Candidate) []Pair {
	pairs := make([]Pair, 0, len(sgws)*len(pgws))

	for _, s := range sgws {
		for _, p := range pgws {
			col := isColocatedByCanonicalNode(s.FQDN, p.FQDN)

			// IMPORTANT: matched topo labels must be computed on canonical node names,
			// not raw FQDNs (per doc wording).
			sCan := canonicalNodeName(s.FQDN)
			pCan := canonicalNodeName(p.FQDN)
			matched := matchedLabelsFromRightOnName(sCan, pCan)

			pairs = append(pairs, Pair{
				SGW:                  s,
				PGW:                  p,
				Colocated:            col,
				MatchedTopoLabelNums: matched,
				NRRank:               nrRank(NrPrioritized, s.SupportsNR, p.SupportsNR),
			})
		}
	}

	sort.SliceStable(pairs, func(i, j int) bool {
		a, b := pairs[i], pairs[j]

		// NR prioritized (Attach)
		if a.NRRank != b.NRRank {
			return a.NRRank < b.NRRank
		}

		// 0) Tiering by (colocated) -> (topon/non-topoff) -> (topoff)
		ta := topoTier(a)
		tb := topoTier(b)
		if ta != tb {
			return ta < tb // 0 best
		}

		// 1) Within same tier: more matched topo labels => higher priority
		// (Doc: "number of matching labels in the suffix ... more matching labels => higher priority")
		if a.MatchedTopoLabelNums != b.MatchedTopoLabelNums {
			return a.MatchedTopoLabelNums > b.MatchedTopoLabelNums
		}

		// 3) Lower SGW Order => higher priority
		if a.SGW.Order != b.SGW.Order {
			return a.SGW.Order < b.SGW.Order
		}

		// 4) Lower SGW Preference => higher weight (preferred)
		if a.SGW.Preference != b.SGW.Preference {
			return a.SGW.Preference < b.SGW.Preference
		}

		// 5) Lower PGW Order => higher priority
		if a.PGW.Order != b.PGW.Order {
			return a.PGW.Order < b.PGW.Order
		}

		// 6) Lower PGW Preference => higher weight (preferred)
		if a.PGW.Preference != b.PGW.Preference {
			return a.PGW.Preference < b.PGW.Preference
		}

		// 7) Final deterministic tie-break
		if a.SGW.ID != b.SGW.ID {
			return a.SGW.ID < b.SGW.ID
		}
		return a.PGW.ID < b.PGW.ID
	})

	return pairs
}

// SortPairsSGWPrioritized implements GwPairsSortingRule = sgw_prioritized.
//
// Sorting logic (matches Table 6 behavior):
//  1. SGW Order asc (higher priority SGW first)
//  2. SGW Preference asc (higher weight SGW first) [deterministic tie-break]
//  3. Within same SGW: topo first
//     3.1) Colocated desc (true first)
//     3.2) Matched topo labels desc (more matched labels first)
//  4. PGW Order asc
//  5. PGW Preference asc
//  6. deterministic tie-break by IDs
func SortPairsSGWPrioritized(sgws, pgws []Candidate) []Pair {
	pairs := make([]Pair, 0, len(sgws)*len(pgws))
	for _, s := range sgws {
		for _, p := range pgws {
			pairs = append(pairs, Pair{
				SGW:                  s,
				PGW:                  p,
				Colocated:            isColocatedByCanonicalNode(s.FQDN, p.FQDN),
				MatchedTopoLabelNums: matchedLabelsFromRightOnName(s.FQDN, p.FQDN),
				NRRank:               nrRank(NrPrioritized, s.SupportsNR, p.SupportsNR),
			})
		}
	}

	sort.SliceStable(pairs, func(i, j int) bool {
		a, b := pairs[i], pairs[j]

		// 1) SGW priority
		if a.SGW.Order != b.SGW.Order {
			return a.SGW.Order < b.SGW.Order
		}
		if a.SGW.Preference != b.SGW.Preference {
			return a.SGW.Preference < b.SGW.Preference
		}

		// 2) same SGW group -> topo inside group
		// (In practice, "same group" means same SGW candidate; using ID is robust.)
		if a.SGW.ID == b.SGW.ID {
			// 2.1 colocated first
			if a.Colocated != b.Colocated {
				return a.Colocated && !b.Colocated
			}
			// 2.2 more matched topo labels first
			if a.MatchedTopoLabelNums != b.MatchedTopoLabelNums {
				return a.MatchedTopoLabelNums > b.MatchedTopoLabelNums
			}
			// 2.3 then PGW order/weight
			if a.PGW.Order != b.PGW.Order {
				return a.PGW.Order < b.PGW.Order
			}
			if a.PGW.Preference != b.PGW.Preference {
				return a.PGW.Preference < b.PGW.Preference
			}
			// deterministic
			return a.PGW.ID < b.PGW.ID
		}

		// Different SGWs (still same order/preference case) -> keep stable by SGW ID
		return a.SGW.ID < b.SGW.ID
	})

	return pairs
}

// SortPairsTopoPrioritizedAcrossOrderGroup implements:
// GwPairsSortingRule = topo_prioritized_across_sgw_pgw_order_group.
//
// Core idea (matches Table 9):
// 1) Colocated pairs first (highest priority)
// 2) Higher number of matched topo labels first
// 3) SGW Order asc
// 4) PGW Order asc
// 5) (Optional) SGW Preference asc
// 6) (Optional) PGW Preference asc
// 7) Deterministic tie-break by IDs
func SortPairsTopoPrioritizedAcrossOrderGroup(sgws, pgws []Candidate) []Pair {
	pairs := make([]Pair, 0, len(sgws)*len(pgws))
	for _, s := range sgws {
		for _, p := range pgws {
			pairs = append(pairs, Pair{
				SGW:                  s,
				PGW:                  p,
				Colocated:            isColocatedByCanonicalNode(s.FQDN, p.FQDN),
				MatchedTopoLabelNums: matchedLabelsFromRightOnName(canonicalNodeName(s.FQDN), canonicalNodeName(p.FQDN)),
				NRRank:               nrRank(NrPrioritized, s.SupportsNR, p.SupportsNR),
			})
		}
	}

	sort.SliceStable(pairs, func(i, j int) bool {
		a, b := pairs[i], pairs[j]

		// 1) Colocated has the highest priority, (colocated) -> (topon/non-topoff) -> (topoff)
		ta := topoTier(a)
		tb := topoTier(b)
		if ta != tb {
			return ta < tb // 0 best
		}

		// 2) More matched topo labels => higher priority
		if a.MatchedTopoLabelNums != b.MatchedTopoLabelNums {
			return a.MatchedTopoLabelNums > b.MatchedTopoLabelNums
		}

		// 3) SGW Order (lower is better)
		if a.SGW.Order != b.SGW.Order {
			return a.SGW.Order < b.SGW.Order
		}

		// 4) PGW Order (lower is better)
		if a.PGW.Order != b.PGW.Order {
			return a.PGW.Order < b.PGW.Order
		}

		// 5) SGW Preference (lower is better)
		if a.SGW.Preference != b.SGW.Preference {
			return a.SGW.Preference < b.SGW.Preference
		}

		// 6) PGW Preference (lower is better)
		if a.PGW.Preference != b.PGW.Preference {
			return a.PGW.Preference < b.PGW.Preference
		}

		// 7) Deterministic tie-break
		if a.SGW.ID != b.SGW.ID {
			return a.SGW.ID < b.SGW.ID
		}
		return a.PGW.ID < b.PGW.ID
	})

	return pairs
}

// SortPairsTopoPrioritizedWithinOrderGroup implements:
// GwPairsSortingRule = topo_prioritized_within_sgw_pgw_order_group
//
// Algorithm (matches Table 12 behavior):
//  1. Build all pairs
//  2. Group pairs by (SGW.Order, PGW.Order)  => "order group"
//  3. Sort groups by SGW.Order asc then PGW.Order asc
//  4. Within each group, topo sort:
//     4.1) Colocated first
//     4.2) More matched topo labels first
//     4.3) SGW.Preference asc
//     4.4) PGW.Preference asc
//     4.5) Stable by original SGW/PGW list order (idx) then IDs
func SortPairsTopoPrioritizedWithinOrderGroup(sgws, pgws []Candidate) []Pair {
	// preserve input order indices for stable tie-break
	sgwCopy := make([]Candidate, len(sgws))
	pgwCopy := make([]Candidate, len(pgws))
	for i := range sgws {
		sgwCopy[i] = sgws[i]
		sgwCopy[i]._idx = i
	}
	for j := range pgws {
		pgwCopy[j] = pgws[j]
		pgwCopy[j]._idx = j
	}

	// build pairs
	all := make([]Pair, 0, len(sgwCopy)*len(pgwCopy))
	for _, s := range sgwCopy {
		for _, p := range pgwCopy {
			all = append(all, Pair{
				SGW:                  s,
				PGW:                  p,
				Colocated:            isColocatedByCanonicalNode(s.FQDN, p.FQDN),
				MatchedTopoLabelNums: matchedLabelsFromRightOnName(canonicalNodeName(s.FQDN), canonicalNodeName(p.FQDN)),
				NRRank:               nrRank(NrPrioritized, s.SupportsNR, p.SupportsNR),
			})
		}
	}

	// group by (SGW.Order, PGW.Order)
	type groupKey struct {
		sgwOrder int
		pgwOrder int
	}
	groups := map[groupKey][]Pair{}
	keys := make([]groupKey, 0)

	for _, pr := range all {
		k := groupKey{sgwOrder: pr.SGW.Order, pgwOrder: pr.PGW.Order}
		if _, ok := groups[k]; !ok {
			keys = append(keys, k)
		}
		groups[k] = append(groups[k], pr)
	}

	// sort groups by order (SGW order, then PGW order)
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].sgwOrder != keys[j].sgwOrder {
			return keys[i].sgwOrder < keys[j].sgwOrder
		}
		return keys[i].pgwOrder < keys[j].pgwOrder
	})

	// sort inside each group by topo, then deterministic ties
	out := make([]Pair, 0, len(all))
	for _, k := range keys {
		g := groups[k]
		sort.SliceStable(g, func(i, j int) bool {
			a, b := g[i], g[j]

			// 1) colocated first
			ta := topoTier(a)
			tb := topoTier(b)
			if ta != tb {
				return ta < tb // 0 best
			}
			// 2) more matched topo labels first
			if a.MatchedTopoLabelNums != b.MatchedTopoLabelNums {
				return a.MatchedTopoLabelNums > b.MatchedTopoLabelNums
			}
			// 3) SGW preference
			if a.SGW.Preference != b.SGW.Preference {
				return a.SGW.Preference < b.SGW.Preference
			}
			// 4) PGW preference
			if a.PGW.Preference != b.PGW.Preference {
				return a.PGW.Preference < b.PGW.Preference
			}
			// 5) stable by original list order
			if a.SGW._idx != b.SGW._idx {
				return a.SGW._idx < b.SGW._idx
			}
			if a.PGW._idx != b.PGW._idx {
				return a.PGW._idx < b.PGW._idx
			}
			// 6) final deterministic
			if a.SGW.ID != b.SGW.ID {
				return a.SGW.ID < b.SGW.ID
			}
			return a.PGW.ID < b.PGW.ID
		})
		out = append(out, g...)
	}

	return out
}

func nrRank(action NrActionForGwSelection, sgwNR, pgwNR bool) int {
	switch action {
	case NrPrioritized:
		// 1) Y/Y
		// 2) N/Y
		// 3) Y/N
		// 4) N/N
		switch {
		case sgwNR && pgwNR:
			return 1
		case !sgwNR && pgwNR:
			return 2
		case sgwNR && !pgwNR:
			return 3
		default:
			return 4
		}

	case NonNrPrioritized:
		// 1) N/N
		// 2) Y/N
		// 3) N/Y
		// 4) Y/Y
		switch {
		case !sgwNR && !pgwNR:
			return 1
		case sgwNR && !pgwNR:
			return 2
		case !sgwNR && pgwNR:
			return 3
		default:
			return 4
		}

	case NrPrioritizedHomo:
		// 1) Y/Y
		// 2) N/N
		// 3) N/Y
		// 4) Y/N
		switch {
		case sgwNR && pgwNR:
			return 1
		case !sgwNR && !pgwNR:
			return 2
		case !sgwNR && pgwNR:
			return 3
		default: // sgwNR && !pgwNR
			return 4
		}

	default:
		// Safe default: behave as nr_prioritized
		return nrRank(NrPrioritized, sgwNR, pgwNR)
	}
}

// topoTier returns:
// 0 = colocated (highest)
// 1 = non-colocated + "topon" label (higher than topoff)
// 2 = non-colocated + at least one "topoff" label (lowest)
func topoTier(p Pair) int {
	if p.Colocated {
		return 0
	}

	// Per doc: "non-colocated gateway pairs with the topon label" come before
	// "pairs with at least one topoff label".
	//
	// Practical interpretation for a "pair with topon label":
	// usually BOTH gateways start with "topon".
	// If your vendor treats "either side is topon" as topon-tier, change (&&) to (||).
	sgwTopon := isTopon(p.SGW.FQDN)
	pgwTopon := isTopon(p.PGW.FQDN)
	if sgwTopon && pgwTopon {
		return 1
	}
	return 2
}

func isTopon(fqdn string) bool {
	parts := splitLabels(fqdn)
	return len(parts) > 0 && parts[0] == "topon"
}

func isTopoff(fqdn string) bool {
	parts := splitLabels(fqdn)
	return len(parts) > 0 && parts[0] == "topoff"
}

// isColocatedByCanonicalNode determines colocation using canonical node name.
// Example:
//
//	topon.int.gw10.east.op.com  -> gw10.east.op.com
//	topon.pg.gw10.east.op.com   -> gw10.east.op.com
func isColocatedByCanonicalNode(fqdnA, fqdnB string) bool {
	return canonicalNodeName(fqdnA) == canonicalNodeName(fqdnB)
}

func canonicalNodeName(fqdn string) string {
	parts := splitLabels(fqdn)

	// Expect: <topoLabel>.<function>.<node>.<...>
	// Examples:
	//  topon.sgw.gw1.cn.sh.com  => gw1.cn.sh.com
	//  topon.pg.gw10.east.op.com => gw10.east.op.com
	if len(parts) < 3 {
		return strings.ToLower(strings.TrimSpace(strings.TrimSuffix(fqdn, ".")))
	}

	// Drop topo label + function label (first 2 labels)
	return strings.ToLower(strings.Join(parts[2:], "."))
}

// matchedLabelsFromRightOnName counts matching labels from right-to-left on names (already canonical).
// Example: "gw10.east.op.com" vs "gw14.east.op.com" matches: com, op, east => 3
func matchedLabelsFromRightOnName(nameA, nameB string) int {
	a := splitLabels(nameA)
	b := splitLabels(nameB)
	i := len(a) - 1
	j := len(b) - 1
	matched := 0
	for i >= 0 && j >= 0 {
		if strings.EqualFold(a[i], b[j]) {
			matched++
			i--
			j--
			continue
		}
		break
	}
	return matched
}

func splitLabels(fqdn string) []string {
	fqdn = strings.ToLower(strings.TrimSpace(fqdn))
	fqdn = strings.TrimSuffix(fqdn, ".")
	if fqdn == "" {
		return nil
	}
	return strings.Split(fqdn, ".")
}

func main() {
	sgws := []Candidate{
		{ID: "SGW1", Order: 1, Preference: 1, FQDN: "topon.sgw.gw1.cn.sh.com", SupportsNR: true},
		{ID: "SGW2", Order: 1, Preference: 65535, FQDN: "topon.sgw.gw2.cn.sh.com", SupportsNR: false},
	}

	pgws := []Candidate{
		{ID: "PGW2", Order: 1, Preference: 1, FQDN: "topon.pgw.gw2.cn.sh.com"},
		{ID: "PGW3", Order: 1, Preference: 2, FQDN: "topoff.pgw.gw2.east.cn.sh.com"},
		{ID: "PGW1", Order: 2, Preference: 2, FQDN: "topon.pgw.gw1.cn.sh.com", SupportsNR: true},
	}

	pairs := SortPairsTopoPrioritized(sgws, pgws)
	for _, pair := range pairs {
		fmt.Println(pair)
	}
	// pairs[0] sẽ là (SGW1, PGW1) colocated
	// pairs[1] sẽ là (SGW2, PGW2) colocated
	// tiếp theo là các cặp matched topo labels = 3 theo thứ tự tie-break

}
