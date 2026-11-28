// Package mcpconfig builds the MCP server entries that bind one
// atomyx-mcp process to one device, and merges them into the JSON file
// an MCP client reads. It only transforms bytes: it never touches the
// file system, starts a process or scans devices, so every function is
// deterministic.
package mcpconfig

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"dev.atomyx/internal/diag"
)

// Client names an MCP client whose configuration file this package
// writes.
type Client string

const (
	// ClientClaudeCode reads .mcp.json in the project directory.
	ClientClaudeCode Client = "claude-code"
	// ClientCursor reads .cursor/mcp.json in the project directory.
	ClientCursor Client = "cursor"
)

// namePrefix starts the name of every server entry this package owns.
const namePrefix = "atomyx-"

// minShortIDLength and maxShortIDLength bound the device id suffix used
// in a server name. The suffix grows from the minimum only when two
// devices would otherwise share a name.
const (
	minShortIDLength = 6
	maxShortIDLength = 24
)

// serversKey is the top-level key every supported client keeps its
// server table under.
const serversKey = "mcpServers"

// Clients lists the supported clients in the order help shows them.
func Clients() []Client {
	return []Client{ClientClaudeCode, ClientCursor}
}

// Valid reports whether c is a supported client.
func (c Client) Valid() bool {
	return c == ClientClaudeCode || c == ClientCursor
}

// RelativePath is the client's configuration file path, relative to the
// project directory, with forward slashes.
func (c Client) RelativePath() string {
	if c == ClientCursor {
		return ".cursor/mcp.json"
	}
	return ".mcp.json"
}

// Target is one device a server entry binds to. Platform is "ios" or
// "android", the values atomyx-mcp takes for --platform.
type Target struct {
	Platform string
	ID       string
}

// Server is one entry of a client's server table.
type Server struct {
	Name string
	// Type is the transport label the client expects, empty when the
	// client's format has no such key.
	Type    string
	Command string
	Args    []string
}

// Servers builds one entry per distinct target, sorted by name. Each
// entry starts command bound to its device. A duplicate target yields
// one entry. It fails with INVALID_ARGUMENT for an unsupported client,
// an empty command, or a target without a platform or an id.
func Servers(client Client, command string, targets []Target) ([]Server, error) {
	if !client.Valid() {
		return nil, invalid(fmt.Sprintf("the client %q is not supported", client), "Use claude-code or cursor.")
	}
	if command == "" {
		return nil, invalid("the atomyx-mcp command path is empty", "Pass the path of the atomyx-mcp binary.")
	}
	distinct := make([]Target, 0, len(targets))
	seen := make(map[Target]bool, len(targets))
	for _, t := range targets {
		if t.Platform == "" || t.ID == "" {
			return nil, invalid("a device target needs both a platform and an id", "Name each device as <platform>:<id>.")
		}
		if !seen[t] {
			seen[t] = true
			distinct = append(distinct, t)
		}
	}
	names := serverNames(distinct)
	servers := make([]Server, len(distinct))
	for i, t := range distinct {
		servers[i] = Server{
			Name:    names[i],
			Command: command,
			Args:    []string{"--platform", t.Platform, "--device", t.ID},
		}
		if client == ClientClaudeCode {
			servers[i].Type = "stdio"
		}
	}
	sort.Slice(servers, func(i, j int) bool { return servers[i].Name < servers[j].Name })
	return servers, nil
}

// ServerName is the entry name for one device: atomyx-<platform>-<short
// id>, where the short id is the last shortLen letters and digits of
// the device id, lower-cased.
func ServerName(t Target, shortLen int) string {
	return namePrefix + strings.ToLower(t.Platform) + "-" + shortID(t.ID, shortLen)
}

