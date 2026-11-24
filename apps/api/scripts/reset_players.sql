-- Clears everything that players created, and keeps everything the show is made of.
--
-- Gone:   player accounts and their sessions, spun games, matches, rounds, every
--         answer a player gave, feedback, and the played/solved/asked counters on
--         questions (they count rounds that no longer exist).
-- Kept:   categories, questions and their answers, the AI generation history, the
--         cached host voice (paid for, and independent of any player), and the
--         STAFF: editors and admins are not players. Their accounts, their
--         sessions and the questions they wrote all stay, so the people who run
--         the back office are not locked out by a clean-up.
--
-- Run with: make reset-players CONFIRM=yes

BEGIN;

DELETE FROM feedback;
DELETE FROM submissions;
DELETE FROM match_rounds;
DELETE FROM matches;
DELETE FROM games;
DELETE FROM refresh_tokens WHERE user_id IN (SELECT id FROM users WHERE role = 'player');
-- Everything that points at a user is ON DELETE SET NULL or CASCADE, so the
-- generation history survives with its requester blanked.
DELETE FROM users WHERE role = 'player';

UPDATE questions SET times_served = 0, times_solved = 0, times_asked = 0, last_asked_at = NULL;

COMMIT;

SELECT 'players' AS what, count(*) FROM users WHERE role = 'player'
UNION ALL SELECT 'staff kept', count(*) FROM users WHERE role <> 'player'
UNION ALL SELECT 'games', count(*) FROM games
UNION ALL SELECT 'matches', count(*) FROM matches
UNION ALL SELECT 'questions kept', count(*) FROM questions
UNION ALL SELECT 'cached voice lines kept', count(*) FROM voice_cache;
