package httpx

import (
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/dennisobel/gameshow/apps/api/internal/auth"
	"github.com/dennisobel/gameshow/apps/api/internal/editorial"
	"github.com/dennisobel/gameshow/apps/api/internal/store"
)

// The back office API: what an editor uses to write, curate and keep track of
// the question bank. Everything here is for editors and admins only, and none of
// it is ever cached, because it shows what players are never told.

// staff admits editors and admins, and forbids anything between the server and
// the editor's screen from keeping a copy of the answer.
func (s *Server) staff(h http.HandlerFunc) http.Handler {
	return s.requireRole("editor", "admin")(noStore(h))
}

func noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

// validID reports whether s is a UUID in its usual written form. Anything else
// cannot name a question, and passing it to the database would be an error rather
// than the "no such question" it deserves.
func validID(s string) bool {
	if len(s) != 36 {
		return false
	}
	_, err := uuid.Parse(s)
	return err == nil
}

func actor(r *http.Request) string { return claimsFrom(r.Context()).UserID }

// ------------------------------------------------------------------ overview

func (s *Server) handleAdminOverview(w http.ResponseWriter, r *http.Request) {
	o, err := s.store.Overview(r.Context())
	if err != nil {
		writeStoreError(w, err, "")
		return
	}
	writeJSON(w, http.StatusOK, o)
}

func (s *Server) handleAdminRegions(w http.ResponseWriter, r *http.Request) {
	regions, err := s.store.RegionsInUse(r.Context())
	if err != nil {
		writeStoreError(w, err, "")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"regions": regions})
}

// ----------------------------------------------------------------- questions

var (
	listSources = []string{"seed", "ai", "human"}
	listUsages  = []string{"fresh", "recent", "idle"}
	// What the list can be ordered by, and the direction an editor most likely
	// wants for each when they do not say.
	listSorts = map[string]bool{"edited": true, "created": true, "asked": true, "last_asked": true, "prompt": true}
)