// serverNames names every target with the shortest shared suffix length
// that keeps all names distinct, so a name stays stable as long as the
// device set has no collision.
func serverNames(targets []Target) []string {
	for n := minShortIDLength; ; n++ {
		names := make([]string, len(targets))
		unique := make(map[string]bool, len(targets))
		for i, t := range targets {
			names[i] = ServerName(t, n)
			unique[names[i]] = true
		}
		if len(unique) == len(names) || n >= maxShortIDLength {
			return names
		}
	}
}

func shortID(id string, n int) string {
	var b strings.Builder
	for _, r := range strings.ToLower(id) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	s := b.String()
	if len(s) > n {
		s = s[len(s)-n:]
	}
	return s
}

// Merge returns the client file content with servers added to its
// server table. Entries the file already holds under another name keep
// their content, entries under the same name as a new one are
// replaced, and keys outside the server table are kept. An existing
// entry whose name starts with atomyx- and whose arguments bind a
// device that a new entry also binds is dropped first, because a device
// that gets a longer name must not stay driven by a second server.
// Entries without that prefix are never touched. An empty
// existing file is treated as an empty configuration. The output is
// indented JSON with sorted keys and a trailing newline, so merging the
// same servers twice yields identical bytes. It fails with
// INVALID_ARGUMENT when existing is not a JSON object or holds a server
// table that is not an object, and then leaves nothing to write.
func Merge(existing []byte, servers []Server) ([]byte, error) {
	top := map[string]json.RawMessage{}
	if len(bytes.TrimSpace(existing)) > 0 {
		if err := json.Unmarshal(existing, &top); err != nil || top == nil {
			return nil, invalid(
				"the existing MCP configuration is not a JSON object",
				"Fix or remove the file, then run the command again. Nothing was changed.",
			)
		}
	}
	table := map[string]json.RawMessage{}
	if raw, ok := top[serversKey]; ok {
		if err := json.Unmarshal(raw, &table); err != nil || table == nil {
			return nil, invalid(
				fmt.Sprintf("the %q value of the existing MCP configuration is not an object", serversKey),
				"Fix or remove the file, then run the command again. Nothing was changed.",
			)
		}
	}
	dropSupersededEntries(table, servers)
	for _, s := range servers {
		entry, err := encodeServer(s)
		if err != nil {
			return nil, err
		}
		table[s.Name] = entry
	}
	rawTable, err := json.Marshal(table)
	if err != nil {
		return nil, err
	}
	top[serversKey] = rawTable
	return encode(top)
}

// dropSupersededEntries removes the table entries this package owns that
// bind a device the new servers bind too.
func dropSupersededEntries(table map[string]json.RawMessage, servers []Server) {
	bound := make(map[string]bool, len(servers))
	for _, s := range servers {
		bound[bindingOf(s.Args)] = true
	}
	delete(bound, "")
	for name, raw := range table {
		if !strings.HasPrefix(name, namePrefix) {
			continue
		}
		var entry serverJSON
		if err := json.Unmarshal(raw, &entry); err != nil {
			continue
		}
		if bound[bindingOf(entry.Args)] {
			delete(table, name)
		}
	}
}

// bindingOf is the platform and device an argument list binds, or an
// empty string when it binds neither.
func bindingOf(args []string) string {
	var platform, device string
	for i := 0; i+1 < len(args); i++ {
		switch args[i] {
		case "--platform":
			platform = args[i+1]
		case "--device":
			device = args[i+1]
		}
	}
	if device == "" {
		return ""
	}
	return platform + "\x00" + device
}

// Document renders servers as a stand-alone client file, the same as
// merging them into an empty one.
func Document(servers []Server) ([]byte, error) {
	return Merge(nil, servers)
}

type serverJSON struct {
	Type    string   `json:"type,omitempty"`
	Command string   `json:"command"`
	Args    []string `json:"args"`
}

func encodeServer(s Server) (json.RawMessage, error) {
	return json.Marshal(serverJSON{Type: s.Type, Command: s.Command, Args: s.Args})
}

func encode(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func invalid(message, remedy string) error {
	return diag.New(diag.CodeInvalidArgument, message, remedy, nil)
}
