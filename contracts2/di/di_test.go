package di_test

import (
	"testing"

	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/parser/memstore"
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
	contracts := ext.Extract("app.module.ts", src, store)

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

func TestDIExtractor_Microservice(t *testing.T) {
	src := []byte(`@MessagePattern('user.get')
async getUser(data: any) { }

@MessagePattern('user.create')
async createUser(data: any) { }

@EventPattern('order.created')
async onOrderCreated(data: any) { }
`)
	ext := &di.DIExtractor{}
	contracts := ext.Extract("events.controller.ts", src, store)

	if len(contracts) != 3 {
		t.Fatalf("expected 3 contracts, got %d; details: %+v", len(contracts), contracts)
	}

	// 验证 message pattern
	foundMsg := false
	foundEvent := false
	for _, c := range contracts {
		kind, _ := c.Meta["kind"].(string)
		switch kind {
		case "message":
			foundMsg = true
			if c.Role != contracts2.RoleProvider {
				t.Errorf("message pattern role = %q, want provider", c.Role)
			}
		case "event":
			foundEvent = true
			if c.Role != contracts2.RoleProvider {
				t.Errorf("event pattern role = %q, want provider", c.Role)
			}
		}
	}
	if !foundMsg {
		t.Error("no message pattern contracts found")
	}
	if !foundEvent {
		t.Error("no event pattern contracts found")
	}
}

var store = memstore.NewMemoryStore(nil, nil)
