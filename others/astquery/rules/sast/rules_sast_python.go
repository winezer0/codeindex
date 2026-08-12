package sast

import (
	"github.com/winezer0/parser/prequery"
)

// Bandit-parity Python SAST ruleset. Patterns target the tree-sitter
// Python grammar; capture names follow the convention
//
//
// Rules are grouped by vulnerability family so adding a rule to a
// family (new pickle helper, another deserialiser) is a one-line
// change.

// ---------------------------------------------------------------------------
// ---------------------------------------------------------------------------

func registerPythonInjection(registry *Registry) {
	registerSAST(registry,
		ruleSpec{
			Name:        "py-eval-use",
			Description: "Python `eval()` invocation 鈥?executes an arbitrary expression. Any caller-controlled input becomes code execution. Use `ast.literal_eval` for safe parsing.",
			Severity:    "error",
			CWE:         "CWE-95",
			OWASP:       "A03:2021-Injection",
			Tags:        []string{"injection", "code-injection"},
			References:  []string{"bandit:B307"},
			Pat: map[string]string{
				"python": `((call function: (identifier) @fn) @match (#eq? @fn "eval"))`,
			},
		},
		ruleSpec{
			Name:        "py-exec-use",
			Description: "Python `exec()` invocation 鈥?runs an arbitrary statement string. Caller-controlled input is full RCE.",
			Severity:    "error",
			CWE:         "CWE-95",
			OWASP:       "A03:2021-Injection",
			Tags:        []string{"injection", "code-injection"},
			References:  []string{"bandit:B102"},
			Pat: map[string]string{
				"python": `((call function: (identifier) @fn) @match (#eq? @fn "exec"))`,
			},
		},
		ruleSpec{
			Name:        "py-compile-use",
			Description: "Python `compile()` invocation 鈥?produces a code object from a string. Useful for ahead-of-time, but a frequent precursor to `eval` / `exec` of user input.",
			Severity:    "warning",
			CWE:         "CWE-95",
			Tags:        []string{"injection", "code-injection"},
			Pat: map[string]string{
				"python": `((call function: (identifier) @fn) @match (#eq? @fn "compile"))`,
			},
		},
		ruleSpec{
			Name:        "py-input-use-py2",
			Description: "Python 2 `input()` evaluates its argument as a Python expression (equivalent to `eval(raw_input())`). On Python 3 this is harmless, but a codebase that targets both runtimes leaks RCE in the older path.",
			Severity:    "warning",
			CWE:         "CWE-20",
			Tags:        []string{"injection", "python2"},
			References:  []string{"bandit:B322"},
			Pat: map[string]string{
				"python": `((call function: (identifier) @fn (#eq? @fn "input")) @match)`,
			},
		},
	)
}

// ---------------------------------------------------------------------------
// ---------------------------------------------------------------------------

func registerPythonDeserialisation(registry *Registry) {
	registerSAST(registry,
		ruleSpec{
			Name:        "py-pickle-load",
			Description: "`pickle.load` / `pickle.loads` / `cPickle.load` / `cPickle.loads` deserialise arbitrary Python objects 鈥?anything attacker-controlled is RCE. Use `json` or a typed schema (msgpack, protobuf).",
			Severity:    "error",
			CWE:         "CWE-502",
			OWASP:       "A08:2021-Software and Data Integrity Failures",
			Tags:        []string{"deserialization", "rce"},
			References:  []string{"bandit:B301", "bandit:B403"},
			Pat: map[string]string{
				"python": `((call function: (attribute object: (identifier) @mod attribute: (identifier) @attr) @target) @match
                              (#match? @mod "^(pickle|cPickle|_pickle|dill)$")
                              (#match? @attr "^(load|loads|Unpickler)$"))`,
			},
		},
		ruleSpec{
			Name:        "py-marshal-load",
			Description: "`marshal.load` / `marshal.loads` 鈥?Python's internal serialisation; arbitrary attacker bytes execute on load. Reserve for pyc files the runtime itself emits.",
			Severity:    "error",
			CWE:         "CWE-502",
			Tags:        []string{"deserialization", "rce"},
			References:  []string{"bandit:B302"},
			Pat: map[string]string{
				"python": `((call function: (attribute object: (identifier) @mod attribute: (identifier) @attr)) @match
                              (#eq? @mod "marshal") (#match? @attr "^(load|loads)$"))`,
			},
		},
		ruleSpec{
			Name:        "py-yaml-load-unsafe",
			Description: "`yaml.load` without an explicit `Loader=yaml.SafeLoader` parses arbitrary YAML tags 鈥?`!!python/object/apply` is RCE. Use `yaml.safe_load` or pass `Loader=yaml.SafeLoader`.",
			Severity:    "error",
			CWE:         "CWE-502",
			OWASP:       "A08:2021-Software and Data Integrity Failures",
			Tags:        []string{"deserialization", "yaml"},
			References:  []string{"bandit:B506"},
			Pat: map[string]string{
				"python": `((call function: (attribute object: (identifier) @mod attribute: (identifier) @attr)) @match
                              (#eq? @mod "yaml") (#eq? @attr "load"))`,
			},
		},
		ruleSpec{
			Name:        "py-shelve-open",
			Description: "`shelve.open(...)` deserialises pickle under the hood; opening an attacker-controlled file means RCE.",
			Severity:    "warning",
			CWE:         "CWE-502",
			Tags:        []string{"deserialization"},
			Pat: map[string]string{
				"python": `((call function: (attribute object: (identifier) @mod attribute: (identifier) @attr)) @match
                              (#eq? @mod "shelve") (#eq? @attr "open"))`,
			},
		},
	)
}

// ---------------------------------------------------------------------------
// 3. Subprocess / shell  (CWE-78)
// ---------------------------------------------------------------------------

