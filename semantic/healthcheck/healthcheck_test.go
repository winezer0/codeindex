package healthcheck

import (
	"testing"

	"github.com/winezer0/codeindex/semantic/semtypes"
)

func TestCheck_GoVersion_ExpectOutput(t *testing.T) {
	specs := []semtypes.HealthCheckSpec{{CMD: &semtypes.CMDHealthCheckSpec{Args: []string{"version"}, ExpectOutput: "go"}}}
	err := Check("go", specs)
	if err != nil {
		t.Fatalf("go version check failed: %v", err)
	}
}

func TestCheck_GoVersion_DefaultFallback(t *testing.T) {
	err := Check("go", nil)
	if err != nil {
		t.Fatalf("go default fallback check failed: %v", err)
	}
}

func TestCheck_NonexistentBinary(t *testing.T) {
	err := Check("__nonexistent_binary_xyz__", nil)
	if err == nil {
		t.Fatal("expected error for nonexistent binary")
	}
}

func TestCheck_ExpectOutputMismatch(t *testing.T) {
	specs := []semtypes.HealthCheckSpec{{CMD: &semtypes.CMDHealthCheckSpec{Args: []string{"version"}, ExpectOutput: "GOPLS"}}}
	err := Check("go", specs)
	if err == nil {
		t.Fatal("expected keyword mismatch error")
	}
}

func TestCheck_UnexpectedOutput_Blacklist(t *testing.T) {
	specs := []semtypes.HealthCheckSpec{{CMD: &semtypes.CMDHealthCheckSpec{Args: []string{"version"}, UnexpectedOutput: "go"}}}
	err := Check("go", specs)
	if err == nil {
		t.Fatal("expected blacklist mismatch error")
	}
}

func TestCheck_ExitCodeOnly(t *testing.T) {
	specs := []semtypes.HealthCheckSpec{{CMD: &semtypes.CMDHealthCheckSpec{Args: []string{"version"}}}}
	err := Check("go", specs)
	if err != nil {
		t.Fatalf("go version exit-only check failed: %v", err)
	}
}

func TestCheck_OS_Supported(t *testing.T) {
	specs := []semtypes.HealthCheckSpec{{CMD: &semtypes.CMDHealthCheckSpec{Args: []string{"version"}}, OS: []string{"windows", "linux", "darwin"}}}
	err := Check("go", specs)
	if err != nil {
		t.Fatalf("go version OS supported check failed: %v", err)
	}
}

func TestCheck_OS_Unsupported(t *testing.T) {
	specs := []semtypes.HealthCheckSpec{{CMD: &semtypes.CMDHealthCheckSpec{Args: []string{"version"}}, OS: []string{"__unsupported_os__"}}}
	err := Check("go", specs)
	if err == nil {
		t.Fatal("expected unsupported OS error")
	}
}

// ── 前缀语法测试 ──

func TestCheck_ExpectOutput_RegexPrefix(t *testing.T) {
	// go version 输出如 "go version go1.22.0 windows/amd64"，版本号是数字
	specs := []semtypes.HealthCheckSpec{{CMD: &semtypes.CMDHealthCheckSpec{Args: []string{"version"}, ExpectOutput: `regex:go\d+\.\d+`}}}
	err := Check("go", specs)
	if err != nil {
		t.Fatalf("go version regex check failed: %v", err)
	}
}

func TestCheck_ExpectOutput_RegexMismatch(t *testing.T) {
	// go version 不含 "GOPLS" → 正则不应匹配
	specs := []semtypes.HealthCheckSpec{{CMD: &semtypes.CMDHealthCheckSpec{Args: []string{"version"}, ExpectOutput: `regex:GOPLS`}}}
	err := Check("go", specs)
	if err == nil {
		t.Fatal("expected regex mismatch error")
	}
}

func TestCheck_UnexpectedOutput_RegexPrefix(t *testing.T) {
	// 黑名单正则：go 输出总含 "go" → 应命中
	specs := []semtypes.HealthCheckSpec{{CMD: &semtypes.CMDHealthCheckSpec{Args: []string{"version"}, UnexpectedOutput: `regex:go`}}}
	err := Check("go", specs)
	if err == nil {
		t.Fatal("expected regex blacklist match error")
	}
}

func TestCheck_ExpectOutput_StringPrefix(t *testing.T) {
	specs := []semtypes.HealthCheckSpec{{CMD: &semtypes.CMDHealthCheckSpec{Args: []string{"version"}, ExpectOutput: "string:go"}}}
	err := Check("go", specs)
	if err != nil {
		t.Fatalf("go version string: prefix check failed: %v", err)
	}
}

func TestCheck_ExpectOutput_BadRegex(t *testing.T) {
	specs := []semtypes.HealthCheckSpec{{CMD: &semtypes.CMDHealthCheckSpec{Args: []string{"version"}, ExpectOutput: `regex:[invalid`}}}
	err := Check("go", specs)
	if err == nil {
		t.Fatal("expected invalid regex error")
	}
}

// ── matchPattern 单元测试 ──

func TestMatchPattern_DefaultSubstring(t *testing.T) {
	ok, err := matchPattern("hello world", "world")
	if err != nil || !ok {
		t.Fatalf("matchPattern default: ok=%v err=%v", ok, err)
	}
}

func TestMatchPattern_DefaultNotFound(t *testing.T) {
	ok, err := matchPattern("hello world", "xyz")
	if err != nil || ok {
		t.Fatalf("matchPattern default not found: ok=%v err=%v", ok, err)
	}
}

func TestMatchPattern_StringPrefix(t *testing.T) {
	ok, err := matchPattern("hello world", "string:world")
	if err != nil || !ok {
		t.Fatalf("matchPattern string:: ok=%v err=%v", ok, err)
	}
}

func TestMatchPattern_RegexPrefix(t *testing.T) {
	ok, err := matchPattern("go version go1.22.0", `regex:go\d+\.\d+`)
	if err != nil || !ok {
		t.Fatalf("matchPattern regex:: ok=%v err=%v", ok, err)
	}
}

func TestMatchPattern_RegexNotFound(t *testing.T) {
	ok, err := matchPattern("go version go1.22.0", `regex:rustc`)
	if err != nil || ok {
		t.Fatalf("matchPattern regex not found: ok=%v err=%v", ok, err)
	}
}

func TestMatchPattern_BadRegex(t *testing.T) {
	ok, err := matchPattern("anything", `regex:[unclosed`)
	if err == nil || ok {
		t.Fatalf("matchPattern bad regex: ok=%v err=%v", ok, err)
	}
}

// ── 策略分发测试 ──

func TestCheck_CommandStrategyStillWorks(t *testing.T) {
	specs := []semtypes.HealthCheckSpec{{CMD: &semtypes.CMDHealthCheckSpec{Args: []string{"version"}, ExpectOutput: "go"}, Strategy: semtypes.HealthCheckStrategyCommand}}
	err := Check("go", specs)
	if err != nil {
		t.Fatalf("command strategy health check failed: %v", err)
	}
}

func TestCleanupCache(t *testing.T) {
	CleanupCache()
}
