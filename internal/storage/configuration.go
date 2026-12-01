package storage

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"regexp"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/cockroachdb/errors"
	"ramos/internal/connection"
	"ramos/internal/preference"
)

const MaxConfigurationBytes = 8 << 20
const MaxConfigurationConnections = 5000

type ConfigurationDocument struct {
	Format      string             `json:"format"`
	Version     int                `json:"version"`
	ExportedAt  string             `json:"exportedAt"`
	Connections []connection.Input `json:"connections"`
	Preferences *preference.Values `json:"preferences,omitempty"`
}
type ImportRow struct {
	Profile         connection.Input    `json:"profile"`
	ExistingProfile *connection.Input   `json:"existingProfile,omitempty"`
	ID              string              `json:"id"`
	Name            string              `json:"name"`
	Protocol        connection.Protocol `json:"protocol"`
	Address         string              `json:"address"`
	Group           string              `json:"group"`
	JumpName        string              `json:"jumpName"`
	Conflict        string              `json:"conflict"`
	ExistingID      string              `json:"existingID"`
	ExistingName    string              `json:"existingName"`
	ExistingAddress string              `json:"existingAddress"`
	CanReplace      bool                `json:"canReplace"`
}
type ImportChoice struct {
	ID     string `json:"id"`
	Action string `json:"action"`
}
type ImportCounts struct {
	Added    int `json:"added"`
	Replaced int `json:"replaced"`
	Skipped  int `json:"skipped"`
}

func EncodeConfiguration(state ConfigurationState) ([]byte, error) {
	d := ConfigurationDocument{Format: "ramos-config", Version: 1, ExportedAt: time.Now().UTC().Format(time.RFC3339Nano), Connections: make([]connection.Input, 0, len(state.Connections)), Preferences: &state.Preferences.Values}
	for _, p := range state.Connections {
		d.Connections = append(d.Connections, p.Input)
	}
	if _, err := validateConnections(d.Connections); err != nil {
		return nil, err
	}
	if err := d.Preferences.Validate(); err != nil {
		return nil, err
	}
	raw, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return nil, err
	}
	if len(raw)+1 > MaxConfigurationBytes {
		return nil, errors.New("The exported configuration exceeds the 8 MiB limit")
	}
	return append(raw, '\n'), nil
}

func DecodeConfiguration(r io.Reader) (ConfigurationDocument, error) {
	var doc ConfigurationDocument
	data, err := io.ReadAll(io.LimitReader(r, MaxConfigurationBytes+1))
	if err != nil {
		return doc, errors.New("Cannot read the configuration file")
	}
	if len(data) > MaxConfigurationBytes {
		return doc, errors.New("The configuration file exceeds the 8 MiB limit")
	}
	if !utf8.Valid(data) {
		return doc, errors.New("The configuration file must be UTF-8 encoded")
	}
	decoder := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(&doc); err != nil {
		return doc, errors.New("The configuration format is invalid or contains unsupported fields; select a JSON configuration exported by Ramos")
	}
	var trailing any
	if decoder.Decode(&trailing) != io.EOF {
		return doc, errors.New("The configuration file contains trailing content")
	}
	// fleetdeck-config and xterm-deck-config are pre-rename export tags; older backups stay importable.
	if (doc.Format != "ramos-config" && doc.Format != "fleetdeck-config" && doc.Format != "xterm-deck-config") || doc.Version != 1 {
		return doc, errors.New("The configuration file type or version is not supported")
	}
	if doc.Connections == nil {
		return doc, errors.New("The configuration file is missing the session list")
	}
	if doc.Connections, err = validateConnections(doc.Connections); err != nil {
		return doc, err
	}
	if doc.Preferences != nil {
		if err = doc.Preferences.Validate(); err != nil {
			return doc, err
		}
	}
	return doc, nil
}

