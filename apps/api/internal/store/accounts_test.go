package store_test

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/dennisobel/gameshow/apps/api/internal/store"
	"github.com/dennisobel/gameshow/apps/api/internal/testdb"
)

func session(t *testing.T, st *store.Store, userID string, token byte) []byte {
	t.Helper()
	hash := []byte{token, 1, 2, 3}
	if _, err := st.StoreRefreshToken(bg, userID, uuid.NewString(), hash, time.Now().Add(time.Hour), "test"); err != nil {
		t.Fatal(err)
	}
	return hash
}

func revoked(t *testing.T, st *store.Store, hash []byte) bool {
	t.Helper()
	rec, err := st.RefreshTokenByHash(bg, hash)
	if err != nil {
		t.Fatal(err)
	}
	return rec.Revoked != nil
}

func TestUpsertStaffCreatesAndPromotes(t *testing.T) {
	st := testdb.New(t)

	u, created, err := st.UpsertStaff(bg, "po@example.com", "hash-one", "Pat Owner", "editor")
	if err != nil || !created {
		t.Fatalf("create: %+v, created=%v, err=%v", u, created, err)
	}
	if u.Role != "editor" || u.IsGuest || u.DisplayName != "Pat Owner" || u.Email == nil || *u.Email != "po@example.com" {
		t.Errorf("created user = %+v", u)
	}
	if _, hash, err := st.UserByEmail(bg, "po@example.com"); err != nil || hash != "hash-one" {
		t.Errorf("stored hash = %q, %v", hash, err)
	}

	// Promoting leaves the password, the name and the sessions alone.
	live := session(t, st, u.ID, 1)
	got, created, err := st.UpsertStaff(bg, "po@example.com", "", "", "admin")
	if err != nil || created {
		t.Fatalf("promote: %+v, created=%v, err=%v", got, created, err)
	}
	if got.ID != u.ID || got.Role != "admin" || got.DisplayName != "Pat Owner" {
		t.Errorf("promoted user = %+v", got)
	}
	if _, hash, _ := st.UserByEmail(bg, "po@example.com"); hash != "hash-one" {
		t.Errorf("promotion changed the password to %q", hash)
	}
	if revoked(t, st, live) {
		t.Error("promotion signed the user out")
	}

	// Setting a password does end every session.
	if _, _, err := st.UpsertStaff(bg, "po@example.com", "hash-two", "", "admin"); err != nil {
		t.Fatal(err)
	}
	if !revoked(t, st, live) {
		t.Error("a new password left the old sessions alive")
	}
	if hash, _ := st.PasswordHashFor(bg, u.ID); hash != "hash-two" {
		t.Errorf("hash = %q", hash)
	}

	// An account that does not exist cannot be made without a password.
	if _, _, err := st.UpsertStaff(bg, "nobody@example.com", "", "", "editor"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
	// The database refuses a role it does not know, even if a caller forgot to.
	if _, _, err := st.UpsertStaff(bg, "x@example.com", "h", "X", "superuser"); err == nil {
		t.Error("an unknown role was accepted")
	}
}

func TestSetPasswordEndsEverySession(t *testing.T) {
	st := testdb.New(t)
	u, _, err := st.UpsertStaff(bg, "po@example.com", "old-hash", "Pat", "editor")
	if err != nil {
		t.Fatal(err)
	}
	a, b := session(t, st, u.ID, 1), session(t, st, u.ID, 2)

	other, _, _ := st.UpsertStaff(bg, "other@example.com", "x", "Other", "editor")
	theirs := session(t, st, other.ID, 3)

	if err := st.SetPassword(bg, u.ID, "new-hash"); err != nil {
		t.Fatal(err)
	}
	if hash, _ := st.PasswordHashFor(bg, u.ID); hash != "new-hash" {
		t.Errorf("hash = %q", hash)
	}
	if !revoked(t, st, a) || !revoked(t, st, b) {
		t.Error("a session survived the password change")
	}
	if revoked(t, st, theirs) {
		t.Error("somebody else's session was ended")
	}
}

func TestAGuestHasNoPasswordToChange(t *testing.T) {
	st := testdb.New(t)
	g, err := st.CreateGuest(bg, "Guest", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetPassword(bg, g.ID, "hash"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("SetPassword on a guest: %v", err)
	}
	if _, err := st.PasswordHashFor(bg, g.ID); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("PasswordHashFor a guest: %v", err)
	}
}
