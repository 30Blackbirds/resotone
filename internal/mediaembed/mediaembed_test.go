package mediaembed

import (
	"errors"
	"net/url"
	"reflect"
	"strings"
	"testing"
)

type want struct {
	provider, id, url string
	options           map[string]string
}

const bcSnippet = `<iframe style="border: 0; width: 350px; height: 470px;" ` +
	`src="https://bandcamp.com/EmbeddedPlayer/album=1234567890/size=large/bgcol=ffffff/linkcol=0687F5/tracklist=false/transparent=true/" ` +
	`seamless onload="alert(1)"><a href="https://artist.bandcamp.com/album/x">X by Artist</a></iframe>`

var accepted = map[string]want{
	// Bandcamp: EmbeddedPlayer URL or the iframe snippet. Numeric id + type kept.
	"https://bandcamp.com/EmbeddedPlayer/album=1234567890/": {
		Bandcamp, "1234567890", "https://bandcamp.com/EmbeddedPlayer/album=1234567890/", map[string]string{"type": "album"},
	},
	"https://bandcamp.com/EmbeddedPlayer/track=42": {
		Bandcamp, "42", "https://bandcamp.com/EmbeddedPlayer/track=42/", map[string]string{"type": "track"},
	},
	"https://bandcamp.com/EmbeddedPlayer/v=2/album=7/track=9/size=small/artwork=none/minimal=true/": {
		Bandcamp, "7", "https://bandcamp.com/EmbeddedPlayer/album=7/track=9/size=small/artwork=none/",
		map[string]string{"type": "album", "track": "9", "size": "small", "artwork": "none"},
	},
	bcSnippet: {
		Bandcamp, "1234567890",
		"https://bandcamp.com/EmbeddedPlayer/album=1234567890/size=large/bgcol=ffffff/linkcol=0687f5/tracklist=false/",
		map[string]string{"type": "album", "size": "large", "bgcol": "ffffff", "linkcol": "0687f5", "tracklist": "false"},
	},
	"  https://BANDCAMP.com/EmbeddedPlayer/track=5/?x=1#frag  ": {
		Bandcamp, "5", "https://bandcamp.com/EmbeddedPlayer/track=5/", map[string]string{"type": "track"},
	},

	// YouTube: watch, short link, embed, shorts, live. URL only, no bare id.
	"https://www.youtube.com/watch?v=dQw4w9WgXcQ": {
		YouTube, "dQw4w9WgXcQ", "https://www.youtube.com/watch?v=dQw4w9WgXcQ", map[string]string{},
	},
	"https://youtube.com/watch?v=dQw4w9WgXcQ&list=PLx&index=2&si=abc": {
		YouTube, "dQw4w9WgXcQ", "https://www.youtube.com/watch?v=dQw4w9WgXcQ", map[string]string{},
	},
	"https://youtu.be/dQw4w9WgXcQ?t=43": {
		YouTube, "dQw4w9WgXcQ", "https://www.youtube.com/watch?v=dQw4w9WgXcQ&t=43", map[string]string{"start": "43"},
	},
	"https://m.youtube.com/watch?v=dQw4w9WgXcQ&t=90s": {
		YouTube, "dQw4w9WgXcQ", "https://www.youtube.com/watch?v=dQw4w9WgXcQ&t=90", map[string]string{"start": "90"},
	},
	"https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ?start=10": {
		YouTube, "dQw4w9WgXcQ", "https://www.youtube.com/watch?v=dQw4w9WgXcQ&t=10", map[string]string{"start": "10"},
	},
	"https://www.youtube.com/shorts/a1B2c3D4e5F": {
		YouTube, "a1B2c3D4e5F", "https://www.youtube.com/watch?v=a1B2c3D4e5F", map[string]string{},
	},
	"https://www.youtube.com/live/a1B2c3D4e5F": {
		YouTube, "a1B2c3D4e5F", "https://www.youtube.com/watch?v=a1B2c3D4e5F", map[string]string{},
	},
	"https://music.youtube.com/watch?v=dQw4w9WgXcQ": {
		YouTube, "dQw4w9WgXcQ", "https://www.youtube.com/watch?v=dQw4w9WgXcQ", map[string]string{},
	},
	`<iframe width="560" src="https://www.youtube.com/embed/dQw4w9WgXcQ" allowfullscreen></iframe>`: {
		YouTube, "dQw4w9WgXcQ", "https://www.youtube.com/watch?v=dQw4w9WgXcQ", map[string]string{},
	},

	// Vimeo.
	"https://vimeo.com/76979871":                                   {Vimeo, "76979871", "https://vimeo.com/76979871", map[string]string{}},
	"https://www.vimeo.com/76979871/":                              {Vimeo, "76979871", "https://vimeo.com/76979871", map[string]string{}},
	"https://vimeo.com/76979871/abcdef0123":                        {Vimeo, "76979871", "https://vimeo.com/76979871/abcdef0123", map[string]string{"hash": "abcdef0123"}},
	"https://player.vimeo.com/video/76979871?h=abcdef0123&badge=0": {Vimeo, "76979871", "https://vimeo.com/76979871/abcdef0123", map[string]string{"hash": "abcdef0123"}},
	"https://player.vimeo.com/video/76979871":                      {Vimeo, "76979871", "https://vimeo.com/76979871", map[string]string{}},

	// SoundCloud: the canonical URL is the id.
	"https://soundcloud.com/some-artist/a-track_1": {
		SoundCloud, "https://soundcloud.com/some-artist/a-track_1", "https://soundcloud.com/some-artist/a-track_1", map[string]string{"type": "track"},
	},
	"https://m.soundcloud.com/some-artist/a-track?si=abc&utm_source=clipboard": {
		SoundCloud, "https://soundcloud.com/some-artist/a-track", "https://soundcloud.com/some-artist/a-track", map[string]string{"type": "track"},
	},
	"https://www.soundcloud.com/some-artist/sets/an-album": {
		SoundCloud, "https://soundcloud.com/some-artist/sets/an-album", "https://soundcloud.com/some-artist/sets/an-album", map[string]string{"type": "playlist"},
	},

	// Tidal.
	"https://tidal.com/browse/track/12345":        {Tidal, "12345", "https://tidal.com/browse/track/12345", map[string]string{"type": "track"}},
	"https://tidal.com/track/12345":               {Tidal, "12345", "https://tidal.com/browse/track/12345", map[string]string{"type": "track"}},
	"https://listen.tidal.com/album/777":          {Tidal, "777", "https://tidal.com/browse/album/777", map[string]string{"type": "album"}},
	"https://www.tidal.com/browse/video/55":       {Tidal, "55", "https://tidal.com/browse/video/55", map[string]string{"type": "video"}},
	"https://embed.tidal.com/albums/777?layout=x": {Tidal, "777", "https://tidal.com/browse/album/777", map[string]string{"type": "album"}},
	"https://tidal.com/browse/playlist/1b2c3d4e-0000-4abc-8def-0123456789ab": {
		Tidal, "1b2c3d4e-0000-4abc-8def-0123456789ab", "https://tidal.com/browse/playlist/1b2c3d4e-0000-4abc-8def-0123456789ab", map[string]string{"type": "playlist"},
	},

	// Qobuz.
	"https://open.qobuz.com/album/0060254788359":                 {Qobuz, "0060254788359", "https://open.qobuz.com/album/0060254788359", map[string]string{"type": "album"}},
	"https://play.qobuz.com/album/abc123xyz":                     {Qobuz, "abc123xyz", "https://open.qobuz.com/album/abc123xyz", map[string]string{"type": "album"}},
	"https://open.qobuz.com/track/59954869":                      {Qobuz, "59954869", "https://open.qobuz.com/track/59954869", map[string]string{"type": "track"}},
	"https://widget.qobuz.com/playlist/1234":                     {Qobuz, "1234", "https://open.qobuz.com/playlist/1234", map[string]string{"type": "playlist"}},
	"https://www.qobuz.com/dk-en/album/some-title-artist/abc123": {Qobuz, "abc123", "https://open.qobuz.com/album/abc123", map[string]string{"type": "album"}},
}

