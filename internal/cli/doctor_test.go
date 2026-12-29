package cli

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"testing"

	tman "github.com/mad01/t-man"
	"github.com/mad01/t-man/internal/doctor"
	"github.com/mad01/t-man/internal/platform/launchd"
	"github.com/mad01/t-man/internal/service"
)

// fakeLaunchd answers doctor from memory, so these tests read no plist
// directory and run no launchctl.
type fakeLaunchd struct {
	insp      launchd.Inspection
	inspErr   error
	loaded    map[string]launchd.ServiceStatus
	loadedErr error
}

func (f fakeLaunchd) Inspect() (launchd.Inspection, error) { return f.insp, f.inspErr }

func (f fakeLaunchd) Loaded(context.Context) (map[string]launchd.ServiceStatus, error) {
	return f.loaded, f.loadedErr
}

func inspected(name string, keepAlive bool) launchd.InspectedService {
	return launchd.InspectedService{
		Definition: &service.Definition{Name: name, KeepAlive: keepAlive},
	}
}

func inspection(services ...launchd.InspectedService) launchd.Inspection {
	return launchd.Inspection{Dir: "/plists", Services: services}
}

func TestDoctorChecks(t *testing.T) {
	up := map[string]launchd.ServiceStatus{"web": {PID: "42", Status: "0"}}
	badHash := inspected("web", true)
	badHash.HashErr = errors.New("TManMetadata has no Hash")
	edited := inspected("web", true)
	edited.Edited = true

	tests := []struct {
		name     string
		in       doctorInput
		want     []string
		wantFail bool
	}{
		{
			name: "healthy",
			in: doctorInput{
				version: "abc1234",
				services: fakeLaunchd{
					insp: inspection(inspected("web", true), inspected("nightly", false)),
					loaded: map[string]launchd.ServiceStatus{
						"web":     {PID: "42", Status: "0"},
						"nightly": {PID: "-", Status: "1"},
					},
				},
				daemons: fakeLaunchd{},
			},
			want: []string{
				"ok version (abc1234)\nok launchctl-answers\nok plist-dir-readable\n" +
					"ok plists-parse\nok hashes-read\nok services-loaded\n" +
					"ok services-running\nok system-daemons\nall checks passed",
			},
		},
		{
			name: "launchctl missing",
			in: doctorInput{services: fakeLaunchd{
				insp: inspection(inspected("web", true)), loadedErr: errors.New("no launchctl"),
			}},
			want: []string{
				"FAIL launchctl-answers: no launchctl",
				"ok services-loaded (skipped", "ok services-running (skipped",
			},
			wantFail: true,
		},
		{
			name: "no plist directory",
			in: doctorInput{
				services: fakeLaunchd{insp: inspection(), inspErr: fs.ErrNotExist},
			},
			want: []string{
				"FAIL plist-dir-readable: /plists does not exist", "ok services-loaded (skipped",
			},
			wantFail: true,
		},
		{
			name: "a broken plist",
			in: doctorInput{services: fakeLaunchd{
				insp: launchd.Inspection{Broken: []string{"web.plist: truncated"}},
			}},
			want:     []string{"FAIL plists-parse: 1 cannot be used:\n  - web.plist: truncated"},
			wantFail: true,
		},
		{
			name:     "no hash",
			in:       doctorInput{services: fakeLaunchd{insp: inspection(badHash), loaded: up}},
			want:     []string{"FAIL hashes-read: ", "web: TManMetadata has no Hash"},
			wantFail: true,
		},
		{
			name: "an edited plist is a note",
			in:   doctorInput{services: fakeLaunchd{insp: inspection(edited), loaded: up}},
			want: []string{"ok hashes-read (changed since t-man wrote them: web)"},
		},
		{
			name: "defined but not loaded",
			in:   doctorInput{services: fakeLaunchd{insp: inspection(inspected("web", true))}},
			want: []string{
				"FAIL services-loaded: 1 are defined but not loaded:",
				"t-man restart web", "ok services-running\n",
			},
			wantFail: true,
		},
		{
			name: "down and wedged services",
			in: doctorInput{services: fakeLaunchd{
				insp: inspection(inspected("web", true), inspected("api", true)),
				loaded: map[string]launchd.ServiceStatus{
					"web": {PID: "-", Status: "1"}, "api": {PID: "-", Status: "78"},
				},
			}},
			want: []string{
				"ok services-loaded\n", "FAIL services-running: 2 should be running",
				"web: last exit code 1; read 't-man logs web --stderr'",
				"api: last exit code 78; re-register it with 't-man restart api'",
			},
			wantFail: true,
		},
		{
			name: "state that belongs to another domain is a note",
			in: doctorInput{
				services: fakeLaunchd{insp: inspection(inspected("web", true))},
				noState:  "daemon state needs root",
			},
			want: []string{
				"ok services-loaded (daemon state needs root)",
				"ok services-running (daemon state needs root)",
			},
		},
		{
			name: "daemons root must check are a note",
			in: doctorInput{
				services: fakeLaunchd{},
				daemons: fakeLaunchd{insp: launchd.Inspection{
					Services:   []launchd.InspectedService{inspected("front", true)},
					Unreadable: []string{"other.plist"},
				}},
			},
			want: []string{
				"ok system-daemons (1 defined, 1 plists not readable without root; " +
					"for the rest run 'sudo t-man --daemon doctor')",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			var out strings.Builder
			tt.in.command = "t-man"
			err := doctor.Run(ctx, &out, tman.Facts(), doctorChecks(ctx, tt.in))
			if (err != nil) != tt.wantFail {
				t.Errorf("doctor error = %v, want failure %v", err, tt.wantFail)
			}
			for _, want := range tt.want {
				if !strings.Contains(out.String(), want) {
					t.Errorf("doctor output lacks %q:\n%s", want, out.String())
				}
			}
		})
	}
}

func TestNoStateReason(t *testing.T) {
	tests := []struct {
		name   string
		daemon bool
		euid   int
		want   string
	}{
		{"agents as the user", false, 501, ""},
		{"daemons as root", true, 0, ""},
		{"daemons as the user", true, 501, "sudo t-man --daemon doctor"},
		{"agents as root", false, 0, "without sudo"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := noStateReason(tt.daemon, tt.euid)
			if (tt.want == "") != (got == "") || !strings.Contains(got, tt.want) {
				t.Errorf("noStateReason() = %q, want %q", got, tt.want)
			}
		})
	}
}
