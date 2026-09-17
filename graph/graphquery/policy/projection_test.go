package policy

import (
	"testing"

	"github.com/winezer0/parser/basetypes"
)

func TestNormalizeHonorsPerProjectionDisable(t *testing.T) {
	got := Normalize(Policy{
		Profile:                  basetypes.FlowCall,
		RouteHandlersProjection:  ProjectionDisabled,
		MethodDispatchProjection: ProjectionAuto,
	})
	if got.IncludeRouteHandlers {
		t.Fatal("route handlers were re-enabled by profile defaults")
	}
	if !got.IncludeMethodDispatch {
		t.Fatal("method dispatch profile default was not retained")
	}
}

func TestNormalizeHonorsPerProjectionEnable(t *testing.T) {
	got := Normalize(Policy{
		Projection:               ProjectionAuto,
		RouteHandlersProjection:  ProjectionEnabled,
		MethodDispatchProjection: ProjectionDisabled,
	})
	if !got.IncludeRouteHandlers || got.IncludeMethodDispatch {
		t.Fatalf("projection selection = route:%v method:%v", got.IncludeRouteHandlers, got.IncludeMethodDispatch)
	}
}