var configurationID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,80}$`)

func validateConnections(inputs []connection.Input) ([]connection.Input, error) {
	if len(inputs) > MaxConfigurationConnections {
		return nil, errors.New("The configuration exceeds the 5000-session limit")
	}
	result := make([]connection.Input, len(inputs))
	byID := map[string]connection.Input{}
	for i, p := range inputs {
		if !configurationID.MatchString(p.ID) {
			return nil, errors.New("Invalid session ID")
		}
		if _, ok := byID[p.ID]; ok {
			return nil, errors.New("The configuration contains duplicate session IDs")
		}
		n, err := connection.Normalize(p)
		if err != nil {
			return nil, errors.Wrapf(err, "Session %d is invalid", i+1)
		}
		result[i] = n
		byID[n.ID] = n
	}
	for _, p := range result {
		seen := map[string]bool{p.ID: true}
		id := p.JumpProfileID
		for level := 1; id != ""; level++ {
			if seen[id] {
				return nil, errors.New("The jump relationships contain a cycle")
			}
			seen[id] = true
			if level > 4 {
				return nil, errors.New("The jump chain exceeds 4 hops")
			}
			hop, ok := byID[id]
			if !ok || hop.Protocol != connection.SSH {
				return nil, errors.New("A jump reference is missing or is not an SSH session; select the required jumps as well")
			}
			id = hop.JumpProfileID
		}
	}
	return result, nil
}

func displayAddress(p connection.Input) string {
	if p.Protocol == connection.Serial {
		return p.Host
	}
	return net.JoinHostPort(p.Host, strconv.Itoa(p.Port))
}

func PreviewConfiguration(doc ConfigurationDocument, current ConfigurationState) []ImportRow {
	byID := map[string]connection.Profile{}
	names := map[string][]connection.Profile{}
	sources := map[string]connection.Input{}
	importNames := map[string]int{}
	for _, p := range current.Connections {
		byID[p.ID] = p
		key := p.Group + "\x00" + p.Name
		names[key] = append(names[key], p)
	}
	for _, p := range doc.Connections {
		sources[p.ID] = p
		importNames[p.Group+"\x00"+p.Name]++
	}
	rows := make([]ImportRow, 0, len(doc.Connections))
	for _, p := range doc.Connections {
		row := ImportRow{Profile: p, ID: p.ID, Name: p.Name, Protocol: p.Protocol, Address: displayAddress(p), Group: p.Group, JumpName: sources[p.JumpProfileID].Name}
		existing, ok := byID[p.ID]
		if ok {
			row.Conflict = "Same ID"
		} else {
			matches := names[p.Group+"\x00"+p.Name]
			if len(matches) == 1 {
				existing = matches[0]
				ok = true
				row.Conflict = "Same name in group"
			} else if len(matches) > 1 {
				row.Conflict = "Multiple sessions with the same name in group"
			}
		}
		if ok {
			row.ExistingProfile = &existing.Input
			row.ExistingID = existing.ID
			row.ExistingName = existing.Name
			row.ExistingAddress = string(existing.Protocol) + " · " + displayAddress(existing.Input)
			row.CanReplace = true
		}
		if row.Conflict == "" && importNames[p.Group+"\x00"+p.Name] > 1 {
			row.Conflict = "Same name in group within the file"
		}
		rows = append(rows, row)
	}
	return rows
}

// BuildImport resolves IDs in two passes so copied jump chains refer to the
// copied hops. A skipped conflicting hop refers only to its reviewed local match.
func BuildImport(doc ConfigurationDocument, current ConfigurationState, choices []ImportChoice, includePreferences bool) (ConfigurationState, ImportCounts, []string, error) {
	counts := ImportCounts{}
	next := ConfigurationState{Connections: append([]connection.Profile(nil), current.Connections...), Preferences: current.Preferences, Credentials: map[string]CredentialRecord{}}
	for id, c := range current.Credentials {
		next.Credentials[id] = c
	}
	actions := map[string]string{}
	rows := PreviewConfiguration(doc, current)
	for _, choice := range choices {
		if _, ok := actions[choice.ID]; ok {
			return next, counts, nil, errors.New("The import selection contains duplicates")
		}
		actions[choice.ID] = choice.Action
	}
	if len(actions) != len(rows) {
		return next, counts, nil, errors.New("The import selection is incomplete; preview again")
	}
	mapped := map[string]string{}
	replacements := map[string]bool{}
	used := map[string]bool{}
	for _, p := range current.Connections {
		used[p.ID] = true
	}
	for _, row := range rows {
		action := actions[row.ID]
		switch action {
		case "skip":
			counts.Skipped++
			if row.ExistingID != "" {
				mapped[row.ID] = row.ExistingID
			}
		case "replace":
			if !row.CanReplace || replacements[row.ExistingID] {
				return next, counts, nil, errors.New("The replacement target is not unique; choose to keep both or skip")
			}
			mapped[row.ID] = row.ExistingID
			replacements[row.ExistingID] = true
			counts.Replaced++
		case "add", "copy":
			if action == "add" && row.Conflict != "" {
				return next, counts, nil, errors.New("Conflicting sessions need an explicit action")
			}
			id := row.ID
			if action == "copy" || used[id] {
				var err error
				id, err = newConfigurationID()
				if err != nil {
					return next, counts, nil, err
				}
			}
			mapped[row.ID] = id
			used[id] = true
			counts.Added++
		default:
			return next, counts, nil, errors.New("Invalid import action")
		}
	}
	if counts.Added+counts.Replaced == 0 && !includePreferences {
		return next, counts, nil, errors.New("No configuration was selected for import")
	}
	names := map[string]bool{}
	for _, p := range current.Connections {
		names[p.Group+"\x00"+p.Name] = true
	}
	changed := []string{}
	for _, input := range doc.Connections {
		action := actions[input.ID]
		if action == "skip" {
			continue
		}
		sourceID := input.ID
		input.ID = mapped[sourceID]
		if input.JumpProfileID != "" {
			id, ok := mapped[input.JumpProfileID]
			if !ok {
				return next, counts, nil, errors.New("The selected sessions depend on skipped jumps; select them as well")
			}
			input.JumpProfileID = id
		}
		if action == "copy" {
			base := []rune(input.Name)
			if len(base) > 62 {
				base = base[:62]
			}
			for i := 1; ; i++ {
				input.Name = string(base) + " (imported " + strconv.Itoa(i) + ")"
				if !names[input.Group+"\x00"+input.Name] {
					break
				}
			}
		}
		names[input.Group+"\x00"+input.Name] = true
		profile := connection.Profile{Input: input, UpdatedAt: time.Now().UTC().Format(time.RFC3339Nano)}
		if action == "replace" {
			for i, p := range next.Connections {
				if p.ID == input.ID {
					next.Connections[i] = profile
					break
				}
			}
		} else {
			next.Connections = append(next.Connections, profile)
		}
		// A portable file cannot authorize reuse of a local secret, even if the
		// imported destination happens to match. Skipped profiles retain credentials.
		delete(next.Credentials, input.ID)
		changed = append(changed, input.ID)
	}
	if includePreferences {
		if doc.Preferences == nil {
			return next, counts, nil, errors.New("The file does not contain application settings")
		}
		next.Preferences.Values = *doc.Preferences
	}
	if err := validateState(next); err != nil {
		return next, counts, nil, err
	}
	return next, counts, changed, nil
}

func ValidateRestore(state *ConfigurationState) error {
	if err := validateState(*state); err != nil {
		return err
	}
	for i, p := range state.Connections {
		normalized, err := connection.Normalize(p.Input)
		if err != nil {
			return err
		}
		state.Connections[i].Input = normalized
	}
	return nil
}
