package model

import (
	"math/rand"
	"reflect"
	"testing"
)

func TestWholeCoinSidePots(t *testing.T) {
	cases := []struct {
		name  string
		rank  [][]string
		bets  map[string]int
		order []string
		want  map[string]int
	}{
		{"odd chip", [][]string{{"b", "c"}}, map[string]int{"a": 11, "b": 11, "c": 11}, []string{"c", "a", "b"}, map[string]int{"a": 0, "b": 16, "c": 17}},
		{"unequal all in", [][]string{{"b", "c"}, {"a"}}, map[string]int{"a": 17, "b": 15, "c": 9}, []string{"b", "c", "a"}, map[string]int{"a": 2, "b": 26, "c": 13}},
		{"unmatched folded excess refunded", [][]string{{"a"}}, map[string]int{"a": 14, "b": 53}, []string{"a", "b"}, map[string]int{"a": 28, "b": 39}},
		{"head to head tie", [][]string{{"a", "b"}}, map[string]int{"a": 53, "b": 244}, []string{"b", "a"}, map[string]int{"a": 53, "b": 244}},
		{"all in tie", [][]string{{"a", "b"}}, map[string]int{"a": 152, "b": 248}, []string{"a", "b"}, map[string]int{"a": 152, "b": 248}},
		{"folded money", [][]string{{"a"}, {"b"}}, map[string]int{"a": 10, "b": 20, "c": 20}, []string{"a", "b", "c"}, map[string]int{"a": 30, "b": 20, "c": 0}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := allocateWholeCoins(c.rank, c.bets, c.order)
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %v, want %v", got, c.want)
			}
		})
	}
}

func TestAllocationConservesCoins(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	ids := []string{"a", "b", "c", "d", "e", "f"}
	for i := 0; i < 20000; i++ {
		bets := map[string]int{}
		ranks := [][]string{{}, {}, {}}
		before := 0
		for _, id := range ids {
			n := rng.Intn(250)
			bets[id] = n
			before += n
			r := rng.Intn(4)
			if r < 3 {
				ranks[r] = append(ranks[r], id)
			}
		}
		got := allocateWholeCoins(ranks, bets, ids)
		after := 0
		for _, n := range got {
			if n < 0 {
				t.Fatal("negative payout")
			}
			after += n
		}
		if before != after {
			t.Fatalf("%v -> %v (%d != %d)", bets, got, before, after)
		}
	}
}

// legacyAllocate is the previous allocator (github.com/alexhans1/poker-chip-allocation
// at e38068d), kept here as a reference. ok is false where it would panic
// (money left that no ranked player can win).
func legacyAllocate(rank [][]string, in map[string]int) (out map[string]int, ok bool) {
	bets := map[string]int{}
	left := 0
	out = map[string]int{}
	for id, v := range in {
		bets[id] = v
		out[id] = 0
		left += v
	}
	for left > 0 {
		var winners []string
		for _, group := range rank {
			for _, id := range group {
				if bets[id] > 0 {
					winners = append(winners, id)
				}
			}
			if len(winners) > 0 {
				break
			}
		}
		if len(winners) == 0 {
			return nil, false
		}
		level := bets[winners[0]]
		for _, id := range winners {
			level = min(level, bets[id])
		}
		pot := 0
		for id, v := range bets {
			a := min(level, v)
			pot += a
			bets[id] -= a
		}
		for _, id := range winners {
			out[id] += pot / len(winners) // truncates: the remainder was lost
		}
		left -= pot
	}
	return out, true
}

// Wherever the old allocator neither lost coins to rounding nor panicked,
// the new one must pay exactly the same amounts.
func TestAllocationMatchesLegacyWithoutRemainders(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	ids := []string{"a", "b", "c", "d", "e"}
	compared, lossy := 0, 0
	for i := 0; i < 50000; i++ {
		bets := map[string]int{}
		ranks := [][]string{{}, {}, {}}
		total := 0
		for _, id := range ids[:2+rng.Intn(4)] {
			bets[id] = rng.Intn(60)
			total += bets[id]
			if r := rng.Intn(4); r < 3 { // r == 3: folded
				ranks[r] = append(ranks[r], id)
			}
		}
		old, ok := legacyAllocate(ranks, bets)
		if !ok {
			continue
		}
		paid := 0
		for _, v := range old {
			paid += v
		}
		if paid != total {
			lossy++
			continue
		}
		compared++
		if got := allocateWholeCoins(ranks, bets, ids); !reflect.DeepEqual(got, old) {
			t.Fatalf("rank %v bets %v: new %v, legacy %v", ranks, bets, got, old)
		}
	}
	if compared < 10000 || lossy == 0 {
		t.Fatalf("weak comparison: %d compared, %d lossy legacy cases", compared, lossy)
	}
}

func TestLegacyAllocatorLosesOddCoins(t *testing.T) {
	// Documents the original bug: a tie over an odd pot (c folded after
	// paying 1) paid 20 of 21 coins.
	rank := [][]string{{"a", "b"}}
	bets := map[string]int{"a": 10, "b": 10, "c": 1}
	old, _ := legacyAllocate(rank, bets)
	if old["a"]+old["b"]+old["c"] != 20 {
		t.Fatalf("legacy paid %v", old)
	}
	got := allocateWholeCoins(rank, bets, []string{"b", "c", "a"})
	if !reflect.DeepEqual(got, map[string]int{"a": 10, "b": 11, "c": 0}) {
		t.Fatalf("new allocator: %v", got)
	}
}
