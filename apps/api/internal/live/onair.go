package live

import (
	"sort"
	"time"
)

// OnAir is a game being played right now, as the public Live board shows it: who is
// playing, in what, how far in, and the score. It carries no room code and no account
// id, so it can neither get anyone into a room nor be used to find a player.
type OnAir struct {
	Mode     string       `json:"mode"` // live | bot
	Category string       `json:"category"`
	Round    int          `json:"round"`
	Rounds   int          `json:"rounds"`
	Sudden   bool         `json:"sudden"`
	Players  [2]OnAirSeat `json:"players"`

	started time.Time
}

// OnAirSeat is one side of a game on air.
type OnAirSeat struct {
	Name     string `json:"name"`
	Avatar   int    `json:"avatar"`
	Score    int    `json:"score"`
	Computer bool   `json:"computer"`
}

// onAir describes this room's game if one is being played in it, and says how many of
// its seats have a phone connected right now.
func (r *Room) onAir() (game OnAir, playing bool, connected int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := 0; i < 2; i++ {
		if r.seats[i].conn != nil {
			connected++
		}
	}
	if r.closed || !r.eng.InProgress() {
		return OnAir{}, false, connected
	}
	scores := r.eng.Scores()
	game = OnAir{
		Mode:     r.mode,
		Category: r.game.Category.Name,
		Round:    min(r.eng.roundOrdinal(), r.eng.Rounds()),
		Rounds:   r.eng.Rounds(),
		Sudden:   r.eng.sudden > 0,
		started:  r.created,
	}
	for i := 0; i < 2; i++ {
		p := r.eng.players[i]
		game.Players[i] = OnAirSeat{Name: p.Name, Avatar: p.Avatar, Score: scores[i], Computer: !r.eng.Human(i)}
	}
	return game, true, connected
}

// Live is what the Live board shows of the rooms: up to limit games being played now,
// games between two people before games against the computer and the newest first in
// each, and how many players are connected to a room at all.
func (h *Hub) Live(limit int) (onAir []OnAir, online int) {
	// Copy the rooms out first: a room takes its own lock, and must never be asked to
	// while the hub's is held.
	h.mu.Lock()
	rooms := make([]*Room, 0, len(h.rooms))
	for _, r := range h.rooms {
		rooms = append(rooms, r)
	}
	h.mu.Unlock()

	onAir = []OnAir{}
	for _, r := range rooms {
		game, playing, connected := r.onAir()
		online += connected
		if playing {
			onAir = append(onAir, game)
		}
	}
	sort.SliceStable(onAir, func(i, j int) bool {
		if (onAir[i].Mode == "live") != (onAir[j].Mode == "live") {
			return onAir[i].Mode == "live"
		}
		return onAir[i].started.After(onAir[j].started)
	})
	if len(onAir) > limit {
		onAir = onAir[:limit]
	}
	return onAir, online
}
