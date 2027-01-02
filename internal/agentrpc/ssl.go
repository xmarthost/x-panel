package agentrpc

// Certificates an account brings itself.
const (
	MSSLInstall   = "ssl.install"
	MSSLUninstall = "ssl.uninstall"
	MSSLShow      = "ssl.show"
)

type SSLInstall struct {
	User   string `json:"user"`
	Domain string `json:"domain"`
	Cert   string `json:"cert"`
	Key    string `json:"key"` // empty: the key that is installed now
	Bundle string `json:"bundle"`
	Later  bool   `json:"later,omitempty"` // installed only; web.reload follows
}

type SSLInstalled struct {
	Info     SSLInfo `json:"info"`
	Complete bool    `json:"complete"` // the chain leads to a known authority
}

type SSLRef struct {
	User   string `json:"user"`
	Domain string `json:"domain"`
}

type SSLChain struct {
	Chain string `json:"chain"` // PEM, "" when there is none
}
