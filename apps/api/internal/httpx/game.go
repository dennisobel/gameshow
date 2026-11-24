package httpx

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/dennisobel/gameshow/apps/api/internal/editorial"
	"github.com/dennisobel/gameshow/apps/api/internal/spin"
	"github.com/dennisobel/gameshow/apps/api/internal/store"
)

// ------------------------------------------------------------- categories

// playerRegion reads the region a player chose, as it arrives in a request, into what the
// store works with: "" for none (Global only), or an upper-case country code. Anything
// that is not a region reads as none, so a stale or mistyped choice makes a game of
// everyone's questions rather than an error.
func playerRegion(raw string) string {
	region, ok := editorial.NormalizeRegion(raw)
	if !ok || region == editorial.RegionGlobal {
		return ""
	}
	return region
}

func (s *Server) handleCategories(w http.ResponseWriter, r *http.Request) {
	cats, err := s.store.Categories(r.Context(), playerRegion(r.URL.Query().Get("region")))
	if err != nil {
		writeStoreError(w, err, "")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"categories": cats})
}

// handleRegions lists the regions a player can choose to be asked about. A region appears
// once the editor has written enough live questions for it to change a game.
func (s *Server) handleRegions(w http.ResponseWriter, r *http.Request) {
	regions, err := s.store.OfferedRegions(r.Context())
	if err != nil {
		writeStoreError(w, err, "")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"regions": regions})
}

// ------------------------------------------------------------------- spin

type spinRequest struct {
	Category   string `json:"category"`
	Rounds     int    `json:"rounds"`
	Difficulty string `json:"difficulty"`
	Region     string `json:"region"`
}

type spinResponse struct {
	Code     string         `json:"code"`
	Category store.Category `json:"category"`
	Rounds   int            `json:"rounds"`
	Title    string         `json:"title"`
}

// spinError is a spin that cannot be done, with the answer to give.
type spinError struct {
	status int
	code   string
	msg    string
}

func (e *spinError) Error() string { return e.msg }

func writeSpinError(w http.ResponseWriter, err error) {
	if se, ok := err.(*spinError); ok {
		writeError(w, se.status, se.code, se.msg)
		return
	}
	writeStoreError(w, err, "No such category.")
}

// suddenDeathQuestions is how many tie-breakers a game carries. Two is plenty:
// a tie that survives two single-question rounds is called a draw.
const suddenDeathQuestions = 2

