//go:build linux || darwin

// Package runner (rlimit_posix.go) turns the requested resource limits
// into a command line that applies them INSIDE THE CHILD.
//
// Why a shell wrapper instead of setrlimit(2): Go's os/exec exposes no
// pre-exec hook, so the only way to call setrlimit from Go is to call
// it on the CURRENT process — and the current process here is the
// long-running analysis service. Doing that permanently caps the
// daemon (a 25s RLIMIT_CPU eventually SIGXCPU-kills it, a 1 GiB
// RLIMIT_AS makes it OOM, RLIMIT_NOFILE=256 throttles an HTTP server),
// while the child merely inherits the damage. That was the behaviour
// this file used to have; see AUD-11.
//
// The wrapper runs `sh -c '<ulimit …>; exec "$0" "$@"'` instead. The
// shell sets the limits for itself, then execs the target, so the
// limits are in force for exactly the process we want and the parent
// is untouched. Every ulimit is checked: a limit that cannot be set
// aborts the run rather than leaving an unbounded child behind.
//
// "Cannot be set" is two different failures and they are reported
// separately (AUD-25). Before setting a limit the wrapper probes
// whether the shell has the option at all; a shell that does not know
// `ulimit -u` exits with limitUnsupportedExit, and one that knows it
// but rejects the value exits with limitSetupFailedExit. Conflating
// them told an operator on Debian to go looking for a bad RLIMIT_NPROC
// value when the answer was "/bin/sh is dash".
package runner

import (
	"fmt"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"syscall"
)

// configureProcessGroup puts the child in its own session, and therefore
// its own process group, disjoint from the daemon's.
//
// This is not cosmetic. The child runs AI-generated code; if it ever
// needs to be killed as a group (`kill -- -<pgid>`), sharing the
// daemon's pgid would make that kill reach the analysis service itself.
// A separate session also keeps the child off the parent's controlling
// terminal.
//
// Applied unconditionally, including when no limits were requested.
func configureProcessGroup(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setsid = true
}

// prepareArgv rewrites argv to run under a POSIX sh wrapper that
// applies limits, then execs the original command.
//
// When no limits are requested argv is returned unchanged, so the
// common case pays no shell and needs no `sh` on PATH.
//
// The unenforced subset is always empty: POSIX can always enforce, and
// a limit that the kernel or the shell refuses aborts the child
// instead of being dropped.
func (r *Runner) prepareArgv(argv []string, l Limits) ([]string, Limits, error) {
	if l.IsZero() {
		return argv, Limits{}, nil
	}

	// Consistency guard. The declaration and the enforcement path share
	// limitSupport(); reaching this means the two were disconnected — this
	// build declares a cap unsupported but would still apply it. Fail closed
	// rather than hand the caller a child whose caps contradict the
	// published declaration.
	if un := unenforceableLimits(l); !un.IsZero() {
		return nil, Limits{}, fmt.Errorf("%w: %s declared unsupported on %s",
			ErrLimitsUnsupported, un.Describe(), runtime.GOOS)
	}

	// argv[0] becomes $0 and the rest become $@, which is exactly the
	// shape `exec "$0" "$@"` needs to re-run the original command
	// without any quoting round-trip through the shell.
	wrapped := append([]string{"sh", "-c", limitScript(l), argv[0]}, argv[1:]...)
	return wrapped, Limits{}, nil
}

// attachProcessLimits is a no-op on POSIX.
//
// Nothing is left for the parent to do after Start: the limits were
// already applied inside the child by the shell wrapper, before it
// exec'd the target. That is the entire point of the wrapper — see the
// package comment and AUD-11.
func attachProcessLimits(*exec.Cmd, Limits, bool) (Limits, func(), error) {
	return Limits{}, func() {}, nil
}

