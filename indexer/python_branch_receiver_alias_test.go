package indexer_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store"
	graph_testutil "github.com/winezer0/codeindex/graph/graph_store/testutil"
	"github.com/winezer0/parser/basetypes"
)

// assertPythonBranchReceiverAlias verifies persisted arity and call slots for identical branch aliases.
func assertPythonBranchReceiverAlias(t *testing.T, store graph_store.Store) {
	t.Helper()
	nodes := map[string]*basetypes.Node{}
	methodID, valueID, exceptionMethodID, withMethodID, typeAliasMethodID, walrusMethodID, matchMethodID := "", "", "", "", "", "", ""
	for _, node := range graph_testutil.AllNodes(t, t.Context(), store) {
		nodes[node.ID] = node
		if node.FilePath == "receiver_parameters.py" && node.Name == "from_branch_alias" {
			methodID = node.ID
			if node.ArgCount == nil || node.ArgCount.String() != "1" {
				t.Errorf("branch alias arity=%v, want 1", node.ArgCount)
			}
		}
		if node.FilePath == "receiver_parameters.py" && node.Name == "value" && node.Kind == basetypes.KindParam && node.StartLine == 55 {
			valueID = node.ID
		}
		if node.FilePath == "receiver_parameters.py" && node.Name == "from_exception_alias" && node.TypeName == "ExceptionClassmethodAliasService" {
			exceptionMethodID = node.ID
			if node.ArgCount == nil || node.ArgCount.String() != "2" {
				t.Errorf("exception target alias arity=%v, want explicit receiver and value", node.ArgCount)
			}
		}
		if node.FilePath == "receiver_parameters.py" && node.Name == "from_with_alias" && node.TypeName == "WithTargetAliasService" {
			withMethodID = node.ID
			if node.ArgCount == nil || node.ArgCount.String() != "2" {
				t.Errorf("with-target alias arity=%v, want explicit receiver and value", node.ArgCount)
			}
		}
		if node.FilePath == "receiver_parameters.py" && node.Name == "from_type_alias" && node.TypeName == "TypeAliasTargetService" {
			typeAliasMethodID = node.ID
			if node.ArgCount == nil || node.ArgCount.String() != "2" {
				t.Errorf("type-alias rebinding arity=%v, want explicit receiver and value", node.ArgCount)
			}
		}
		if node.FilePath == "receiver_parameters.py" && node.Name == "from_walrus_alias" && node.TypeName == "WalrusTargetAliasService" {
			walrusMethodID = node.ID
			if node.ArgCount == nil || node.ArgCount.String() != "2" {
				t.Errorf("walrus rebinding arity=%v, want explicit receiver and value", node.ArgCount)
			}
		}
		if node.FilePath == "receiver_parameters.py" && node.Name == "from_match_capture" && node.TypeName == "MatchCaptureAliasService" {
			matchMethodID = node.ID
			if node.ArgCount == nil || node.ArgCount.String() != "2" {
				t.Errorf("match-capture rebinding arity=%v, want explicit receiver and value", node.ArgCount)
			}
		}
	}
	if methodID == "" || valueID == "" {
		t.Fatalf("branch alias method=%q value parameter=%q", methodID, valueID)
	}
	var parameterOwner, callTarget, argumentTarget, withCallTarget, typeAliasCallTarget, walrusCallTarget, matchCallTarget string
	var exceptionParams, withParams, typeAliasParams, walrusParams, matchParams []string
	for _, edge := range graph_testutil.AllEdges(t, t.Context(), store) {
		if edge.Kind == basetypes.EdgeParamOf && edge.From == valueID {
			parameterOwner = edge.To
		}
		if edge.Kind == basetypes.EdgeParamOf && edge.To == exceptionMethodID {
			param := nodes[edge.From]
			if param == nil {
				t.Errorf("exception target parameter missing: %+v", edge)
				continue
			}
			exceptionParams = append(exceptionParams, param.Name+":"+fmt.Sprint(param.Meta[basetypes.MetaPosition]))
		}
		if edge.Kind == basetypes.EdgeParamOf && edge.To == withMethodID {
			param := nodes[edge.From]
			if param != nil {
				withParams = append(withParams, param.Name+":"+fmt.Sprint(param.Meta[basetypes.MetaPosition]))
			}
		}
		if edge.Kind == basetypes.EdgeParamOf && edge.To == typeAliasMethodID {
			param := nodes[edge.From]
			if param != nil {
				typeAliasParams = append(typeAliasParams, param.Name+":"+fmt.Sprint(param.Meta[basetypes.MetaPosition]))
			}
		}
		if edge.Kind == basetypes.EdgeParamOf && edge.To == walrusMethodID {
			param := nodes[edge.From]
			if param != nil {
				walrusParams = append(walrusParams, param.Name+":"+fmt.Sprint(param.Meta[basetypes.MetaPosition]))
			}
		}
		if edge.Kind == basetypes.EdgeParamOf && edge.To == matchMethodID {
			param := nodes[edge.From]
			if param != nil {
				matchParams = append(matchParams, param.Name+":"+fmt.Sprint(param.Meta[basetypes.MetaPosition]))
			}
		}
		if edge.SourceFile != "receiver_parameters.py" {
			continue
		}
		if edge.Kind == basetypes.EdgeCalls && edge.Line == 58 && edge.SourceCol == 5 {
			callTarget = edge.To
		}
		if edge.Kind == basetypes.EdgeArgOf && edge.Line == 58 && edge.Meta[basetypes.MetaArgIndex] == 1 {
			argumentTarget = edge.To
		}
		if edge.Kind == basetypes.EdgeCalls && edge.Line == 78 && edge.SourceCol == 5 {
			withCallTarget = edge.To
		}
		if edge.Kind == basetypes.EdgeCalls && edge.Line == 87 && edge.SourceCol == 5 {
			typeAliasCallTarget = edge.To
		}
		if edge.Kind == basetypes.EdgeCalls && edge.Line == 96 && edge.SourceCol == 5 {
			walrusCallTarget = edge.To
		}
		if edge.Kind == basetypes.EdgeCalls && edge.Line == 107 && edge.SourceCol == 5 {
			matchCallTarget = edge.To
		}
	}
	if parameterOwner != methodID || basetypes.ToNodeFromID(callTarget).Name != "from_branch_alias" || argumentTarget != valueID {
		t.Errorf("persisted branch alias owner=%s call=%s arg=%s; want method=%s value=%s", parameterOwner, basetypes.ToNodeFromID(callTarget).Name, argumentTarget, methodID, valueID)
	}
	slices.Sort(exceptionParams)
	if !slices.Equal(exceptionParams, []string{"owner:1", "value:2"}) {
		t.Errorf("except-target parameters=%v, want explicit owner/value slots", exceptionParams)
	}
	slices.Sort(withParams)
	if !slices.Equal(withParams, []string{"owner:1", "value:2"}) || basetypes.ToNodeFromID(withCallTarget).Name != "from_with_alias" {
		t.Errorf("with-target params=%v call=%s; want explicit owner/value slots and from_with_alias call", withParams, basetypes.ToNodeFromID(withCallTarget).Name)
	}
	slices.Sort(typeAliasParams)
	if !slices.Equal(typeAliasParams, []string{"owner:1", "value:2"}) || basetypes.ToNodeFromID(typeAliasCallTarget).Name != "from_type_alias" {
		t.Errorf("type-alias params=%v call=%s; want explicit owner/value slots and from_type_alias call", typeAliasParams, basetypes.ToNodeFromID(typeAliasCallTarget).Name)
	}
	slices.Sort(walrusParams)
	if !slices.Equal(walrusParams, []string{"owner:1", "value:2"}) || basetypes.ToNodeFromID(walrusCallTarget).Name != "from_walrus_alias" {
		t.Errorf("walrus params=%v call=%s; want explicit owner/value slots and from_walrus_alias call", walrusParams, basetypes.ToNodeFromID(walrusCallTarget).Name)
	}
	slices.Sort(matchParams)
	if !slices.Equal(matchParams, []string{"owner:1", "value:2"}) || basetypes.ToNodeFromID(matchCallTarget).Name != "from_match_capture" {
		t.Errorf("match params=%v call=%s; want explicit owner/value slots and from_match_capture call", matchParams, basetypes.ToNodeFromID(matchCallTarget).Name)
	}
}