// spinGame picks a set of questions from a category and stores the result, so a
// share code replays exactly this game.
//
// What it may pick depends on who it is for. A player who chose a region is asked mostly
// that region's questions and some for everyone; a player who chose none is asked only
// what is written for everyone. Either way it steers away from what this player has
// already played. The rules, and the reasons for them, are in spin.Choose.
func (s *Server) spinGame(ctx context.Context, ownerID, categorySlug string, rounds int, difficulty, region string) (store.Game, store.Category, error) {
	if rounds <= 0 {
		rounds = 5
	}
	rounds = min(rounds, 10)
	region = playerRegion(region)

	cat, err := s.store.CategoryBySlug(ctx, strings.TrimSpace(categorySlug))
	if err != nil {
		return store.Game{}, store.Category{}, err
	}
	pool, err := s.store.PlayableQuestions(ctx, cat.ID, region)
	if err != nil {
		return store.Game{}, store.Category{}, err
	}
	if len(pool) < rounds {
		return store.Game{}, store.Category{}, &spinError{http.StatusConflict, "bank_too_small",
			"That category does not have enough approved questions yet."}
	}

	// What this player has already played. A failure here costs the steering, not the
	// game: a spin must not fail because history could not be read.
	ids := make([]string, len(pool))
	for i, q := range pool {
		ids[i] = q.ID
	}
	played, err := s.store.LastPlayed(ctx, ownerID, ids)
	if err != nil {
		s.log.Warn("could not read what a player has played; choosing without it", "err", err)
		played = nil
	}
	cands := make([]spin.Candidate, len(pool))
	for i, q := range pool {
		cands[i] = spin.Candidate{ID: q.ID, Difficulty: q.Difficulty, Local: q.Local, Played: played[q.ID]}
	}

	seed := spin.NewSeed()
	chosen := spin.Choose(cands, rounds, seed)
	chosenIDs := make([]string, len(chosen))
	chosenDiffs := make([]string, len(chosen))
	for i, c := range chosen {
		chosenIDs[i], chosenDiffs[i] = c.ID, c.Difficulty
	}
	plan := spin.Plan(chosenIDs, chosenDiffs, rounds, seed)
	questionIDs := make([]string, len(plan))
	for i, p := range plan {
		questionIDs[i] = p.QuestionID
	}

	// A game is recorded as being from a region only if it was dealt some of that region's
	// questions. A category with nothing written for the region gives a game of everyone's,
	// and a lobby or a shared link that named the region over it would be saying something
	// that is not so. (The player's own choice is not changed by this: it is kept for the
	// next game, and the next category may well have some.)
	dealt := ""
	for _, c := range chosen {
		if c.Local {
			dealt = region
			break
		}
	}
	sudden := s.pickSuddenDeath(ctx, cands, questionIDs, seed, dealt)

	// Retry on the rare share-code collision rather than failing the spin.
	var code string
	for attempt := 0; attempt < 5 && code == ""; attempt++ {
		candidate := spin.NewShareCode(6)
		exists, err := s.store.ShareCodeExists(ctx, candidate)
		if err != nil {
			return store.Game{}, store.Category{}, err
		}
		if !exists {
			code = candidate
		}
	}
	if code == "" {
		return store.Game{}, store.Category{}, &spinError{http.StatusInternalServerError, "internal", "Could not allocate a share code."}
	}

	var owner *string
	if ownerID != "" {
		owner = &ownerID
	}
	game, err := s.store.CreateGame(ctx, store.NewGame{
		ShareCode:   code,
		OwnerID:     owner,
		CategoryID:  cat.ID,
		Title:       cat.Name,
		Rounds:      rounds,
		Difficulty:  difficulty,
		Seed:        seed,
		QuestionIDs: questionIDs,
		// The region it was dealt for is kept so that a room opened from this game's share
		// code, and a rematch in it, are dealt from the same pool.
		Config: map[string]any{"plan": plan, "sudden": sudden, "region": dealt},
	})
	if err != nil {
		return store.Game{}, store.Category{}, err
	}
	s.store.RecordQuestionServed(ctx, questionIDs)
	return game, cat, nil
}

// pickSuddenDeath chooses the tie-breakers: questions from the same category that are
// not already in the game, by the same rules as the game itself, topped up from elsewhere
// in the bank if the category is small. They come from the same approved bank as
// everything else, and from the same region.
func (s *Server) pickSuddenDeath(ctx context.Context, pool []spin.Candidate, chosen []string, seed int64, region string) []string {
	var rest []spin.Candidate
	for _, c := range pool {
		if !slices.Contains(chosen, c.ID) {
			rest = append(rest, c)
		}
	}
	// A different seed from the game's own, so the tie-breakers are not a function of it.
	var picked []string
	for _, c := range spin.Choose(rest, suddenDeathQuestions, seed^0x5EED) {
		picked = append(picked, c.ID)
	}

	if need := suddenDeathQuestions - len(picked); need > 0 {
		exclude := append(slices.Clone(chosen), picked...)
		if more, err := s.store.RandomApprovedQuestionIDs(ctx, exclude, need, region); err == nil {
			picked = append(slices.Clone(picked), more...)
		}
	}
	return slices.Clone(picked)
}

func (s *Server) handleSpin(w http.ResponseWriter, r *http.Request) {
	var req spinRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	game, cat, err := s.spinGame(r.Context(), claimsFrom(r.Context()).UserID, req.Category, req.Rounds, req.Difficulty, req.Region)
	if err != nil {
		writeSpinError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, spinResponse{
		Code: game.ShareCode, Category: cat, Rounds: game.Rounds, Title: game.Title,
	})
}

// --------------------------------------------------------- game by code

// roundView is what the client is allowed to see before a round is played:
// the prompt, and the shape of the board. Answer text is withheld until the
// player earns it or the round closes (ARCHITECTURE §7).
type roundView struct {
	Round      int        `json:"round"`
	QuestionID string     `json:"questionId"`
	Prompt     string     `json:"prompt"`
	Kind       string     `json:"kind"`
	Multiplier int        `json:"multiplier"`
	Seconds    int        `json:"seconds"`
	Difficulty string     `json:"difficulty"`
	PanelSize  int        `json:"panelSize"`
	Slots      []slotView `json:"slots"`
}

type slotView struct {
	Rank   int `json:"rank"`
	Points int `json:"points"`
}

