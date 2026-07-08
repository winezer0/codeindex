package dangerous

func init() {
	register("go", goDangerousFuncs)
}

var goDangerousFuncs = []DangerousFunc{
	{QualName: "os/exec.Command", Name: "Command", Category: CategoryCommandInjection, Package: "os/exec", Description: "执行外部命令，参数未净化可致命令注入", TaintRole: "sink"},
	{QualName: "os/exec.CommandContext", Name: "CommandContext", Category: CategoryCommandInjection, Package: "os/exec", Description: "带上下文执行外部命令，参数未净化可致命令注入", TaintRole: "sink"},
	{QualName: "os.StartProcess", Name: "StartProcess", Category: CategoryCommandInjection, Package: "os", Description: "启动进程，参数未净化可致命令注入", TaintRole: "sink"},
	{QualName: "syscall.Exec", Name: "Exec", Category: CategoryCommandInjection, Package: "syscall", Description: "替换当前进程镜像，参数未净化可致命令注入", TaintRole: "sink"},

	{QualName: "filepath.Join", Name: "Join", Category: CategoryPathTraversal, Package: "path/filepath", Description: "路径拼接，输入含 ../ 可致路径穿越", TaintRole: "sink"},
	{QualName: "path.Join", Name: "Join", Category: CategoryPathTraversal, Package: "path", Description: "路径拼接，输入含 ../ 可致路径穿越", TaintRole: "sink"},

	{QualName: "net/http.Get", Name: "Get", Category: CategorySSRF, Package: "net/http", Description: "HTTP GET，URL 来自用户输入可致 SSRF", TaintRole: "sink"},
	{QualName: "net/http.Post", Name: "Post", Category: CategorySSRF, Package: "net/http", Description: "HTTP POST，URL 来自用户输入可致 SSRF", TaintRole: "sink"},
	{QualName: "net/http.NewRequest", Name: "NewRequest", Category: CategorySSRF, Package: "net/http", Description: "构造 HTTP 请求，URL 来自用户输入可致 SSRF", TaintRole: "sink"},
	{QualName: "net/http.Client.Do", Name: "Do", Category: CategorySSRF, Package: "net/http", Description: "发送 HTTP 请求，URL 来自用户输入可致 SSRF", TaintRole: "sink"},

	{QualName: "database/sql.DB.Exec", Name: "Exec", Category: CategorySQLInjection, Package: "database/sql", Description: "执行 SQL，语句拼接用户输入可致注入", TaintRole: "sink"},
	{QualName: "database/sql.DB.Query", Name: "Query", Category: CategorySQLInjection, Package: "database/sql", Description: "查询 SQL，语句拼接用户输入可致注入", TaintRole: "sink"},
	{QualName: "database/sql.DB.QueryRow", Name: "QueryRow", Category: CategorySQLInjection, Package: "database/sql", Description: "单行查询，语句拼接用户输入可致注入", TaintRole: "sink"},

	{QualName: "encoding/gob.NewDecoder", Name: "NewDecoder", Category: CategoryDeserialization, Package: "encoding/gob", Description: "GOB 反序列化，不可信数据可致反序列化漏洞", TaintRole: "sink"},

	{QualName: "html/template.HTML", Name: "HTML", Category: CategoryXSS, Package: "html/template", Description: "标记为安全 HTML，绕过转义可致 XSS", TaintRole: "sink"},
	{QualName: "html/template.JS", Name: "JS", Category: CategoryXSS, Package: "html/template", Description: "标记为安全 JS，绕过转义可致 XSS", TaintRole: "sink"},
	{QualName: "html/template.URL", Name: "URL", Category: CategoryXSS, Package: "html/template", Description: "标记为安全 URL，绕过转义可致 XSS", TaintRole: "sink"},

	{QualName: "reflect.Value.Call", Name: "Call", Category: CategoryCodeExecution, Package: "reflect", Description: "反射调用，动态执行可致代码执行", TaintRole: "sink"},

	{QualName: "crypto/md5.New", Name: "New", Category: CategoryCryptoMisuse, Package: "crypto/md5", Description: "MD5 已被破解，不应用于安全场景", TaintRole: "sink"},
	{QualName: "crypto/sha1.New", Name: "New", Category: CategoryCryptoMisuse, Package: "crypto/sha1", Description: "SHA1 已被破解，不应用于安全场景", TaintRole: "sink"},
	{QualName: "crypto/des.NewCipher", Name: "NewCipher", Category: CategoryCryptoMisuse, Package: "crypto/des", Description: "DES 密钥过短，不应用于安全场景", TaintRole: "sink"},
	{QualName: "math/rand.Read", Name: "Read", Category: CategoryCryptoMisuse, Package: "math/rand", Description: "伪随机数不应用于安全场景，应使用 crypto/rand", TaintRole: "sink"},

	{QualName: "os.Getenv", Name: "Getenv", Category: CategorySensitiveDataRead, Package: "os", Description: "读取环境变量，可泄露敏感配置", TaintRole: "source"},
	{QualName: "os.ReadFile", Name: "ReadFile", Category: CategorySensitiveDataRead, Package: "os", Description: "读取文件，可泄露敏感数据", TaintRole: "source"},

	{QualName: "os.Open", Name: "Open", Category: CategoryFileRead, Package: "os", Description: "打开文件，路径来自用户输入可致任意文件读取", TaintRole: "sink"},
	{QualName: "os.OpenFile", Name: "OpenFile", Category: CategoryFileRead, Package: "os", Description: "打开文件，路径来自用户输入可致任意文件读取", TaintRole: "sink"},

	{QualName: "os.Create", Name: "Create", Category: CategoryFileWrite, Package: "os", Description: "创建文件，路径来自用户输入可致任意文件写入", TaintRole: "sink"},
	{QualName: "os.WriteFile", Name: "WriteFile", Category: CategoryFileWrite, Package: "os", Description: "写入文件，路径来自用户输入可致任意文件写入", TaintRole: "sink"},

	{QualName: "net.Listen", Name: "Listen", Category: CategoryNetworkBind, Package: "net", Description: "监听端口，绑定 0.0.0.0 可致未授权访问", TaintRole: "sink"},
	{QualName: "net/http.ListenAndServe", Name: "ListenAndServe", Category: CategoryNetworkBind, Package: "net/http", Description: "HTTP 监听，绑定 0.0.0.0 可致未授权访问", TaintRole: "sink"},

	{QualName: "os/exec.Cmd.Start", Name: "Start", Category: CategoryProcessSpawn, Package: "os/exec", Description: "启动进程，参数未净化可致进程注入", TaintRole: "sink"},
	{QualName: "os/exec.Cmd.Run", Name: "Run", Category: CategoryProcessSpawn, Package: "os/exec", Description: "运行进程，参数未净化可致进程注入", TaintRole: "sink"},

	{QualName: "net/http.Redirect", Name: "Redirect", Category: CategoryRedirect, Package: "net/http", Description: "HTTP 重定向，URL 来自用户输入可致开放重定向", TaintRole: "sink"},
}
