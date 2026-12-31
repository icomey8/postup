package main

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"postup/espn"
)

// signInStep is where the sign-in screen is.
type signInStep int

const (
	typing   signInStep = iota // the user is filling in the fields
	checking                   // ESPN is checking them
	signedIn                   // they work and are saved
)

// The sign-in fields, in screen order.
const (
	leagueField = iota
	s2Field
	swidField
)

var signInLabels = []string{leagueField: "League link", s2Field: "espn_s2", swidField: "SWID"}

const (
	signInLabelWidth = 14
	signInFieldWidth = 60
)

// signIn is the screen that asks for a user's ESPN league and cookies. It
// is a program of its own that runs before the app, so the app always
// starts with credentials.
type signIn struct {
	newClient func(espn.Credentials) *espn.Client
	again     bool // whether ESPN refused a saved sign-in
	fields    []textinput.Model
	focus     int
	step      signInStep
	creds     espn.Credentials // set once step is signedIn
	err       string
}

// checked is the message a sign-in check sends back to Update.
type checked struct {
	creds espn.Credentials
	err   error
}

// runSignIn shows the screen until the user signs in or quits. refused is
// the saved sign-in that ESPN no longer accepts, or zero if there is none.
// ok is false if the user quit.
func runSignIn(season int, refused espn.Credentials) (creds espn.Credentials, ok bool, err error) {
	final, err := tea.NewProgram(newSignIn(func(c espn.Credentials) *espn.Client {
		return espn.NewClient(c, season)
	}, refused)).Run()
	if err != nil {
		return espn.Credentials{}, false, err
	}
	s := final.(signIn)
	return s.creds, s.step == signedIn, nil
}

// newSignIn starts with refused's league and SWID filled in, because usually
// only its espn_s2 has expired.
func newSignIn(newClient func(espn.Credentials) *espn.Client, refused espn.Credentials) signIn {
	s := signIn{newClient: newClient, again: refused != espn.Credentials{}, fields: make([]textinput.Model, len(signInLabels))}
	for i := range s.fields {
		f := textinput.New()
		f.Prompt = ""
		f.SetWidth(signInFieldWidth)
		// The cookies work like a password, so they show as dots.
		if i != leagueField {
			f.EchoMode = textinput.EchoPassword
			f.EchoCharacter = '•'
		}
		s.fields[i] = f
	}
	if s.again {
		s.fields[leagueField].SetValue(strconv.Itoa(refused.LeagueID))
		s.fields[swidField].SetValue(refused.SWID)
		s.focus = s2Field
	}
	s.fields[s.focus].Focus()
	return s
}

func (s signIn) Init() tea.Cmd { return textinput.Blink }

func (s signIn) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case checked:
		if msg.err != nil {
			s.step, s.err = typing, msg.err.Error()
			return s, nil
		}
		s.step, s.creds = signedIn, msg.creds
		return s, tea.Quit
	case tea.KeyPressMsg:
		key := msg.String()
		if key == "esc" || key == "ctrl+c" {
			return s, tea.Quit
		}
		if s.step != typing {
			return s, nil
		}
		s.err = ""
		switch key {
		case "tab", "down":
			return s.focusOn((s.focus + 1) % len(s.fields))
		case "shift+tab", "up":
			return s.focusOn((s.focus - 1 + len(s.fields)) % len(s.fields))
		case "enter":
			return s.submit()
		}
	case tea.PasteMsg:
		if s.step != typing {
			return s, nil
		}
		s.err = ""
	}
	// The rest is typing, a paste, or the cursor's blink.
	var cmd tea.Cmd
	s.fields[s.focus], cmd = s.fields[s.focus].Update(msg)
	return s, cmd
}

func (s signIn) focusOn(i int) (tea.Model, tea.Cmd) {
	s.fields[s.focus].Blur()
	s.focus = i
	return s, s.fields[i].Focus()
}

// submit moves to the first empty field, or checks the fields if none is.
func (s signIn) submit() (tea.Model, tea.Cmd) {
	for i, f := range s.fields {
		if strings.TrimSpace(f.Value()) == "" {
			return s.focusOn(i)
		}
	}
	creds, err := espn.ParseCredentials(s.fields[leagueField].Value(), s.fields[s2Field].Value(), s.fields[swidField].Value())
	if err != nil {
		s.err = err.Error()
		return s, nil
	}
	s.step = checking
	client := s.newClient(creds)
	return s, func() tea.Msg { return checked{creds, checkAndSave(client)} }
}

// checkAndSave saves the client's credentials if ESPN accepts them and they
// belong to a team in the league. ESPN shows a public league to anyone, so
// there a wrong espn_s2 still passes.
func checkAndSave(client *espn.Client) error {
	league, err := client.League(context.Background())
	if errors.Is(err, espn.ErrUnauthorized) {
		return errors.New("ESPN refused these. Check the league link, then copy both cookies again")
	}
	if err != nil {
		return fmt.Errorf("could not load the league: %w", err)
	}
	if myTeamID(league, client.Creds.SWID) == 0 {
		return fmt.Errorf("that SWID has no team in %s", league.Settings.Name)
	}
	return espn.SaveCredentials(client.Creds)
}

var signInTitleStyle = lipgloss.NewStyle().Foreground(orange).Bold(true)

func (s signIn) View() tea.View {
	// The last frame stays in the terminal, so leave nothing above the app.
	if s.step == signedIn {
		return tea.NewView("")
	}
	title := "Sign in to ESPN"
	if s.again {
		title = "Your ESPN sign-in expired. Paste a new espn_s2 to continue."
	}
	lines := []string{
		"",
		signInTitleStyle.Render(title),
		"",
		"1. Log in at fantasy.espn.com, open your league, and copy its link.",
		"2. In Chrome, open View > Developer > Developer Tools, then Application > Cookies.",
		"3. Copy the espn_s2 and SWID values from there.",
		"",
	}
	for i, f := range s.fields {
		mark := "  "
		if i == s.focus {
			mark = signInTitleStyle.Render("▸ ")
		}
		lines = append(lines, mark+fmt.Sprintf("%-*s", signInLabelWidth, signInLabels[i])+f.View())
	}
	status := ""
	switch {
	case s.step == checking:
		status = "Checking with ESPN…"
	case s.err != "":
		status = red.Render(ansi.Truncate(s.err, appWidth, "…"))
	}
	lines = append(lines,
		"",
		status,
		"",
		refreshLineStyle.Render("Saved only in this Mac's Keychain. Sent only to ESPN."),
		refreshLineStyle.Render("tab next · enter sign in · esc quit"),
	)
	for i, l := range lines {
		if l != "" {
			lines[i] = sideMargin + l
		}
	}
	return tea.NewView(strings.Join(lines, "\n"))
}
