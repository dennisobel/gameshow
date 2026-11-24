package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/mail"
	"strings"

	"github.com/dennisobel/gameshow/apps/api/internal/auth"
	"github.com/dennisobel/gameshow/apps/api/internal/editorial"
	"github.com/dennisobel/gameshow/apps/api/internal/store"
)

// minStaffPassword is longer than the eight a player needs: an editor's account
// can change what every player is asked.
const minStaffPassword = 10

// makeEditor creates the account that signs in to the back office, or gives an
// existing account the role.
//
// It is a command on the server and not an endpoint because a role must never be
// something a request can ask for. Whoever can run it already has the database.
//
// The password comes in as an argument from the environment, never from a flag,
// so it does not appear in a process list or a shell history.
func makeEditor(ctx context.Context, st *store.Store, out io.Writer, email, name, role, password string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	if _, err := mail.ParseAddress(email); err != nil || !strings.Contains(email, "@") {
		return fmt.Errorf("%q is not an email address", email)
	}
	switch role {
	case "editor", "admin":
	default:
		return fmt.Errorf("role must be editor or admin, not %q", role)
	}
	if password != "" && len(password) < minStaffPassword {
		return fmt.Errorf("the password must be at least %d characters", minStaffPassword)
	}

	// An empty name is passed on as empty: the store names a new account after
	// the front of its email, and leaves an existing account's name alone.
	name = editorial.Tidy(name)
	if r := []rune(name); len(r) > 40 {
		name = string(r[:40])
	}

	hash := ""
	if password != "" {
		var err error
		if hash, err = auth.HashPassword(password); err != nil {
			return err
		}
	}

	u, created, err := st.UpsertStaff(ctx, email, hash, name, role)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return fmt.Errorf("no account has the email %s yet, so there is no password to keep: set EDITOR_PASSWORD to create one", email)
	case err != nil:
		return err
	}

	switch {
	case created:
		fmt.Fprintf(out, "Created the %s account %s (%s).\n", role, u.DisplayName, email)
	case hash != "":
		fmt.Fprintf(out, "%s (%s) is now %s. Their password was replaced and every session they had was ended.\n", u.DisplayName, email, role)
	default:
		fmt.Fprintf(out, "%s (%s) is now %s. Their password and sessions were left alone.\n", u.DisplayName, email, role)
	}
	return nil
}
