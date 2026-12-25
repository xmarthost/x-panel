// SPDX-License-Identifier: Apache-2.0

package agentrpc

const (
	MWebPages   = "web.pages"     // the pages shown instead of a website; saves one when name is given
	MFTPLogRead = "usage.ftp_log" // lines of the FTP log of given logins
)

type WebPageReq struct {
	Name    string  `json:"name,omitempty"`
	Content *string `json:"content,omitempty"` // nil = as delivered
	Company string  `json:"company"`           // from Customization, for the marks in the pages
	Contact string  `json:"contact"`           // address of the support page
}

type WebPage struct {
	Name    string `json:"name"`
	Content string `json:"content"`
	Changed bool   `json:"changed"` // not as delivered
}

type WebPages struct {
	Pages []WebPage `json:"pages"`
}

type FTPLogReq struct {
	User   string   `json:"user"`
	Logins []string `json:"logins"`
}

type FTPLogData struct {
	Content string `json:"content"` // base64, gzip
	Lines   int    `json:"lines"`
	Cut     bool   `json:"cut"` // only the newest part
}
