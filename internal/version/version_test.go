package version

import (
	"runtime/debug"
	"testing"
)

func TestFrom(t *testing.T) {
	built := func(v string) *debug.BuildInfo {
		return &debug.BuildInfo{Main: debug.Module{Version: v}}
	}
	tests := []struct {
		name string
		info *debug.BuildInfo
		ok   bool
		want string
	}{
		{"missing", nil, false, "dev"},
		{"nil info", nil, true, "dev"},
		{"not ok", built("v0.1.0"), false, "dev"},
		{"empty", built(""), true, "dev"},
		{"devel", built("(devel)"), true, "dev"},
		{"tagged", built("v0.1.0"), true, "v0.1.0"},
		{"dirty", built("v0.1.0+dirty"), true, "v0.1.0+dirty"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := from(tt.info, tt.ok); got != tt.want {
				t.Errorf("from() = %q, want %q", got, tt.want)
			}
		})
	}
}
