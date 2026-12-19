package version

import (
	"runtime/debug"
	"strings"
	"testing"
)

func TestStringLdflagsOverride(t *testing.T) {
	restore := stubBuild(t, "v9.9.9", true)
	defer restore()

	buildVersion = "1.2.3"
	if got := String(); got != "1.2.3" {
		t.Fatalf("String() = %q, want ldflags override 1.2.3", got)
	}

	buildVersion = "v1.2.3"
	if got := String(); got != "1.2.3" {
		t.Fatalf("String() = %q, want trimmed ldflags override 1.2.3", got)
	}
}

func TestStringReadBuildInfoTaggedVersion(t *testing.T) {
	restore := stubBuild(t, "v0.5.0", true)
	defer restore()

	if got := String(); got != "0.5.0" {
		t.Fatalf("String() = %q, want tagged module version 0.5.0", got)
	}
}

func TestStringDevelFallback(t *testing.T) {
	t.Run("devel", func(t *testing.T) {
		restore := stubBuild(t, "(devel)", true)
		defer restore()
		if got := String(); got != Default {
			t.Fatalf("String() = %q, want default %s for (devel)", got, Default)
		}
	})
	t.Run("empty", func(t *testing.T) {
		restore := stubBuild(t, "", true)
		defer restore()
		if got := String(); got != Default {
			t.Fatalf("String() = %q, want default %s for empty module version", got, Default)
		}
	})
	t.Run("missing", func(t *testing.T) {
		restore := stubBuild(t, "v0.5.0", false)
		defer restore()
		if got := String(); got != Default {
			t.Fatalf("String() = %q, want default %s when build info is missing", got, Default)
		}
	})
}

func TestStringNoDoubleV(t *testing.T) {
	cases := []struct {
		name    string
		ldflags string
		module  string
	}{
		{name: "ldflags with v", ldflags: "v0.5.2", module: "(devel)"},
		{name: "ldflags already doubled", ldflags: "vv0.5.2", module: "(devel)"},
		{name: "tagged module with v", ldflags: "", module: "v0.5.0"},
		{name: "default checkout", ldflags: "", module: "(devel)"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			restore := stubBuild(t, tc.module, true)
			defer restore()
			buildVersion = tc.ldflags

			got := String()
			if strings.HasPrefix(got, "v") || strings.HasPrefix(got, "V") {
				t.Fatalf("String() = %q, want no leading v", got)
			}
			formatted := "v" + got
			if strings.HasPrefix(formatted, "vv") {
				t.Fatalf("formatted version %q has a double v", formatted)
			}
		})
	}
}

func TestCheckoutFallback(t *testing.T) {
	if buildVersion != "" {
		t.Fatalf("buildVersion = %q, want empty in a normal test build", buildVersion)
	}
	if got := String(); got != Default {
		t.Fatalf("String() = %q, want checkout fallback %s", got, Default)
	}
	if got := UserAgent(); got != "hammail/"+Default {
		t.Fatalf("UserAgent() = %q, want hammail/%s", got, Default)
	}
}

func stubBuild(t *testing.T, moduleVersion string, ok bool) func() {
	t.Helper()
	prevOverride := buildVersion
	prevRead := readBuildInfo
	buildVersion = ""
	readBuildInfo = func() (*debug.BuildInfo, bool) {
		if !ok {
			return nil, false
		}
		return &debug.BuildInfo{Main: debug.Module{Version: moduleVersion}}, true
	}
	return func() {
		buildVersion = prevOverride
		readBuildInfo = prevRead
	}
}
