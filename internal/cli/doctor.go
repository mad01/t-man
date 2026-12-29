package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"time"

	tman "github.com/mad01/t-man"
	"github.com/mad01/t-man/internal/agentdoc/agentcli"
	"github.com/mad01/t-man/internal/doctor"
	"github.com/mad01/t-man/internal/platform/launchd"
)

// launchctlTimeout bounds doctor's one launchctl call: a diagnostic that
// hangs is worse than one that fails.
const launchctlTimeout = 5 * time.Second

// exitConfig is the exit status launchd keeps for a job stuck after its
// binary was replaced (operating.md, "spawn scheduled").
const exitConfig = "78"

func init() {
	rootCmd.AddCommand(
		agentcli.DoctorCommand(tman.Facts(), func(ctx context.Context) []doctor.Check {
			in := doctorInput{
				version:  GetVersion(),
				services: launchd.NewManager(GetVersion(), !daemonMode),
				noState:  noStateReason(daemonMode, os.Geteuid()),
				command:  "sudo t-man --daemon",
			}
			if !daemonMode {
				in.command = "t-man"
				in.daemons = launchd.NewManager(GetVersion(), false)
			}
			return doctorChecks(ctx, in)
		}),
	)
}

// inspector is the read-only side of the launchd manager. doctor gets
// nothing else, so no check can load, unload or write a service.
type inspector interface {
	Inspect() (launchd.Inspection, error)
	Loaded(ctx context.Context) (map[string]launchd.ServiceStatus, error)
}

// doctorInput is what one doctor run looks at.
type doctorInput struct {
	version  string
	services inspector // the agents, or the daemons under --daemon
	daemons  inspector // the system daemons beside the agents; nil under --daemon
	command  string    // how the fixes doctor names spell t-man in this mode
	noState  string    // why launchd's answer would be about another domain; "" when it is not
}

// noStateReason says why launchctl would list another domain than the
// plists come from: it answers for the user who asks.
func noStateReason(daemon bool, euid int) string {
	switch {
	case daemon && euid != 0:
		return "daemon state needs root; run 'sudo t-man --daemon doctor'"
	case !daemon && euid == 0:
		return "root cannot see your agents; run doctor without sudo"
	default:
		return ""
	}
}

// doctorChecks reads the plists and launchd's job list once and returns the
// checks over them.
func doctorChecks(ctx context.Context, in doctorInput) []doctor.Check {
	ctx, cancel := context.WithTimeout(ctx, launchctlTimeout)
	defer cancel()
	loaded, loadedErr := in.services.Loaded(ctx)
	insp, inspErr := in.services.Inspect()

	state := func(run func() error) func() error {
		return func() error {
			switch {
			case in.noState != "":
				return doctor.Skip(in.noState)
			case loadedErr != nil:
				return doctor.Skip("skipped: launchctl-answers says why")
			case inspErr != nil:
				return doctor.Skip("skipped: plist-dir-readable says why")
			}
			return run()
		}
	}
	checks := []doctor.Check{
		check("version", func() error { return doctor.Skip(in.version) }),
		check("launchctl-answers", func() error { return loadedErr }),
		check("plist-dir-readable", func() error { return checkPlistDir(insp, inspErr) }),
		check("plists-parse", func() error { return listed("cannot be used", insp.Broken) }),
		check("hashes-read", func() error { return checkHashes(insp.Services) }),
		check("services-loaded", state(func() error {
			return checkLoaded(in.command, insp.Services, loaded)
		})),
		check("services-running", state(func() error {
			return checkRunning(in.command, insp.Services, loaded)
		})),
	}
	if in.daemons != nil {
		checks = append(checks, check("system-daemons", func() error {
			return checkDaemons(in.daemons)
		}))
	}
	return checks
}

func check(name string, run func() error) doctor.Check {
	return doctor.Check{Name: name, Run: func(context.Context) error { return run() }}
}

// checkPlistDir fails on a missing directory too: add writes into it and
// does not create it.
func checkPlistDir(insp launchd.Inspection, err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%s does not exist, so add cannot write there; create it with mkdir -p",
			insp.Dir)
	}
	if err != nil {
		return err
	}
	if len(insp.Unreadable) > 0 {
		return doctor.Skip("cannot read " + strings.Join(insp.Unreadable, ", "))
	}
	return nil
}

func checkHashes(services []launchd.InspectedService) error {
	var bad, edited []string
	for _, svc := range services {
		switch {
		case svc.HashErr != nil:
			bad = append(bad, fmt.Sprintf("%s: %v", svc.Definition.Name, svc.HashErr))
		case svc.Edited:
			edited = append(edited, svc.Definition.Name)
		}
	}
	if len(bad) > 0 {
		return listed("have no readable hash; the next add writes one", bad)
	}
	if len(edited) > 0 {
		return doctor.Skip("changed since t-man wrote them: " + strings.Join(edited, ", "))
	}
	return nil
}

func checkLoaded(
	command string,
	services []launchd.InspectedService,
	loaded map[string]launchd.ServiceStatus,
) error {
	var missing []string
	for _, svc := range services {
		name := svc.Definition.Name
		if _, ok := loaded[name]; !ok {
			missing = append(
				missing,
				fmt.Sprintf("%s: load it with '%s restart %s'", name, command, name),
			)
		}
	}
	return listed("are defined but not loaded", missing)
}

// checkRunning reports long-lived services launchd has no process for. A
// scheduled job is idle between runs, and a service that is not loaded is
// checkLoaded's to report.
func checkRunning(
	command string,
	services []launchd.InspectedService,
	loaded map[string]launchd.ServiceStatus,
) error {
	var down []string
	for _, svc := range services {
		name := svc.Definition.Name
		st, ok := loaded[name]
		if !ok || !svc.Definition.KeepAlive || st.PID != "-" {
			continue
		}
		next := fmt.Sprintf("read '%s logs %s --stderr'", command, name)
		if st.Status == exitConfig {
			next = fmt.Sprintf("re-register it with '%s restart %s'", command, name)
		}
		down = append(down, fmt.Sprintf("%s: last exit code %s; %s", name, st.Status, next))
	}
	return listed("should be running and are not", down)
}

// checkDaemons looks at the system plists an ordinary user can read. Whether
// launchd has them loaded takes root to ask, so that stays a note.
func checkDaemons(daemons inspector) error {
	insp, err := daemons.Inspect()
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	const rest = "for the rest run 'sudo t-man --daemon doctor'"
	if err != nil {
		return doctor.Skip(fmt.Sprintf("cannot read %s; %s", insp.Dir, rest))
	}
	if len(insp.Broken) > 0 {
		return listed("cannot be used", insp.Broken)
	}
	if len(insp.Services) == 0 && len(insp.Unreadable) == 0 {
		return nil
	}
	return doctor.Skip(fmt.Sprintf("%d defined, %d plists not readable without root; %s",
		len(insp.Services), len(insp.Unreadable), rest))
}

// listed returns an error naming every item, or nil when there are none.
func listed(what string, items []string) error {
	if len(items) == 0 {
		return nil
	}
	return fmt.Errorf("%d %s:\n  - %s", len(items), what, strings.Join(items, "\n  - "))
}
