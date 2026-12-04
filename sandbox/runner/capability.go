// capability.go — the machine-readable sandbox capability declaration
// (E-V39-3 / I-V39.P3).
//
// runner.go describes the threat model in prose. Prose cannot be read by a
// gate, and it cannot be read by a caller deciding whether this runner may
// be handed a workload that must not reach the network. So the same facts
// are published as data:
//
//	runner.SandboxCapabilities()
//
// Two rules keep the declaration honest:
//
//  1. The entries that map onto a Limits field are DERIVED from
//     limitSupport() — the same table prepareArgv() reads to decide what it
//     must refuse to run. "Declared unsupported" and "refused at run time"
//     are therefore one fact, not two comments that can drift.
//  2. TestCapabilityDeclared pins every entry to a literal expected value
//     per platform, and TestCapabilityDeclarationMatchesRuntime drives
//     prepareArgv() one Limits field at a time and asserts the runtime path
//     agrees with the declaration. Flipping an entry without changing
//     behaviour turns both red.
//
// The three isolation properties this sandbox does NOT provide are declared
// unsupported on every platform. They are not "not implemented yet": each
// needs a kernel facility this package deliberately does not use (network
// namespaces, chroot/CAP_SYS_ADMIN, seccomp-bpf), so a caller that depends
// on one must not run here.
package runner

import "runtime"

// Support is the state of one sandbox property in this build.
//
// It is a string rather than an int so the declaration stays readable in
// JSON and in a failing test message without a lookup table.
type Support string

const (
	// SupportUnsupported means the property is not enforced at all. A
	// caller that depends on it must not run here.
	SupportUnsupported Support = "unsupported"
	// SupportSupported means the property is enforced.
	SupportSupported Support = "supported"
	// SupportPartial means it is enforced with a documented caveat; read
	// the entry's Detail before budgeting on it.
	SupportPartial Support = "partial"
	// SupportConditional means it is enforced only when a condition holds
	// (named in Detail); callers must check the condition themselves.
	SupportConditional Support = "conditional"
)

// Capability names. These are the stable machine-readable identifiers a gate
// or a caller matches on; renaming one is a breaking change.
const (
	// CapabilityTimeout is the wall-clock bound on the child.
	CapabilityTimeout = "timeout"
	// CapabilityMemory is the address-space / committed-memory bound.
	CapabilityMemory = "memory"
	// CapabilityCPUSeconds is the CPU-seconds bound.
	CapabilityCPUSeconds = "cpu_seconds"
	// CapabilityOpenFiles is the open-file-descriptor bound.
	CapabilityOpenFiles = "open_files"
	// CapabilityFileSize is the per-file size bound.
	CapabilityFileSize = "file_size"
	// CapabilityProcessCount is the subprocess-count bound.
	CapabilityProcessCount = "process_count"
	// CapabilityProcessGroup is process-group / process-tree isolation.
	CapabilityProcessGroup = "process_group"
	// CapabilityNetwork is outbound network isolation.
	CapabilityNetwork = "network"
	// CapabilityFilesystemChroot is filesystem chroot / mount isolation.
	CapabilityFilesystemChroot = "filesystem_chroot"
	// CapabilitySyscallFilter is syscall filtering (seccomp-bpf / eBPF).
	CapabilitySyscallFilter = "syscall_filter"
)

// Capability is one entry of the declaration.
type Capability struct {
	// Name is one of the Capability* identifiers.
	Name string `json:"name"`
	// Support is the property's state in this build.
	Support Support `json:"support"`
	// Detail says what is missing, or what the caveat is. Required for
	// anything that is not SupportSupported.
	Detail string `json:"detail,omitempty"`
}

// Declaration is the machine-readable answer to "what does this sandbox
// enforce here".
//
// Platform is runtime.GOOS of the build that produced it, so a consumer
// holding declarations from several builds can tell them apart.
type Declaration struct {
	Platform     string       `json:"platform"`
	Capabilities []Capability `json:"capabilities"`
}

// Get returns the entry for name and whether it was declared. Lookup is
// linear because the table has ten entries and is rebuilt per call.
func (d Declaration) Get(name string) (Capability, bool) {
	for _, c := range d.Capabilities {
		if c.Name == name {
			return c, true
		}
	}
	return Capability{}, false
}

// SandboxCapabilities returns the declaration for this build.
//
// It is cheap and stateless: call it wherever the answer is needed rather
// than snapshotting it at init, so a test can compare it with the runtime
// path in the same build.
func SandboxCapabilities() Declaration {
	return Declaration{
		Platform:     runtime.GOOS,
		Capabilities: platformCapabilities(),
	}
}

// limitSupportEntry is one platform's answer for one Limits field.
type limitSupportEntry struct {
	name    string
	support Support
	detail  string
}

// limitSupport is implemented per platform (rlimit_posix.go /
// rlimit_windows.go). It is the single fact behind both rules above: the
// published declaration and the runtime refusal are rendered from it.
//
// A capability whose Support is SupportUnsupported must be refused by
// prepareArgv(); SupportPartial and SupportConditional are accepted, with
// the caveat in detail.
func limitCapabilities() []Capability {
	specs := limitSupport()
	out := make([]Capability, 0, len(specs))
	for _, s := range specs {
		out = append(out, Capability{Name: s.name, Support: s.support, Detail: s.detail})
	}
	return out
}

// limitSupportState returns the declared state for a capability name. The
// second result is false for a name that has no Limits field (the isolation
// properties), so a caller can tell "not enforced" from "not a limit".
func limitSupportState(name string) (Support, bool) {
	for _, s := range limitSupport() {
		if s.name == name {
			return s.support, true
		}
	}
	return "", false
}

// limitValue is one Limits field paired with the capability name that
// enforces it.
type limitValue struct {
	name  string
	value int64
}

// limitValues returns every field of l with its capability name, zero fields
// included; the caller filters.
func (l Limits) limitValues() []limitValue {
	return []limitValue{
		{CapabilityCPUSeconds, int64(l.CPUSeconds)},
		{CapabilityMemory, l.MemoryBytes},
		{CapabilityOpenFiles, int64(l.OpenFiles)},
		{CapabilityFileSize, l.FileSize},
		{CapabilityProcessCount, int64(l.NumProcs)},
	}
}

// setLimit copies one named capability's field into l. It is the inverse of
// limitValues() and keeps the name->field mapping in one place.
func (l *Limits) setLimit(name string, value int64) {
	switch name {
	case CapabilityCPUSeconds:
		l.CPUSeconds = int(value)
	case CapabilityMemory:
		l.MemoryBytes = value
	case CapabilityOpenFiles:
		l.OpenFiles = int(value)
	case CapabilityFileSize:
		l.FileSize = value
	case CapabilityProcessCount:
		l.NumProcs = int(value)
	}
}

// unenforceableLimits returns the subset of l whose capability this platform
// declares unsupported.
//
// Derived from limitSupport() on purpose: if the declaration and the
// enforcement path were written twice, a capability could be declared
// unsupported while still being applied — the exact failure mode this
// declaration exists to prevent.
func unenforceableLimits(l Limits) Limits {
	var out Limits
	for _, v := range l.limitValues() {
		if v.value == 0 {
			continue
		}
		if state, ok := limitSupportState(v.name); ok && state == SupportUnsupported {
			out.setLimit(v.name, v.value)
		}
	}
	return out
}
