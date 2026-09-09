package indexer

import (
	"fmt"
	"testing"

	"github.com/winezer0/codeindex/indexer/buildidentity"
	"github.com/winezer0/parser/basetypes"
)

func TestBuildIdentityDiagnosticsClassifyMissingAndInvalidFacts(t *testing.T) {
	quality := basetypes.FileQualitySummary{}
	node := &basetypes.Node{AccessBoundaryState: basetypes.AccessBoundaryStateIncomplete, AccessBoundaries: []basetypes.AccessBoundaryFact{{Scope: basetypes.AccessScopeAssembly, Origin: basetypes.AccessBoundaryOriginDeclaration}}}
	addBuildIdentityDiagnostics(&quality, []*basetypes.Node{node}, "Service.cs")
	if quality.DiagnosticCount(basetypes.DiagnosticBuildIdentityMissing) != 1 || quality.OverallStatus != basetypes.StageStatusPartial {
		t.Fatalf("quality = %+v", quality)
	}
	tests := []struct {
		err  error
		want string
	}{
		{err: fmt.Errorf("resolve: %w", buildidentity.ErrManifestAmbiguous), want: basetypes.DiagnosticBuildIdentityAmbiguous},
		{err: fmt.Errorf("resolve: %w", buildidentity.ErrManifestInvalid), want: basetypes.DiagnosticBuildIdentityInvalid},
		{err: fmt.Errorf("resolve: %w", buildidentity.ErrIdentityInvalid), want: basetypes.DiagnosticBuildIdentityInvalid},
	}
	for _, test := range tests {
		if got := identityFailureDiagnostic(test.err); got != test.want {
			t.Fatalf("diagnostic = %q, want %q", got, test.want)
		}
	}
}

func TestBuildIdentityResolutionDiagnosticsRemainNonFatal(t *testing.T) {
	for _, test := range []struct {
		status buildidentity.ResolutionStatus
		code   string
	}{
		{status: buildidentity.ResolutionUnavailable, code: basetypes.DiagnosticBuildIdentityMissing},
		{status: buildidentity.ResolutionAmbiguous, code: basetypes.DiagnosticBuildIdentityAmbiguous},
		{status: buildidentity.ResolutionInvalid, code: basetypes.DiagnosticBuildIdentityInvalid},
	} {
		t.Run(string(test.status), func(t *testing.T) {
			quality := basetypes.FileQualitySummary{}
			addBuildIdentityResolutionDiagnostics(&quality, nil, []buildidentity.Resolution{{Status: test.status, Message: "manifest issue"}}, "Service.cs")
			if quality.DiagnosticCount(test.code) != 1 || quality.OverallStatus != basetypes.StageStatusPartial {
				t.Fatalf("quality = %+v", quality)
			}
		})
	}
}
