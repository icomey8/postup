package espn

import (
	"errors"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"
)

func TestLoadCredentialsNamesEveryMissingEntry(t *testing.T) {
	keyring.MockInit()
	keyring.Set(KeychainService, "swid", "{ME}")

	_, err := LoadCredentials()
	if !errors.Is(err, keyring.ErrNotFound) {
		t.Fatalf("err = %v, want keyring.ErrNotFound", err)
	}
	for _, account := range []string{"espn_s2", "league_id"} {
		if !strings.Contains(err.Error(), KeychainService+"/"+account) {
			t.Errorf("error does not name missing %s:\n%v", account, err)
		}
	}
	if strings.Contains(err.Error(), "/swid") {
		t.Errorf("error names swid, which is present:\n%v", err)
	}
}

func TestLoadCredentials(t *testing.T) {
	keyring.MockInit()
	keyring.Set(KeychainService, "espn_s2", "s2")
	keyring.Set(KeychainService, "swid", "{ME}")
	keyring.Set(KeychainService, "league_id", "123")

	got, err := LoadCredentials()
	if err != nil {
		t.Fatal(err)
	}
	if want := (Credentials{EspnS2: "s2", SWID: "{ME}", LeagueID: 123}); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

const testSWID = "{01234567-89AB-CDEF-0123-456789ABCDEF}"

func TestParseCredentials(t *testing.T) {
	bare := strings.Trim(testSWID, "{}")
	good := Credentials{EspnS2: "AEB%2Fx", SWID: testSWID, LeagueID: 123}
	tests := []struct {
		name, league, s2, swid string
		wantErr                string // "" means it parses to good
	}{
		{"link", "https://fantasy.espn.com/basketball/league?leagueId=123&seasonId=2027", "AEB%2Fx", testSWID, ""},
		{"link without https", "fantasy.espn.com/basketball/team?leagueId=123&teamId=4", "AEB%2Fx", testSWID, ""},
		{"bare id, names, spaces, no braces", " 123 ", " espn_s2=AEB%2Fx ", "SWID=" + bare, ""},
		{"link without an id", "https://fantasy.espn.com/basketball/", "AEB%2Fx", testSWID, "leagueId"},
		{"cookies swapped", "123", testSWID, "AEB%2Fx", "SWID"},
		{"two cookies in one", "123", "AEB; SWID=x", testSWID, "espn_s2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseCredentials(tt.league, tt.s2, tt.swid)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want one naming %s", err, tt.wantErr)
				}
				return
			}
			if err != nil || got != good {
				t.Errorf("got %+v, %v, want %+v", got, err, good)
			}
		})
	}
}

func TestSaveCredentialsReplacesTheOldOnes(t *testing.T) {
	keyring.MockInit()
	if _, err := LoadCredentials(); !errors.Is(err, ErrNotSignedIn) {
		t.Errorf("empty Keychain: err = %v, want ErrNotSignedIn", err)
	}
	for _, c := range []Credentials{{"old", testSWID, 1}, {"new", testSWID, 2}} {
		if err := SaveCredentials(c); err != nil {
			t.Fatal(err)
		}
		if got, err := LoadCredentials(); err != nil || got != c {
			t.Errorf("loaded %+v, %v, want %+v", got, err, c)
		}
	}
}
