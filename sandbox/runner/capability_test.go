package runner

import (
	"encoding/json"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// expectedCapabilities is the literal, per-platform truth this build asserts.
//
// The duplication with the declaration is deliberate: expectations computed
// from the same table would move with the table and prove nothing. Writing
// them out is what turns "declared" into "frozen".
func expectedCapabilities() map[string]Support {
	switch runtime.GOOS {
	case "windows":
		return map[string]Support{
			CapabilityTimeout:          SupportSupported,
			CapabilityMemory:           SupportPartial,
			CapabilityCPUSeconds:       SupportPartial,
			CapabilityOpenFiles:        SupportUnsupported,
			CapabilityFileSize:         SupportUnsupported,
			CapabilityProcessCount:     SupportPartial,
			CapabilityProcessGroup:     SupportConditional,
			CapabilityNetwork:          SupportUnsupported,
			CapabilityFilesystemChroot: SupportUnsupported,
			CapabilitySyscallFilter:    SupportUnsupported,
		}
	default:
		// POSIX: limits are applied inside the child by the sh wrapper, so
		// four of the five are hard caps. RLIMIT_NPROC is the exception —
		// it depends on the shell having `ulimit -u` (dash does not), so it
		// is declared conditional and fails closed when the shell lacks it.
		return map[string]Support{
			CapabilityTimeout:          SupportSupported,
			CapabilityMemory:           SupportSupported,
			CapabilityCPUSeconds:       SupportSupported,
			CapabilityOpenFiles:        SupportSupported,
			CapabilityFileSize:         SupportSupported,
			CapabilityProcessCount:     SupportConditional,
			CapabilityProcessGroup:     SupportSupported,
			CapabilityNetwork:          SupportUnsupported,
			CapabilityFilesystemChroot: SupportUnsupported,
			CapabilitySyscallFilter:    SupportUnsupported,
		}
	}
}

// TestCapabilityDeclared pins the declaration value by value, and pins it to
// a literal expectation per platform rather than to whatever the code
// happens to compute.
//
// A declaration that only restates the code cannot catch drift: flip the
// network entry to "supported" and a self-referential assertion stays green.
func TestCapabilityDeclared(t *testing.T) {
	t.Parallel()

	decl := SandboxCapabilities()
	require.Equal(t, runtime.GOOS, decl.Platform,
		"the declaration must name the build it came from")

	// Every entry, exactly once, with an explanation wherever the answer is
	// not a plain "supported".
	got := make(map[string]Support, len(decl.Capabilities))
	for _, c := range decl.Capabilities {
		_, dup := got[c.Name]
		require.False(t, dup, "%s is declared twice", c.Name)
		got[c.Name] = c.Support
		if c.Support != SupportSupported {
			assert.NotEmpty(t, c.Detail,
				"%s: an entry that is not supported must say what is missing", c.Name)
		}
	}
	assert.Equal(t, expectedCapabilities(), got,
		"the declaration must match this platform's behaviour, item by item")

	// The three properties this sandbox does not provide at all. Asserted
	// separately from the map so a platform-level table edit cannot quietly
	// drop one of them, and so the failure message names the consequence.
	for _, name := range []string{
		CapabilityNetwork, CapabilityFilesystemChroot, CapabilitySyscallFilter,
	} {
		c, ok := decl.Get(name)
		require.True(t, ok, "%s must be declared on every platform", name)
		assert.Equal(t, SupportUnsupported, c.Support,
			"%s is not implemented on any platform; declaring it supported would be a lie", name)
		assert.NotEmpty(t, c.Detail, "%s: say which facility is missing", name)
	}

	_, ok := decl.Get("no_such_capability")
	assert.False(t, ok, "an undeclared name must report a miss, not a zero-valued entry")

	// Machine-readable means the shape survives JSON, not just that the
	// values are correct in Go. Gates and callers read the serialized form.
	raw, err := json.Marshal(decl)
	require.NoError(t, err)
	var decoded struct {
		Platform     string       `json:"platform"`
		Capabilities []Capability `json:"capabilities"`
	}
	require.NoError(t, json.Unmarshal(raw, &decoded))
	assert.Equal(t, runtime.GOOS, decoded.Platform)
	assert.Len(t, decoded.Capabilities, len(expectedCapabilities()),
		"a round trip must not lose an entry; JSON is the gate-facing form")
}

// TestCapabilityDeclarationMatchesRuntime is the consistency guard: a
// capability declared unsupported on a Limits field must be refused by
// prepareArgv() — the same pre-start decision Run() makes — and one declared
// supported, partial or conditional must not be.
//
// Without this, the declaration is a typed comment. With it, "declared
// unsupported" and "refused at run time" are one fact, and disconnecting the
// two (hard-coding the refusal list again) turns this red.
func TestCapabilityDeclarationMatchesRuntime(t *testing.T) {
	t.Parallel()

	decl := SandboxCapabilities()
	for _, c := range decl.Capabilities {
		limits, mapped := capabilityLimits(t, c.Name)
		if !mapped {
			// The isolation properties have no Limits field, so there is no
			// runtime switch to compare. They are constants of the threat
			// model, pinned above.
			continue
		}

		_, unenforced, err := New().prepareArgv([]string{"runner-capability-probe"}, limits)

		if c.Support == SupportUnsupported {
			require.ErrorIs(t, err, ErrLimitsUnsupported,
				"%s is declared unsupported, so prepareArgv must refuse to run it", c.Name)

			// The documented opt-out must degrade exactly that subset and
			// nothing else. "Run anyway, and tell me which cap is missing" is
			// the contract WithAllowUnenforcedLimits establishes.
			_, allowed, allowErr := New(WithAllowUnenforcedLimits()).
				prepareArgv([]string{"runner-capability-probe"}, limits)
			require.NoError(t, allowErr, "%s: the opt-out must accept it", c.Name)
			require.Equal(t, limits, allowed,
				"%s: the opt-out must report the declared-unsupported subset", c.Name)
			continue
		}

		require.NoError(t, err,
			"%s is declared %s, so prepareArgv must accept it", c.Name, c.Support)
		require.True(t, unenforced.IsZero(),
			"%s is declared %s, so it must not be reported as dropped", c.Name, c.Support)
	}
}

// capabilityLimits builds a Limits carrying exactly the named capability,
// through the same setLimit() mapping the runtime uses. The bool is false for
// capabilities that have no Limits field (the isolation properties).
func capabilityLimits(t *testing.T, name string) (Limits, bool) {
	t.Helper()

	switch name {
	case CapabilityCPUSeconds, CapabilityMemory, CapabilityOpenFiles,
		CapabilityFileSize, CapabilityProcessCount:
		var l Limits
		l.setLimit(name, 1)
		require.False(t, l.IsZero(), "%s: setLimit must map it onto a Limits field", name)
		return l, true
	}
	return Limits{}, false
}
