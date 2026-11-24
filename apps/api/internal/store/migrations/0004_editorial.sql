-- The back office.
--
-- Questions used to come from two places: a hand-written starter file and the AI
-- pipeline. They are now also written and curated by people in the back office,
-- and a team that does that needs to know four things the schema did not record:
--
--   * where a question applies (a Kenyan question is for Kenyan players);
--   * who wrote it and who last changed it;
--   * how many times it has been asked, so a worn-out question can be refreshed
--     and the AI is not left repeating itself;
--   * whether two people edited it at once.
--
-- Every column added here has a default. The AI service inserts questions without
-- naming them, and must keep working untouched.

ALTER TABLE questions
    -- Where the question applies. 'global' suits players anywhere; anything else is
    -- an upper-case two-letter country code. One region per question, not a list:
    -- a board is a survey of what people in one place said, so the same wording
    -- asked in Nairobi and in Lagos is two questions with two boards.
    ADD COLUMN region        text        NOT NULL DEFAULT 'global',

    -- Authorship. Null for the starter bank and the AI, and for anyone since deleted.
    ADD COLUMN created_by    uuid        REFERENCES users (id) ON DELETE SET NULL,
    ADD COLUMN updated_by    uuid        REFERENCES users (id) ON DELETE SET NULL,

    -- When a person last changed the question, and how many times. updated_at is
    -- no use for this: every round played touches the counters below, which bumps
    -- it, so "recently updated" would just mean "recently asked". The revision is
    -- what an editor's save is checked against, so two people cannot silently
    -- overwrite each other.
    ADD COLUMN edited_at     timestamptz,
    ADD COLUMN revision      int         NOT NULL DEFAULT 1,

    -- How often the host has put this question to players: a round that was played
    -- with it. times_served (kept) counts the games it was drawn into, which is a
    -- different and much looser number.
    ADD COLUMN times_asked   int         NOT NULL DEFAULT 0,
    ADD COLUMN last_asked_at timestamptz,

    -- Which starter-bank question this row came from, as "category|normalised
    -- prompt". The seed loader used to decide whether a question was already
    -- loaded by comparing wording, so an editor who corrected a typo in one would
    -- have the original loaded again beside it on the next restart. The key stays
    -- with the row however it is edited, moved or archived.
    ADD COLUMN seed_key      text,

    ADD CONSTRAINT questions_region_valid CHECK (region = 'global' OR region ~ '^[A-Z]{2}$');

UPDATE questions SET edited_at = created_at;
ALTER TABLE questions
    ALTER COLUMN edited_at SET NOT NULL,
    ALTER COLUMN edited_at SET DEFAULT now();

UPDATE questions q
   SET seed_key = c.slug::text || '|' || q.prompt_norm
  FROM categories c
 WHERE c.id = q.category_id AND q.source = 'seed';

CREATE UNIQUE INDEX questions_seed_key_idx ON questions (seed_key) WHERE seed_key IS NOT NULL;

-- Rounds already played count as asks. Without this the first week of the back
-- office would show every question as never asked, which is false.
UPDATE questions q
   SET times_asked = r.n, last_asked_at = r.last
  FROM (SELECT question_id, count(*) AS n, max(created_at) AS last
          FROM match_rounds GROUP BY question_id) r
 WHERE r.question_id = q.id;

-- The back office filters by status and region within a category, and by how
-- recently and how often a question was asked.
CREATE INDEX questions_region_idx ON questions (category_id, status, region);
CREATE INDEX questions_asked_idx  ON questions (status, times_asked, last_asked_at);
