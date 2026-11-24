-- What a player has played, looked up at the start of every game.
--
-- The game steers each player away from questions they have already played, so every
-- spin and every rematch asks "which of these questions has THIS player played, and
-- when?" (store.LastPlayed). That starts from the player's own matches, in either seat,
-- against a person or the computer. The only indexes on these columns were for the
-- leaderboard, and cover finished live matches alone, so without these the answer would
-- be found by reading every match ever played: harmless today, and slower with every
-- game after.
--
-- A match's rounds are then found through (match_id, round_no), already unique.

CREATE INDEX matches_p1_user_idx ON matches (p1_user_id) WHERE p1_user_id IS NOT NULL;
CREATE INDEX matches_p2_user_idx ON matches (p2_user_id) WHERE p2_user_id IS NOT NULL;
