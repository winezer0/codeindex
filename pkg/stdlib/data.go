package stdlib

// stdlibEntry 定义一种语言的标准库前缀匹配规则。
type stdlibEntry struct {
	Language string
	Prefixes []string
}

// stdlibSeparators 命名空间分隔符列表，用于精确匹配时区分包边界。
var stdlibSeparators = []string{"/", ":", ".", "\\"}

// stdlibTable 所有语言的标准库前缀匹配表。
var stdlibTable = []stdlibEntry{
	{Language: "go", Prefixes: []string{
		"archive/", "bufio/", "bytes/", "compress/", "container/", "context/",
		"crypto/", "database/", "debug/", "encoding/", "errors", "expvar/",
		"flag", "fmt", "go/", "hash/", "html/", "image/", "index/",
		"io", "log", "math/", "mime/", "net/", "os", "path/",
		"plugin/", "reflect", "regexp", "runtime/", "sort", "strconv",
		"strings", "sync", "syscall/", "testing/", "text/", "time/",
		"unicode/", "unsafe",
	}},
	{Language: "python", Prefixes: []string{
		"abc", "argparse", "array", "ast", "asyncio",
		"base64", "binascii", "bisect", "builtins", "bz2",
		"calendar", "collections", "concurrent", "contextlib", "copy",
		"csv", "ctypes", "dataclasses", "datetime", "decimal",
		"difflib", "dis", "enum", "errno", "fnmatch",
		"fractions", "functools", "gc", "getpass", "glob",
		"gzip", "hashlib", "heapq", "hmac", "html",
		"http", "importlib", "inspect", "io", "ipaddress",
		"itertools", "json", "logging", "lzma", "math",
		"mmap", "multiprocessing", "operator", "os", "pathlib",
		"pickle", "platform", "pprint", "queue", "random",
		"re", "secrets", "select", "shlex", "shutil",
		"signal", "socket", "sqlite3", "ssl", "stat",
		"statistics", "string", "struct", "subprocess", "sys",
		"tempfile", "textwrap", "threading", "time", "timeit",
		"traceback", "types", "typing", "unittest", "urllib",
		"uuid", "warnings", "weakref", "xml", "zipfile",
		"zlib", "zoneinfo",
	}},
	{Language: "javascript", Prefixes: []string{
		"assert", "async_hooks", "buffer", "child_process",
		"cluster", "console", "constants", "crypto",
		"dgram", "diagnostics_channel", "dns", "domain",
		"events", "fs", "http", "http2", "https",
		"inspector", "module", "net", "os", "path",
		"perf_hooks", "process", "punycode", "querystring",
		"readline", "repl", "stream", "string_decoder",
		"sys", "timers", "tls", "trace_events", "tty",
		"url", "util", "v8", "vm", "wasi",
		"worker_threads", "zlib",
	}},
	{Language: "typescript", Prefixes: []string{
		"node:", "@types/node",
	}},
	{Language: "java", Prefixes: []string{
		"java.", "javax.", "jakarta.", "jdk.", "sun.", "com.sun.",
	}},
	{Language: "kotlin", Prefixes: []string{
		"java.", "javax.", "jakarta.", "jdk.", "sun.", "com.sun.",
	}},
	{Language: "scala", Prefixes: []string{
		"java.", "javax.", "jakarta.", "jdk.", "sun.", "com.sun.",
	}},
	{Language: "csharp", Prefixes: []string{
		"System", "Microsoft.", "mscorlib", "netstandard",
	}},
	{Language: "fsharp", Prefixes: []string{
		"System", "Microsoft.", "mscorlib", "netstandard",
	}},
	{Language: "rust", Prefixes: []string{
		"std", "core", "alloc", "proc_macro", "test",
	}},
	{Language: "ruby", Prefixes: []string{
		"English", "Set", "Date", "JSON", "URI", "ERB", "FileUtils",
		"Pathname", "Tempfile", "StringIO", "YAML", "OpenSSL", "Socket",
		"WEBrick", "Rake", "RDoc", "RbConfig", "CGI", "Benchmark",
		"Logger", "Monitor", "OptionParser", "OStruct", "PP", "PrettyPrint",
		"PStore", "Readline", "Resolv", "Rinda", "Ripper", "Timeout",
		"Tracer", "WeakRef",
	}},
	{Language: "dart", Prefixes: []string{
		"dart:",
	}},
	{Language: "cpp", Prefixes: []string{
		"std::", "boost::",
	}},
	{Language: "php", Prefixes: []string{
		"\\",
	}},
}