func registerPythonSubprocess(registry *Registry) {
	registerSAST(registry,
		ruleSpec{
			Name:        "py-subprocess-shell-true",
			Description: "`subprocess.Popen|call|run|check_output|check_call(..., shell=True)` 鈥?runs the command line through `/bin/sh -c`. Any caller-controlled argument is command injection. Pass an argv list instead.",
			Severity:    "error",
			CWE:         "CWE-78",
			OWASP:       "A03:2021-Injection",
			Tags:        []string{"injection", "command-injection", "subprocess"},
			References:  []string{"bandit:B602", "bandit:B604"},
			Pat: map[string]string{
				"python": `((call
                                function: (attribute object: (identifier) @mod attribute: (identifier) @attr)
                                arguments: (argument_list
                                    (keyword_argument name: (identifier) @kw value: (true)))) @match
                              (#eq? @mod "subprocess")
                              (#match? @attr "^(Popen|call|run|check_output|check_call)$")
                              (#eq? @kw "shell"))`,
			},
		},
		ruleSpec{
			Name:        "py-os-system",
			Description: "`os.system(...)` runs the command via `/bin/sh -c`. Any non-literal argument is command injection 鈥?use `subprocess.run([..], shell=False)`.",
			Severity:    "error",
			CWE:         "CWE-78",
			OWASP:       "A03:2021-Injection",
			Tags:        []string{"injection", "command-injection"},
			References:  []string{"bandit:B605"},
			Pat: map[string]string{
				"python": `((call function: (attribute object: (identifier) @mod attribute: (identifier) @attr)) @match
                              (#eq? @mod "os") (#eq? @attr "system"))`,
			},
		},
		ruleSpec{
			Name:        "py-os-popen",
			Description: "`os.popen(...)` is a thin shim over `subprocess.Popen(..., shell=True)` and inherits the same injection surface. Deprecated since 2.6.",
			Severity:    "error",
			CWE:         "CWE-78",
			Tags:        []string{"injection", "command-injection", "deprecated"},
			References:  []string{"bandit:B605"},
			Pat: map[string]string{
				"python": `((call function: (attribute object: (identifier) @mod attribute: (identifier) @attr)) @match
                              (#eq? @mod "os") (#match? @attr "^(popen|popen2|popen3|popen4)$"))`,
			},
		},
		ruleSpec{
			Name:        "py-os-spawn",
			Description: "`os.spawnl` / `os.spawnv` / `os.spawnle` / `os.spawnve` / `os.exec*` family 鈥?superseded by `subprocess` for a reason; the shell variants (`spawnlpe`, etc.) inherit shell quoting issues.",
			Severity:    "warning",
			CWE:         "CWE-78",
			Tags:        []string{"command-injection", "deprecated"},
			Pat: map[string]string{
				"python": `((call function: (attribute object: (identifier) @mod attribute: (identifier) @attr)) @match
                              (#eq? @mod "os") (#match? @attr "^(spawnl|spawnle|spawnlp|spawnlpe|spawnv|spawnve|spawnvp|spawnvpe|execl|execle|execlp|execlpe|execv|execve|execvp|execvpe)$"))`,
			},
		},
		ruleSpec{
			Name:        "py-commands-getoutput",
			Description: "`commands.getoutput` / `commands.getstatusoutput` 鈥?Python 2 stdlib, shells out via `/bin/sh -c`. Removed in Python 3; flag any lingering imports.",
			Severity:    "warning",
			CWE:         "CWE-78",
			Tags:        []string{"command-injection", "deprecated"},
			References:  []string{"bandit:B404"},
			Pat: map[string]string{
				"python": `((call function: (attribute object: (identifier) @mod attribute: (identifier) @attr)) @match
                              (#eq? @mod "commands") (#match? @attr "^(getoutput|getstatusoutput)$"))`,
			},
		},
		ruleSpec{
			Name:        "py-popen2",
			Description: "`popen2.popen2` / `popen2.popen3` / `popen2.Popen3` / `popen2.Popen4` 鈥?Python 2 stdlib, deprecated. All variants shell-quote arguments themselves and are routinely misused.",
			Severity:    "warning",
			CWE:         "CWE-78",
			Tags:        []string{"command-injection", "deprecated"},
			Pat: map[string]string{
				"python": `((call function: (attribute object: (identifier) @mod attribute: (identifier) @attr)) @match
                              (#eq? @mod "popen2"))`,
			},
		},
		ruleSpec{
			Name:        "py-shell-true-import",
			Description: "`from os import system` or `from subprocess import Popen` 鈥?the rename hides the dangerous call from downstream `os.system` greps. Audit every use site.",
			Severity:    "info",
			CWE:         "CWE-78",
			Tags:        []string{"command-injection", "import-alias"},
			Pat: map[string]string{
				"python": `((import_from_statement
                                module_name: (dotted_name (identifier) @mod)) @match
                              (#match? @mod "^(os|subprocess|commands|popen2)$"))`,
			},
		},
	)
}

// ---------------------------------------------------------------------------
// ---------------------------------------------------------------------------

func registerPythonCryptoWeakHash(registry *Registry) {
	registerSAST(registry,
		ruleSpec{
			Name:        "py-hashlib-weak-direct",
			Description: "`hashlib.md5(...)` / `hashlib.sha1(...)` 鈥?cryptographically broken for any security-sensitive purpose. Use `hashlib.sha256` (or BLAKE2 / SHA-3) for fingerprinting and `argon2` / `bcrypt` / `scrypt` / `pbkdf2_hmac` for password hashing.",
			Severity:    "error",
			CWE:         "CWE-327",
			OWASP:       "A02:2021-Cryptographic Failures",
			Tags:        []string{"crypto", "weak-hash"},
			References:  []string{"bandit:B303", "bandit:B324"},
			Pat: map[string]string{
				"python": `((call function: (attribute object: (identifier) @mod attribute: (identifier) @attr)) @match
                              (#eq? @mod "hashlib") (#match? @attr "^(md5|sha1|md4)$"))`,
			},
		},
		ruleSpec{
			Name:        "py-hashlib-new-weak",
			Description: "`hashlib.new(\"md5\"|\"sha1\"|\"md4\"|\"ripemd160\")` 鈥?same weak-hash story as direct ctor, hidden behind the `new()` factory.",
			Severity:    "error",
			CWE:         "CWE-327",
			OWASP:       "A02:2021-Cryptographic Failures",
			Tags:        []string{"crypto", "weak-hash"},
			References:  []string{"bandit:B324"},
			Pat: map[string]string{
				"python": `((call function: (attribute object: (identifier) @mod attribute: (identifier) @attr)
                                arguments: (argument_list (string) @algo)) @match
                              (#eq? @mod "hashlib") (#eq? @attr "new")
                              (#match? @algo "[\"']?(md5|sha1|md4|ripemd160)[\"']?"))`,
			},
		},
		ruleSpec{
			Name:        "py-pycryptodome-weak-hash",
			Description: "`from Crypto.Hash import MD5|SHA1|MD4|RIPEMD` (or pycryptodome's `Cryptodome.Hash` mirror) 鈥?pycryptodome wrappers for cryptographically-broken hashes.",
			Severity:    "error",
			CWE:         "CWE-327",
			Tags:        []string{"crypto", "weak-hash"},
			Pat: map[string]string{
				"python": `((import_from_statement
                                module_name: (dotted_name) @mod
                                name: (dotted_name (identifier) @name)) @match
                              (#match? @mod "^(Crypto|Cryptodome)\\.Hash$")
                              (#match? @name "^(MD5|MD4|SHA1|RIPEMD)$"))`,
			},
		},
	)
}

// ---------------------------------------------------------------------------
// ---------------------------------------------------------------------------

