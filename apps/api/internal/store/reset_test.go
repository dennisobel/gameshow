package store_test

import (
	"os"
	"testing"
)

// `make reset-players` is run to clean up after testing and before inviting people.
// Before the back office it could delete every user. Now there are users who are
// not players, and a clean-up that locked the editor out, or took the questions they
// wrote with them, would be a bad surprise. This runs the real script.
func TestResetPlayersLeavesStaffAndTheirWorkAlone(t *testing.T) {
	e := newEnv(t)
	staff, _, err := e.st.UpsertStaff(bg, "po@example.com", "hash", "Pat Owner", "editor")
	if err != nil {
		t.Fatal(err)
	}
	admin, _, _ := e.st.UpsertStaff(bg, "admin@example.com", "hash", "Ada", "admin")
	player, err := e.st.CreateUser(bg, "fan@example.com", "hash", "Fan", 0)
	if err != nil {
		t.Fatal(err)
	}
	guest, _ := e.st.CreateGuest(bg, "Guest", 0)

	staffSession := session(t, e.st, staff.ID, 1)
	adminSession := session(t, e.st, admin.ID, 2)
	playerSession := session(t, e.st, player.ID, 3)
	_ = session(t, e.st, guest.ID, 4)

	// A question written by the editor, played by players.
	e.user = staff.ID
	id := e.write(t, "Name something people do at a wedding.")
	win := 0
	e.play(t, id, e.food, player.ID, &guest.ID, &win)
	e.play(t, id, e.food, player.ID, nil, &win)
	if q := e.detail(t, id); q.Stats.TimesAsked != 2 {
		t.Fatalf("setup: asked %d times", q.Stats.TimesAsked)
	}

	script, err := os.ReadFile("../../scripts/reset_players.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.st.Pool().Exec(bg, string(script)); err != nil {
		t.Fatalf("the reset script: %v", err)
	}

	count := func(sql string, args ...any) int { return scalar[int](t, e.st, sql, args...) }

	if n := count(`SELECT count(*) FROM users WHERE role = 'player'`); n != 0 {
		t.Errorf("%d players survived", n)
	}
	for _, email := range []string{"po@example.com", "admin@example.com"} {
		if n := count(`SELECT count(*) FROM users WHERE email = $1`, email); n != 1 {
			t.Errorf("%s was deleted", email)
		}
	}
	if revoked(t, e.st, staffSession) || revoked(t, e.st, adminSession) {
		t.Error("a staff member's session was ended")
	}
	if _, err := e.st.RefreshTokenByHash(bg, playerSession); err == nil {
		t.Error("a player's session survived")
	}

	for _, table := range []string{"games", "matches", "match_rounds", "submissions", "feedback"} {
		if n := count(`SELECT count(*) FROM ` + table); n != 0 {
			t.Errorf("%d rows left in %s", n, table)
		}
	}

	// The question, who wrote it, and what it says all stay. What players did with
	// it does not: its counters described rounds that no longer exist.
	q := e.detail(t, id)
	if q.Prompt != "Name something people do at a wedding." || q.CreatedBy == nil || q.CreatedBy.ID != staff.ID {
		t.Errorf("the question or its author was lost: %+v", q)
	}
	if q.Stats.TimesAsked != 0 || q.Stats.TimesSolved != 0 || q.Stats.TimesServed != 0 || q.Stats.LastAskedAt != nil {
		t.Errorf("counters were not cleared: %+v", q.Stats)
	}
	if n := count(`SELECT count(*) FROM categories`); n == 0 {
		t.Error("the categories went")
	}
}
