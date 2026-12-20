package projectindex

import "testing"

func TestResolveDataflowModePreservesLegacyConfiguration(t *testing.T) {
	for _, test := range []struct {
		name       string
		mode       DataflowMode
		legacyFull bool
		want       DataflowMode
		wantErr    bool
	}{
		{name: "legacy default", want: DataflowModeBasic},
		{name: "legacy false", legacyFull: false, want: DataflowModeBasic},
		{name: "legacy full", legacyFull: true, want: DataflowModeFull},
		{name: "explicit off", mode: DataflowModeOff, want: DataflowModeOff},
		{name: "explicit basic", mode: DataflowModeBasic, want: DataflowModeBasic},
		{name: "explicit full", mode: DataflowModeFull, want: DataflowModeFull},
		{name: "invalid mode", mode: "unknown", wantErr: true},
		{name: "contradictory legacy full", mode: DataflowModeOff, legacyFull: true, wantErr: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := ResolveDataflowMode(test.mode, test.legacyFull)
			if (err != nil) != test.wantErr || got != test.want {
				t.Fatalf("ResolveDataflowMode(%q, %t) = %q, %v", test.mode, test.legacyFull, got, err)
			}
		})
	}
}

func TestDataflowModeForCapabilities(t *testing.T) {
	for _, test := range []struct {
		base, full bool
		want       DataflowMode
	}{
		{want: DataflowModeOff},
		{base: true, want: DataflowModeBasic},
		{full: true, want: DataflowModeFull},
		{base: true, full: true, want: DataflowModeFull},
	} {
		if got := DataflowModeForCapabilities(test.base, test.full); got != test.want {
			t.Fatalf("DataflowModeForCapabilities(%t, %t) = %q, want %q", test.base, test.full, got, test.want)
		}
	}
}
