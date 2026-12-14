package model

import "sort"

// allocateWholeCoins builds side pots from contribution levels. Unmatched bets
// are returned; folded players contribute but cannot win a contested pot.
// Odd chips go to tied winners in clockwise order, starting left of the dealer.
func allocateWholeCoins(rank [][]string, bets map[string]int, seatOrder []string) map[string]int {
	paid := make(map[string]int, len(bets))
	levels := make([]int, 0, len(bets))
	seen := map[int]bool{}
	for id, bet := range bets {
		paid[id] = 0
		if bet > 0 && !seen[bet] {
			levels = append(levels, bet)
			seen[bet] = true
		}
	}
	sort.Ints(levels)
	priority := map[string]int{}
	for i, id := range seatOrder {
		priority[id] = i
	}
	// Consecutive layers with the same winners form one side pot, so an odd
	// coin is only assigned where the pot really cannot be split evenly. This
	// pays exactly what the previous allocator paid whenever that allocator
	// did not lose coins to rounding.
	var potWinners []string
	pot := 0
	pay := func() {
		if pot == 0 {
			return
		}
		for i, id := range potWinners {
			paid[id] += pot / len(potWinners)
			if i < pot%len(potWinners) {
				paid[id]++
			}
		}
		pot = 0
	}
	previous := 0
	for _, level := range levels {
		contributors := []string{}
		for id, amount := range bets {
			if amount >= level {
				contributors = append(contributors, id)
			}
		}
		increment := level - previous
		previous = level
		var winners []string
		for _, tied := range rank {
			for _, id := range tied {
				if bets[id] >= level {
					winners = append(winners, id)
				}
			}
			if len(winners) > 0 {
				break
			}
		}
		if len(winners) == 0 {
			// No eligible player in this layer (or above it): return the
			// contributions, e.g. an unmatched excess of a folded player.
			for _, id := range contributors {
				paid[id] += increment
			}
			continue
		}
		sort.Slice(winners, func(i, j int) bool {
			a, aOK := priority[winners[i]]
			b, bOK := priority[winners[j]]
			if aOK != bOK {
				return aOK
			}
			if aOK && a != b {
				return a < b
			}
			return winners[i] < winners[j]
		})
		if !sameIDs(winners, potWinners) {
			pay()
			potWinners = winners
		}
		pot += increment * len(contributors)
	}
	pay()
	return paid
}

func sameIDs(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
