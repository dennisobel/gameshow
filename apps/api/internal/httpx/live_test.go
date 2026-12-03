package httpx_test

import (
	"testing"
)

func TestTheLiveBoardIsPublicAndCarriesNoIDs(t *testing.T) {
	h := newHarness(t)
	r := h.do("GET", "/v1/live", "", nil)
	if r.Status != 200 {
		t.Fatalf("live: %d %s", r.Status, r.Raw)
	}
	for _, key := range []string{"onAir", "recent", "top"} {
		if _, ok := r.Body[key].([]any); !ok {
			t.Errorf("%s is %v, want a list, even an empty one", key, r.Body[key])
		}
	}
	if r.Body["online"] != float64(0) {
		t.Errorf("online = %v, want 0", r.Body["online"])
	}

	// A player's own record needs them to be signed in, and starts at nothing.
	if r := h.do("GET", "/v1/me/record", "", nil); r.Status != 401 {
		t.Errorf("record without a session: %d", r.Status)
	}
	rec := h.do("GET", "/v1/me/record", h.player, nil)
	if rec.Status != 200 || rec.Body["played"] != float64(0) || rec.Body["won"] != float64(0) || rec.Body["best"] != float64(0) {
		t.Errorf("a new player's record: %d %s", rec.Status, rec.Raw)
	}
}
