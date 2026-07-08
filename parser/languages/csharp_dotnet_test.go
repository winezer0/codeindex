package languages

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/parser/basetypes"
)

func TestDetectDotNetSurfaces_DIRegistrations(t *testing.T) {
	result := &basetypes.ExtractionResult{
		Nodes: []*basetypes.Node{{ID: "Startup.cs", Kind: basetypes.KindFile, FilePath: "Startup.cs"}},
	}
	src := []byte(`public void ConfigureServices(IServiceCollection services) {
    services.AddScoped<IUserRepo, UserRepo>();
    services.AddSingleton<ILogger>();
    builder.Services.AddTransient<IFoo, Foo>();
}`)
	detectDotNetSurfaces(src, result)

	regs, _ := result.Nodes[0].Meta["di_registrations"].([]string)
	require.Len(t, regs, 3)
	require.Contains(t, regs, "scoped IUserRepo -> UserRepo")
	require.Contains(t, regs, "singleton ILogger")
	require.Contains(t, regs, "transient IFoo -> Foo")
}

func TestDetectDotNetSurfaces_COMInterop(t *testing.T) {
	result := &basetypes.ExtractionResult{
		Nodes: []*basetypes.Node{{ID: "Com.cs", Kind: basetypes.KindFile, FilePath: "Com.cs"}},
	}
	src := []byte(`[ComImport]
[Guid("00000000-0000-0000-0000-000000000000")]
interface IShellLink {}`)
	detectDotNetSurfaces(src, result)
	require.Equal(t, true, result.Nodes[0].Meta["com_interop"])
}

func TestDetectDotNetSurfaces_PlainFile(t *testing.T) {
	result := &basetypes.ExtractionResult{
		Nodes: []*basetypes.Node{{ID: "Plain.cs", Kind: basetypes.KindFile, FilePath: "Plain.cs"}},
	}
	detectDotNetSurfaces([]byte(`public class Plain { void M() {} }`), result)
	require.Nil(t, result.Nodes[0].Meta) // nothing to stamp
}