func TestAcceptedForms(t *testing.T) {
	for in, w := range accepted {
		got, err := Normalize(in)
		if err != nil {
			t.Errorf("%q rejected: %v", in, err)
			continue
		}
		exp := Embed{Provider: w.provider, ID: w.id, URL: w.url, Options: w.options}
		if !reflect.DeepEqual(got, exp) {
			t.Errorf("%q\n got  %+v\n want %+v", in, got, exp)
			continue
		}
		// The canonical URL normalises to itself: a stored embed can be re-saved.
		again, err := Normalize(got.URL)
		if err != nil || !reflect.DeepEqual(again, got) {
			t.Errorf("canonical %q is not a fixed point: %+v %v", got.URL, again, err)
		}
		if !strings.HasPrefix(got.URL, "https://") {
			t.Errorf("canonical URL not https: %q", got.URL)
		}
	}
}

var rejected = map[string]string{
	// General.
	"empty":                  "",
	"spaces only":            "   ",
	"plain text":             "hello",
	"relative":               "/watch?v=dQw4w9WgXcQ",
	"scheme-relative":        "//www.youtube.com/watch?v=dQw4w9WgXcQ",
	"http":                   "http://www.youtube.com/watch?v=dQw4w9WgXcQ",
	"javascript":             "javascript:alert(1)",
	"data":                   "data:text/html,<iframe src=https://youtu.be/dQw4w9WgXcQ>",
	"credentials":            "https://user:pw@www.youtube.com/watch?v=dQw4w9WgXcQ",
	"host in userinfo":       "https://www.youtube.com@evil.example/watch?v=dQw4w9WgXcQ",
	"port":                   "https://www.youtube.com:8443/watch?v=dQw4w9WgXcQ",
	"default port":           "https://www.youtube.com:443/watch?v=dQw4w9WgXcQ",
	"inner space":            "https://www.youtube.com/watch?v=dQw4w9 WgXcQ",
	"newline":                "https://www.youtube.com/watch?v=dQw4w9WgXcQ\nhttps://evil.example",
	"tab in host":            "https://www.you\ttube.com/watch?v=dQw4w9WgXcQ",
	"too long":               "https://www.youtube.com/watch?v=dQw4w9WgXcQ&x=" + strings.Repeat("a", MaxInput),
	"suffix trick":           "https://youtube.com.evil.example/watch?v=dQw4w9WgXcQ",
	"prefix trick":           "https://notyoutube.com/watch?v=dQw4w9WgXcQ",
	"subdomain not listed":   "https://evil.youtube.com/watch?v=dQw4w9WgXcQ",
	"trailing dot host":      "https://www.youtube.com./watch?v=dQw4w9WgXcQ",
	"host in path":           "https://evil.example/www.youtube.com/watch?v=dQw4w9WgXcQ",
	"host in query":          "https://evil.example/?u=https://www.youtube.com/watch?v=dQw4w9WgXcQ",
	"spotify":                "https://open.spotify.com/track/4uLU6hMCjMI75M1A2tKUQC",
	"apple music":            "https://music.apple.com/us/album/x/1440857781",
	"unicode host lookalike": "https://www.youtubе.com/watch?v=dQw4w9WgXcQ", // Cyrillic е
	"ip host":                "https://127.0.0.1/watch?v=dQw4w9WgXcQ",

	"space in another param": "https://www.youtube.com/watch?v=dQw4w9WgXcQ&x=a b",

	// Snippets.
	"src on another tag":    `<img src="https://youtu.be/dQw4w9WgXcQ">`,
	"srcdoc holding a url":  `<iframe srcdoc="https://youtu.be/dQw4w9WgXcQ"></iframe>`,
	"html without iframe":   `<a href="https://youtu.be/dQw4w9WgXcQ">x</a>`,
	"iframe without src":    `<iframe srcdoc="<script>alert(1)</script>"></iframe>`,
	"iframe http src":       `<iframe src="http://bandcamp.com/EmbeddedPlayer/album=1/"></iframe>`,
	"iframe wrong host":     `<iframe src="https://bandcamp.com.evil.example/EmbeddedPlayer/album=1/"></iframe>`,
	"iframe js src":         `<iframe src="javascript:alert(1)"></iframe>`,
	"script then iframe":    `<script src="https://evil.example/x.js"></script>`,
	"second iframe ignored": `<iframe src="https://evil.example/"></iframe><iframe src="https://bandcamp.com/EmbeddedPlayer/album=1/"></iframe>`,

	// Bandcamp.
	"bandcamp page":            "https://artist.bandcamp.com/album/some-album",
	"bandcamp track page":      "https://artist.bandcamp.com/track/some-track",
	"bandcamp root":            "https://bandcamp.com/",
	"bandcamp discover":        "https://bandcamp.com/discover",
	"bandcamp no id":           "https://bandcamp.com/EmbeddedPlayer/size=large/",
	"bandcamp non-digit id":    "https://bandcamp.com/EmbeddedPlayer/album=12ab/",
	"bandcamp empty id":        "https://bandcamp.com/EmbeddedPlayer/album=/",
	"bandcamp negative id":     "https://bandcamp.com/EmbeddedPlayer/album=-1/",
	"bandcamp script id":       "https://bandcamp.com/EmbeddedPlayer/album=1%22%3E%3Cscript%3E/",
	"bandcamp bad track":       "https://bandcamp.com/EmbeddedPlayer/album=1/track=x/",
	"bandcamp duplicate album": "https://bandcamp.com/EmbeddedPlayer/album=1/album=2/",
	"bandcamp bad color":       "https://bandcamp.com/EmbeddedPlayer/album=1/bgcol=red/",
	"bandcamp bad size":        "https://bandcamp.com/EmbeddedPlayer/album=1/size=huge/",
	"bandcamp wrong case path": "https://bandcamp.com/embeddedplayer/album=1/",
	"evilbandcamp":             "https://evilbandcamp.com/EmbeddedPlayer/album=1/",
	"bandcamp subdomain embed": "https://artist.bandcamp.com/EmbeddedPlayer/album=1/",

	// YouTube.
	"youtube bare id":      "dQw4w9WgXcQ",
	"youtube short id":     "https://www.youtube.com/watch?v=dQw4w9WgXc",
	"youtube long id":      "https://youtu.be/dQw4w9WgXcQQ",
	"youtube bad char":     "https://youtu.be/dQw4w9WgXc!",
	"youtube no v":         "https://www.youtube.com/watch",
	"youtube channel":      "https://www.youtube.com/@somechannel",
	"youtube playlist":     "https://www.youtube.com/playlist?list=PL123",
	"youtube bad start":    "https://youtu.be/dQw4w9WgXcQ?t=1m30s",
	"youtube embed deeper": "https://www.youtube.com/embed/dQw4w9WgXcQ/extra",
	"youtu.be with path":   "https://youtu.be/embed/dQw4w9WgXcQ",

	// Vimeo.
	"vimeo non-digit":  "https://vimeo.com/channels",
	"vimeo channel":    "https://vimeo.com/channels/staffpicks/76979871",
	"vimeo bad hash":   "https://vimeo.com/76979871/NOTHEX",
	"vimeo player bad": "https://player.vimeo.com/76979871",
	"vimeo root":       "https://vimeo.com/",

	// SoundCloud.
	"soundcloud user":       "https://soundcloud.com/some-artist",
	"soundcloud user tab":   "https://soundcloud.com/some-artist/tracks",
	"soundcloud sets index": "https://soundcloud.com/some-artist/sets",
	"soundcloud discover":   "https://soundcloud.com/discover/sets/x",
	"soundcloud short link": "https://on.soundcloud.com/AbCdE",
	"soundcloud widget":     "https://w.soundcloud.com/player/?url=https%3A//api.soundcloud.com/tracks/1",
	"soundcloud api":        "https://api.soundcloud.com/tracks/1",
	"soundcloud too deep":   "https://soundcloud.com/a/b/c/d",
	"soundcloud bad chars":  "https://soundcloud.com/some-artist/a%3Cb",

	// Tidal.
	"tidal artist":          "https://tidal.com/browse/artist/123",
	"tidal non-digit":       "https://tidal.com/browse/track/abc",
	"tidal playlist digits": "https://tidal.com/browse/playlist/123",
	"tidal root":            "https://tidal.com/",
	"tidal embed browse":    "https://embed.tidal.com/browse/track/1",

	// Qobuz.
	"qobuz artist":         "https://open.qobuz.com/artist/123",
	"qobuz track letters":  "https://open.qobuz.com/track/abc",
	"qobuz upper album":    "https://open.qobuz.com/album/ABC",
	"qobuz shop not album": "https://www.qobuz.com/dk-en/interpreter/some-artist/123",
	"qobuz shop short":     "https://www.qobuz.com/album/abc123",
}

