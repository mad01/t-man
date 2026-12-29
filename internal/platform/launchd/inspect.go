package launchd

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/mad01/t-man/internal/service"
)

// Inspection is what one plist directory holds, as far as t-man manages it.
type Inspection struct {
	Dir      string
	Services []InspectedService
	// Broken lists the plists t-man wrote that it can no longer use, one
	// "<file>: <reason>" each.
	Broken []string
	// Unreadable lists the plists this user may not read, so whether t-man
	// manages them is unknown.
	Unreadable []string
}

// InspectedService is one managed service and what its hash metadata says.
type InspectedService struct {
	Definition *service.Definition
	// HashErr is set when the plist records no usable hash. A serviceman
	// plist never has one, so there it stays nil.
	HashErr error
	// Edited reports a definition that no longer hashes to the recorded
	// value: the plist was edited by hand, or another build wrote it.
	Edited bool
}

// Inspect reads every plist in the manager's directory without changing
// anything or calling launchctl. Unlike List it reports what it could not
// use instead of skipping it. The error covers the directory itself.
func (m *Manager) Inspect() (Inspection, error) {
	dir, err := m.getPlistDir()
	if err != nil {
		return Inspection{}, err
	}
	insp := Inspection{Dir: dir}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return insp, err
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || filepath.Ext(name) != ".plist" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			insp.Unreadable = append(insp.Unreadable, name)
			continue
		}
		svc, managed, err := m.inspectPlist(name, data)
		switch {
		case !managed:
		case err != nil:
			insp.Broken = append(insp.Broken, fmt.Sprintf("%s: %v", name, err))
		default:
			insp.Services = append(insp.Services, svc)
		}
	}
	return insp, nil
}

// inspectPlist reads one plist. managed is false for a plist that is
// somebody else's, whatever its shape.
func (m *Manager) inspectPlist(
	name string,
	data []byte,
) (svc InspectedService, managed bool, err error) {
	ours, err := IsManagedByTMan(data)
	if err != nil {
		// Too damaged to ask for its metadata; the text still says whose it was.
		if HasMarkerComment(data) || bytes.Contains(data, []byte("<key>TManMetadata</key>")) {
			return svc, true, err
		}
		return svc, false, nil
	}
	if !ours && !IsServicemanPlist(data) {
		return svc, false, nil
	}
	parsed, err := ParsePlist(data)
	if err != nil {
		return svc, true, err
	}
	if parsed.Label+".plist" != name {
		return svc, true, fmt.Errorf(
			"its Label is %q, but t-man finds a service by its file name", parsed.Label)
	}
	if len(parsed.ProgramArguments) == 0 {
		return svc, true, errors.New("it has no ProgramArguments, so there is nothing to run")
	}
	svc.Definition = m.plistToDefinition(parsed)
	if ours {
		svc.Edited, svc.HashErr = checkStoredHash(parsed.TManMetadata.Hash, svc.Definition)
	}
	return svc, true, nil
}

// checkStoredHash compares the recorded hash with the definition read back
// from the same plist (docs/adr/0001).
func checkStoredHash(stored string, def *service.Definition) (edited bool, err error) {
	if stored == "" {
		return false, errors.New("TManMetadata has no Hash")
	}
	if _, err := hex.DecodeString(stored); err != nil {
		return false, fmt.Errorf("TManMetadata.Hash is not a hash: %w", err)
	}
	current, err := def.Hash()
	if err != nil {
		return false, err
	}
	return current != stored, nil
}

// Loaded returns every job launchd has loaded in this user's domain, keyed
// by label, from one `launchctl list` call. Run as root it is the system
// domain. ServiceStatus.Status holds the last exit code.
func (m *Manager) Loaded(ctx context.Context) (map[string]ServiceStatus, error) {
	statuses, err := m.launchctl.List(ctx)
	if err != nil {
		return nil, err
	}
	loaded := make(map[string]ServiceStatus, len(statuses))
	for _, st := range statuses {
		loaded[st.Label] = st
	}
	return loaded, nil
}
