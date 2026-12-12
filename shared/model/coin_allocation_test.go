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