func (s *Server) handleAdminQuestions(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := store.QuestionFilter{
		Category: strings.TrimSpace(q.Get("category")),
		Search:   trimTo(q.Get("q"), 100),
		Limit:    clampLimit(q.Get("limit"), 50, 200),
		Sort:     "edited",
		Desc:     true,
	}
	f.Offset, _ = parseInt(q.Get("offset"))

	if raw := strings.TrimSpace(q.Get("status")); raw != "" {
		for _, st := range strings.Split(raw, ",") {
			st = strings.TrimSpace(st)
			if !slices.Contains(editorial.Statuses, st) {
				writeFieldError(w, "bad_status", "Unknown status.", "status")
				return
			}
			f.Statuses = append(f.Statuses, st)
		}
	}
	if raw := strings.TrimSpace(q.Get("region")); raw != "" {
		region, ok := editorial.NormalizeRegion(raw)
		if !ok {
			writeFieldError(w, "bad_region", "Unknown region.", "region")
			return
		}
		f.Region = region
	}
	if v := q.Get("source"); v != "" {
		if !slices.Contains(listSources, v) {
			writeFieldError(w, "bad_source", "Unknown source.", "source")
			return
		}
		f.Source = v
	}
	if v := q.Get("usage"); v != "" {
		if !slices.Contains(listUsages, v) {
			writeFieldError(w, "bad_usage", "Unknown usage filter.", "usage")
			return
		}
		f.Usage = v
	}
	if v := q.Get("sort"); v != "" {
		if !listSorts[v] {
			writeFieldError(w, "bad_sort", "Unknown sort.", "sort")
			return
		}
		f.Sort = v
		f.Desc = v != "prompt" // alphabetical reads A to Z; everything else, biggest or newest first
	}
	switch q.Get("order") {
	case "asc":
		f.Desc = false
	case "desc":
		f.Desc = true
	}

	page, err := s.store.ListQuestions(r.Context(), f)
	if err != nil {
		writeStoreError(w, err, "")
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (s *Server) handleAdminQuestion(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validID(id) {
		writeError(w, http.StatusNotFound, "not_found", "No such question.")
		return
	}
	q, err := s.store.EditorQuestionByID(r.Context(), id)
	if err != nil {
		writeStoreError(w, err, "No such question.")
		return
	}
	writeJSON(w, http.StatusOK, q)
}

func (s *Server) handleAdminCreateQuestion(w http.ResponseWriter, r *http.Request) {
	var in editorial.QuestionInput
	if !decodeJSON(w, r, &in) {
		return
	}
	s.saveQuestion(w, r, "", in)
}

func (s *Server) handleAdminUpdateQuestion(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validID(id) {
		writeError(w, http.StatusNotFound, "not_found", "No such question.")
		return
	}
	var in editorial.QuestionInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.Revision < 1 {
		writeFieldError(w, "revision_required", "Say which version of the question this change is to.", "revision")
		return
	}
	s.saveQuestion(w, r, id, in)
}

// saveQuestion creates a question (id empty) or saves changes to one, and answers
// with the question as it now stands.
func (s *Server) saveQuestion(w http.ResponseWriter, r *http.Request, id string, in editorial.QuestionInput) {
	if problems := in.Validate(); len(problems) > 0 {
		writeProblems(w, problems)
		return
	}
	created := id == ""
	var err error
	if created {
		id, err = s.store.CreateQuestion(r.Context(), in, actor(r))
	} else {
		err = s.store.UpdateQuestion(r.Context(), id, in, actor(r))
	}
	switch {
	case err == nil:
	case errors.Is(err, store.ErrNoCategory):
		writeFieldError(w, "no_category", "That category no longer exists.", "category")
		return
	case errors.Is(err, store.ErrStale):
		writeError(w, http.StatusConflict, "stale",
			"Somebody else saved this question after you opened it. Reload it to see what changed.")
		return
	case errors.Is(err, store.ErrConflict):
		s.writeDuplicate(w, r, in)
		return
	default:
		writeStoreError(w, err, "No such question.")
		return
	}
	s.log.Info("question saved", "id", id, "created", created, "status", in.Status, "region", in.Region, "by", actor(r))

	q, err := s.store.EditorQuestionByID(r.Context(), id)
	if err != nil {
		writeStoreError(w, err, "No such question.")
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, q)
}

// writeDuplicate says which question is in the way, and what state it is in:
// "you already have this, archived" calls for a different next step from "you
// already have this, live".
func (s *Server) writeDuplicate(w http.ResponseWriter, r *http.Request, in editorial.QuestionInput) {
	body := errorBody{
		Error: "duplicate", Field: "prompt",
		Message: "A question with this wording already exists in this category.",
	}
	if id, status, err := s.store.QuestionWith(r.Context(), in.Category, in.Prompt); err == nil {
		body.ExistingID = id
		switch status {
		case "approved":
			body.Message = "A question with this wording is already live in this category."
		case "draft":
			body.Message = "A question with this wording is already a draft in this category."
		case "review":
			body.Message = "A question with this wording is already waiting for review in this category."
		case "retired":
			body.Message = "A question with this wording is archived in this category. Restore it instead of writing it again."
		}
	}
	writeJSON(w, http.StatusConflict, body)
}

func (s *Server) handleAdminSimilar(w http.ResponseWriter, r *http.Request) {
	prompt := trimTo(editorial.Tidy(r.URL.Query().Get("prompt")), editorial.MaxPromptLen+60)
	exclude := r.URL.Query().Get("exclude")
	if exclude != "" && !validID(exclude) {
		exclude = ""
	}
	out := []store.SimilarQuestion{}
	// Under about three words there is nothing to compare, only noise.
	if len(strings.Fields(prompt)) >= 3 {
		var err error
		if out, err = s.store.SimilarQuestions(r.Context(), prompt, exclude, 5); err != nil {
			writeStoreError(w, err, "")
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"similar": out})
}

type bulkRequest struct {
	IDs        []string `json:"ids"`
	Status     string   `json:"status"`
	Region     string   `json:"region"`
	Category   string   `json:"category"`
	Difficulty string   `json:"difficulty"`
}

// maxBulk bounds one request. The page shows 50 at a time; a few hundred is the
// most any editor selects on purpose.
const maxBulk = 200

func (s *Server) handleAdminBulk(w http.ResponseWriter, r *http.Request) {
	var req bulkRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if len(req.IDs) == 0 || len(req.IDs) > maxBulk {
		writeFieldError(w, "bad_ids", "Choose between one and 200 questions.", "ids")
		return
	}
	for _, id := range req.IDs {
		if !validID(id) {
			writeFieldError(w, "bad_ids", "One of the questions chosen does not exist.", "ids")
			return
		}
	}

	ch := store.BulkChange{
		Status:     strings.ToLower(strings.TrimSpace(req.Status)),
		Category:   strings.TrimSpace(req.Category),
		Difficulty: strings.ToLower(strings.TrimSpace(req.Difficulty)),
	}
	if ch.Status != "" && !slices.Contains(editorial.Statuses, ch.Status) {
		writeFieldError(w, "bad_status", "Unknown status.", "status")
		return
	}
	if ch.Difficulty != "" && !slices.Contains(editorial.Difficulties, ch.Difficulty) {
		writeFieldError(w, "bad_difficulty", "Unknown difficulty.", "difficulty")
		return
	}
	if strings.TrimSpace(req.Region) != "" {
		region, ok := editorial.NormalizeRegion(req.Region)
		if !ok {
			writeFieldError(w, "bad_region", "Choose Global or a country.", "region")
			return
		}
		ch.Region = region
	}
	if ch == (store.BulkChange{}) {
		writeError(w, http.StatusUnprocessableEntity, "nothing_to_do", "Choose what to change.")
		return
	}

	res, err := s.store.BulkUpdate(r.Context(), req.IDs, ch, actor(r))
	switch {
	case errors.Is(err, store.ErrNoCategory):
		writeFieldError(w, "no_category", "That category no longer exists.", "category")
		return
	case err != nil:
		writeStoreError(w, err, "")
		return
	}
	s.log.Info("bulk change", "requested", len(req.IDs), "updated", res.Updated, "skipped", len(res.Skipped),
		"status", ch.Status, "region", ch.Region, "category", ch.Category, "by", actor(r))
	writeJSON(w, http.StatusOK, res)
}

// ---------------------------------------------------------------- categories

var accentPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

const (
	maxCategoryName    = 40
	maxCategoryTagline = 80
	defaultAccent      = "#9b7bff"
)

type categoryRequest struct {
	Name    *string `json:"name"`
	Tagline *string `json:"tagline"`
	Accent  *string `json:"accent"`
	Active  *bool   `json:"active"`
}

// clean tidies and checks whichever fields were sent.
func (c *categoryRequest) clean() []editorial.Problem {
	var problems []editorial.Problem
	if c.Name != nil {
		n := editorial.Tidy(*c.Name)
		c.Name = &n
		switch l := editorial.RuneLen(n); {
		case l < 2:
			problems = append(problems, editorial.Problem{Field: "name", Message: "Give the category a name."})
		case l > maxCategoryName:
			problems = append(problems, editorial.Problem{Field: "name", Message: "Keep the name under 40 characters so it fits on a button."})
		}
	}
	if c.Tagline != nil {
		t := editorial.Tidy(*c.Tagline)
		c.Tagline = &t
		if editorial.RuneLen(t) > maxCategoryTagline {
			problems = append(problems, editorial.Problem{Field: "tagline", Message: "Keep the tagline under 80 characters."})
		}
	}
	if c.Accent != nil {
		a := strings.ToLower(strings.TrimSpace(*c.Accent))
		c.Accent = &a
		if !accentPattern.MatchString(a) {
			problems = append(problems, editorial.Problem{Field: "accent", Message: "Choose a colour."})
		}
	}
	return problems
}

func (s *Server) handleAdminCategories(w http.ResponseWriter, r *http.Request) {
	cats, err := s.store.AdminCategories(r.Context())
	if err != nil {
		writeStoreError(w, err, "")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"categories": cats})
}

func (s *Server) handleAdminCreateCategory(w http.ResponseWriter, r *http.Request) {
	var req categoryRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Name == nil {
		writeProblems(w, []editorial.Problem{{Field: "name", Message: "Give the category a name."}})
		return
	}
	if req.Tagline == nil {
		empty := ""
		req.Tagline = &empty
	}
	if req.Accent == nil || strings.TrimSpace(*req.Accent) == "" {
		a := defaultAccent
		req.Accent = &a
	}
	if problems := req.clean(); len(problems) > 0 {
		writeProblems(w, problems)
		return
	}
	cat, err := s.store.CreateCategory(r.Context(), *req.Name, *req.Tagline, *req.Accent)
	if err != nil {
		writeStoreError(w, err, "")
		return
	}
	s.log.Info("category created", "slug", cat.Slug, "by", actor(r))
	writeJSON(w, http.StatusCreated, cat)
}

func (s *Server) handleAdminUpdateCategory(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	var req categoryRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if problems := req.clean(); len(problems) > 0 {
		writeProblems(w, problems)
		return
	}
	err := s.store.UpdateCategory(r.Context(), slug, store.CategoryUpdate{
		Name: req.Name, Tagline: req.Tagline, Accent: req.Accent, Active: req.Active,
	})
	if err != nil {
		writeStoreError(w, err, "No such category.")
		return
	}
	cat, err := s.store.AdminCategory(r.Context(), slug)
	if err != nil {
		writeStoreError(w, err, "No such category.")
		return
	}
	s.log.Info("category saved", "slug", slug, "by", actor(r))
	writeJSON(w, http.StatusOK, cat)
}

type orderRequest struct {
	Slugs []string `json:"slugs"`
}

func (s *Server) handleAdminCategoryOrder(w http.ResponseWriter, r *http.Request) {
	var req orderRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := s.store.ReorderCategories(r.Context(), req.Slugs); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeFieldError(w, "bad_order", "The order has to list every category exactly once.", "slugs")
			return
		}
		writeStoreError(w, err, "")
		return
	}
	s.handleAdminCategories(w, r)
}