func registerPythonCryptoWeakCipher(registry *Registry) {
	registerSAST(registry,
		ruleSpec{
			Name:        "py-weak-cipher-pycrypto",
			Description: "`from Crypto.Cipher import DES|ARC2|ARC4|Blowfish` (or pycryptodome's `Cryptodome.Cipher` mirror) 鈥?DES / RC2 / RC4 / 64-bit Blowfish are all broken. Use AES-GCM or ChaCha20-Poly1305.",
			Severity:    "error",
			CWE:         "CWE-327",
			OWASP:       "A02:2021-Cryptographic Failures",
			Tags:        []string{"crypto", "weak-cipher"},
			References:  []string{"bandit:B304"},
			Pat: map[string]string{
				"python": `((import_from_statement
                                module_name: (dotted_name) @mod
                                name: (dotted_name (identifier) @name)) @match
                              (#match? @mod "^(Crypto|Cryptodome)\\.Cipher$")
                              (#match? @name "^(DES|DES3|ARC2|ARC4|XOR|Blowfish)$"))`,
			},
		},
		ruleSpec{
			Name:        "py-cryptography-weak-cipher",
			Description: "`cryptography.hazmat.primitives.ciphers.algorithms.TripleDES|Blowfish|ARC4|IDEA|CAST5|SEED` 鈥?legacy ciphers retained for interop only; new code should use AES-GCM or ChaCha20-Poly1305.",
			Severity:    "warning",
			CWE:         "CWE-327",
			Tags:        []string{"crypto", "weak-cipher"},
			Pat: map[string]string{
				"python": `((call function: (attribute attribute: (identifier) @algo)) @match
                              (#match? @algo "^(TripleDES|Blowfish|ARC4|IDEA|CAST5|SEED)$"))`,
			},
		},
	)
}

// ---------------------------------------------------------------------------
// ---------------------------------------------------------------------------

func registerPythonCryptoModeECB(registry *Registry) {
	registerSAST(registry,
		ruleSpec{
			Name:        "py-aes-mode-ecb",
			Description: "AES in ECB mode (`AES.MODE_ECB` / `modes.ECB()`) 鈥?does not hide patterns in the plaintext; identical blocks produce identical ciphertext. Use AES-GCM or AES-CBC with a random IV + MAC.",
			Severity:    "error",
			CWE:         "CWE-327",
			OWASP:       "A02:2021-Cryptographic Failures",
			Tags:        []string{"crypto", "ecb"},
			References:  []string{"bandit:B305"},
			Pat: map[string]string{
				"python": `((attribute object: (identifier) @mod attribute: (identifier) @attr) @match
                              (#match? @attr "^(MODE_ECB|ECB)$"))`,
			},
		},
	)
}

// ---------------------------------------------------------------------------
// ---------------------------------------------------------------------------

func registerPythonNetwork(registry *Registry) {
	registerSAST(registry,
		ruleSpec{
			Name:        "py-telnetlib-import",
			Description: "`import telnetlib` 鈥?Telnet transmits credentials in cleartext. Use SSH (paramiko / asyncssh) or HTTPS. Removed from stdlib in Python 3.13.",
			Severity:    "error",
			CWE:         "CWE-319",
			OWASP:       "A02:2021-Cryptographic Failures",
			Tags:        []string{"cleartext", "deprecated"},
			References:  []string{"bandit:B401"},
			Pat: map[string]string{
				"python": `((import_statement name: (dotted_name (identifier) @name)) @match (#eq? @name "telnetlib"))`,
			},
		},
		ruleSpec{
			Name:        "py-ftplib-import",
			Description: "`import ftplib` 鈥?FTP transmits credentials in cleartext. Use SFTP (paramiko) or FTPS (`ftplib.FTP_TLS`).",
			Severity:    "warning",
			CWE:         "CWE-319",
			Tags:        []string{"cleartext"},
			References:  []string{"bandit:B402"},
			Pat: map[string]string{
				"python": `((import_statement name: (dotted_name (identifier) @name)) @match (#eq? @name "ftplib"))`,
			},
		},
		ruleSpec{
			Name:        "py-nntplib-import",
			Description: "`import nntplib` 鈥?NNTP transmits credentials in cleartext; deprecated in Python 3.11, removed in 3.13.",
			Severity:    "warning",
			CWE:         "CWE-319",
			Tags:        []string{"cleartext", "deprecated"},
			Pat: map[string]string{
				"python": `((import_statement name: (dotted_name (identifier) @name)) @match (#eq? @name "nntplib"))`,
			},
		},
		ruleSpec{
			Name:        "py-imaplib-no-starttls",
			Description: "`imaplib.IMAP4(...)` (not `IMAP4_SSL`) connects without TLS. Use `IMAP4_SSL` or call `IMAP4.starttls()` immediately after connect.",
			Severity:    "warning",
			CWE:         "CWE-319",
			Tags:        []string{"cleartext"},
			Pat: map[string]string{
				"python": `((call function: (attribute object: (identifier) @mod attribute: (identifier) @attr)) @match
                              (#eq? @mod "imaplib") (#eq? @attr "IMAP4"))`,
			},
		},
		ruleSpec{
			Name:        "py-poplib-no-tls",
			Description: "`poplib.POP3(...)` (not `POP3_SSL`) connects without TLS. POP3 transmits credentials in cleartext otherwise.",
			Severity:    "warning",
			CWE:         "CWE-319",
			Tags:        []string{"cleartext"},
			Pat: map[string]string{
				"python": `((call function: (attribute object: (identifier) @mod attribute: (identifier) @attr)) @match
                              (#eq? @mod "poplib") (#eq? @attr "POP3"))`,
			},
		},
		ruleSpec{
			Name:        "py-smtplib-no-starttls",
			Description: "`smtplib.SMTP(...)` without a subsequent `starttls()` call leaks credentials in cleartext. Use `SMTP_SSL` or call `starttls()` immediately.",
			Severity:    "info",
			CWE:         "CWE-319",
			Tags:        []string{"cleartext"},
			Pat: map[string]string{
				"python": `((call function: (attribute object: (identifier) @mod attribute: (identifier) @attr)) @match
                              (#eq? @mod "smtplib") (#eq? @attr "SMTP"))`,
			},
		},
		ruleSpec{
			Name:        "py-socket-bind-all-interfaces",
			Description: "Socket bound to `0.0.0.0` / empty string 鈥?exposes the service on every interface, often unintentional in development paths shipped to prod. Bind to `127.0.0.1` unless the service is genuinely public.",
			Severity:    "warning",
			CWE:         "CWE-605",
			Tags:        []string{"bind", "all-interfaces"},
			References:  []string{"bandit:B104"},
			Pat: map[string]string{
				"python": `((call function: (attribute attribute: (identifier) @attr)
                                arguments: (argument_list (tuple (string) @host))) @match
                              (#eq? @attr "bind")
                              (#match? @host "^[\"']?(0\\.0\\.0\\.0|::|\\s*)[\"']?$"))`,
			},
		},
	)
}

// ---------------------------------------------------------------------------
// 8. SSL / TLS  (CWE-295, CWE-326)
// ---------------------------------------------------------------------------

