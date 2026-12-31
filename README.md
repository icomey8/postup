# postup

A terminal app for an ESPN fantasy basketball league. It shows your matchup, roster, free agents, every matchup, and the standings, and it sets today's lineup from the My Roster tab.

## Sign in

You need macOS, Go, and a team in an ESPN fantasy basketball league. Run `go run .` from this folder. The first run asks for three things:

1. **League link.** Open your league at [fantasy.espn.com](https://fantasy.espn.com) and copy the address.
2. **espn_s2 and SWID.** These are cookies that ESPN sets when you log in. In Chrome, open View > Developer > Developer Tools, then Application > Cookies > `https://fantasy.espn.com`, and copy each value.

The app checks them with ESPN, then saves them in your Mac's Keychain. It sends them only to ESPN. Treat `espn_s2` like a password.

When your sign-in expires, the app opens this screen again with your league and SWID filled in, so you only paste a new `espn_s2`. To switch leagues, run `go run . -sign-in`.

If your league is public, ESPN shows it even when `espn_s2` is wrong, so the app can't check that value. If ESPN refuses a lineup move for it, the app asks you to sign in again.

## Keys

| Key | What it does |
| --- | --- |
| `?` | Show or hide the current page's keys in the bottom bar, which starts hidden |
| `tab`, `shift+tab` | Next or previous tab |
| `1`-`4` | Jump to a tab |
| `r` | Refresh now, at most once every 15 seconds |
| `←` `→` or `h` `l` | On My Matchup, step back or forward one day within the matchup |
| `w` | On My Matchup, hold for the week's points (or toggle, in a terminal without key release events) |
| `↑` `↓` or `k` `j` | On My Roster, move the cursor over the lineup. On Free Agents, select a player for the Player card. |
| `p`, `s` | On Free Agents, cycle the position filter and the sort |
| `enter` | On My Roster, pick up the player under the cursor, then press it again on a slot to move him there. A player in that slot swaps with him. The `Bench` label is the slot for moving a starter to the bench. |
| `esc` | On My Roster, put a picked-up player back. Anywhere else, quit. |
| `q`, `ctrl+c` | Quit |
