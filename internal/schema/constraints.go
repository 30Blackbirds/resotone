package schema

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"sync"
)

// maxURLLength bounds a url field; browsers and proxies cap far lower anyway.
const maxURLLength = 2048

// urlSchemes are the schemes a `url` field may be configured to accept.
// Without `schemes:` a url field accepts http and https.
var urlSchemes = map[string]bool{"http": true, "https": true, "mailto": true}

func allowedSchemes(f Field) []string {
	if len(f.Schemes) == 0 {
		return []string{"http", "https"}
	}
	return f.Schemes
}

func describeURLRule(f Field) string {
	d := strings.Join(allowedSchemes(f), " or ")
	if len(f.Hosts) > 0 {
		d += "; host " + strings.Join(f.Hosts, ", ")
	}
	return d
}

// validURL checks a url value against the field's scheme and host rules. The
// value is parsed, never fetched. Control characters and whitespace are
// rejected so a value cannot smuggle a second URL or header through a later
// consumer; embedded credentials are rejected.
func validURL(f Field, s string) bool {
	if s == "" || len(s) > maxURLLength {
		return false
	}
	for _, r := range s {
		if r <= ' ' || r == 0x7f {
			return false
		}
	}
	u, err := url.Parse(s)
	if err != nil || u.User != nil {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	if !containsString(allowedSchemes(f), scheme) {
		return false
	}
	var host string
	if scheme == "mailto" {
		// mailto:addr[,addr][?query] — a single plain address, host = domain.
		addr := u.Opaque
		if addr == "" || strings.Contains(addr, ",") || u.Host != "" {
			return false
		}
		if !validEmail(addr) {
			return false
		}
		host = addr[strings.LastIndex(addr, "@")+1:]
	} else {
		host = u.Hostname()
		if host == "" {
			return false
		}
	}
	if len(f.Hosts) == 0 {
		return true
	}
	return hostAllowed(f.Hosts, host)
}

// hostAllowed matches host against exact entries and "*.example.com" entries.
// A wildcard entry matches only names that end in ".example.com" (dot boundary)
// and have at least one label before it: "evilexample.com" and "example.com"
// itself do not match "*.example.com". Comparison is case-insensitive.
func hostAllowed(hosts []string, host string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	for _, h := range hosts {
		if suffix, ok := strings.CutPrefix(h, "*"); ok {
			if len(host) > len(suffix) && strings.HasSuffix(host, suffix) {
				return true
			}
			continue
		}
		if host == h {
			return true
		}
	}
	return false
}

func checkURLConstraints(owner string, f Field) error {
	for _, sc := range f.Schemes {
		if !urlSchemes[sc] {
			return fmt.Errorf("schema: %s.%s (url) has unsupported scheme %q (want http, https or mailto)", owner, f.Name, sc)
		}
	}
	for _, h := range f.Hosts {
		bare, wild := strings.CutPrefix(h, "*.")
		if wild {
			h = bare
		}
		if h == "" || h != strings.ToLower(h) || strings.ContainsAny(h, "*/:@ ?#") || !strings.Contains(h, ".") && wild {
			return fmt.Errorf("schema: %s.%s (url) has invalid host %q (use example.com or *.example.com, lower-case)", owner, f.Name, f.Hosts)
		}
	}
	return nil
}

var patternCache sync.Map // pattern -> *regexp.Regexp

// compilePattern anchors the pattern on both ends and compiles it with RE2
// (linear time; no catastrophic backtracking).
func compilePattern(p string) (*regexp.Regexp, error) {
	if re, ok := patternCache.Load(p); ok {
		return re.(*regexp.Regexp), nil
	}
	re, err := regexp.Compile(`^(?:` + p + `)$`)
	if err != nil {
		return nil, err
	}
	patternCache.Store(p, re)
	return re, nil
}

func checkStringConstraints(owner string, f Field) error {
	if f.Pattern == "" && f.Format == "" {
		return nil
	}
	if f.I18n {
		return fmt.Errorf("schema: %s.%s: pattern/format are not supported on i18n fields", owner, f.Name)
	}
	if f.Format != "" && f.Format != "email" {
		return fmt.Errorf("schema: %s.%s has unknown format %q (want email)", owner, f.Name, f.Format)
	}
	if f.Pattern != "" {
		if _, err := compilePattern(f.Pattern); err != nil {
			return fmt.Errorf("schema: %s.%s has an invalid pattern: %w", owner, f.Name, err)
		}
	}
	return nil
}

func validateStringConstraints(f Field, s, path string) error {
	if f.Pattern != "" {
		re, err := compilePattern(f.Pattern)
		if err != nil || !re.MatchString(s) {
			return fmt.Errorf("%w: field %s does not match the required pattern %s", ErrInvalid, path, f.Pattern)
		}
	}
	if f.Format == "email" && !validEmail(s) {
		return fmt.Errorf("%w: field %s must be an email address", ErrInvalid, path)
	}
	return nil
}

// validEmail is a deliberately simple rule, not RFC 5322: at most 254 bytes,
// exactly one "@", a 1–64 byte local part of printable ASCII without
// whitespace or any of <>()[]\,;:"@, and a domain of at least two dot-separated
// labels, each 1–63 of [A-Za-z0-9-] not starting or ending with "-".
// It does not check that the domain exists. Quoted local parts, comments and
// internationalised addresses are rejected.
func validEmail(s string) bool {
	if len(s) > 254 || strings.Count(s, "@") != 1 {
		return false
	}
	local, domain, _ := strings.Cut(s, "@")
	if len(local) < 1 || len(local) > 64 {
		return false
	}
	for _, r := range local {
		if r <= ' ' || r >= 0x7f || strings.ContainsRune(`<>()[]\,;:"`, r) {
			return false
		}
	}
	if strings.HasPrefix(local, ".") || strings.HasSuffix(local, ".") || strings.Contains(local, "..") {
		return false
	}
	labels := strings.Split(domain, ".")
	if len(labels) < 2 {
		return false
	}
	for _, l := range labels {
		if len(l) < 1 || len(l) > 63 || l[0] == '-' || l[len(l)-1] == '-' {
			return false
		}
		for _, r := range l {
			if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '-' {
				return false
			}
		}
	}
	return true
}
