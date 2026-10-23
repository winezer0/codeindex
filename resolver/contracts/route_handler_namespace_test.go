package contracts

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

// TestResolvePHPRouteHandlerNamespace requires exact namespace evidence.
func TestResolvePHPRouteHandlerNamespace(t *testing.T) {
	api := &basetypes.Node{ID: "api-index", Kind: basetypes.KindMethod, Language: basetypes.LanguagePHP, PkgName: `App\Http\Controllers`, TypeName: "UserController", Name: "index"}
	admin := &basetypes.Node{ID: "admin-index", Kind: basetypes.KindMethod, Language: basetypes.LanguagePHP, PkgName: `App\Admin\Controllers`, TypeName: "UserController", Name: "index"}
	nodes := map[string]*basetypes.Node{api.ID: api, admin.ID: admin}
	if got := resolveRouteHandlerCandidate(nodes, `App\Http\Controllers\UserController.index`, ""); got != api {
		t.Fatalf("qualified route target=%#v, want api", got)
	}
	if got := resolveRouteHandlerCandidate(nodes, "UserController.index", ""); got != nil {
		t.Fatalf("ambiguous short route target=%#v", got)
	}
	api.TypeName, admin.TypeName = `app\http\controllers\usercontroller`, `app\admin\controllers\usercontroller`
	if got := resolveRouteHandlerCandidate(nodes, `App\Http\Controllers\UserController.INDEX`, ""); got != api {
		t.Fatalf("canonical PHP route target=%#v, want api", got)
	}
	if got := resolveRouteHandlerCandidate(nodes, `App\Missing\UserController.index`, ""); got != nil {
		t.Fatalf("unrelated namespace selected=%#v", got)
	}
}
