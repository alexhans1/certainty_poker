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
		pot := increment * len(contributors)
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
			// No eligible player in this layer: return its contributions.
			// This also handles an unmatched excess from a departed/folded player.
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
		for i, id := range winners {
			paid[id] += pot / len(winners)
			if i < pot%len(winners) {
				paid[id]++
			}
		}
	}
	return paid
}