func TestRejectedForms(t *testing.T) {
	for name, in := range rejected {
		got, err := Normalize(in)
		if !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %q accepted as %+v (err %v)", name, in, got, err)
		}
		if got.Provider != "" || got.URL != "" {
			t.Errorf("%s: a rejected input still returned data: %+v", name, got)
		}
	}
}

// A Bandcamp page URL gets a message that says what to paste instead.
func TestBandcampPageMessage(t *testing.T) {
	for _, in := range []string{"https://artist.bandcamp.com/album/x", "https://bandcamp.com/"} {
		_, err := Normalize(in)
		if err == nil || !strings.Contains(err.Error(), "embed code") {
			t.Errorf("%q: want a message pointing at the embed code, got %v", in, err)
		}
	}
}

// Nothing from the snippet but the src survives: no attribute, no markup.
func TestSnippetKeepsOnlyTheSrc(t *testing.T) {
	e, err := Normalize(bcSnippet)
	if err != nil {
		t.Fatal(err)
	}
	all := e.Provider + e.ID + e.URL
	for k, v := range e.Options {
		all += k + v
	}
	for _, bad := range []string{"<", ">", "onload", "alert", "style", "transparent", "artist.bandcamp.com", "\""} {
		if strings.Contains(all, bad) {
			t.Errorf("normalised embed still contains %q: %+v", bad, e)
		}
	}
}

