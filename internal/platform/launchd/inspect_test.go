package launchd

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/mad01/t-man/internal/service"
)

func writeRaw(t *testing.T, mgr *Manager, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(mgr.plistDir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestInspect(t *testing.T) {
	const plistHead = `<?xml version="1.0" encoding="UTF-8"?>` + "\n"
	def := func(name string) *service.Definition {
		return &service.Definition{Name: name, Command: "/usr/bin/true", KeepAlive: true}
	}

	tests := []struct {
		name        string
		setup       func(t *testing.T, mgr *Manager)
		wantLabels  []string
		wantBroken  string // substring of the one Broken entry; "" wants none
		wantHashErr string
		wantEdited  bool
	}{
		{
			name: "a plist t-man wrote",
			setup: func(t *testing.T, mgr *Manager) {
				writeManagedPlist(t, mgr, def("svc"))
			},
			wantLabels: []string{"svc"},
		},
		{
			name: "somebody else's plists are left alone, damaged or not",
			setup: func(t *testing.T, mgr *Manager) {
				writeRaw(t, mgr, "com.example.a.plist", plistHead+
					"<plist><dict><key>Label</key><string>x</string></dict></plist>")
				writeRaw(t, mgr, "com.example.b.plist", plistHead+"<plist><dict>")
			},
		},
		{
			name: "a truncated managed plist",
			setup: func(t *testing.T, mgr *Manager) {
				writeRaw(t, mgr, "svc.plist", plistHead+MarkerComment+"\n<plist><dict>")
			},
			wantBroken: "svc.plist: ",
		},
		{
			name: "a renamed plist",
			setup: func(t *testing.T, mgr *Manager) {
				path := writeManagedPlist(t, mgr, def("svc"))
				if err := os.Rename(path, filepath.Join(mgr.plistDir, "other.plist")); err != nil {
					t.Fatal(err)
				}
			},
			wantBroken: `other.plist: its Label is "svc"`,
		},
		{
			name: "a hand-edited command",
			setup: func(t *testing.T, mgr *Manager) {
				edit(t, writeManagedPlist(t, mgr, def("svc")), "/usr/bin/true", "/usr/bin/false")
			},
			wantLabels: []string{"svc"},
			wantEdited: true,
		},
		{
			name: "no recorded hash",
			setup: func(t *testing.T, mgr *Manager) {
				hash, err := def("svc").Hash()
				if err != nil {
					t.Fatal(err)
				}
				edit(t, writeManagedPlist(t, mgr, def("svc")), hash, "")
			},
			wantLabels:  []string{"svc"},
			wantHashErr: "has no Hash",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mgr := newTestManager(t)
			rec := recordLaunchctl(mgr)
			tt.setup(t, mgr)
			insp, err := mgr.Inspect()
			if err != nil {
				t.Fatalf("Inspect() error = %v", err)
			}
			var labels []string
			for _, svc := range insp.Services {
				labels = append(labels, svc.Definition.Name)
				if svc.Edited != tt.wantEdited {
					t.Errorf("Edited = %v, want %v", svc.Edited, tt.wantEdited)
				}
				switch {
				case tt.wantHashErr == "" && svc.HashErr != nil:
					t.Errorf("HashErr = %v, want nil", svc.HashErr)
				case tt.wantHashErr != "" && (svc.HashErr == nil ||
					!strings.Contains(svc.HashErr.Error(), tt.wantHashErr)):
					t.Errorf("HashErr = %v, want %q", svc.HashErr, tt.wantHashErr)
				}
			}
			if !reflect.DeepEqual(labels, tt.wantLabels) {
				t.Errorf("labels = %v, want %v", labels, tt.wantLabels)
			}
			broken := strings.Join(insp.Broken, "\n")
			if (tt.wantBroken == "") != (broken == "") || !strings.Contains(broken, tt.wantBroken) {
				t.Errorf("Broken = %q, want %q", broken, tt.wantBroken)
			}
			if len(rec.calls) != 0 {
				t.Errorf("Inspect called launchctl: %v", rec.calls)
			}
		})
	}
}

func edit(t *testing.T, path, old, replacement string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), old) {
		t.Fatalf("%s does not hold %q", path, old)
	}
	out := strings.ReplaceAll(string(data), old, replacement)
	if err := os.WriteFile(path, []byte(out), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestInspectAdoptedServiceman: a serviceman plist never recorded a hash, so
// its absence is no finding.
func TestInspectAdoptedServiceman(t *testing.T) {
	mgr := newTestManager(t)
	fixture := filepath.Join("../../../testdata/plists/serviceman", "minimal-service.plist")
	data, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParsePlist(data)
	if err != nil {
		t.Fatal(err)
	}
	writeRaw(t, mgr, parsed.Label+".plist", string(data))
	insp, err := mgr.Inspect()
	if err != nil || len(insp.Services) != 1 || insp.Services[0].HashErr != nil {
		t.Fatalf("Inspect() = %+v, %v; want the service with no hash finding", insp, err)
	}
}

func TestInspectMissingDirectory(t *testing.T) {
	mgr := newTestManager(t)
	mgr.plistDir = filepath.Join(mgr.plistDir, "LaunchAgents")
	if _, err := mgr.Inspect(); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Inspect() error = %v, want fs.ErrNotExist", err)
	}
}

func TestLoadedOnlyLists(t *testing.T) {
	mgr := newTestManager(t)
	mgr.launchctl = &LaunchctlClient{
		execCommand: mockExecCommand("PID\tStatus\tLabel\n42\t0\tup\n-\t78\tdown\n", nil),
	}
	loaded, err := mgr.Loaded(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded) != 2 || loaded["up"].PID != "42" || loaded["down"].Status != "78" {
		t.Errorf("Loaded() = %+v", loaded)
	}

	rec := recordLaunchctl(mgr)
	if _, err := mgr.Loaded(context.Background()); err != nil {
		t.Fatal(err)
	}
	if want := [][]string{{"launchctl", "list"}}; !reflect.DeepEqual(rec.calls, want) {
		t.Errorf("launchctl calls = %v, want %v", rec.calls, want)
	}
}