func registerPythonSSLTLS(registry *Registry) {
	registerSAST(registry,
		ruleSpec{
			Name:        "py-ssl-unverified-context",
			Description: "`ssl._create_unverified_context()` 鈥?bypasses certificate validation. Lets any MITM impersonate the server.",
			Severity:    "error",
			CWE:         "CWE-295",
			OWASP:       "A02:2021-Cryptographic Failures",
			Tags:        []string{"tls", "no-verify"},
			References:  []string{"bandit:B501"},
			Pat: map[string]string{
				"python": `((call function: (attribute object: (identifier) @mod attribute: (identifier) @attr)) @match
                              (#eq? @mod "ssl") (#eq? @attr "_create_unverified_context"))`,
			},
		},
		ruleSpec{
			Name:        "py-ssl-no-verify",
			Description: "`ssl.CERT_NONE` selected as `verify_mode` 鈥?disables certificate validation. Any MITM with a self-signed cert is accepted.",
			Severity:    "error",
			CWE:         "CWE-295",
			Tags:        []string{"tls", "no-verify"},
			References:  []string{"bandit:B504"},
			Pat: map[string]string{
				"python": `((attribute object: (identifier) @mod attribute: (identifier) @attr) @match
                              (#eq? @mod "ssl") (#eq? @attr "CERT_NONE"))`,
			},
		},
		ruleSpec{
			Name:        "py-ssl-old-protocol",
			Description: "`ssl.PROTOCOL_SSLv2|SSLv3|TLSv1|TLSv1_1` 鈥?broken or deprecated TLS versions. Use `PROTOCOL_TLS_CLIENT` / `PROTOCOL_TLS_SERVER` which negotiate the highest mutually-supported version.",
			Severity:    "error",
			CWE:         "CWE-326",
			OWASP:       "A02:2021-Cryptographic Failures",
			Tags:        []string{"tls", "weak-protocol"},
			References:  []string{"bandit:B502", "bandit:B503"},
			Pat: map[string]string{
				"python": `((attribute object: (identifier) @mod attribute: (identifier) @attr) @match
                              (#eq? @mod "ssl") (#match? @attr "^(PROTOCOL_SSLv2|PROTOCOL_SSLv3|PROTOCOL_TLSv1|PROTOCOL_TLSv1_1)$"))`,
			},
		},
		ruleSpec{
			Name:        "py-paramiko-autoadd-policy",
			Description: "`paramiko.AutoAddPolicy()` 鈥?accepts any host key automatically, defeating SSH host-key verification. Use `paramiko.RejectPolicy()` with a known_hosts file.",
			Severity:    "error",
			CWE:         "CWE-295",
			Tags:        []string{"ssh", "host-key"},
			References:  []string{"bandit:B507"},
			Pat: map[string]string{
				"python": `((call function: (attribute object: (identifier) @mod attribute: (identifier) @attr)) @match
                              (#eq? @mod "paramiko") (#match? @attr "^(AutoAddPolicy|MissingHostKeyPolicy|WarningPolicy)$"))`,
			},
		},
	)
}

// ---------------------------------------------------------------------------
// ---------------------------------------------------------------------------

func registerPythonXML(registry *Registry) {
	registerSAST(registry,
		ruleSpec{
			Name:        "py-xml-etree-no-defusedxml",
			Description: "`from xml.etree import 鈥 / `import xml.etree.鈥 鈥?stdlib XML parser is vulnerable to XXE + billion-laughs. Use `defusedxml.ElementTree` instead. Rule fires on the import; review the call site.",
			Severity:    "error",
			CWE:         "CWE-611",
			OWASP:       "A05:2021-Security Misconfiguration",
			Tags:        []string{"xxe", "xml"},
			References:  []string{"bandit:B313", "bandit:B314"},
			Pat: map[string]string{
				"python": `((import_from_statement module_name: (dotted_name) @mod) @match
				                 (#match? @mod "^xml\\.etree(\\.|$)"))
				                ((import_statement name: (dotted_name) @mod) @match
				                 (#match? @mod "^xml\\.etree(\\.|$)"))`,
			},
		},
		ruleSpec{
			Name:        "py-xml-sax-no-defusedxml",
			Description: "`xml.sax.*` import 鈥?XXE-vulnerable stdlib parser. Use `defusedxml.sax`.",
			Severity:    "error",
			CWE:         "CWE-611",
			Tags:        []string{"xxe", "xml"},
			References:  []string{"bandit:B317"},
			Pat: map[string]string{
				"python": `((import_from_statement module_name: (dotted_name) @mod) @match
				                 (#match? @mod "^xml\\.sax(\\.|$)"))
				                ((import_statement name: (dotted_name) @mod) @match
				                 (#match? @mod "^xml\\.sax(\\.|$)"))`,
			},
		},
		ruleSpec{
			Name:        "py-xml-minidom-no-defusedxml",
			Description: "`xml.dom.minidom` import 鈥?XXE-vulnerable stdlib parser. Use `defusedxml.minidom`.",
			Severity:    "error",
			CWE:         "CWE-611",
			Tags:        []string{"xxe", "xml"},
			References:  []string{"bandit:B318"},
			Pat: map[string]string{
				"python": `((import_from_statement module_name: (dotted_name) @mod
				                  name: (dotted_name (identifier) @name)) @match
				                 (#eq? @mod "xml.dom") (#eq? @name "minidom"))
				                ((import_from_statement module_name: (dotted_name) @mod) @match
				                 (#eq? @mod "xml.dom.minidom"))
				                ((import_statement name: (dotted_name) @mod) @match
				                 (#eq? @mod "xml.dom.minidom"))`,
			},
		},
		ruleSpec{
			Name:        "py-xml-pulldom-no-defusedxml",
			Description: "`xml.dom.pulldom` import 鈥?XXE-vulnerable stdlib parser. Use `defusedxml.pulldom`.",
			Severity:    "error",
			CWE:         "CWE-611",
			Tags:        []string{"xxe", "xml"},
			Pat: map[string]string{
				"python": `((import_from_statement module_name: (dotted_name) @mod
				                  name: (dotted_name (identifier) @name)) @match
				                 (#eq? @mod "xml.dom") (#eq? @name "pulldom"))
				                ((import_from_statement module_name: (dotted_name) @mod) @match
				                 (#eq? @mod "xml.dom.pulldom"))
				                ((import_statement name: (dotted_name) @mod) @match
				                 (#eq? @mod "xml.dom.pulldom"))`,
			},
		},
		ruleSpec{
			Name:        "py-lxml-no-resolve-entities",
			Description: "`lxml` import 鈥?XXE-vulnerable unless every parser is built with `resolve_entities=False`. Use `defusedxml.lxml`, or audit every call site manually.",
			Severity:    "warning",
			CWE:         "CWE-611",
			Tags:        []string{"xxe", "xml", "lxml"},
			Pat: map[string]string{
				"python": `((import_from_statement module_name: (dotted_name) @mod) @match
				                 (#match? @mod "^lxml(\\.|$)"))
				                ((import_statement name: (dotted_name) @mod) @match
				                 (#match? @mod "^lxml(\\.|$)"))`,
			},
		},
		ruleSpec{
			Name:        "py-xmlrpc-import",
			Description: "`import xmlrpc.client` / `import xmlrpc.server` 鈥?XML-RPC unmarshals method arguments via the standard XML parser; same XXE risk as raw `xml.etree`. Use `defusedxml.xmlrpc.monkey_patch()` or migrate to JSON-RPC.",
			Severity:    "warning",
			CWE:         "CWE-611",
			Tags:        []string{"xxe", "xml-rpc"},
			References:  []string{"bandit:B411"},
			Pat: map[string]string{
				"python": `((import_statement name: (dotted_name) @name) @match (#match? @name "^xmlrpc(\\.client|\\.server)?$"))`,
			},
		},
	)
}

