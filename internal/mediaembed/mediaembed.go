// Package mediaembed recognizes a pasted media link and normalises it to a
// provider, an id and a canonical URL. It is pure string work: nothing here
// opens a connection, so a pasted URL is never fetched.
//
// Rules that hold for every provider:
//   - https only; no credentials, no port, no control characters or whitespace
//     inside the URL;
//   - the host must equal an entry of the provider's allow-list exactly
//     (case-insensitive). There is no suffix matching, so
//     "youtube.com.evil.example" and "notyoutube.com" match nothing;
//   - the id must match the provider's own id shape.
//
// The input may also be an <iframe ...> embed snippet. Only the first iframe's
// `src` attribute is read and it then goes through the same rules; no other
// part of the snippet is kept.
package mediaembed

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

// Providers, in the order they are documented.
const (
	Bandcamp   = "bandcamp"
	YouTube    = "youtube"
	Vimeo      = "vimeo"
	SoundCloud = "soundcloud"
	Tidal      = "tidal"
	Qobuz      = "qobuz"
)

// MaxInput bounds the pasted text (a Bandcamp snippet is about 400 bytes).
const MaxInput = 4096

// ErrInvalid is the base error for input that is not an accepted media link.
var ErrInvalid = errors.New("media embed not accepted")

// Embed is the stored and delivered shape.
type Embed struct {
	Provider string `json:"provider"`
	// ID is the provider's own id; for SoundCloud, which has no stable public
	// id in its URLs, it is the canonical URL.
	ID string `json:"id"`
	// URL is canonical: Normalize(URL) returns this same Embed.
	URL string `json:"url"`
	// Options holds the provider-specific extras (always present, maybe empty).
	Options map[string]string `json:"options"`
}

// hosts maps every accepted host to its provider. Exact match only.
var hosts = map[string]string{
	"bandcamp.com": Bandcamp,

	"www.youtube.com": YouTube, "youtube.com": YouTube, "m.youtube.com": YouTube,
	"music.youtube.com": YouTube, "youtu.be": YouTube, "www.youtube-nocookie.com": YouTube,

	"vimeo.com": Vimeo, "www.vimeo.com": Vimeo, "player.vimeo.com": Vimeo,

	"soundcloud.com": SoundCloud, "www.soundcloud.com": SoundCloud, "m.soundcloud.com": SoundCloud,

	"tidal.com": Tidal, "www.tidal.com": Tidal, "listen.tidal.com": Tidal, "embed.tidal.com": Tidal,

	"open.qobuz.com": Qobuz, "play.qobuz.com": Qobuz, "widget.qobuz.com": Qobuz, "www.qobuz.com": Qobuz,
}

// Sites are the hosts of the canonical URLs, one for each provider: what a
// field's allowed sites are compared with. Any other accepted host, such as
// youtu.be, is turned into one of these.
var Sites = []string{"bandcamp.com", "www.youtube.com", "vimeo.com", "soundcloud.com", "tidal.com", "open.qobuz.com"}

// Names are the same sites as people write them.
var Names = []string{"bandcamp.com", "youtube.com", "vimeo.com", "soundcloud.com", "tidal.com", "qobuz.com"}

func fail(format string, a ...any) (Embed, error) {
	return Embed{}, fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, a...))
}

// Normalize turns a pasted URL or iframe snippet into an Embed.
func Normalize(input string) (Embed, error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return fail("empty")
	}
	if len(input) > MaxInput {
		return fail("longer than %d bytes", MaxInput)
	}
	raw := input
	if strings.HasPrefix(input, "<") {
		src, ok := iframeSrc(input)
		if !ok {
			return fail("the pasted HTML has no <iframe> with a src")
		}
		raw = strings.TrimSpace(src)
	}
	for _, r := range raw {
		if r <= ' ' || r == 0x7f {
			return fail("the URL contains whitespace or control characters")
		}
	}
	u, err := url.Parse(raw)
	if err != nil {
		return fail("not a URL")
	}
	if u.Scheme != "https" {
		return fail("only https URLs are accepted")
	}
	if u.User != nil {
		return fail("a URL with credentials is not accepted")
	}
	if u.Port() != "" {
		return fail("a URL with a port is not accepted")
	}
	host := strings.ToLower(u.Hostname())
	provider, ok := hosts[host]
	if !ok {
		if strings.HasSuffix(host, ".bandcamp.com") {
			return bandcampPageError()
		}
		return fail("host %q is not a supported provider (Bandcamp, YouTube, Vimeo, SoundCloud, Tidal, Qobuz)", host)
	}
	segs := segments(u.Path)
	switch provider {
	case Bandcamp:
		return bandcamp(segs)
	case YouTube:
		return youtube(host, segs, u.Query())
	case Vimeo:
		return vimeo(host, segs, u.Query())
	case SoundCloud:
		return soundcloud(segs)
	case Tidal:
		return tidal(host, segs)
	default:
		return qobuz(host, segs)
	}
}

