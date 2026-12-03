package store

import (
	"context"
	"time"
)

// ResultSeat is one side of a finished game.
type ResultSeat struct {
	Name   string `json:"name"`
	Avatar int    `json:"avatar"`
	Score  int    `json:"score"`
}

// RecentResult is a finished game between two people, as the Live board shows it.
type RecentResult struct {
	Category string        `json:"category"`
	Players  [2]ResultSeat `json:"players"`
	// Winner is the seat that won, or nil for a draw.
	Winner  *int      `json:"winner"`
	EndedAt time.Time `json:"endedAt"`
}

// RecentResults lists the games between two different people that finished most
// recently: the same games the leaderboard counts, so the board never shows a result the
// leaderboard would not.
func (s *Store) RecentResults(ctx context.Context, limit int) ([]RecentResult, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT c.name, m.p1_name, m.p1_avatar, m.p1_score, m.p2_name, m.p2_avatar, m.p2_score,
		       m.winner, COALESCE(m.finished_at, m.started_at)
		  FROM matches m
		  JOIN games g ON g.id = m.game_id
		  JOIN categories c ON c.id = g.category_id
		 WHERE m.status = 'finished' AND m.mode = 'live'
		   AND m.p1_user_id IS NOT NULL AND m.p2_user_id IS NOT NULL
		   AND m.p1_user_id <> m.p2_user_id
		 ORDER BY COALESCE(m.finished_at, m.started_at) DESC
		 LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RecentResult{}
	for rows.Next() {
		var r RecentResult
		var w *int16
		if err := rows.Scan(&r.Category, &r.Players[0].Name, &r.Players[0].Avatar, &r.Players[0].Score,
			&r.Players[1].Name, &r.Players[1].Avatar, &r.Players[1].Score, &w, &r.EndedAt); err != nil {
			return nil, err
		}
		if w != nil {
			v := int(*w)
			r.Winner = &v
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// PlayerRecord is one player's own history: the games they finished, against a person or
// the computer, how many they won, and their best score in one.
type PlayerRecord struct {
	Played int `json:"played"`
	Won    int `json:"won"`
	Best   int `json:"best"`
}

// Record works out a player's record. A game a person played against themselves in two
// tabs counts once.
func (s *Store) Record(ctx context.Context, userID string) (PlayerRecord, error) {
	var r PlayerRecord
	err := s.pool.QueryRow(ctx, `
		WITH seats AS (
		    SELECT p1_score AS score, (winner = 0) AS won
		      FROM matches WHERE status = 'finished' AND p1_user_id = $1::uuid
		    UNION ALL
		    SELECT p2_score, (winner = 1)
		      FROM matches WHERE status = 'finished' AND p2_user_id = $1::uuid AND NOT p2_is_bot
		       AND p1_user_id IS DISTINCT FROM p2_user_id
		)
		SELECT count(*), count(*) FILTER (WHERE won), COALESCE(max(score), 0) FROM seats`, userID).
		Scan(&r.Played, &r.Won, &r.Best)
	return r, translate(err)
}
