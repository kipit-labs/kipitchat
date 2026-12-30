package main

import (
	"net/http"
	"testing"

	kipitid "github.com/kipit-labs/kipitid/client"
)

// Connected, kipitchat wears the theme kipitid's admin has it take, sign-in page included, from the next sync on. With
// none, or alone, the state has no theme: kipitchat's own colours.
func TestJourneyTheme(t *testing.T) {
	theme := func(app *testApp) *kipitid.Theme {
		t.Helper()
		var st struct{ Theme *kipitid.Theme }
		want(t, "the state, signed out", app.client(t).do("GET", "/api/auth/state", nil, &st), http.StatusOK)
		return st.Theme
	}
	if got := theme(newTestApp(t)); got != nil {
		t.Errorf("alone: %+v", got)
	}
	w := connected(t)
	w.pull()
	if got := theme(w.app); got != nil {
		t.Errorf("connected, none to take: %+v", got)
	}
	nord := kipitid.Theme{Accent: "#4c6a92", AccentDark: "#88c0d0", Tint: "#4c566a", Radius: "large"}
	w.k.SetTheme(nord)
	w.pull()
	if got := theme(w.app); got == nil || *got != nord {
		t.Errorf("connected: %+v, want %+v", got, nord)
	}
}
