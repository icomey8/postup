package main

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/zalando/go-keyring"

	"postup/espn"
)

const (
	testSWID = "{01234567-89AB-CDEF-0123-456789ABCDEF}"
	testLink = "https://fantasy.espn.com/basketball/league?leagueId=123"
)

// startSignIn is the sign-in screen against a fake ESPN and an empty Keychain.
func startSignIn(t *testing.T, status int, body string) tea.Model {
	t.Helper()
	keyring.MockInit()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		fmt.Fprint(w, body)
	}))
	t.Cleanup(srv.Close)
	return newSignIn(func(c espn.Credentials) *espn.Client {
		client := espn.NewClient(c, 2027)
		client.BaseURL = srv.URL
		return client
	}, espn.Credentials{})
}

// fillIn pastes each value into its field and leaves the last one focused.
func fillIn(m tea.Model, league, s2, swid string) tea.Model {
	for i, v := range []string{league, s2, swid} {
		if i > 0 {
			m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
		}
		m, _ = m.Update(tea.PasteMsg{Content: v})
	}
	return m
}

func pressEnter(m tea.Model) (tea.Model, tea.Cmd) {
	return m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
}

const myLeague = `{"settings":{"name":"Coom League"},"teams":[{"id":4,"owners":["` + testSWID + `"]}]}`

func TestSignInSavesWhatESPNAccepts(t *testing.T) {
	m, check := pressEnter(fillIn(startSignIn(t, 200, myLeague), testLink, "secret-s2", testSWID))
	if got := ansi.Strip(m.View().Content); !strings.Contains(got, "Checking with ESPN") {
		t.Errorf("view = %q, want it checking", got)
	}
	m, quit := m.Update(check())
	want := espn.Credentials{EspnS2: "secret-s2", SWID: testSWID, LeagueID: 123}
	if s := m.(signIn); s.step != signedIn || s.creds != want {
		t.Errorf("step %v with %+v, want signed in with %+v", s.step, s.creds, want)
	}
	if quit == nil {
		t.Error("the screen did not close")
	}
	if saved, err := espn.LoadCredentials(); err != nil || saved != want {
		t.Errorf("Keychain has %+v, %v, want %+v", saved, err, want)
	}
}

func TestSignInKeepsTheFieldsAndSavesNothingWhenRefused(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
		want   string
	}{
		{"bad cookies", 401, `{}`, "ESPN refused these"},
		{"no such league", 404, `{"details":[{"message":"Not Found"}]}`, "could not load the league: Not Found"},
		{"someone else's league", 200, `{"settings":{"name":"Coom League"},"teams":[{"id":4,"owners":["{THEM}"]}]}`, "no team in Coom League"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, check := pressEnter(fillIn(startSignIn(t, tt.status, tt.body), testLink, "secret-s2", testSWID))
			m, _ = m.Update(check())
			got := ansi.Strip(m.View().Content)
			if !strings.Contains(got, tt.want) || !strings.Contains(got, testLink) {
				t.Errorf("view = %q, want %q and the league link", got, tt.want)
			}
			if _, err := espn.LoadCredentials(); !errors.Is(err, espn.ErrNotSignedIn) {
				t.Errorf("Keychain load err = %v, want nothing saved", err)
			}
			if _, check := pressEnter(m); check == nil {
				t.Error("enter does not try again")
			}
		})
	}
}

func TestSignInNeverShowsTheCookies(t *testing.T) {
	got := ansi.Strip(fillIn(startSignIn(t, 200, myLeague), testLink, "secret-s2", testSWID).View().Content)
	if strings.Contains(got, "secret") || strings.Contains(got, "89AB") {
		t.Errorf("view shows a cookie:\n%s", got)
	}
}

func TestSignInEnterGoesToTheFirstEmptyField(t *testing.T) {
	m, _ := startSignIn(t, 200, myLeague).Update(tea.PasteMsg{Content: testLink})
	m, _ = pressEnter(m)
	if s := m.(signIn); s.step != typing || s.focus != s2Field {
		t.Errorf("step %v on field %d, want typing in espn_s2", s.step, s.focus)
	}
}

func TestARefusedSignInClosesTheAppForTheSignInScreen(t *testing.T) {
	refused := fmt.Errorf("%w (HTTP 401)", espn.ErrUnauthorized)
	for name, msg := range map[string]tea.Msg{
		"league":      fetched[espn.League]{err: refused},
		"box scores":  fetched[[]espn.Matchup]{err: refused},
		"another day": fetched[dayScores]{err: refused},
		"lineup move": moved{refused},
	} {
		t.Run(name, func(t *testing.T) {
			m, cmd := loadedModel(t).Update(msg)
			if !m.(model).refused || cmd == nil {
				t.Fatal("the app stayed open")
			}
			if _, ok := cmd().(tea.QuitMsg); !ok {
				t.Error("the app did not quit")
			}
		})
	}
	if m, _ := loadedModel(t).Update(fetched[espn.League]{err: errOffline}); m.(model).refused {
		t.Error("a network error asked for a new sign-in")
	}
}

func TestSigningInAgainNeedsOnlyANewS2(t *testing.T) {
	fresh := startSignIn(t, 200, myLeague).(signIn)
	old := espn.Credentials{EspnS2: "expired", SWID: testSWID, LeagueID: 123}
	var m tea.Model = newSignIn(fresh.newClient, old)
	if got := ansi.Strip(m.View().Content); !strings.Contains(got, "sign-in expired") {
		t.Errorf("view = %q, want it to say why", got)
	}
	m, _ = m.Update(tea.PasteMsg{Content: "new-s2"})
	m, check := pressEnter(m)
	if check == nil {
		t.Fatal("enter did not check the sign-in")
	}
	m, _ = m.Update(check())
	want := espn.Credentials{EspnS2: "new-s2", SWID: testSWID, LeagueID: 123}
	if s := m.(signIn); s.step != signedIn || s.creds != want {
		t.Errorf("step %v with %+v, want signed in with %+v", s.step, s.creds, want)
	}
}
