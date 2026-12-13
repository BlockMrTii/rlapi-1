package main

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"time"

	"github.com/BlockMrTii/rlapi-1"
)

// Keep bounded local data. A rank point is an observation, not an inferred match result.
const (
	maxRankPoints = 12000
	maxMatches    = 1000
)

type rankPoint struct {
	At       int64 `json:"at"`
	Playlist int   `json:"playlist"`
	Tier     int   `json:"tier"`
	Division int   `json:"division"`
	MMR      int   `json:"mmr"`
	Played   int   `json:"played"`
}
type game struct {
	ID       string   `json:"id"`
	At       int64    `json:"at"`
	Playlist int      `json:"playlist"`
	Map      string   `json:"map"`
	Blue     int      `json:"blue"`
	Orange   int      `json:"orange"`
	Team     *int     `json:"team,omitempty"`
	Goals    int      `json:"goals"`
	Saves    int      `json:"saves"`
	Assists  int      `json:"assists"`
	Shots    int      `json:"shots"`
	Seconds  int      `json:"seconds"`
	OT       bool     `json:"ot"`
	Tags     []string `json:"tags,omitempty"`
}
type history struct {
	Points    []rankPoint       `json:"points"`
	Peaks     map[int]rankPoint `json:"peaks"`
	Games     []game            `json:"games"`
	RanksAt   int64             `json:"ranksAt"`
	MatchesAt int64             `json:"matchesAt"`
}

func shortID(key string) string {
	hash := sha256.Sum256([]byte(key))
	return hex.EncodeToString(hash[:16])
}
func historyPath(dir, account string) string {
	return filepath.Join(dir, "history-"+shortID(account)+".json")
}
func readHistory(path string) (history, error) {
	var h history
	err := readPrivate(path, &h)
	if os.IsNotExist(err) {
		return history{}, nil
	}
	return h, err
}

func (h *history) ranks(now int64, skills []rlapi.Skill) bool {
	h.RanksAt = now
	if h.Peaks == nil {
		h.Peaks = map[int]rankPoint{}
	}
	changed := false
	last := map[int]rankPoint{}
	for j := len(h.Points) - 1; j >= 0 && len(last) < 3; j-- {
		p := h.Points[j]
		if _, ok := last[p.Playlist]; !ok {
			last[p.Playlist] = p
		}
	}
	for _, sk := range skills {
		if sk.Playlist != 10 && sk.Playlist != 11 && sk.Playlist != 13 {
			continue
		}
		// Same display scale as kaorukowaguri67/rlapi. Tier zero means unranked.
		score := sk.MMR*20 + 100
		if math.IsInf(score, 0) || math.IsNaN(score) || score < 0 || score > 5000 {
			continue
		}
		p := rankPoint{now, sk.Playlist, sk.Tier, sk.Division, int(math.Round(score)), sk.MatchesPlayed}
		if p.Tier == 0 {
			p.MMR = 0
		}
		if prev, ok := last[p.Playlist]; ok {
			prev.At = now
			if prev == p {
				continue
			}
		}
		h.Points = append(h.Points, p)
		last[p.Playlist] = p
		if best, ok := h.Peaks[p.Playlist]; p.Tier > 0 && (!ok || p.MMR > best.MMR) {
			h.Peaks[p.Playlist] = p
		}
		changed = true
	}
	if len(h.Points) > maxRankPoints {
		// Preserve the most recent point for inactive playlists as well.
		first := len(h.Points) - maxRankPoints
		kept := make([]rankPoint, 0, maxRankPoints+3)
		for i, p := range h.Points {
			if i >= first || last[p.Playlist] == p {
				kept = append(kept, p)
			}
		}
		h.Points = kept
	}
	return changed
}

func summarize(m rlapi.Match, me string) game {
	id := m.MatchGUID
	if id == "" {
		id = fmt.Sprintf("%d/%d/%s/%d/%d", m.RecordStartTimestamp, m.Playlist, m.MapName, m.Team0Score, m.Team1Score)
	}
	stamp := m.RecordStartTimestamp
	if stamp > 10_000_000_000 {
		stamp /= 1000
	}
	g := game{ID: shortID(id), At: stamp, Playlist: m.Playlist, Map: m.MapName, Blue: m.Team0Score, Orange: m.Team1Score, Seconds: int(m.SecondsPlayed), OT: m.OverTime, Tags: m.Mutators}
	for _, p := range m.Players {
		if p.PlayerID != me {
			continue
		}
		if p.LastTeam == 0 || p.LastTeam == 1 {
			team := p.LastTeam
			g.Team = &team
		}
		g.Goals = p.Goals
		g.Saves = p.Saves
		g.Assists = p.Assists
		g.Shots = p.Shots
		break
	}
	return g
}

func (h *history) matches(now int64, entries []rlapi.MatchEntry, me string) bool {
	h.MatchesAt = now
	byID := map[string]game{}
	for _, g := range h.Games {
		byID[g.ID] = g
	}
	for _, entry := range entries {
		g := summarize(entry.Match, me)
		byID[g.ID] = g
	}
	result := make([]game, 0, len(byID))
	for _, g := range byID {
		result = append(result, g)
	}
	slices.SortFunc(result, func(a, b game) int {
		if n := cmp.Compare(b.At, a.At); n != 0 {
			return n
		}
		return cmp.Compare(a.ID, b.ID)
	})
	result = result[:min(maxMatches, len(result))]
	same := reflect.DeepEqual(result, h.Games)
	h.Games = result
	return !same
}

// Independent deadlines allow one source to stay useful when the other fails.
func (h *history) collect(ctx context.Context, c socket, me rlapi.PlayerID, now int64) (changed bool, warning string) {
	ranksCtx, cancel := context.WithTimeout(ctx, 18*time.Second)
	ranks, err := c.GetPlayerSkill(ranksCtx, me)
	cancel()
	if err != nil || ranks == nil {
		warning = "Rangabfrage fehlgeschlagen."
	} else {
		changed = h.ranks(now, ranks.Skills)
	}
	if ctx.Err() != nil {
		return
	}
	matchesCtx, cancel := context.WithTimeout(ctx, 18*time.Second)
	games, err := c.GetMatchHistory(matchesCtx)
	cancel()
	if err != nil {
		if warning != "" {
			warning += " "
		}
		warning += "Matchabfrage fehlgeschlagen."
	} else if h.matches(now, games, me.String()) {
		changed = true
	}
	return
}
