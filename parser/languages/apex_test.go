package languages

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/parser/basetypes"
)

func TestApexExtractor_Basics(t *testing.T) {
	src := []byte(`public with sharing class AccountService {
    public static Account findById(Id accountId) {
        return [SELECT Id, Name FROM Account WHERE Id = :accountId];
    }

    private void logAccess(String who) {
        System.debug(who);
    }
}

public interface IGreeter {
    String greet(String name);
}

trigger AccountTrigger on Account (before insert, before update) {
    AccountService.findById(null);
}
`)
	e := NewApexExtractor()
	require.Equal(t, "apex", e.Language())

	res, err := e.Extract("Accounts.cls", src)
	require.NoError(t, err)

	var gotClass, gotIface, gotTrigger, gotFind bool
	for _, n := range res.Nodes {
		switch n.Name {
		case "AccountService":
			gotClass = n.Kind == basetypes.KindType
		case "IGreeter":
			gotIface = n.Kind == basetypes.KindInterface
		case "AccountTrigger":
			gotTrigger = n.Kind == basetypes.KindType
		case "findById":
			gotFind = n.Kind == basetypes.KindMethod
		}
	}
	assert.True(t, gotClass)
	assert.True(t, gotIface)
	assert.True(t, gotTrigger)
	assert.True(t, gotFind)
}

func TestApexExtractor_EmptyInput(t *testing.T) {
	res, err := NewApexExtractor().Extract("e.cls", []byte(""))
	require.NoError(t, err)
	require.Len(t, res.Nodes, 1)
	assert.Equal(t, basetypes.KindFile, res.Nodes[0].Kind)
}
