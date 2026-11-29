package schema

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"testing/fstest"
)

func embedReg(t *testing.T) *Registry {
	t.Helper()
	r, err := Load(fstest.MapFS{
		"blocks.yaml": {Data: []byte(`blocks:
  - name: media_embed
    fields:
      - { name: embed, type: mediaEmbed, required: true }
`)},
		"types/release.yaml": {Data: []byte(`type: release
fields:
  - { name: player, type: mediaEmbed }
  - name: players
    type: array
    of:
      - { name: embed, type: mediaEmbed, required: true }
  - name: body
    type: blocks
    allow: [media_embed]
`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func embedWrite(t *testing.T, body string) (map[string]any, error) {
	t.Helper()
	r := embedReg(t)
	if err := ValidateDocument(r, "release", json.RawMessage(body)); err != nil {
		return nil, err
	}
	out, err := SanitizeDocument(r, "release", json.RawMessage(body))
	if err != nil {
		return nil, err
	}
	var m map[string]any
	_ = json.Unmarshal(out, &m)
	return m, nil
}

const bandcampSnippet = `<iframe style=\"border:0\" src=\"https://bandcamp.com/EmbeddedPlayer/album=123/size=large/tracklist=false/transparent=true/\" seamless onload=\"x()\"><a href=\"https://a.bandcamp.com/album/x\">x</a></iframe>`

func TestMediaEmbedIsNormalisedOnWrite(t *testing.T) {
	m, err := embedWrite(t, `{
		"player": "`+bandcampSnippet+`",
		"players": [{"embed": "https://youtu.be/dQw4w9WgXcQ?t=5"}],
		"body": [{"_type":"media_embed","embed":"https://soundcloud.com/artist/track?si=x"}]
	}`)
	if err != nil {
		t.Fatal(err)
	}
	p := m["player"].(map[string]any)
	opts := p["options"].(map[string]any)
	if p["provider"] != "bandcamp" || p["id"] != "123" || opts["type"] != "album" || opts["size"] != "large" {
		t.Fatalf("bandcamp embed = %v", p)
	}
	if p["url"] != "https://bandcamp.com/EmbeddedPlayer/album=123/size=large/tracklist=false/" {
		t.Fatalf("bandcamp url = %v", p["url"])
	}
	// Nothing of the raw HTML is stored anywhere in the document.
	raw, _ := json.Marshal(m)
	for _, bad := range []string{"iframe", "onload", "seamless", "transparent", "a.bandcamp.com", "\\u003c"} {
		if strings.Contains(string(raw), bad) {
			t.Errorf("stored document still contains %q: %s", bad, raw)
		}
	}
	yt := m["players"].([]any)[0].(map[string]any)["embed"].(map[string]any)
	if yt["provider"] != "youtube" || yt["id"] != "dQw4w9WgXcQ" || yt["options"].(map[string]any)["start"] != "5" {
		t.Fatalf("youtube embed in array = %v", yt)
	}
	sc := m["body"].([]any)[0].(map[string]any)["embed"].(map[string]any)
	if sc["provider"] != "soundcloud" || sc["id"] != "https://soundcloud.com/artist/track" {
		t.Fatalf("soundcloud embed in block = %v", sc)
	}
}

// The stored object can be sent back unchanged (an editor re-saving), and the
// client cannot set provider, id or options by hand: they come from url.
func TestMediaEmbedObjectIsRebuiltFromItsURL(t *testing.T) {
	first, err := embedWrite(t, `{"player":"https://vimeo.com/76979871"}`)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(first)
	second, err := embedWrite(t, string(b))
	if err != nil {
		t.Fatalf("re-saving the stored object failed: %v", err)
	}
	b2, _ := json.Marshal(second)
	if string(b) != string(b2) {
		t.Fatalf("re-save changed the document:\n%s\n%s", b, b2)
	}
	forged, err := embedWrite(t, `{"player":{"provider":"youtube","id":"<script>","url":"https://vimeo.com/76979871","options":{"type":"x","evil":"<b>"},"extra":1}}`)
	if err != nil {
		t.Fatal(err)
	}
	p := forged["player"].(map[string]any)
	if p["provider"] != "vimeo" || p["id"] != "76979871" || len(p["options"].(map[string]any)) != 0 || len(p) != 4 {
		t.Fatalf("forged fields survived: %v", p)
	}
}

func TestMediaEmbedRejections(t *testing.T) {
	cases := map[string]string{
		"other host":         `{"player":"https://evil.example/watch?v=dQw4w9WgXcQ"}`,
		"suffix trick":       `{"player":"https://youtube.com.evil.example/watch?v=dQw4w9WgXcQ"}`,
		"http":               `{"player":"http://youtu.be/dQw4w9WgXcQ"}`,
		"spotify":            `{"player":"https://open.spotify.com/track/4uLU6hMCjMI75M1A2tKUQC"}`,
		"bandcamp page":      `{"player":"https://artist.bandcamp.com/album/x"}`,
		"number":             `{"player":7}`,
		"array":              `{"player":["https://youtu.be/dQw4w9WgXcQ"]}`,
		"object without url": `{"player":{"provider":"youtube","id":"dQw4w9WgXcQ"}}`,
		"object bad url":     `{"player":{"url":"https://evil.example/"}}`,
		"object url number":  `{"player":{"url":5}}`,
		"empty string":       `{"player":""}`,
		"in array":           `{"players":[{"embed":"https://evil.example/"}]}`,
		"in block":           `{"body":[{"_type":"media_embed","embed":"javascript:alert(1)"}]}`,
		"block missing":      `{"body":[{"_type":"media_embed"}]}`,
	}
	for name, body := range cases {
		if _, err := embedWrite(t, body); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: accepted (%v)", name, err)
		}
	}
	_, err := embedWrite(t, `{"player":"https://artist.bandcamp.com/album/x"}`)
	if err == nil || !strings.Contains(err.Error(), "embed code") || !strings.Contains(err.Error(), "release.player") {
		t.Errorf("bandcamp page error should name the field and the fix: %v", err)
	}
}

func TestMediaEmbedCannotBeI18n(t *testing.T) {
	_, err := Load(fstest.MapFS{
		"blocks.yaml":  {Data: []byte("blocks: []\n")},
		"types/t.yaml": {Data: []byte("type: t\nfields:\n  - { name: p, type: mediaEmbed, i18n: true }\n")},
	})
	if err == nil {
		t.Fatal("i18n mediaEmbed accepted at load")
	}
}

// The shipped media_embed block is allowed in post, page and lesson bodies.
func TestShippedMediaEmbedBlock(t *testing.T) {
	for _, typ := range []string{"post", "page", "lesson"} {
		body := `{"body":[{"_type":"media_embed","embed":"https://tidal.com/browse/album/777","title":{"da":"Album"}}]}`
		if err := validate(t, typ, body); err != nil {
			t.Errorf("%s: media_embed block rejected: %v", typ, err)
		}
		bad := `{"body":[{"_type":"media_embed","embed":"https://evil.example/"}]}`
		if err := validate(t, typ, bad); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: bad media_embed block accepted", typ)
		}
	}
}
