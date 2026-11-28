// Package findings turns the bug findings recorded across many runs into
// groups of the same bug. It is pure: it takes values and returns
// values, with no file system, clock or process access, so every
// function is deterministic.
package findings

import (
	"regexp"
	"sort"
	"strings"
)

// Finding is one bug finding together with the run that recorded it.
type Finding struct {
	RunID       string
	RunName     string
	Title       string
	Description string
	Timestamp   int64
}

// Signature is what two findings must share to count as the same bug.
// Title is the normalized title, App is the application identifier the
// finding names, and Code is the error code. App and Code are empty
// when the finding gives none.
type Signature struct {
	Title string
	App   string
	Code  string
}

// Group is the findings that share one Signature. RunNames lists each
// distinct run name once, sorted. FirstSeen and LastSeen are epoch
// milliseconds.
type Group struct {
	Signature Signature
	Count     int
	RunNames  []string
	FirstSeen int64
	LastSeen  int64
}

var (
	digitRun = regexp.MustCompile(`[0-9]+`)
	nonWord  = regexp.MustCompile(`[^\p{L}\p{N}#]+`)
	// codeToken matches an upper-case error code with at least one
	// underscore, such as AGENT_NOT_READY.
	codeToken = regexp.MustCompile(`\b[A-Z][A-Z0-9]*(?:_[A-Z0-9]+)+\b`)
	// appToken matches a dotted lowercase name with at least three
	// labels, such as com.example.shop.
	appToken = regexp.MustCompile(`\b[a-z][a-z0-9]*(?:\.[a-z][a-z0-9_]*){2,}\b`)
	// webTLDs are final labels that mark a host name rather than a
	// reverse-DNS application identifier.
	webTLDs = map[string]bool{"com": true, "org": true, "net": true, "io": true, "dev": true, "app": true}
)

// appIDOf returns the first reverse-DNS application identifier in text.
// A web host is not an identifier, so a name that starts with www., or
// ends in a common web top-level domain without starting with one, is
// skipped. A reverse-DNS identifier starts with its top-level domain, so
// com.example.app is kept while api.example.com is not.
func appIDOf(text string) string {
	for _, tok := range appToken.FindAllString(text, -1) {
		first, _, _ := strings.Cut(tok, ".")
		last := tok[strings.LastIndex(tok, ".")+1:]
		if strings.HasPrefix(tok, "www.") || (webTLDs[last] && !webTLDs[first]) {
			continue
		}
		return tok
	}
	return ""
}

// NormalizeTitle lowercases a title, replaces each run of digits with a
// single hash sign so counts and ids do not split a bug, drops
// punctuation, and collapses whitespace.
func NormalizeTitle(title string) string {
	t := strings.ToLower(title)
	t = digitRun.ReplaceAllString(t, "#")
	t = nonWord.ReplaceAllString(t, " ")
	return strings.Join(strings.Fields(t), " ")
}

// SignatureOf computes the signature of one finding. The error code is
// the first code token in the title or description, so a run's own
// failure never splits one bug into several groups. The application is
// the first reverse-DNS identifier in the title alone, because a
// description often mentions unrelated packages and hosts.
func SignatureOf(f Finding) Signature {
	return Signature{
		Title: NormalizeTitle(f.Title),
		App:   appIDOf(f.Title),
		Code:  codeToken.FindString(f.Title + "\n" + f.Description),
	}
}

// Key is a stable string identity of the signature.
func (s Signature) Key() string {
	return s.Title + "\x00" + s.App + "\x00" + s.Code
}

// GroupFindings groups findings by signature. Groups come back largest
// first, then most recently seen first, then by signature key, so the
// order is deterministic. It returns an empty slice for no findings.
func GroupFindings(all []Finding) []Group {
	byKey := map[string]*Group{}
	names := map[string]map[string]bool{}
	var order []string
	for _, f := range all {
		sig := SignatureOf(f)
		key := sig.Key()
		g, ok := byKey[key]
		if !ok {
			g = &Group{Signature: sig, FirstSeen: f.Timestamp, LastSeen: f.Timestamp}
			byKey[key] = g
			names[key] = map[string]bool{}
			order = append(order, key)
		}
		g.Count++
		if f.Timestamp < g.FirstSeen {
			g.FirstSeen = f.Timestamp
		}
		if f.Timestamp > g.LastSeen {
			g.LastSeen = f.Timestamp
		}
		names[key][f.RunName] = true
	}
	groups := make([]Group, 0, len(order))
	for _, key := range order {
		g := *byKey[key]
		for name := range names[key] {
			g.RunNames = append(g.RunNames, name)
		}
		sort.Strings(g.RunNames)
		groups = append(groups, g)
	}
	sort.SliceStable(groups, func(i, j int) bool {
		a, b := groups[i], groups[j]
		if a.Count != b.Count {
			return a.Count > b.Count
		}
		if a.LastSeen != b.LastSeen {
			return a.LastSeen > b.LastSeen
		}
		return a.Signature.Key() < b.Signature.Key()
	})
	return groups
}
