//go:build windows

package desktop

import (
	"testing"
	"unsafe"
)

func TestShouldDeElevateDecisionMatrix(t *testing.T) {
	cases := []struct {
		name string
		ctx  deElevateContext
		want bool
	}{
		{
			name: "elevated self and limited explorer",
			ctx: deElevateContext{
				SelfElevation:  tokenElevationTypeFull,
				HasShellWindow: true,
				ShellElevation: tokenElevationTypeLimited,
			},
			want: true,
		},
		{
			name: "elevated self and default explorer",
			ctx: deElevateContext{
				SelfElevation:  tokenElevationTypeFull,
				HasShellWindow: true,
				ShellElevation: tokenElevationTypeDefault,
			},
			want: true,
		},
		{
			name: "elevated self and elevated explorer",
			ctx: deElevateContext{
				SelfElevation:  tokenElevationTypeFull,
				HasShellWindow: true,
				ShellElevation: tokenElevationTypeFull,
			},
			want: false,
		},
		{
			name: "elevated self without shell window",
			ctx: deElevateContext{
				SelfElevation:  tokenElevationTypeFull,
				HasShellWindow: false,
				ShellElevation: tokenElevationTypeLimited,
			},
			want: false,
		},
		{
			name: "limited self",
			ctx: deElevateContext{
				SelfElevation:  tokenElevationTypeLimited,
				HasShellWindow: true,
				ShellElevation: tokenElevationTypeLimited,
			},
			want: false,
		},
		{
			name: "default self",
			ctx: deElevateContext{
				SelfElevation:  tokenElevationTypeDefault,
				HasShellWindow: true,
				ShellElevation: tokenElevationTypeDefault,
			},
			want: false,
		},
		{
			name: "flag disabled",
			ctx: deElevateContext{
				FlagDisabled:   true,
				SelfElevation:  tokenElevationTypeFull,
				HasShellWindow: true,
				ShellElevation: tokenElevationTypeLimited,
			},
			want: false,
		},
		{
			name: "env disabled",
			ctx: deElevateContext{
				EnvDisabled:    true,
				SelfElevation:  tokenElevationTypeFull,
				HasShellWindow: true,
				ShellElevation: tokenElevationTypeLimited,
			},
			want: false,
		},
	}

	for _, tc := range cases {
		if got := shouldDeElevate(tc.ctx); got != tc.want {
			t.Errorf("%s: shouldDeElevate(%+v) = %v, want %v", tc.name, tc.ctx, got, tc.want)
		}
	}

	for _, truthy := range []string{"1", "true", "TRUE", " yes "} {
		if !isNoDeElevateEnv(truthy) {
			t.Errorf("isNoDeElevateEnv(%q) = false, want true", truthy)
		}
	}
	for _, falsy := range []string{"", "0", "false", "no"} {
		if isNoDeElevateEnv(falsy) {
			t.Errorf("isNoDeElevateEnv(%q) = true, want false", falsy)
		}
	}
}

func TestBuildDeElevateArgs(t *testing.T) {
	if got := buildDeElevateArgs(nil); got != "--no-deelevate" {
		t.Fatalf("empty args = %q, want --no-deelevate", got)
	}
	got := buildDeElevateArgs([]string{`D:\My Share\`, "--title", `A "B"`})
	want := `"D:\My Share\\" --title "A \"B\"" --no-deelevate`
	if got != want {
		t.Fatalf("quoted args = %q, want %q", got, want)
	}
	if dedup := buildDeElevateArgs([]string{"--no-deelevate", "--tray"}); dedup != "--no-deelevate --tray" {
		t.Fatalf("dedup --no-deelevate = %q, want %q", dedup, "--no-deelevate --tray")
	}
	if dedupEq := buildDeElevateArgs([]string{"--no-deelevate=true"}); dedupEq != "--no-deelevate=true" {
		t.Fatalf("dedup --no-deelevate=true = %q, want %q", dedupEq, "--no-deelevate=true")
	}
}

func TestCOMVariantAndDispParamsLayout(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) == 8 {
		if sz := unsafe.Sizeof(comVariant{}); sz != 24 {
			t.Fatalf("sizeof(comVariant) = %d, want 24", sz)
		}
		if sz := unsafe.Sizeof(dispParams{}); sz != 24 {
			t.Fatalf("sizeof(dispParams) = %d, want 24", sz)
		}
	}
}

func TestQuerySelfAndShellElevationLive(t *testing.T) {
	elev, err := querySelfElevationType()
	if err != nil {
		t.Fatalf("querySelfElevationType failed: %v", err)
	}
	if elev < tokenElevationTypeDefault || elev > tokenElevationTypeLimited {
		t.Fatalf("unexpected self elevation type: %d", elev)
	}
	hasShell, shellElev, err := queryShellExplorerElevation()
	if err != nil {
		t.Fatalf("queryShellExplorerElevation failed: %v", err)
	}
	if hasShell && (shellElev < tokenElevationTypeDefault || shellElev > tokenElevationTypeLimited) {
		t.Fatalf("unexpected shell elevation type: %d", shellElev)
	}
}