// ---------------------------------------------------------------------------
// 10. Django  (CWE-79 / CWE-89 / CWE-489 / CWE-352)
// ---------------------------------------------------------------------------

func registerPythonDjango(registry *Registry) {
	registerSAST(registry,
		ruleSpec{
			Name:        "py-django-mark-safe",
			Description: "`django.utils.safestring.mark_safe(...)` 鈥?flags arbitrary text as safe-from-escaping. Calling with user input is XSS.",
			Severity:    "error",
			CWE:         "CWE-79",
			OWASP:       "A03:2021-Injection",
			Tags:        []string{"xss", "django"},
			References:  []string{"bandit:B703"},
			Pat: map[string]string{
				"python": `((call function: [(identifier) @fn (attribute attribute: (identifier) @fn)]) @match (#eq? @fn "mark_safe"))`,
			},
		},
		ruleSpec{
			Name:        "py-django-extra-method",
			Description: "Django ORM `.extra(...)` clause 鈥?bypasses ORM escaping and lets raw SQL fragments through.",
			Severity:    "error",
			CWE:         "CWE-89",
			OWASP:       "A03:2021-Injection",
			Tags:        []string{"sqli", "django"},
			References:  []string{"bandit:B610"},
			Pat: map[string]string{
				"python": `((call function: (attribute attribute: (identifier) @fn)) @match (#eq? @fn "extra"))`,
			},
		},
		ruleSpec{
			Name:        "py-django-raw-query",
			Description: "Django ORM `.raw(...)` clause 鈥?executes raw SQL on the manager; trivially exploitable with user input.",
			Severity:    "error",
			CWE:         "CWE-89",
			OWASP:       "A03:2021-Injection",
			Tags:        []string{"sqli", "django"},
			References:  []string{"bandit:B611"},
			Pat: map[string]string{
				"python": `((call function: (attribute attribute: (identifier) @fn)) @match (#eq? @fn "raw"))`,
			},
		},
		ruleSpec{
			Name:        "py-django-csrf-exempt",
			Description: "`@csrf_exempt` decorator disables CSRF protection on a view. Use `@csrf_protect` or design the view to be safe-by-default.",
			Severity:    "warning",
			CWE:         "CWE-352",
			OWASP:       "A01:2021-Broken Access Control",
			Tags:        []string{"csrf", "django"},
			Pat: map[string]string{
				"python": `((decorator [(identifier) @fn (attribute attribute: (identifier) @fn) (call function: [(identifier) @fn (attribute attribute: (identifier) @fn)])]) @match (#eq? @fn "csrf_exempt"))`,
			},
		},
		ruleSpec{
			Name:        "py-django-debug-true",
			Description: "`DEBUG = True` at module scope in settings 鈥?leaks stack traces, environment, and SECRET_KEY in error pages.",
			Severity:    "warning",
			CWE:         "CWE-489",
			OWASP:       "A05:2021-Security Misconfiguration",
			Tags:        []string{"django", "debug"},
			Pat: map[string]string{
				"python": `((assignment left: (identifier) @name right: (true)) @match (#eq? @name "DEBUG"))`,
			},
		},
		ruleSpec{
			Name:        "py-django-allowed-hosts-wildcard",
			Description: "`ALLOWED_HOSTS = ['*']` 鈥?disables Django's Host header validation. Allows host header attacks (cache poisoning, password-reset poisoning).",
			Severity:    "warning",
			CWE:         "CWE-942",
			Tags:        []string{"django", "host-header"},
			Pat: map[string]string{
				"python": `((assignment left: (identifier) @name right: (list (string) @host)) @match
                              (#eq? @name "ALLOWED_HOSTS") (#match? @host "[\"']?\\*[\"']?"))`,
			},
		},
	)
}

// ---------------------------------------------------------------------------
// 11. Flask  (CWE-489 / CWE-79)
// ---------------------------------------------------------------------------

func registerPythonFlask(registry *Registry) {
	registerSAST(registry,
		ruleSpec{
			Name:        "py-flask-debug-true",
			Description: "`app.run(debug=True)` 鈥?exposes the Werkzeug debugger on the network. Anyone who hits the dev server can run arbitrary Python via the debug console.",
			Severity:    "error",
			CWE:         "CWE-489",
			OWASP:       "A05:2021-Security Misconfiguration",
			Tags:        []string{"flask", "debug"},
			References:  []string{"bandit:B201"},
			Pat: map[string]string{
				"python": `((call function: (attribute attribute: (identifier) @fn)
                                arguments: (argument_list (keyword_argument name: (identifier) @kw value: (true)))) @match
                              (#eq? @fn "run") (#eq? @kw "debug"))`,
			},
		},
		ruleSpec{
			Name:        "py-flask-render-template-string",
			Description: "`flask.render_template_string(...)` 鈥?Jinja2 templating from a runtime string; if the string contains user input, this is SSTI / RCE.",
			Severity:    "warning",
			CWE:         "CWE-94",
			OWASP:       "A03:2021-Injection",
			Tags:        []string{"flask", "ssti"},
			Pat: map[string]string{
				"python": `((call function: [(identifier) @fn (attribute attribute: (identifier) @fn)]) @match (#eq? @fn "render_template_string"))`,
			},
		},
		ruleSpec{
			Name:        "py-flask-redirect-user-input",
			Description: "`flask.redirect(...)` to a value that flows from `request.*` 鈥?open redirect. Validate against an allow-list of paths.",
			Severity:    "info",
			CWE:         "CWE-601",
			Tags:        []string{"flask", "open-redirect"},
			Pat: map[string]string{
				"python": `((call function: [(identifier) @fn (attribute attribute: (identifier) @fn)]
                                arguments: (argument_list (attribute object: (identifier) @src))) @match
                              (#eq? @fn "redirect") (#eq? @src "request"))`,
			},
		},
		ruleSpec{
			Name:        "py-flask-send-file-user-input",
			Description: "`flask.send_file(path)` where `path` flows from `request.*` 鈥?path traversal: an attacker reads any file the process can open. Resolve and validate against a base directory.",
			Severity:    "error",
			CWE:         "CWE-22",
			OWASP:       "A01:2021-Broken Access Control",
			Tags:        []string{"flask", "path-traversal"},
			Pat: map[string]string{
				"python": `((call function: [(identifier) @fn (attribute attribute: (identifier) @fn)]
                                arguments: (argument_list (attribute object: (identifier) @src))) @match
                              (#eq? @fn "send_file") (#eq? @src "request"))`,
			},
		},
	)
}

