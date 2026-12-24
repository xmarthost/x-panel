package agentrpc

// Folders of a mailbox: sizes, clearing, and the held mail of BoxTrapper.
const (
	MMailFolders = "mail.folders"
	MMailClean   = "mail.clean"
	MMailHeld    = "mail.held"
	MMailRelease = "mail.release"
)

// MailBoxRef names a mailbox; Email "" is the account's own system mailbox.
type MailBoxRef struct {
	User  string `json:"user"`
	Email string `json:"email"`
}

type MailFolder struct {
	Name     string `json:"name"`
	Messages int64  `json:"messages"`
	Bytes    int64  `json:"bytes"`
}

type MailFolders struct {
	Folders []MailFolder `json:"folders"`
}

type MailCleanReq struct {
	User   string `json:"user"`
	Email  string `json:"email"`
	Folder string `json:"folder"`
	What   string `json:"what"`            // all | seen | older | larger
	Value  int    `json:"value,omitempty"` // days or megabytes
}

type MailCleanResult struct {
	Messages int64 `json:"messages"`
	Bytes    int64 `json:"bytes"`
}

type MailHeldReq struct {
	User   string `json:"user"`
	Email  string `json:"email"`
	Folder string `json:"folder"`
}

type HeldMail struct {
	UID     int64  `json:"uid"`
	From    string `json:"from"` // the bare address
	Subject string `json:"subject"`
	Date    string `json:"date"`
	Bytes   int64  `json:"bytes"`
}

type MailHeld struct {
	Messages []HeldMail `json:"messages"`
	Total    int        `json:"total"`
}

type MailReleaseReq struct {
	User   string  `json:"user"`
	Email  string  `json:"email"`
	Folder string  `json:"folder"`
	UIDs   []int64 `json:"uids"`
	Delete bool    `json:"delete"` // otherwise move to the inbox
}