type gameView struct {
	Code     string         `json:"code"`
	Title    string         `json:"title"`
	Category store.Category `json:"category"`
	// Region is the region the board was dealt for, as a country code, or "" for everyone,
	// so a link can say where its questions are from before anyone plays it.
	Region    string      `json:"region"`
	Rounds    []roundView `json:"rounds"`
	Plays     int         `json:"plays"`
	CreatedAt string      `json:"createdAt"`
}

func (s *Server) handleGameByCode(w http.ResponseWriter, r *http.Request) {
	code := strings.ToUpper(strings.TrimSpace(r.PathValue("code")))
	game, cat, err := s.store.GameByCode(r.Context(), code)
	if err != nil {
		writeStoreError(w, err, "No game with that code.")
		return
	}
	questions, err := s.store.QuestionsWithAnswers(r.Context(), game.QuestionIDs)
	if err != nil {
		writeStoreError(w, err, "")
		return
	}
	plan := spin.Plan(game.QuestionIDs, difficultiesOf(questions, game.QuestionIDs), game.Rounds, game.Seed)

	view := gameView{
		Code: game.ShareCode, Title: game.Title, Category: cat, Region: s.gameRegion(r.Context(), game),
		Plays: game.Plays, CreatedAt: game.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
	}
	byID := map[string]store.Question{}
	for _, q := range questions {
		byID[q.ID] = q
	}
	// The stored question order is authoritative; the plan only supplies the
	// round dressing, so a retired question cannot reshuffle a shared game.
	for i, id := range game.QuestionIDs {
		q, ok := byID[id]
		if !ok {
			continue
		}
		rv := roundView{
			Round: i + 1, QuestionID: q.ID, Prompt: q.Prompt,
			Kind: "normal", Multiplier: 1, Seconds: 15,
			Difficulty: q.Difficulty, PanelSize: q.PanelSize,
		}
		if i < len(plan) {
			rv.Kind, rv.Multiplier, rv.Seconds = string(plan[i].Kind), plan[i].Multiplier, plan[i].Seconds
		}
		for _, a := range q.Answers {
			rv.Slots = append(rv.Slots, slotView{Rank: a.Rank, Points: a.Points * rv.Multiplier})
		}
		view.Rounds = append(view.Rounds, rv)
	}
	writeJSON(w, http.StatusOK, view)
}

func difficultiesOf(qs []store.Question, order []string) []string {
	byID := map[string]string{}
	for _, q := range qs {
		byID[q.ID] = q.Difficulty
	}
	out := make([]string, len(order))
	for i, id := range order {
		if d, ok := byID[id]; ok {
			out[i] = d
		} else {
			out[i] = "medium"
		}
	}
	return out
}

func (s *Server) handleMyGames(w http.ResponseWriter, r *http.Request) {
	games, err := s.store.GamesByOwner(r.Context(), claimsFrom(r.Context()).UserID,
		clampLimit(r.URL.Query().Get("limit"), 20, 100))
	if err != nil {
		writeStoreError(w, err, "")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"games": games})
}

// ---------------------------------------------------- leaderboard, feedback

func (s *Server) handleLeaderboard(w http.ResponseWriter, r *http.Request) {
	rows, err := s.store.Leaderboard(r.Context(), clampLimit(r.URL.Query().Get("limit"), 20, 100))
	if err != nil {
		writeStoreError(w, err, "")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"leaderboard": rows})
}

type feedbackRequest struct {
	QuestionID string `json:"questionId"`
	MatchID    string `json:"matchId"`
	Kind       string `json:"kind"`
	Value      *int   `json:"value"`
	Note       string `json:"note"`
}

func (s *Server) handleFeedback(w http.ResponseWriter, r *http.Request) {
	var req feedbackRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	switch req.Kind {
	case "question_rating", "answer_missing", "bug", "report":
	default:
		writeFieldError(w, "bad_kind", "Unknown feedback kind.", "kind")
		return
	}
	uid := claimsFrom(r.Context()).UserID
	var qid, mid *string
	if req.QuestionID != "" {
		qid = &req.QuestionID
	}
	if req.MatchID != "" {
		mid = &req.MatchID
	}
	if err := s.store.RecordFeedback(r.Context(), &uid, qid, mid, req.Kind, req.Value, trimTo(req.Note, 2000)); err != nil {
		writeStoreError(w, err, "")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func trimTo(s string, n int) string {
	s = strings.TrimSpace(s)
	if len([]rune(s)) > n {
		return string([]rune(s)[:n])
	}
	return s
}