// ---------------------------------------------------------------------------
// 12. Jinja2  (CWE-79)
// ---------------------------------------------------------------------------

func registerPythonJinja(registry *Registry) {
	registerSAST(registry,
		ruleSpec{
			Name:        "py-jinja2-autoescape-false",
			Description: "`jinja2.Environment(autoescape=False)` 鈥?explicitly opts out of HTML escaping. Any user-controlled variable rendered into a template becomes XSS.",
			Severity:    "error",
			CWE:         "CWE-79",
			OWASP:       "A03:2021-Injection",
			Tags:        []string{"xss", "jinja2"},
			References:  []string{"bandit:B701"},
			Pat: map[string]string{
				"python": `((call function: (attribute object: (identifier) @mod attribute: (identifier) @attr)
                                arguments: (argument_list (keyword_argument name: (identifier) @kw value: (false)))) @match
                              (#eq? @mod "jinja2") (#eq? @attr "Environment") (#eq? @kw "autoescape"))`,
			},
		},
		ruleSpec{
			Name:        "py-mako-template-no-default-filters",
			Description: "`mako.template.Template(...)` without `default_filters=['h']` doesn't HTML-escape by default 鈥?XSS when used to render web responses.",
			Severity:    "info",
			CWE:         "CWE-79",
			Tags:        []string{"xss", "mako"},
			Pat: map[string]string{
				"python": `((call function: (attribute object: (identifier) @mod attribute: (identifier) @attr)) @match
                              (#eq? @mod "mako") (#eq? @attr "Template"))`,
			},
		},
	)
}

// ---------------------------------------------------------------------------
// ---------------------------------------------------------------------------

func registerPythonSQLi(registry *Registry) {
	registerSAST(registry,
		ruleSpec{
			Name:        "py-sqli-execute-format",
			Description: "`cursor.execute(\"...{}...\".format(x))` 鈥?Python str.format() builds the query before the driver sees it. The driver's placeholder mechanism (`%s` + `params` tuple) is bypassed entirely.",
			Severity:    "error",
			CWE:         "CWE-89",
			OWASP:       "A03:2021-Injection",
			Tags:        []string{"sqli", "format"},
			Pat: map[string]string{
				"python": `((call function: (attribute attribute: (identifier) @fn)
                                arguments: (argument_list
                                    (call function: (attribute attribute: (identifier) @sfn)))) @match
                              (#match? @fn "^(execute|executemany|raw|fetch|fetchall|fetchone)$") (#eq? @sfn "format"))`,
			},
		},
		ruleSpec{
			Name:        "py-sqli-execute-percent",
			Description: "`cursor.execute(\"... %s ...\" % values)` 鈥?Python % formatting builds the query string before parameterisation. Same SQL-injection risk as `.format()`.",
			Severity:    "error",
			CWE:         "CWE-89",
			OWASP:       "A03:2021-Injection",
			Tags:        []string{"sqli", "percent-format"},
			Pat: map[string]string{
				"python": `((call function: (attribute attribute: (identifier) @fn)
                                arguments: (argument_list
                                    (binary_operator operator: "%"))) @match
                              (#match? @fn "^(execute|executemany|raw|fetch|fetchall|fetchone)$"))`,
			},
		},
		ruleSpec{
			Name:        "py-sqli-execute-fstring",
			Description: "`cursor.execute(f\"... {val} ...\")` 鈥?f-string interpolation runs before the driver; user-controlled `val` is SQL-injection.",
			Severity:    "error",
			CWE:         "CWE-89",
			OWASP:       "A03:2021-Injection",
			Tags:        []string{"sqli", "fstring"},
			Pat: map[string]string{
				"python": `((call function: (attribute attribute: (identifier) @fn)
                                arguments: (argument_list (string (interpolation)))) @match
                              (#match? @fn "^(execute|executemany|raw|fetch|fetchall|fetchone)$"))`,
			},
		},
		ruleSpec{
			Name:        "py-sqlalchemy-text-with-fstring",
			Description: "`sqlalchemy.text(f\"...\")` 鈥?building the SQL text via f-string interpolation rather than `:bindparam` placeholders is SQL-injection.",
			Severity:    "error",
			CWE:         "CWE-89",
			OWASP:       "A03:2021-Injection",
			Tags:        []string{"sqli", "sqlalchemy"},
			Pat: map[string]string{
				"python": `((call function: [(identifier) @fn (attribute attribute: (identifier) @fn)]
                                arguments: (argument_list (string (interpolation)))) @match
                              (#eq? @fn "text"))`,
			},
		},
	)
}

// ---------------------------------------------------------------------------
// 14. Hardcoded credentials  (CWE-798)
// ---------------------------------------------------------------------------

func registerPythonHardcoded(registry *Registry) {
	registerSAST(registry,
		ruleSpec{
			Name:        "py-hardcoded-credential-keyword-arg",
			Description: "Function call passes a credential-like keyword argument with a non-trivial string literal, embedding the credential in source control. Move it to an environment variable or secrets manager.",
			Severity:    "error",
			CWE:         "CWE-798",
			OWASP:       "A07:2021-Identification and Authentication Failures",
			Tags:        []string{"secrets", "credentials"},
			References:  []string{"bandit:B106"},
			Pat: map[string]string{
				"python": `((call arguments: (argument_list
                                (keyword_argument name: (identifier) @name value: (string) @val))) @match
                              (#match? @name "(?i)^(password|passwd|pass|secret|api_?key|token|aws_?secret(_?key)?|access_?key|private_?key)$"))`,
			},
			PostFilter: secretLiteralLooksReal,
		},
		ruleSpec{
			Name:        "py-hardcoded-credential-default-arg",
			Description: "Function default parameter named like a credential (`password=\"...\"`, `api_key=\"...\"`) with a non-trivial string literal 鈥?exposed in `help()` output and source control.",
			Severity:    "error",
			CWE:         "CWE-798",
			Tags:        []string{"secrets", "credentials"},
			References:  []string{"bandit:B107"},
			Pat: map[string]string{
				"python": `((default_parameter name: (identifier) @name value: (string) @val) @match
                              (#match? @name "(?i)^(password|passwd|pass|secret|api_?key|token|aws_?secret(_?key)?|access_?key|private_?key)$"))`,
			},
			PostFilter: secretLiteralLooksReal,
		},
		ruleSpec{
			Name:        "py-django-secret-key-hardcoded",
			Description: "`SECRET_KEY = \"...\"` literal in Django settings 鈥?must be loaded from env / KMS, not committed.",
			Severity:    "error",
			CWE:         "CWE-798",
			Tags:        []string{"secrets", "django"},
			Pat: map[string]string{
				"python": `((assignment left: (identifier) @name right: (string) @val) @match (#eq? @name "SECRET_KEY"))`,
			},
			PostFilter: secretLiteralLooksReal,
		},
	)
}

