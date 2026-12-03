package httpx

import (
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/dennisobel/gameshow/apps/api/internal/live"
	"github.com/dennisobel/gameshow/apps/api/internal/store"
)

// The Live board: what is on air now, who is online, recent results and the top players.
//
// Every open home screen asks for it every few seconds, so the answer is shared: it is
// worked out at most once per liveTTL, however many ask. Nothing in it identifies a room
// (no codes) or an account (no ids): names, avatars, scores and categories only, which is
// what the leaderboard has always shown.

const (
	liveTTL    = 5 * time.Second
	liveOnAir  = 8
	liveRecent = 6
	liveTop    = 5
)

type liveBoard struct {
	OnAir  []live.OnAir         `json:"onAir"`
	Online int                  `json:"online"`
	Recent []store.RecentResult `json:"recent"`
	Top    []store.LeaderRow    `json:"top"`
	At     time.Time            `json:"at"`
}

type liveCache struct {
	mu   sync.Mutex
	at   time.Time
	body []byte
}

func (s *Server) handleLive(w http.ResponseWriter, r *http.Request) {
	s.live.mu.Lock()
	defer s.live.mu.Unlock()
	if s.live.body == nil || time.Since(s.live.at) >= liveTTL {
		onAir, online := s.hub.Live(liveOnAir)
		board := liveBoard{OnAir: onAir, Online: online, Recent: []store.RecentResult{}, Top: []store.LeaderRow{}, At: time.Now().UTC()}
		// The history is a nice-to-have beside what is happening now: if the database is
		// slow or down, the board still says what is on air.
		if recent, err := s.store.RecentResults(r.Context(), liveRecent); err == nil {
			board.Recent = recent
		} else {
			s.log.Warn("live board: recent results", "err", err)
		}
		if top, err := s.store.Leaderboard(r.Context(), liveTop); err == nil {
			board.Top = top
		} else {
			s.log.Warn("live board: leaderboard", "err", err)
		}
		body, err := json.Marshal(board)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal", "Something went wrong on our side.")
			return
		}
		s.live.body, s.live.at = body, time.Now()
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(s.live.body)
}

// handleMyRecord is the signed-in player's own record, for the Live board's "You" card.
func (s *Server) handleMyRecord(w http.ResponseWriter, r *http.Request) {
	rec, err := s.store.Record(r.Context(), claimsFrom(r.Context()).UserID)
	if err != nil {
		writeStoreError(w, err, "")
		return
	}
	writeJSON(w, http.StatusOK, rec)
}