// ------------------------------------------------------------------ password

type passwordRequest struct {
	Current string `json:"current"`
	Next    string `json:"next"`
}

// handleChangePassword lets someone who is signed in change their own password.
//
// Every session the account has is ended, this one included, and a fresh one is
// handed back for this device: a password changed because someone else may know
// it must not leave them signed in. A wrong current password is a 422 and not a
// 401, because the client takes a 401 to mean "your session expired" and would
// sign the person out for mistyping.
func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	var req passwordRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	uid := actor(r)
	hash, err := s.store.PasswordHashFor(r.Context(), uid)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusForbidden, "no_password", "This account has no password to change.")
			return
		}
		writeStoreError(w, err, "")
		return
	}
	if auth.VerifyPassword(req.Current, hash) != nil {
		writeFieldError(w, "wrong_password", "That is not your current password.", "current")
		return
	}
	switch {
	case len(req.Next) < 8:
		writeFieldError(w, "weak_password", "Use at least 8 characters.", "next")
		return
	case len(req.Next) > 200:
		writeFieldError(w, "weak_password", "That password is too long.", "next")
		return
	case req.Next == req.Current:
		writeFieldError(w, "same_password", "Choose a password you have not used here.", "next")
		return
	}
	newHash, err := auth.HashPassword(req.Next)
	if err != nil {
		writeStoreError(w, err, "")
		return
	}
	if err := s.store.SetPassword(r.Context(), uid, newHash); err != nil {
		writeStoreError(w, err, "That account no longer exists.")
		return
	}
	u, err := s.store.UserByID(r.Context(), uid)
	if err != nil {
		writeStoreError(w, err, "That account no longer exists.")
		return
	}
	session, err := s.issueSession(w, r, u, "")
	if err != nil {
		writeStoreError(w, err, "")
		return
	}
	s.log.Info("password changed", "user", uid)
	writeJSON(w, http.StatusOK, session)
}