// secretLiteralLooksReal drops obvious placeholder strings so the
// credential detectors don't spam every example / test fixture.
// Shared by py-hardcoded-credential-* and py-django-secret-key-*.
func secretLiteralLooksReal(qr prequery.QueryResult, _ []byte) bool {
	v, ok := qr.Captures["val"]
	if !ok {
		return false
	}
	text := trimQuotes(v.Text)
	if len(text) < 8 {
		return false
	}
	low := lower(text)
	for _, marker := range []string{"todo", "fixme", "changeme", "placeholder", "example", "your-", "xxx", "***", "...", "<", "test", "demo", "dummy", "sample"} {
		if containsStr(low, marker) {
			return false
		}
	}
	return true
}

// ---------------------------------------------------------------------------
// 15. Insecure random  (CWE-330)
// ---------------------------------------------------------------------------

func registerPythonRandom(registry *Registry) {
	registerSAST(registry,
		ruleSpec{
			Name:        "py-random-for-secret",
			Description: "`random.random` / `random.randint` / `random.choice` / `random.choices` etc. 鈥?`random` is a Mersenne Twister, not cryptographically secure. Use `secrets` module for any token / id / key.",
			Severity:    "warning",
			CWE:         "CWE-330",
			OWASP:       "A02:2021-Cryptographic Failures",
			Tags:        []string{"crypto", "insecure-random"},
			References:  []string{"bandit:B311"},
			Pat: map[string]string{
				"python": `((call function: (attribute object: (identifier) @mod attribute: (identifier) @attr)) @match
                              (#eq? @mod "random") (#match? @attr "^(random|randint|randrange|choice|choices|sample|uniform|getrandbits|shuffle)$"))`,
			},
		},
		ruleSpec{
			Name:        "py-uuid1-predictable",
			Description: "`uuid.uuid1()` embeds the host MAC address and a timestamp 鈥?predictable across hosts. Use `uuid.uuid4()` for unguessable identifiers.",
			Severity:    "info",
			CWE:         "CWE-330",
			Tags:        []string{"random", "uuid"},
			Pat: map[string]string{
				"python": `((call function: (attribute object: (identifier) @mod attribute: (identifier) @attr)) @match
                              (#eq? @mod "uuid") (#eq? @attr "uuid1"))`,
			},
		},
	)
}

// ---------------------------------------------------------------------------
// ---------------------------------------------------------------------------

func registerPythonFilesystem(registry *Registry) {
	registerSAST(registry,
		ruleSpec{
			Name:        "py-tempfile-mktemp",
			Description: "`tempfile.mktemp()` 鈥?race-prone: the returned name can be created by another process between the call and the open. Use `tempfile.mkstemp()` or `tempfile.NamedTemporaryFile()`.",
			Severity:    "error",
			CWE:         "CWE-377",
			Tags:        []string{"tempfile", "race"},
			References:  []string{"bandit:B306"},
			Pat: map[string]string{
				"python": `((call function: (attribute object: (identifier) @mod attribute: (identifier) @attr)) @match
                              (#eq? @mod "tempfile") (#eq? @attr "mktemp"))`,
			},
		},
		ruleSpec{
			Name:        "py-hardcoded-tmp-path",
			Description: "Hardcoded `/tmp/...` / `/var/tmp/...` path passed to `open(...)` / `os.path.join` etc. 鈥?predictable temp paths invite symlink attacks. Use `tempfile.mkstemp()`.",
			Severity:    "warning",
			CWE:         "CWE-377",
			Tags:        []string{"tempfile", "race"},
			References:  []string{"bandit:B108"},
			Pat: map[string]string{
				"python": `((string) @match (#match? @match "^[\"'](/tmp|/var/tmp|/dev/shm)/[^\"']+[\"']$"))`,
			},
		},
		ruleSpec{
			Name:        "py-chmod-world-writable",
			Description: "`os.chmod(..., 0o666)` / `0o777` / `stat.S_IWOTH` 鈥?world-writable file. Almost always a privilege-management bug.",
			Severity:    "warning",
			CWE:         "CWE-732",
			Tags:        []string{"permissions"},
			References:  []string{"bandit:B103"},
			Pat: map[string]string{
				"python": `((call function: (attribute object: (identifier) @mod attribute: (identifier) @attr)
                                arguments: (argument_list (_) (integer) @mode)) @match
                              (#eq? @mod "os") (#eq? @attr "chmod")
                              (#match? @mode "^(0o?7[0-7]7|0o?6[0-7]6)$"))`,
			},
		},
	)
}

// ---------------------------------------------------------------------------
// ---------------------------------------------------------------------------

func registerPythonArchive(registry *Registry) {
	registerSAST(registry,
		ruleSpec{
			Name:        "py-tarfile-extractall",
			Description: "`tarfile.extractall(...)` without `filter=` (3.12+) or per-member path validation 鈥?\"tar slip\" / path-traversal: a malicious archive writes outside the destination.",
			Severity:    "warning",
			CWE:         "CWE-22",
			Tags:        []string{"path-traversal", "tar-slip"},
			References:  []string{"bandit:B202"},
			Pat: map[string]string{
				"python": `((call function: (attribute attribute: (identifier) @fn)) @match
                              (#match? @fn "^(extractall|extract)$"))`,
			},
			PostFilter: func(qr prequery.QueryResult, _ []byte) bool {
				m, ok := qr.Captures["match"]
				if !ok {
					return true
				}
				// 3.12+'s `filter=` kwarg (filter="data" / "tar"
				// the call safe. If the caller passed it, drop
				// the match.
				return !containsStr(m.Text, "filter=")
			},
		},
		ruleSpec{
			Name:        "py-shutil-unpack-archive-user-input",
			Description: "`shutil.unpack_archive(...)` 鈥?no per-member validation; identical zipslip / tarslip exposure as raw `tarfile.extractall`.",
			Severity:    "info",
			CWE:         "CWE-22",
			Tags:        []string{"path-traversal"},
			Pat: map[string]string{
				"python": `((call function: (attribute object: (identifier) @mod attribute: (identifier) @attr)) @match
                              (#eq? @mod "shutil") (#eq? @attr "unpack_archive"))`,
			},
		},
	)
}

// ---------------------------------------------------------------------------
// 18. Insecure imports of removed / weak modules
// ---------------------------------------------------------------------------

