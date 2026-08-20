package graphsidecar

import (
	"reflect"
	"testing"
)

type testStore struct {
	churn    []Churn
	coverage []Coverage
	releases []Release
	blame    []Blame
}

func (s *testStore) BulkSetChurn(scopeID string, rows []Churn) error {
	for i := range rows {
		rows[i].ScopeID = scopeID
	}
	s.churn = rows
	return nil
}
func (s *testStore) DeleteChurn(_ string, _ []string) error { return nil }
func (s *testStore) ChurnRows(_ string) []Churn             { return s.churn }
func (s *testStore) BulkSetCoverage(scopeID string, rows []Coverage) error {
	for i := range rows {
		rows[i].ScopeID = scopeID
	}
	s.coverage = rows
	return nil
}
func (s *testStore) DeleteCoverage(_ string, _ []string) error { return nil }
func (s *testStore) CoverageRows(_ string) []Coverage          { return s.coverage }
func (s *testStore) BulkSetReleases(scopeID string, rows []Release) error {
	for i := range rows {
		rows[i].ScopeID = scopeID
	}
	s.releases = rows
	return nil
}
func (s *testStore) DeleteReleases(_ string, _ []string) error { return nil }
func (s *testStore) ReleaseRows(_ string) []Release            { return s.releases }
func (s *testStore) BulkSetBlame(scopeID string, rows []Blame) error {
	for i := range rows {
		rows[i].ScopeID = scopeID
	}
	s.blame = rows
	return nil
}
func (s *testStore) DeleteBlame(_ string, _ []string) error { return nil }
func (s *testStore) BlameRows(_ string) []Blame             { return s.blame }

var (
	_ ChurnWriter    = (*testStore)(nil)
	_ ChurnReader    = (*testStore)(nil)
	_ CoverageWriter = (*testStore)(nil)
	_ CoverageReader = (*testStore)(nil)
	_ ReleaseWriter  = (*testStore)(nil)
	_ ReleaseReader  = (*testStore)(nil)
	_ BlameWriter    = (*testStore)(nil)
	_ BlameReader    = (*testStore)(nil)
)

func TestStoreContractsPreserveRows(t *testing.T) {
	tests := []struct {
		name string
		run  func(*testStore) any
		want any
	}{
		{name: "churn", run: func(s *testStore) any {
			rows := []Churn{{NodeID: "fn", CommitCount: 2}}
			_ = s.BulkSetChurn("repo", rows)
			return s.ChurnRows("repo")
		}, want: []Churn{{NodeID: "fn", ScopeID: "repo", CommitCount: 2}}},
		{name: "coverage", run: func(s *testStore) any {
			rows := []Coverage{{NodeID: "fn", CoveragePct: 75}}
			_ = s.BulkSetCoverage("repo", rows)
			return s.CoverageRows("repo")
		}, want: []Coverage{{NodeID: "fn", ScopeID: "repo", CoveragePct: 75}}},
		{name: "release", run: func(s *testStore) any {
			rows := []Release{{NodeID: "file", AddedIn: "v1"}}
			_ = s.BulkSetReleases("repo", rows)
			return s.ReleaseRows("repo")
		}, want: []Release{{NodeID: "file", ScopeID: "repo", AddedIn: "v1"}}},
		{name: "blame", run: func(s *testStore) any {
			rows := []Blame{{NodeID: "fn", Commit: "abc"}}
			_ = s.BulkSetBlame("repo", rows)
			return s.BlameRows("repo")
		}, want: []Blame{{NodeID: "fn", ScopeID: "repo", Commit: "abc"}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.run(&testStore{}); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("rows = %#v, want %#v", got, tc.want)
			}
		})
	}
}
