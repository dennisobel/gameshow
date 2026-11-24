# The back office

The back office is where the questions are written. The AI still hosts the show and
reads each question aloud; what it reads comes from the bank this tool fills.

It lives at **`/admin/`** on the same address as the game
(`http://localhost:8088/admin/` locally), behind its own sign-in. Players cannot reach
it, and signing up in the game can never make someone an editor.

- [Using it](#using-it) is for whoever writes the questions.
- [How it works](#how-it-works) is for whoever looks after the system.

---

## Using it

### Getting in

Someone with access to the server creates your account (one command, below). You get
an email address and a password, and **should change the password the first time you
sign in** (Account, in the side menu).

```bash
make editor EMAIL=pat@example.com NAME="Pat Owner" ARGS=--generate
```

`--generate` makes up a strong password and prints it once. Leave it off and the script
asks for one instead, twice, without showing it. Run it for an account that already
exists and it gives that account the editor role; **given a password, it also replaces
the old one and signs that person out everywhere**, so add `--no-password` to change
only the role. On a server, run `./scripts/make-editor.sh` from the folder the stack
was deployed from.

### What you can do

**Overview** is the page to start a working session on. It shows how much is in the
bank, how much of it has never been asked, what is waiting for a decision, how much
was added in the last two weeks, and the one number the whole tool exists to bring
down: **how often a player was asked something they had already played**.

**Questions** is the stockpile. Search it, filter it by status, category, region,
who wrote it, and how recently it was used, and sort it by how many times it has been
asked or when it was last asked. Select several and change their status, category,
region or level in one go.

**A question** is a sentence, a board of answers, and a few settings:

| | |
| --- | --- |
| Question | 12 to 140 characters. Under about 110 reads best aloud. |
| Answers | 4 to 8, each up to 60 characters (about 30 reads best). Points are what an answer is worth out of 100: the share of 100 people who would say it. They must not add up to more than 100. |
| Level | Easy, Medium, Hard or Insane. A game is played easiest to hardest, so its last round, which is worth triple, is the hardest question in the game. |
| Category | One. Players pick a category to start a game. |
| Region | **Global**, or one country. See below. |
| Status | **Draft**: kept, never asked. **Awaiting review**: waiting for a decision. **Live**: asked. **Archived**: kept, never asked again. |

The board is previewed beside the form as you type, with the points laid out the way a
player will meet them. Writing a question the bank already has in that category is
refused, and the page names the one it clashes with. Wording that is close to a
question already in the bank, in any category and whatever its status (an archived
question is still a repeat), is flagged beside the form, so you can decide whether it
is the same question in different words.

Save a question and it is live as soon as its status says so. If somebody else changed
it while you were editing, the page says so and nothing is overwritten.

**Categories** are what players choose from. Add one, rename it, change its colour,
reorder them, hide one without losing its questions. A category needs **five live
Global questions** before a player who has not chosen a region can start a game in it,
and the page warns you when one is short.

**AI drafts** appear in Questions as *Awaiting review*, marked as written by the AI.
Edit them like any other question, then make them Live or Archive them.

### Regions

Most questions are **Global**: they suit anyone, and everyone can be asked them. Write
one for a country when it is *about* that country: a matatu question put to someone in
Lagos is just a bad question.

Players choose where their questions are from. On the screen where they start a game
there is a **Questions from** choice: Global, or any region the game offers. A region
is offered once it has **five live questions** in categories players can see. Until
then its questions are saved but never asked, and the Overview says how many more it
needs.

What a player who chooses Kenya gets:

- **Mostly Kenyan.** At least half the rounds (three of five) come from Kenya, and the
  rest from Global. If a category has fewer Kenyan questions than that, all of them are
  used and Global ones fill the game. If it has none, the game is all Global, and the
  lobby says so.
- **Their own phone remembers.** Phones set to English (Kenya) start on Kenya if the
  game offers it; anyone can change it, and the choice is remembered.
- **A friend plays the host's choice.** The friend's lobby shows where the questions
  are from and whose choice it was.

A player who does not choose a region is never asked a regional question.

The questions the game came with include a category called **Kenya**. Its eight
questions are marked Global, because the region setting did not exist when they were
written, so they count as questions for everyone. If you want them to be Kenya-only,
select them in Questions and change their region; do that knowing that players who
have not chosen Kenya will then find that category too small to play.

### Not asking the same thing twice

Each question carries **how many times it has been asked** and **when it was last
asked**, so you can see at a glance what is worn out and what players have never met.
A round counts once for each question it uses, however many people were in the round.

The game uses the same history to steer games. For each player it prefers questions
**they** have not played; once they have played everything in the pool, it asks what
they played longest ago first. A shared link always replays the same five questions.
The friend who joins a live game is not considered when the board is dealt, because
the board exists before they arrive.

### A fortnightly routine

1. **Overview.** Read the repeat rate and how many live questions have never been
   asked. A low number of fresh questions is the sign to write more.
2. **Coverage by region.** See which categories and regions are thin.
3. **Questions → Never asked** shows what players have not yet met, and **sort by
   times asked** shows what is worn out. Archive or rewrite the worn-out ones.
4. Write the new batch. Save as *Draft* if you want a second look, *Live* when it is
   ready.

---

## How it works

### Where it is

| | |
| --- | --- |
| `apps/backoffice/` | The app: React, TypeScript, Tailwind, served under `/admin/`. |
| `apps/api/internal/httpx/backoffice.go` | The `/v1/admin/...` endpoints and `POST /v1/me/password`. |
| `apps/api/internal/editorial/` | What makes a question valid and how its wording is normalised. |
| `apps/api/internal/store/editorial*.go` | Reading and writing questions, categories and the Overview figures. |
| `apps/api/internal/store/catalog.go` | What the *game* may ask a player: counting, drawing and offering regions. |
| `apps/api/internal/spin/spin.go` | `Choose`, the rules for the mix and for not repeating. |
| `apps/api/internal/store/migrations/0004_editorial.sql` | The columns this needed. |
| `scripts/make-editor.sh`, `cmd/api/editor.go` | Creating the account. |

### Access

There are three roles: `player`, `editor` and `admin`. The back office and its API
accept **editor** and **admin** (they can do the same things today). A role is only
ever set in the database or by `make editor`; nothing reachable over the network can
grant one, and registering gives a player. Every back-office response carries
`Cache-Control: no-store`, because it shows what players are never told (the board).

The page is served by the same nginx image as the game, with its own
Content-Security-Policy (`apps/web/nginx.conf`), and is built by `apps/web/Dockerfile`
beside the game. `/admin` redirects to `/admin/` on the same port.

> **Use HTTPS.** Served from a bare IP, the sign-in travels unencrypted, and so does
> everything else. The sign-in page warns when it is not on HTTPS. Put a TLS-terminating
> proxy in front before the product owner signs in from anywhere that is not trusted.

### Endpoints

All are staff-only, JSON, and rejected for anyone else.

| | |
| --- | --- |
| `GET /v1/admin/overview` | Everything the Overview shows. |
| `GET /v1/admin/regions` | Regions with questions, for the region pickers. |
| `GET /v1/admin/questions` | The list. Filters: `status`, `category`, `region`, `source`, `usage` (`fresh`, `recent`, `idle`), `q`; `sort` (`edited`, `created`, `asked`, `last_asked`, `prompt`) and `order`; `limit`, `offset`. |
| `POST /v1/admin/questions` | Create. |
| `GET /v1/admin/questions/similar` | Questions worded like a draft: a pg_trgm similarity of at least 0.65, a floor chosen from measurements (see `SimilarityFloor`). |
| `POST /v1/admin/questions/bulk` | Change `status`, `category`, `region` or `difficulty` for up to 200 questions. Each is checked as it would be alone, and the reply lists any skipped. |
| `GET`, `PUT /v1/admin/questions/{id}` | Read, or save. A save names the `revision` it was made from; if the question has since changed it is refused with 409. |
| `GET`, `POST /v1/admin/categories` | List, create. |
| `PUT /v1/admin/categories/order` | Reorder (the full list of slugs, once each). |
| `PATCH /v1/admin/categories/{slug}` | Rename, recolour, hide. The slug never changes. |
| `POST /v1/me/password` | Change your own password. Every session is ended and this device is handed a fresh one, so any other device is signed out. |

A rejected save reports **every** problem at once, each against its field.

### The data

`0004_editorial.sql` adds, all with defaults (the AI service inserts questions without
naming them and must keep working):

- `region`: `global`, or an upper-case ISO 3166-1 alpha-2 code. One per question: a
  board is a survey of what people in one place said, so the same wording in Nairobi
  and in Lagos is two questions.
- `created_by`, `updated_by`, `edited_at`, `revision`: authorship, and the number a
  save is checked against.
- `times_asked`, `last_asked_at`: see below. Back-filled from `match_rounds`, so the
  back office opens showing real history.
- `seed_key`: ties a row to the starter file by category and normalised wording.

**Asked** means a round was played with the question, counted when the round's row is
first written (`store.CloseRound`), so a retried write cannot inflate it. The Overview's
repeat rate counts *questions put to a player* instead: a live round puts its question
to two people, so it counts twice, and the Overview says so beside the figure.

**The starter file** is loaded on every start, and must never undo an editor's work. A
starter question that has been edited, archived or deleted stays so; a category that
has been renamed or hidden is left alone. That is what `seed_key` is for.

**`make reset-players`** deletes players and everything they made, keeps questions and
**staff**, and zeroes `times_asked` and `last_asked_at` so a fresh launch starts clean.

Human-written boards are stored as a survey of 100: `panel_count` equals the points.

### What the game asks

Selection is in two steps, both in code you can read and test:

1. **What is eligible** (`store.PlayableQuestions`): approved questions in the category
   that are Global, plus the player's region if they chose one. A regional question is
   never eligible for anyone who did not choose its region. The same condition counts
   the questions on the category cards, draws the tie-breakers and decides which regions
   are offered, so what is counted, drawn and offered cannot disagree.
2. **Which of those** (`spin.Choose`): a mix, then freshness. Of the rounds, at least
   half (`LocalRounds`) come from the player's region if it has that many, the rest
   from Global; if either runs short the other makes up the difference. Within each
   group, questions this player has never played come first, in random order, then
   those they played longest ago. The result depends only on the candidates and the
   seed, so a game can be reproduced.

`GET /v1/regions` lists the regions on offer (`store.OfferedRegions`: five live
questions in categories that are shown, `MinOfferedQuestions`). The Overview's
"Offered to players" is read from the same query. A player's history is read with
`store.LastPlayed`, from the rounds of matches they were in, against a person or the
computer.

A game is recorded as being from a region only if it was **dealt** some of that
region's questions. Asking for Kenya in a category with none gives a game of Global
questions, and the lobby, the room and the share link all say Global. The player's own
choice is not changed by that.

### Developing it

```bash
make up                                  # the stack, with the API on 127.0.0.1:8090
npm run dev:admin                        # the back office on http://localhost:5175/admin/
npm run dev                              # the game; set API_PROXY=http://localhost:8090 for same-origin
make editor EMAIL=you@example.com NAME=You ARGS=--generate
```

The development servers proxy `/v1` to the API (`API_PROXY`), playing nginx's part, so
neither app needs an API address of its own.

### Tests

```bash
make test-api-db     # Go, including the tests that need Postgres (make db first)
npm test             # the front-end rule tests, both apps
```

The Go tests that touch the database use a real Postgres (`internal/testdb`, set
`TEST_DATABASE_URL`) and are skipped without one. Each test gets its own database.
`make test-api` alone will therefore pass without running them: use `test-api-db`.

The rules an editor is told about as they type (`apps/backoffice/src/lib/rules.ts`)
are the rules the server refuses by (`internal/editorial`), and both are tested with the
same cases, so nobody is told "fine" and then refused. The same goes for the region
list and `check-regions.mjs`.

Beyond the suites, the work was checked by planting bugs in the code one at a time and
confirming a test fails, and by driving the real screens in Chrome and Firefox (a
Kenyan phone and an American one, a host and a friend, a whole match and a rematch).
Those browser scripts were run by hand and are not in the repository.

### Known limitations

- **No scheduling, CSV import or edit history.** A question has one current version; the
  `revision` stops overwrites, but earlier wordings are not kept.
- **Editors and admins can do the same things.** There is no finer-grained permission.
- **Human questions are not in the AI's similarity index until it is rebuilt**, so the
  pipeline can write something close to one of yours. After a batch:
  `docker compose exec ai python -m app.cli reindex`.
- **One region per question.** A question that suits several countries is written once
  for each, with its own board.
- **A player is one browser.** Guests are per browser, so someone who clears their data,
  or switches phone, starts with no history and may meet questions again.
- **The friend who joins is not considered when the board is dealt.** Only the host's
  history steers it.
- **A game that was not finished does not count as played.** History is the rounds that
  closed.
- **Plain HTTP** exposes the sign-in. See above.
