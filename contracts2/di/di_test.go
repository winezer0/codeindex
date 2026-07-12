package di_test

import (
	"testing"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/codeindex/contracts2/di"
)

func TestDIExtractor_NestJS(t *testing.T) {
	src := []byte(`@Module({
  providers: [
    { provide: 'USER_SERVICE', useClass: UserService },
    { provide: 'AUTH_SERVICE', useClass: AuthService },
  ],
})
export class AppModule {}

export class UserController {
  constructor(@Inject('USER_SERVICE') private userService: UserService) {}
}
`)
	ext := &di.DIExtractor{}
	contracts := ext.Extract("app.module.ts", src, nil, nil)

	if len(contracts) < 3 {
		t.Fatalf("expected at least 3 contracts, got %d; details: %+v", len(contracts), contracts)
	}

	// 验证 provider
	found := false
	for _, c := range contracts {
		if c.Role == contracts2.RoleProvider {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("no provider contracts found; got: %+v", contracts)
	}
}