func registerPythonImports(registry *Registry) {
	registerSAST(registry,
		ruleSpec{
			Name:        "py-import-pickle",
			Description: "`import pickle` / `import cPickle` / `import dill` 鈥?flag every site so an audit can ensure no `load()` is called on untrusted bytes.",
			Severity:    "info",
			CWE:         "CWE-502",
			Tags:        []string{"deserialization", "audit-hook"},
			References:  []string{"bandit:B403"},
			Pat: map[string]string{
				"python": `((import_statement name: (dotted_name (identifier) @name)) @match (#match? @name "^(pickle|cPickle|dill|_pickle)$"))`,
			},
		},
		ruleSpec{
			Name:        "py-import-subprocess",
			Description: "`import subprocess` 鈥?flag for audit. Most uses are fine, but cohort-wide most command-injection vulns trace back to this module.",
			Severity:    "info",
			CWE:         "CWE-78",
			Tags:        []string{"audit-hook"},
			References:  []string{"bandit:B404"},
			Pat: map[string]string{
				"python": `((import_statement name: (dotted_name (identifier) @name)) @match (#eq? @name "subprocess"))`,
			},
		},
	)
}

// ---------------------------------------------------------------------------
// 19. Logging  (CWE-117, CWE-94)
// ---------------------------------------------------------------------------

func registerPythonLogging(registry *Registry) {
	registerSAST(registry,
		ruleSpec{
			Name:        "py-logging-config-listen",
			Description: "`logging.config.listen()` 鈥?accepts a config update on a TCP socket; any caller can re-program the logger to call arbitrary handlers. RCE-class.",
			Severity:    "error",
			CWE:         "CWE-94",
			Tags:        []string{"logging", "remote-config"},
			Pat: map[string]string{
				"python": `((call function: (attribute object: (attribute object: (identifier) @mod attribute: (identifier) @sub) attribute: (identifier) @fn)) @match
                              (#eq? @mod "logging") (#eq? @sub "config") (#eq? @fn "listen"))`,
			},
		},
	)
}

// ---------------------------------------------------------------------------
// 20. requests / urllib  (CWE-295, CWE-918, CWE-22)
// ---------------------------------------------------------------------------

func registerPythonRequests(registry *Registry) {
	registerSAST(registry,
		ruleSpec{
			Name:        "py-requests-verify-false",
			Description: "`requests.get|post|put|delete|...(verify=False)` 鈥?disables TLS certificate verification. Any MITM with a self-signed cert intercepts the request.",
			Severity:    "error",
			CWE:         "CWE-295",
			OWASP:       "A02:2021-Cryptographic Failures",
			Tags:        []string{"tls", "no-verify"},
			References:  []string{"bandit:B501"},
			Pat: map[string]string{
				"python": `((call function: (attribute object: (identifier) @mod attribute: (identifier) @attr)
                                arguments: (argument_list (keyword_argument name: (identifier) @kw value: (false)))) @match
                              (#match? @mod "^(requests|httpx)$") (#match? @attr "^(get|post|put|delete|patch|head|options|request|Session)$")
                              (#eq? @kw "verify"))`,
			},
		},
		ruleSpec{
			Name:        "py-urlopen-file-scheme",
			Description: "`urllib.urlopen(...)` / `urllib.request.urlopen(...)` / `urllib2.urlopen(...)` accepts any URL 鈥?`file://` reads local files, `http://attacker/` is SSRF. Validate the scheme allow-list.",
			Severity:    "warning",
			CWE:         "CWE-918",
			OWASP:       "A10:2021-Server-Side Request Forgery (SSRF)",
			Tags:        []string{"ssrf"},
			References:  []string{"bandit:B310"},
			Pat: map[string]string{
				"python": `((call function: (attribute object: (identifier) @mod attribute: (identifier) @attr)) @match
				                 (#match? @mod "^(urllib|urllib2|urllib3|request)$") (#match? @attr "^(urlopen|urlretrieve)$"))
				                ((call function: (attribute object: (attribute attribute: (identifier) @mid) attribute: (identifier) @attr)) @match
				                 (#eq? @mid "request") (#match? @attr "^(urlopen|urlretrieve)$"))`,
			},
		},
		ruleSpec{
			Name:        "py-requests-host-validation",
			Description: "`requests.get(<dynamic url>, ...)` 鈥?flag every request whose URL flows from a non-literal expression. The agent should verify SSRF is impossible at every site (allow-list of hosts, fixed-URL pattern).",
			Severity:    "info",
			CWE:         "CWE-918",
			Tags:        []string{"ssrf", "audit-hook"},
			Pat: map[string]string{
				"python": `((call function: (attribute object: (identifier) @mod attribute: (identifier) @attr)
                                arguments: (argument_list . (call) @url)) @match
                              (#match? @mod "^(requests|httpx)$") (#match? @attr "^(get|post|put|delete|patch|head|options|request)$"))`,
			},
		},
	)
}

// ---------------------------------------------------------------------------
// 21. Paramiko / SSH
// ---------------------------------------------------------------------------

func registerPythonParamiko(registry *Registry) {
	registerSAST(registry,
		ruleSpec{
			Name:        "py-paramiko-exec-command",
			Description: "`paramiko.SSHClient.exec_command(cmd)` 鈥?the remote shell parses `cmd`. Any caller-controlled portion of `cmd` is remote command injection.",
			Severity:    "warning",
			CWE:         "CWE-78",
			Tags:        []string{"command-injection", "ssh"},
			Pat: map[string]string{
				"python": `((call function: (attribute attribute: (identifier) @fn)) @match (#eq? @fn "exec_command"))`,
			},
		},
	)
}

// ---------------------------------------------------------------------------
// ---------------------------------------------------------------------------

func registerPythonExceptionHandling(registry *Registry) {
	registerSAST(registry,
		ruleSpec{
			Name:        "py-try-except-continue",
			Description: "`except: continue` 鈥?silently swallows every exception inside a loop. Production debugging gets nothing; consider logging or narrowing the except.",
			Severity:    "info",
			CWE:         "CWE-703",
			Tags:        []string{"exception", "swallow"},
			References:  []string{"bandit:B112"},
			Pat: map[string]string{
				"python": `((except_clause (block (continue_statement) @body)) @match)`,
			},
		},
	)
}

// ---------------------------------------------------------------------------
// strings.ToLower / strings.Contains so the rule files don't repeat
// the import.
// ---------------------------------------------------------------------------

func trimQuotes(s string) string {
	if len(s) >= 2 {
		first, last := s[0], s[len(s)-1]
		if (first == '"' || first == '\'' || first == '`') && first == last {
			return s[1 : len(s)-1]
		}
	}
	return s
}

func lower(s string) string {
	out := make([]byte, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		out[i] = c
	}
	return string(out)
}

func containsStr(haystack, needle string) bool {
	if len(needle) == 0 {
		return true
	}
	if len(needle) > len(haystack) {
		return false
	}
	last := len(haystack) - len(needle)
	for i := 0; i <= last; i++ {
		if haystack[i:i+len(needle)] == needle {
			return true
		}
	}
	return false
}
