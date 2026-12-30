package settings

import "testing"

func TestValidatePreviewURL(t *testing.T) {
	ok := map[string]string{
		"https://app.example/preview/{type}/{slug}?token={token}&locale={locale}": "https://app.example",
		"https://app.example:8443/p?t={token}":                                    "https://app.example:8443",
		"http://localhost:3000/preview?token={token}":                             "http://localhost:3000",
		"https://app.example/api/preview?path={path}&token={token}":               "https://app.example",
		"https://app.example/{path}?token={token}":                                "https://app.example",
		"http://127.0.0.1:4000/{slug}?token={token}":                              "http://127.0.0.1:4000",
	}
	for in, want := range ok {
		got, err := ValidatePreviewURL(in)
		if err != nil || got != want {
			t.Errorf("ValidatePreviewURL(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	bad := []string{
		"",
		"https://app.example/preview/{slug}",            // no {token}
		"http://app.example/p?token={token}",            // plain http off localhost
		"javascript:alert(1)//{token}",                  // not http(s)
		"/preview?token={token}",                        // relative: no fixed origin
		"https://{slug}.example/p?token={token}",        // placeholder in host
		"https://app.example{path}?token={token}",       // placeholder in host
		"https://user:pw@app.example/p?token={token}",   // credentials
		"https://app.example/p?token={token}#frag",      // fragment
		"ftp://app.example/{token}",                     // scheme
		"http://localhost.evil.example/p?token={token}", // localhost lookalike
	}
	for _, in := range bad {
		if got, err := ValidatePreviewURL(in); err == nil {
			t.Errorf("ValidatePreviewURL(%q) = %q, want error", in, got)
		}
	}
}
