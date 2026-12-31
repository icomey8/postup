package espn

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/zalando/go-keyring"
)

// KeychainService keeps the app's old name, so credentials saved before the
// rename to postup still load.
const KeychainService = "fbball_tui"

// ErrNotSignedIn means the Keychain has no entry for at least one credential.
var ErrNotSignedIn = keyring.ErrNotFound

type Credentials struct {
	EspnS2   string
	SWID     string
	LeagueID int
}

// LoadCredentials reads the espn_s2, swid and league_id entries from the
// Keychain. Each read runs /usr/bin/security, so the three run in parallel.
func LoadCredentials() (Credentials, error) {
	accounts := []string{"espn_s2", "swid", "league_id"}
	values := make([]string, len(accounts))
	errs := make([]error, len(accounts))
	var wg sync.WaitGroup
	for i, account := range accounts {
		wg.Go(func() {
			v, err := keyring.Get(KeychainService, account)
			if err != nil {
				err = fmt.Errorf("keychain %s/%s: %w", KeychainService, account, err)
			}
			values[i], errs[i] = v, err
		})
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		return Credentials{}, err
	}

	s2, swid, rawID := values[0], values[1], values[2]
	leagueID, err := strconv.Atoi(rawID)
	if err != nil {
		return Credentials{}, fmt.Errorf("keychain league_id %q is not a number: %w", rawID, err)
	}
	return Credentials{EspnS2: s2, SWID: swid, LeagueID: leagueID}, nil
}

// guid is the part of a SWID between its braces.
var guid = regexp.MustCompile(`^[0-9A-Fa-f]{8}(-[0-9A-Fa-f]{4}){3}-[0-9A-Fa-f]{12}$`)

// ParseCredentials reads what a user pastes at sign-in. league is the
// league's link or just its id, and swid may lack its braces.
func ParseCredentials(league, s2, swid string) (Credentials, error) {
	league = strings.TrimSpace(league)
	if u, err := url.Parse(league); err == nil && u.Query().Has("leagueId") {
		league = u.Query().Get("leagueId")
	}
	leagueID, err := strconv.Atoi(league)
	if err != nil || leagueID <= 0 {
		return Credentials{}, errors.New("the league link needs a leagueId, as in ...?leagueId=123")
	}

	s2 = strings.TrimPrefix(strings.TrimSpace(s2), "espn_s2=")
	if s2 == "" || strings.ContainsAny(s2, " ;") {
		return Credentials{}, errors.New("espn_s2 should be one long value with no spaces")
	}

	swid = strings.TrimPrefix(strings.TrimSpace(swid), "SWID=")
	swid = strings.TrimSuffix(strings.TrimPrefix(swid, "{"), "}")
	if !guid.MatchString(swid) {
		return Credentials{}, errors.New("SWID should look like {XXXXXXXX-XXXX-XXXX-XXXX-XXXXXXXXXXXX}")
	}
	return Credentials{EspnS2: s2, SWID: "{" + swid + "}", LeagueID: leagueID}, nil
}

// SaveCredentials writes c to the Keychain, replacing any entries already
// there. It then reads them back, because the security command that
// keyring.Set runs may not report a failed write.
func SaveCredentials(c Credentials) error {
	entries := []struct{ account, value string }{
		{"espn_s2", c.EspnS2},
		{"swid", c.SWID},
		{"league_id", strconv.Itoa(c.LeagueID)},
	}
	for _, e := range entries {
		if err := keyring.Set(KeychainService, e.account, e.value); err != nil {
			return fmt.Errorf("saving keychain %s/%s: %w", KeychainService, e.account, err)
		}
	}
	saved, err := LoadCredentials()
	if err != nil {
		return err
	}
	if saved != c {
		return errors.New("the Keychain did not keep the new sign-in")
	}
	return nil
}
