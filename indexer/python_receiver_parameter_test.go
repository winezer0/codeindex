package indexer_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// assertPythonReceiverParameters verifies independent receiver slots through persisted ownership.
func assertPythonReceiverParameters(t *testing.T, store graph_store.Store) {
	t.Helper()
	var got []string
	aliasMethod := ""
	builtinImportAliasMethod := ""
	chainedBuiltinImportAliasMethod := ""
	nodes := make(map[string]*basetypes.Node)
	for _, node := range graph_testutil.AllNodes(t, t.Context(), store) {
		nodes[node.ID] = node
		if node.FilePath == "receiver_parameters.py" && node.Name == "from_alias" && node.TypeName == "ClassmethodAliasService" {
			aliasMethod = node.ID
			if node.ArgCount == nil || node.ArgCount.String() != "1" {
				t.Errorf("classmethod alias arity=%v, want 1", node.ArgCount)
			}
		}
		if node.FilePath == "receiver_parameters.py" && node.Name == "from_builtin_alias" && node.TypeName == "BuiltinImportAliasService" {
			builtinImportAliasMethod = node.ID
			if node.ArgCount == nil || node.ArgCount.String() != "1" {
				t.Errorf("builtins classmethod import alias arity=%v, want 1", node.ArgCount)
			}
		}
		if node.FilePath == "receiver_parameters.py" && node.Name == "from_chained_builtin_alias" && node.TypeName == "ChainedBuiltinImportAliasService" {
			chainedBuiltinImportAliasMethod = node.ID
			if node.ArgCount == nil || node.ArgCount.String() != "1" {
				t.Errorf("chained builtins classmethod alias arity=%v, want 1", node.ArgCount)
			}
		}
	}
	if aliasMethod == "" {
		t.Fatal("missing classmethod alias target")
	}
	if builtinImportAliasMethod == "" {
		t.Fatal("missing builtins classmethod import alias target")
	}
	if chainedBuiltinImportAliasMethod == "" {
		t.Fatal("missing chained builtins classmethod import alias target")
	}
	var aliasParams []string
	var builtinImportAliasParams []string
	var chainedBuiltinImportAliasParams []string
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), store) {
		if edge.Kind == basetypes.EdgeParamOf && edge.To == aliasMethod {
			param := nodes[edge.From]
			if param == nil {
				t.Errorf("classmethod alias parameter node missing: %+v", edge)
				continue
			}
			aliasParams = append(aliasParams, fmt.Sprintf("%s:%v", param.Name, param.Meta[basetypes.MetaPosition]))
			assertPythonReceiverSlot(t, param)
		}
		if edge.Kind == basetypes.EdgeParamOf && edge.To == builtinImportAliasMethod {
			param := nodes[edge.From]
			if param == nil {
				t.Errorf("builtins classmethod import alias parameter node missing: %+v", edge)
				continue
			}
			builtinImportAliasParams = append(builtinImportAliasParams, fmt.Sprintf("%s:%v", param.Name, param.Meta[basetypes.MetaPosition]))
			assertPythonReceiverSlot(t, param)
		}
		if edge.Kind == basetypes.EdgeParamOf && edge.To == chainedBuiltinImportAliasMethod {
			param := nodes[edge.From]
			if param == nil {
				t.Errorf("chained builtins classmethod alias parameter node missing: %+v", edge)
				continue
			}
			chainedBuiltinImportAliasParams = append(chainedBuiltinImportAliasParams, fmt.Sprintf("%s:%v", param.Name, param.Meta[basetypes.MetaPosition]))
			assertPythonReceiverSlot(t, param)
		}
	}
	slices.Sort(aliasParams)
	if !slices.Equal(aliasParams, []string{"owner:0", "value:1"}) {
		t.Errorf("classmethod alias params=%v, want [owner:0 value:1]", aliasParams)
	}
	slices.Sort(builtinImportAliasParams)
	if !slices.Equal(builtinImportAliasParams, []string{"owner:0", "value:1"}) {
		t.Errorf("builtins classmethod import alias params=%v, want [owner:0 value:1]", builtinImportAliasParams)
	}
	slices.Sort(chainedBuiltinImportAliasParams)
	if !slices.Equal(chainedBuiltinImportAliasParams, []string{"owner:0", "value:1"}) {
		t.Errorf("chained builtins classmethod import alias params=%v, want [owner:0 value:1]", chainedBuiltinImportAliasParams)
	}
	for _, e := range graph_testutil.AllEdges(t, t.Context(), store) {
		if e.SourceFile != "receiver_parameters.py" {
			continue
		}
		if e.Kind == basetypes.EdgeCalls && (e.Line == 28 || e.Line == 38 || e.Line == 47) {
			wantTarget, wantCaller := "from_alias", "use_class_alias"
			if e.Line == 38 {
				wantTarget, wantCaller = "from_builtin_alias", "use_builtin_class_alias"
			}
			if e.Line == 47 {
				wantTarget, wantCaller = "from_chained_builtin_alias", "use_chained_builtin_alias"
			}
			if basetypes.ToNodeFromID(e.To).Name != wantTarget || basetypes.ToNodeFromID(e.From).Name != wantCaller || e.SourceCol != 5 {
				t.Errorf("classmethod alias call=%+v", e)
			}
			continue
		}
		if e.Kind != basetypes.EdgeArgOf {
			continue
		}
		if e.Line == 21 {
			from, to := basetypes.ToNodeFromID(e.From), basetypes.ToNodeFromID(e.To)
			if from.NodeKind != basetypes.KindParam || to.NodeKind != basetypes.KindFunction || to.Name != "parameter_sink" {
				t.Errorf("duplicate argument was confirmed: %+v", e)
			}
			got = append(got, fmt.Sprintf("%d:%s:%s:%v", e.Line, from.Name, to.Name, e.Meta[basetypes.MetaArgIndex]))
			continue
		}
		from, to := basetypes.ToNodeFromID(e.From), basetypes.ToNodeFromID(e.To)
		if target := map[int]string{78: "from_with_alias", 87: "from_type_alias", 96: "from_walrus_alias", 107: "from_match_capture"}[e.Line]; target != "" {
			exclusions, err := basetypes.DecodeCandidateExclusions(e.Meta[basetypes.MetaCandidateExclusions])
			if err != nil {
				t.Errorf("shadowed descriptor argument exclusions: %v", err)
			}
			arityConflict := false
			for _, exclusion := range exclusions {
				if exclusion.Reason == basetypes.CandidateExclusionArityConflict && basetypes.ToNodeFromID(exclusion.CandidateID).Name == target {
					arityConflict = true
					break
				}
			}
			// The operand edge is a real source fact. Require its descriptor call
			// target to stay unresolved because the explicit receiver convention
			// cannot be proven after the decorator name was rebound.
			if from.NodeKind != basetypes.KindParam || !from.IsResolved || to.NodeKind != basetypes.KindMethod || to.Name != target || to.IsResolved || e.ResolutionState != basetypes.ResolutionUnresolved || e.Meta[basetypes.MetaCandidateStatus] != basetypes.CandidateStatusUnresolved || !arityConflict {
				t.Errorf("shadowed descriptor argument target must remain unresolved: %s -> %s state=%v metadata=%v", from.Name, to.Name, e.ResolutionState, e.Meta)
			}
			got = append(got, fmt.Sprintf("%d:%s:%s:%v", e.Line, from.Name, to.Name, e.Meta[basetypes.MetaArgIndex]))
			continue
		}
		if from.NodeKind != basetypes.KindParam || to.NodeKind != basetypes.KindParam || !from.IsResolved || !to.IsResolved {
			t.Errorf("wrong endpoints: %+v", e)
		}
		if e.Line == 28 || e.Line == 38 || e.Line == 47 {
			target := nodes[e.To]
			if target == nil || target.Kind != basetypes.KindParam || target.Name != "value" || target.Meta[basetypes.MetaPosition] != 1 {
				t.Errorf("classmethod alias argument target=%+v, want value parameter at slot 1", target)
			}
		}
		got = append(got, fmt.Sprintf("%d:%s:%s:%v", e.Line, from.Name, to.Name, e.Meta[basetypes.MetaArgIndex]))
	}
	want := []string{"3:self:first:1", "3:cls:second:2", "3:_:third:3", "7:self:first:1", "7:cls:second:2", "9:value:first:1", "12:value:first:1", "18:self:first:1", "18:cls:second:2", "21:first:parameter_sink:1", "21:second:parameter_sink:0", "26:value:first:1", "28:value:value:1", "35:value:first:1", "38:value:value:1", "44:value:first:1", "47:value:value:1", "56:value:first:1", "58:value:value:1", "68:value:first:1", "76:value:first:1", "78:value:from_with_alias:1", "85:value:first:1", "87:value:from_type_alias:1", "94:value:first:1", "96:value:from_walrus_alias:1", "105:value:first:1", "107:value:from_match_capture:1"}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("edges=%v want=%v", got, want)
	}
}

// assertPythonReceiverSlot keeps the source receiver separate from ordinary keyword-bindable parameters.
func assertPythonReceiverSlot(t *testing.T, param *basetypes.Node) {
	t.Helper()
	wantKind := basetypes.ParameterPositionalOrKeyword
	if param.Name == "owner" {
		wantKind = basetypes.ParameterReceiver
	}
	if param.Meta[basetypes.MetaParameterKind] != wantKind {
		t.Errorf("parameter %s kind=%v want=%s", param.Name, param.Meta[basetypes.MetaParameterKind], wantKind)
	}
}