// limitScript renders the sh snippet that applies l and then execs the
// target. Exported behaviour (for tests) is the exact text below.
//
// Every requested limit costs two ulimit calls: a capability probe,
// then the set. The probe is not defensive padding — `ulimit -u` is
// genuinely missing from dash, which is /bin/sh on Debian and Ubuntu
// (AUD-25). Without it the failure surfaced as "cannot set
// RLIMIT_NPROC", which reads like a bad value.
func limitScript(l Limits) string {
	var b strings.Builder

	// emit sets one limit, after checking the shell can express it.
	//
	// Both branches write to stderr and abort: silently continuing after
	// a rejected ulimit is the exact failure mode AUD-11 is about — the
	// caller believes the child is capped when it is not.
	//
	// The probe queries with no value and discards the output. A shell
	// that does not have the option fails here, before the target runs.
	emit := func(flag, value, name string) {
		fmt.Fprintf(&b, "ulimit -%s >/dev/null 2>&1 || { echo '%s%s' >&2; exit %d; }\n",
			flag, limitUnsupportedMarker, name, limitUnsupportedExit)
		fmt.Fprintf(&b, "ulimit -%s %s || { echo '%s%s' >&2; exit %d; }\n",
			flag, value, limitSetupMarker, name, limitSetupFailedExit)
	}

	if l.CPUSeconds > 0 {
		emit("t", strconv.Itoa(l.CPUSeconds), "RLIMIT_CPU")
	}
	if l.MemoryBytes > 0 {
		// ulimit -v takes KiB. Round UP: 0 means "unlimited" to the
		// shell, so a tiny non-zero request must never truncate to 0.
		emit("v", strconv.FormatInt(toKiB(l.MemoryBytes), 10), "RLIMIT_AS")
	}
	if l.OpenFiles > 0 {
		emit("n", strconv.Itoa(l.OpenFiles), "RLIMIT_NOFILE")
	}
	if l.NumProcs > 0 {
		// `ulimit -u` is the one this file cannot take for granted.
		// Verified against the shells it actually runs under:
		//
		//	bash  ✅   busybox ash (Alpine)  ✅   dash (Debian/Ubuntu /bin/sh)  ❌
		//
		// The probe above turns that ❌ into ErrLimitsUnsupported naming
		// RLIMIT_NPROC. The production composition root does not set
		// NumProcs and the runtime image is Alpine, so this is a
		// landmine for a Debian-based deployment, not a live problem.
		emit("u", strconv.Itoa(l.NumProcs), "RLIMIT_NPROC")
	}
	if l.FileSize > 0 {
		// ulimit -f takes 512-byte blocks, rounded up for the same
		// reason as -v.
		emit("f", strconv.FormatInt(toBlocks512(l.FileSize), 10), "RLIMIT_FSIZE")
	}

	b.WriteString("exec \"$0\" \"$@\"\n")
	return b.String()
}

// toKiB converts a byte count to KiB, rounding up so that a non-zero
// request never becomes 0 (which the shell reads as "unlimited").
func toKiB(bytes int64) int64 {
	return (bytes + 1023) / 1024
}

// toBlocks512 converts a byte count to 512-byte blocks, rounding up.
func toBlocks512(bytes int64) int64 {
	return (bytes + 511) / 512
}

// limitSupport is the single fact behind the declaration and the runtime
// refusal (E-V39-3): prepareArgv computes what it must refuse from this
// table, and limitCapabilities() publishes it as data.
//
// POSIX can express all five caps, so none is declared unsupported. The one
// entry that is not a plain "supported" is RLIMIT_NPROC: `ulimit -u` is
// missing from dash, so the cap is enforced only under a shell that has it.
// That is discovered inside the child, after the pre-start decision, so
// prepareArgv must accept the request; the wrapper fails closed when the
// shell cannot express it.
func limitSupport() []limitSupportEntry {
	return []limitSupportEntry{
		{
			name:    CapabilityCPUSeconds,
			support: SupportSupported,
			detail:  "RLIMIT_CPU set inside the child by the sh wrapper",
		},
		{
			name:    CapabilityMemory,
			support: SupportSupported,
			detail:  "RLIMIT_AS set inside the child by the sh wrapper",
		},
		{
			name:    CapabilityOpenFiles,
			support: SupportSupported,
			detail:  "RLIMIT_NOFILE set inside the child by the sh wrapper",
		},
		{
			name:    CapabilityFileSize,
			support: SupportSupported,
			detail:  "RLIMIT_FSIZE set inside the child by the sh wrapper",
		},
		{
			name:    CapabilityProcessCount,
			support: SupportConditional,
			detail: "RLIMIT_NPROC needs a shell with `ulimit -u` (bash / busybox ash have it, " +
				"dash — Debian/Ubuntu /bin/sh — does not); a shell without it fails closed " +
				"with ErrLimitsUnsupported",
		},
	}
}

// platformCapabilities is this platform's declaration.
//
// The three unsupported properties are constants, not "not implemented
// yet": each needs a kernel facility this package does not use (network
// namespaces, chroot/CAP_SYS_ADMIN, seccomp-bpf), so a caller that depends
// on one must not run here. The limit entries are rendered from
// limitSupport(), the same table the refusal reads.
func platformCapabilities() []Capability {
	caps := []Capability{
		{
			Name:    CapabilityNetwork,
			Support: SupportUnsupported,
			Detail:  "no network namespace and no egress rule is applied: the child inherits the daemon's network access",
		},
		{
			Name:    CapabilityFilesystemChroot,
			Support: SupportUnsupported,
			Detail:  "no chroot or mount namespace (would need CAP_SYS_ADMIN): the child sees the daemon's filesystem",
		},
		{
			Name:    CapabilitySyscallFilter,
			Support: SupportUnsupported,
			Detail:  "no seccomp-bpf / eBPF filter: system calls are not filtered",
		},
		{
			Name:    CapabilityTimeout,
			Support: SupportSupported,
			Detail:  "wall-clock deadline via context cancellation; the child is killed when it expires",
		},
		{
			Name:    CapabilityProcessGroup,
			Support: SupportSupported,
			Detail:  "Setsid puts the child in its own session and process group, disjoint from the daemon's",
		},
	}
	return append(caps, limitCapabilities()...)
}
