package main

import (
	"fmt"
	"time"

	"github.com/BlockMrTii/rlapi-1"
)

// Fictional observations only. Demo mode never opens the session directory.
func example(now time.Time) snapshot {
	v := snapshot{Demo: true}
	steps := []int{0, 7, 17, 9, 21, 30, 22, 18, 26, 38, 47, 37, 48, 41, 53, 60, 61, 73, 62, 54, 67, 78, 91, 82, 73, 85, 94, 83}
	for i, step := range steps {
		at := now.Add(-time.Duration(len(steps)-1-i) * 12 * time.Hour).Unix()
		for j, playlist := range []int{10, 11, 13} {
			x := step
			if j != 1 {
				x = (steps[(i+7*j+2)%len(steps)] + i) / 2
			}
			value := []int{818, 1175, 1000}[j] + x
			v.ranks(at, []rlapi.Skill{{Playlist: playlist, Tier: []int{12, 17, 15}[j], Division: (i/9 + j) % 4, MMR: float64(value-100) / 20, MatchesPlayed: 40 + i}})
		}
	}
	for j := 0; j < 20; j++ {
		team := j % 2
		v.Games = append(v.Games, game{
			ID:       fmt.Sprintf("example-%d", j),
			At:       now.Add(-time.Duration(j*j*16+j*22+5) * time.Minute).Unix(),
			Playlist: []int{11, 11, 10, 13, 11}[j%5], Map: []string{"Mannfield", "Utopia Coliseum", "DFH Stadium", "Urban Central", "Farmstead"}[j%5],
			Blue: []int{4, 1, 1, 2, 2}[j%5], Orange: []int{2, 3, 3, 1, 4}[j%5], Team: &team, Seconds: 300 + (j%3)*9, OT: j%5 == 3,
			Goals: 1, Saves: j % 4, Shots: 3 + j%3, Assists: (j + 1) % 2,
		})
	}
	v.MatchesAt = now.Unix()
	return v
}
