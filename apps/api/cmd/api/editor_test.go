package main

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/dennisobel/gameshow/apps/api/internal/auth"
	"github.com/dennisobel/gameshow/apps/api/internal/store"
	"github.com/dennisobel/gameshow/apps/api/internal/testdb"
)

// Needs a real Postgres (see package testdb); skips without one.

func TestMakeEditor(t *testing.T) {
	st := testdb.New(t)
	ctx := context.Background()
	run := func(email, name, role, password string) (string, error) {
		var out bytes.Buffer
		err := makeEditor(ctx, st, &out, email, name, role, password)
		return out.String(), err
	}

	// What is refused, and why.
	for _, c := range []struct{ email, role, password, want string }{
		{"not-an-email", "editor", "a long enough password", "not an email"},
		{"po@example.com", "superuser", "a long enough password", "role must be"},
		{"po@example.com", "editor", "short", "at least 10"},
		{"nobody@example.com", "editor", "", "no account has the email"},
	} {
		if _, err := run(c.email, "", c.role, c.password); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%+v: err = %v, want one containing %q", c, err, c.want)
		}
	}
	if n := countUsers(t, st); n != 0 {
		t.Fatalf("refused commands left %d accounts behind", n)
	}

	// A new account, with a name; the email is folded to lower case.
	out, err := run("  PO@Example.com ", "Pat Owner", "editor", "a long enough password")
	if err != nil || !strings.Contains(out, "Created the editor account Pat Owner") {
		t.Fatalf("create: %q, %v", out, err)
	}
	u, hash, err := st.UserByEmail(ctx, "po@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if u.Role != "editor" || u.IsGuest || u.DisplayName != "Pat Owner" {
		t.Errorf("created = %+v", u)
	}
	if auth.VerifyPassword("a long enough password", hash) != nil {
		t.Error("the stored password does not verify")
	}
	if strings.Contains(hash, "a long enough password") {
		t.Error("the password is stored in the clear")
	}

	// Promoting without a password leaves the password alone.
	out, err = run("po@example.com", "", "admin", "")
	if err != nil || !strings.Contains(out, "left alone") {
		t.Fatalf("promote: %q, %v", out, err)
	}
	u, hash2, _ := st.UserByEmail(ctx, "po@example.com")
	if u.Role != "admin" || u.DisplayName != "Pat Owner" || hash2 != hash {
		t.Errorf("after promotion: %+v, password changed = %v", u, hash2 != hash)
	}

	// Giving a password replaces it.
	out, err = run("po@example.com", "", "editor", "another long password")
	if err != nil || !strings.Contains(out, "password was replaced") {
		t.Fatalf("reset: %q, %v", out, err)
	}
	_, hash3, _ := st.UserByEmail(ctx, "po@example.com")
	if auth.VerifyPassword("another long password", hash3) != nil || auth.VerifyPassword("a long enough password", hash3) == nil {
		t.Error("the password was not replaced")
	}

	// With no name, the part of the email before the @ stands in.
	if _, err := run("sam@example.com", "", "editor", "a long enough password"); err != nil {
		t.Fatal(err)
	}
	if u, _, _ := st.UserByEmail(ctx, "sam@example.com"); u.DisplayName != "sam" {
		t.Errorf("default name = %q", u.DisplayName)
	}
}

func countUsers(t *testing.T, st *store.Store) int {
	t.Helper()
	var n int
	if err := st.Pool().QueryRow(context.Background(), `SELECT count(*) FROM users`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
