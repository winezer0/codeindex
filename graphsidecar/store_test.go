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

func (s *testStore) BulkSetChurn(_ string, rows []Churn) error       { s.churn = rows; return nil }
func (s *testStore) DeleteChurn(_ []string) error                    { return nil }
func (s *testStore) ChurnRows(_ string) []Churn                      { return s.churn }
func (s *testStore) BulkSetCoverage(_ string, rows []Coverage) error { s.coverage = rows; return nil }
func (s *testStore) DeleteCoverage(_ []string) error                 { return nil }
func (s *testStore) CoverageRows(_ string) []Coverage                { return s.coverage }
func (s *testStore) BulkSetReleases(_ string, rows []Release) error  { s.releases = rows; return nil }
func (s *testStore) DeleteReleases(_ []string) error                 { return nil }
func (s *testStore) ReleaseRows(_ string) []Release                  { return s.releases }
func (s *testStore) BulkSetBlame(_ string, rows []Blame) error       { s.blame = rows; return nil }
func (s *testStore) DeleteBlame(_ []string) error                    { return nil }
func (s *testStore) BlameRows(_ string) []Blame                      { return s.blame }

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
		}, want: []Churn{{NodeID: "fn", CommitCount: 2}}},
		{name: "coverage", run: func(s *testStore) any {
			rows := []Coverage{{NodeID: "fn", CoveragePct: 75}}
			_ = s.BulkSetCoverage("repo", rows)
			return s.CoverageRows("repo")
		}, want: []Coverage{{NodeID: "fn", CoveragePct: 75}}},
		{name: "release", run: func(s *testStore) any {
			rows := []Release{{NodeID: "file", AddedIn: "v1"}}
			_ = s.BulkSetReleases("repo", rows)
			return s.ReleaseRows("repo")
		}, want: []Release{{NodeID: "file", AddedIn: "v1"}}},
		{name: "blame", run: func(s *testStore) any {
			rows := []Blame{{NodeID: "fn", Commit: "abc"}}
			_ = s.BulkSetBlame("repo", rows)
			return s.BlameRows("repo")
		}, want: []Blame{{NodeID: "fn", Commit: "abc"}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.run(&testStore{}); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("rows = %#v, want %#v", got, tc.want)
			}
		})
	}
}