// iframeSrc returns the src attribute of the first <iframe> in s.
func iframeSrc(s string) (string, bool) {
	z := html.NewTokenizer(strings.NewReader(s))
	for {
		switch z.Next() {
		case html.ErrorToken:
			return "", false
		case html.StartTagToken, html.SelfClosingTagToken:
			t := z.Token()
			if t.Data != "iframe" {
				continue
			}
			for _, a := range t.Attr {
				if a.Key == "src" && a.Val != "" {
					return a.Val, true
				}
			}
			return "", false
		}
	}
}

func segments(path string) []string {
	var out []string
	for _, s := range strings.Split(path, "/") {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

var (
	digits   = regexp.MustCompile(`^[0-9]{1,20}$`)
	hex6     = regexp.MustCompile(`^[0-9a-fA-F]{6}$`)
	ytID     = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)
	vimeoKey = regexp.MustCompile(`^[0-9a-f]{6,40}$`)
	scSlug   = regexp.MustCompile(`^[A-Za-z0-9_-]{1,255}$`)
	uuidRe   = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	qobuzID  = regexp.MustCompile(`^[a-z0-9]{1,32}$`)
)

func bandcampPageError() (Embed, error) {
	return fail("a Bandcamp page URL carries no embed id; paste the embed code from Share / Embed, " +
		"or its https://bandcamp.com/EmbeddedPlayer/... URL")
}

// bandcampOptions are the display options kept from an EmbeddedPlayer URL, with
// the values each may take. Everything else in the URL is dropped.
var bandcampOptions = []struct {
	key string
	ok  func(string) bool
}{
	{"size", func(v string) bool { return v == "large" || v == "small" }},
	{"bgcol", hex6.MatchString},
	{"linkcol", hex6.MatchString},
	{"tracklist", func(v string) bool { return v == "true" || v == "false" }},
	{"artwork", func(v string) bool { return v == "small" || v == "big" || v == "none" }},
}

// bandcamp accepts https://bandcamp.com/EmbeddedPlayer/album=N/... and
// .../track=N/... (segments are key=value). With both, the album is the id and
// the track is options.track (the featured track of an album player).
func bandcamp(segs []string) (Embed, error) {
	if len(segs) < 2 || segs[0] != "EmbeddedPlayer" {
		return bandcampPageError()
	}
	kv := map[string]string{}
	for _, s := range segs[1:] {
		k, v, ok := strings.Cut(s, "=")
		if !ok {
			continue
		}
		if _, dup := kv[k]; dup {
			return fail("Bandcamp embed repeats %q", k)
		}
		kv[k] = v
	}
	album, hasAlbum := kv["album"]
	track, hasTrack := kv["track"]
	if !hasAlbum && !hasTrack {
		return fail("Bandcamp embed has no album= or track= id")
	}
	if (hasAlbum && !digits.MatchString(album)) || (hasTrack && !digits.MatchString(track)) {
		return fail("Bandcamp album and track ids must be digits")
	}
	e := Embed{Provider: Bandcamp, Options: map[string]string{}}
	path := "https://bandcamp.com/EmbeddedPlayer/"
	if hasAlbum {
		e.ID, e.Options["type"] = album, "album"
		path += "album=" + album + "/"
		if hasTrack {
			e.Options["track"] = track
			path += "track=" + track + "/"
		}
	} else {
		e.ID, e.Options["type"] = track, "track"
		path += "track=" + track + "/"
	}
	for _, o := range bandcampOptions {
		v, present := kv[o.key]
		if !present {
			continue
		}
		if !o.ok(v) {
			return fail("Bandcamp option %s has an unsupported value", o.key)
		}
		v = strings.ToLower(v)
		e.Options[o.key] = v
		path += o.key + "=" + v + "/"
	}
	e.URL = path
	return e, nil
}

// youtube accepts watch?v=, youtu.be/ID, /embed/ID, /shorts/ID and /live/ID.
// A start time given as t= or start= in whole seconds is kept as options.start.
// A bare 11-character id is NOT accepted: a URL only.
func youtube(host string, segs []string, q url.Values) (Embed, error) {
	var id string
	switch {
	case host == "youtu.be":
		if len(segs) == 1 {
			id = segs[0]
		}
	case len(segs) == 1 && segs[0] == "watch":
		id = q.Get("v")
	case len(segs) == 2 && (segs[0] == "embed" || segs[0] == "shorts" || segs[0] == "live"):
		id = segs[1]
	}
	if !ytID.MatchString(id) {
		return fail("not a YouTube video URL (expected watch?v=ID, youtu.be/ID, /embed/ID, /shorts/ID or /live/ID with an 11-character id)")
	}
	e := Embed{Provider: YouTube, ID: id, URL: "https://www.youtube.com/watch?v=" + id, Options: map[string]string{}}
	start := q.Get("t")
	if start == "" {
		start = q.Get("start")
	}
	start = strings.TrimSuffix(start, "s")
	if start != "" && start != "0" {
		if !digits.MatchString(start) || len(start) > 6 {
			return fail("YouTube start time must be whole seconds")
		}
		e.Options["start"] = start
		e.URL += "&t=" + start
	}
	return e, nil
}

// vimeo accepts vimeo.com/ID, vimeo.com/ID/HASH (unlisted) and
// player.vimeo.com/video/ID[?h=HASH].
func vimeo(host string, segs []string, q url.Values) (Embed, error) {
	var id, hash string
	switch {
	case host == "player.vimeo.com":
		if len(segs) == 2 && segs[0] == "video" {
			id, hash = segs[1], q.Get("h")
		}
	case len(segs) == 1:
		id = segs[0]
	case len(segs) == 2:
		id, hash = segs[0], segs[1]
	}
	if !digits.MatchString(id) {
		return fail("not a Vimeo video URL (expected vimeo.com/ID, vimeo.com/ID/HASH or player.vimeo.com/video/ID)")
	}
	e := Embed{Provider: Vimeo, ID: id, URL: "https://vimeo.com/" + id, Options: map[string]string{}}
	if hash != "" {
		if !vimeoKey.MatchString(hash) {
			return fail("Vimeo privacy hash is not valid")
		}
		e.Options["hash"] = hash
		e.URL += "/" + hash
	}
	return e, nil
}

// soundcloudReserved are first path segments that are site pages, not users.
var soundcloudReserved = map[string]bool{
	"discover": true, "stream": true, "search": true, "upload": true, "you": true, "settings": true,
	"charts": true, "pages": true, "terms-of-use": true, "player": true, "stations": true, "tags": true,
}

// soundcloud accepts soundcloud.com/USER/TRACK and soundcloud.com/USER/sets/SET.
// SoundCloud URLs carry no stable id, so the canonical URL is the id.
func soundcloud(segs []string) (Embed, error) {
	for _, s := range segs {
		if !scSlug.MatchString(s) {
			return fail("not a SoundCloud track or playlist URL")
		}
	}
	if len(segs) >= 1 && soundcloudReserved[strings.ToLower(segs[0])] {
		return fail("not a SoundCloud track or playlist URL")
	}
	var typ, path string
	switch {
	case len(segs) == 2 && segs[1] != "sets" && !soundcloudUserPage[segs[1]]:
		typ, path = "track", segs[0]+"/"+segs[1]
	case len(segs) == 3 && segs[1] == "sets":
		typ, path = "playlist", segs[0]+"/sets/"+segs[2]
	default:
		return fail("not a SoundCloud track or playlist URL (expected soundcloud.com/USER/TRACK or soundcloud.com/USER/sets/SET)")
	}
	u := "https://soundcloud.com/" + path
	return Embed{Provider: SoundCloud, ID: u, URL: u, Options: map[string]string{"type": typ}}, nil
}

// soundcloudUserPage are second segments that are tabs of a user page.
var soundcloudUserPage = map[string]bool{
	"tracks": true, "albums": true, "sets": true, "reposts": true, "likes": true, "followers": true,
	"following": true, "popular-tracks": true, "comments": true,
}

var tidalKinds = map[string]string{
	"track": "track", "tracks": "track", "album": "album", "albums": "album",
	"playlist": "playlist", "playlists": "playlist", "video": "video", "videos": "video",
}

// tidal accepts [browse/]{track|album|playlist|video}/ID on tidal.com,
// www.tidal.com and listen.tidal.com, and {tracks|albums|playlists|videos}/ID on
// embed.tidal.com. A playlist id is a UUID, the others are digits.
func tidal(host string, segs []string) (Embed, error) {
	if len(segs) == 3 && segs[0] == "browse" && host != "embed.tidal.com" {
		segs = segs[1:]
	}
	if len(segs) != 2 {
		return fail("not a Tidal track, album, playlist or video URL")
	}
	kind, ok := tidalKinds[segs[0]]
	if !ok {
		return fail("not a Tidal track, album, playlist or video URL")
	}
	id := segs[1]
	if (kind == "playlist" && !uuidRe.MatchString(id)) || (kind != "playlist" && !digits.MatchString(id)) {
		return fail("Tidal %s id is not valid", kind)
	}
	return Embed{
		Provider: Tidal, ID: id, URL: "https://tidal.com/browse/" + kind + "/" + id,
		Options: map[string]string{"type": kind},
	}, nil
}

// qobuz accepts {album|track|playlist}/ID on open.qobuz.com, play.qobuz.com and
// widget.qobuz.com, and the shop form www.qobuz.com/LOCALE/album/SLUG/ID.
// Album ids are lower-case letters and digits; track and playlist ids are digits.
func qobuz(host string, segs []string) (Embed, error) {
	var kind, id string
	switch {
	case host == "www.qobuz.com":
		if len(segs) == 4 && segs[1] == "album" {
			kind, id = "album", segs[3]
		}
	case len(segs) == 2:
		kind, id = segs[0], segs[1]
	}
	valid := false
	switch kind {
	case "album":
		valid = qobuzID.MatchString(id)
	case "track", "playlist":
		valid = digits.MatchString(id)
	}
	if !valid {
		return fail("not a Qobuz album, track or playlist URL")
	}
	return Embed{
		Provider: Qobuz, ID: id, URL: "https://open.qobuz.com/" + kind + "/" + id,
		Options: map[string]string{"type": kind},
	}, nil
}