// Every accepted host is exercised by at least one accepted form, so a host in
// the allow-list cannot sit there untested.
func TestEveryAllowedHostIsExercised(t *testing.T) {
	used := map[string]bool{}
	for in := range accepted {
		low := strings.ToLower(in)
		for h := range hosts {
			if strings.Contains(low, "https://"+h+"/") {
				used[h] = true
			}
		}
	}
	for h := range hosts {
		if !used[h] {
			t.Errorf("allowed host %q has no accepted test case", h)
		}
	}
}

// Sites has the host of every canonical URL and no other, and each of Names is
// one of them or the site above it.
func TestSitesAreTheCanonicalHosts(t *testing.T) {
	got := map[string]bool{}
	for in := range accepted {
		e, err := Normalize(in)
		if err != nil {
			t.Fatal(err)
		}
		u, err := url.Parse(e.URL)
		if err != nil {
			t.Fatal(err)
		}
		got[u.Hostname()] = true
	}
	if len(got) != len(Sites) || len(Names) != len(Sites) {
		t.Errorf("hosts of canonical URLs = %v, Sites = %v, Names = %v", got, Sites, Names)
	}
	for i, s := range Sites {
		if !got[s] || (s != Names[i] && !strings.HasSuffix(s, "."+Names[i])) {
			t.Errorf("site %q, named %q", s, Names[i])
		}
	}
}
