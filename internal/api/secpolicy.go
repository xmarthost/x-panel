// SPDX-License-Identifier: Apache-2.0

package api

import (
	"context"
	"crypto/sha256"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	rpc "github.com/xmarthost/x-panel/internal/agentrpc"
	"github.com/xmarthost/x-panel/internal/netsec"
	"github.com/xmarthost/x-panel/internal/rbac"
	"github.com/xmarthost/x-panel/internal/store"
	"github.com/xmarthost/x-panel/internal/validate"
)

// Security policies of the logins: required password strength per service, password
// age, two-factor authentication for everybody, and questions at unknown addresses.

// passwordKinds are the services with a strength of their own.
var passwordKinds = []string{"createacct", "virtual", "ftp", "mysql", "postgres", "passwd"}

const (
	defaultStrength = 50
	questionCount   = 4 // to set up
	questionAsk     = 2 // asked at a login
)

// minStrength is the strength a new password of this kind needs.
func (s *Server) minStrength(kind string) int {
	if n := s.settingInt("minpw_"+kind, -1); n >= 0 {
		return n
	}
	return s.settingInt("minpw_default", defaultStrength)
}

type StrengthReq struct {
	Default int             `json:"default"`
	Kinds   map[string]*int `json:"kinds"` // null = the default
}

type SecPolicy struct {
	KnownIP   bool `json:"known_ip"`   // questions at unknown addresses
	TwoFactor bool `json:"two_factor"` // everybody needs a second factor
	Strength  bool `json:"strength"`   // a weak password has to be changed at the login
	Age       bool `json:"age"`
	MaxAge    int  `json:"max_age"` // days
}

type QuestionItem struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

type QuestionsReq struct {
	Items []QuestionItem `json:"items"`
}

type KnownIPReq struct {
	IP string `json:"ip"`
}

func (s *Server) mountSecPolicy(r chi.Router) {
	s.mountExtAdmin(r)
	s.mountMailAdmin(r)
	const tg = "security"
	s.opPerm(r, rbac.SecurityRead, "GET", "/admin/password-strength", tg, "Required password strength per service", nil, s.h(s.strengthGet))
	s.opPerm(r, rbac.SecurityWrite, "PUT", "/admin/password-strength", tg, "Set the required password strength", StrengthReq{}, s.h(s.strengthPut))
	s.opPerm(r, rbac.SecurityRead, "GET", "/admin/security-policy", tg, "Security policies of the logins", nil, s.h(s.secPolicyGet))
	s.opPermReauth(r, rbac.SecurityWrite, "PUT", "/admin/security-policy", tg, "Change the security policies of the logins", SecPolicy{}, s.h(s.secPolicyPut))
	s.opPerm(r, rbac.SecurityRead, "GET", "/admin/host-access", tg, "Host Access Control: rules in their order", nil, agentGet[rpc.HostAccess](s, rpc.MHostAccessGet))
	s.opPermReauth(r, rbac.FirewallWrite, "PUT", "/admin/host-access", tg, "Host Access Control: replace the rules", rpc.HostAccessSetParams{}, s.h(s.hostAccessPut))
	s.opPerm(r, rbac.SecurityRead, "GET", "/admin/userdir", tg, "Addresses of the form /~user: settings per host name", nil, s.h(s.userdirGet))
	s.opPerm(r, rbac.SecurityWrite, "PUT", "/admin/userdir", tg, "Set where accounts can be reached as /~user", Userdir{}, s.h(s.userdirPut))
	s.opPerm(r, rbac.SecurityRead, "GET", "/admin/security-advisor", tg, "Check the settings of the server for security problems", nil, s.h(s.securityAdvisor))
}

func (s *Server) mountQuestions(r chi.Router) {
	s.op(r, "GET", "/account/questions", "account", "Own security questions and known addresses", nil, s.h(s.questionsGet))
	s.op(r, "PUT", "/account/questions", "account", "Set the security questions with their answers", QuestionsReq{}, s.h(s.questionsPut))
	s.op(r, "POST", "/account/questions/ips", "account", "Add a known address or network", KnownIPReq{}, s.h(s.knownIPAdd))
	s.op(r, "DELETE", "/account/questions/ips", "account", "Remove a known address (?ip=)", nil, s.h(s.knownIPDel))
}

// ---- password strength ----------------------------------------------------------------

func (s *Server) strengthGet(http.ResponseWriter, *http.Request) (any, error) {
	kinds := map[string]any{}
	for _, k := range passwordKinds {
		kinds[k] = nil
		if n := s.settingInt("minpw_"+k, -1); n >= 0 {
			kinds[k] = n
		}
	}
	return map[string]any{"default": s.settingInt("minpw_default", defaultStrength), "kinds": kinds, "order": passwordKinds}, nil
}

func (s *Server) strengthPut(w http.ResponseWriter, r *http.Request) (any, error) {
	var in StrengthReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if in.Default < 0 || in.Default > 100 {
		return nil, badField("invalid_strength", "default")
	}
	keys, set := []string{"minpw_default"}, map[string]string{"minpw_default": strconv.Itoa(in.Default)}
	for _, k := range passwordKinds {
		v, ok := in.Kinds[k]
		if !ok {
			continue
		}
		keys = append(keys, "minpw_"+k)
		if v == nil {
			set["minpw_"+k] = "-1"
			continue
		}
		if *v < 0 || *v > 100 {
			return nil, badField("invalid_strength", k)
		}
		set["minpw_"+k] = strconv.Itoa(*v)
	}
	if err := s.setAll(keys, set); err != nil {
		return nil, err
	}
	s.audit(r, "security.strength", "", string(mustJSON(set)), true)
	return s.strengthGet(w, r)
}

// ---- policies -------------------------------------------------------------------------

func (s *Server) secPolicy() SecPolicy {
	on := func(k string) bool { return s.Store.Get(k, "0") == "1" }
	return SecPolicy{KnownIP: on("secpol_ip"), TwoFactor: on("secpol_2fa"), Strength: on("secpol_strength"), Age: on("secpol_age"), MaxAge: s.settingInt("secpol_max_age", 90)}
}

func (s *Server) secPolicyGet(http.ResponseWriter, *http.Request) (any, error) {
	return s.secPolicy(), nil
}

func (s *Server) secPolicyPut(w http.ResponseWriter, r *http.Request) (any, error) {
	var in SecPolicy
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if in.MaxAge < 1 || in.MaxAge > 3650 {
		return nil, badField("invalid_days", "max_age")
	}
	if in.KnownIP { // whoever switches it on stays logged in from here
		if err := s.addKnownIP(r.Context(), userOf(r).ID, s.clientIP(r)); err != nil {
			return nil, err
		}
	}
	b := map[bool]string{true: "1", false: "0"}
	set := map[string]string{"secpol_ip": b[in.KnownIP], "secpol_2fa": b[in.TwoFactor], "secpol_strength": b[in.Strength], "secpol_age": b[in.Age], "secpol_max_age": strconv.Itoa(in.MaxAge)}
	if err := s.setAll(sortedKeys(set), set); err != nil {
		return nil, err
	}
	s.audit(r, "security.policy", "", string(mustJSON(set)), true)
	return in, nil
}

// loginPolicy marks a password that is too weak or too old: the panel opens
// only the page that changes it. The password was checked before.
func (s *Server) loginPolicy(ctx context.Context, u *store.User, password string) {
	p := s.secPolicy()
	if u.MustChange || u.Demo {
		return
	}
	bad := p.Strength && validate.Strength(password) < s.minStrength("passwd")
	if p.Age && u.Username != rootUser { // the age of root's password is a matter of the system
		var at int64
		if err := s.Store.R.QueryRowContext(ctx, `SELECT CASE WHEN password_changed_at>0 THEN password_changed_at ELSE created_at END FROM users WHERE id=?`, u.ID).Scan(&at); err == nil {
			bad = bad || time.Since(time.Unix(at, 0)) > time.Duration(p.MaxAge)*24*time.Hour
		}
	}
	if !bad {
		return
	}
	if _, err := s.Store.DB.ExecContext(ctx, `UPDATE users SET must_change_password=1 WHERE id=?`, u.ID); err != nil {
		s.Log.Warn("password policy", "err", err)
		return
	}
	u.MustChange = true
}

// mustDo names what a login has to finish before the panel opens: password,
// two_factor or questions.
func (s *Server) mustDo(r *http.Request, u *store.User) string {
	ss := sessionOf(r)
	if ss == nil || ss.ImpersonatorID != 0 || tokenOf(r) != nil || realmOf(r) == RealmWebmail {
		return ""
	}
	if u.MustChange {
		return "password"
	}
	if u.Demo {
		return ""
	}
	p := s.secPolicy()
	if p.TwoFactor && !u.TOTPEnabled {
		return "two_factor"
	}
	if p.KnownIP && len(s.questionsOf(r.Context(), u.ID)) == 0 && !s.knownIP(r.Context(), u.ID, s.clientIP(r)) {
		return "questions"
	}
	return ""
}

// ---- security questions ---------------------------------------------------------------

type question struct{ text, hash string }

func (s *Server) questionsOf(ctx context.Context, uid int64) []question {
	out := []question{}
	rows, err := s.Store.R.QueryContext(ctx, `SELECT question, answer_hash FROM security_questions WHERE user_id=? ORDER BY n`, uid)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var q question
		if rows.Scan(&q.text, &q.hash) == nil {
			out = append(out, q)
		}
	}
	return out
}

func (s *Server) knownIPs(ctx context.Context, uid int64) []string {
	out := []string{}
	rows, err := s.Store.R.QueryContext(ctx, `SELECT ip FROM known_ips WHERE user_id=? ORDER BY added_at DESC, ip`, uid)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var ip string
		if rows.Scan(&ip) == nil {
			out = append(out, ip)
		}
	}
	return out
}

func (s *Server) knownIP(ctx context.Context, uid int64, ip string) bool {
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return false
	}
	for _, k := range s.knownIPs(ctx, uid) {
		if p, err := netsec.ParseCIDR(k); err == nil && p.Contains(a.Unmap()) {
			return true
		}
	}
	return false
}

func (s *Server) addKnownIP(ctx context.Context, uid int64, ip string) error {
	v, ok := normIPOrCIDR(ip)
	if !ok {
		return badField("invalid_ip", "ip")
	}
	_, err := s.Store.DB.ExecContext(ctx, `INSERT OR IGNORE INTO known_ips(user_id,ip,added_at) VALUES(?,?,?)`, uid, v, time.Now().Unix())
	return err
}

// plainAnswer ignores capitals and extra spaces.
func plainAnswer(a string) string { return strings.ToLower(strings.Join(strings.Fields(a), " ")) }

// pickQuestions chooses which questions an address is asked: always the same
// ones, so that nobody can reload until the easy one comes.
func pickQuestions(uid int64, ip string, n int) []int {
	h := sha256.Sum256([]byte(strconv.FormatInt(uid, 10) + "|" + ip))
	first := int(h[0]) % n
	out := []int{first}
	if n > 1 {
		out = append(out, (first+1+int(h[1])%(n-1))%n)
	}
	return out[:min(questionAsk, n)]
}

// checkAddress asks the security questions when the address is not known. It
// returns the questions, or nil when the login may go on.
func (s *Server) checkAddress(r *http.Request, u *store.User, ip string, answers []string) (any, error) {
	ctx := r.Context()
	if !s.secPolicy().KnownIP || u.Demo || s.knownIP(ctx, u.ID, ip) {
		return nil, nil
	}
	list := s.questionsOf(ctx, u.ID)
	if len(list) == 0 { // set up after the login (mustDo)
		return nil, nil
	}
	pick := pickQuestions(u.ID, ip, len(list))
	if len(answers) == 0 {
		qs := []string{}
		for _, i := range pick {
			qs = append(qs, list[i].text)
		}
		return map[string]any{"questions": qs}, nil
	}
	ok := len(answers) == len(pick)
	for n, i := range pick {
		a := ""
		if n < len(answers) {
			a = plainAnswer(answers[n])
		}
		good, err := s.checkPassword(ctx, list[i].hash, trunc(a, 200))
		if err != nil {
			return nil, err
		}
		ok = ok && good
	}
	if !ok {
		s.recordFailure(r, ip, u.Username)
		s.authFailure(r, u.Username, ip, "bad answer")
		s.audit(r, "auth.login", u.Username, "wrong security answer", false)
		return nil, &apiError{Status: 401, Code: "wrong_answer"}
	}
	return nil, s.addKnownIP(ctx, u.ID, ip)
}

func (s *Server) questionsGet(_ http.ResponseWriter, r *http.Request) (any, error) {
	u, qs := userOf(r), []string{}
	for _, q := range s.questionsOf(r.Context(), u.ID) {
		qs = append(qs, q.text)
	}
	return map[string]any{"policy": s.secPolicy().KnownIP, "count": questionCount, "questions": qs, "ips": s.knownIPs(r.Context(), u.ID), "client_ip": s.clientIP(r)}, nil
}

func (s *Server) questionsPut(w http.ResponseWriter, r *http.Request) (any, error) {
	var in QuestionsReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if len(in.Items) != questionCount {
		return nil, bad("questions_needed")
	}
	seen, hashes := map[string]bool{}, []string{}
	for i, q := range in.Items {
		f := "question" + strconv.Itoa(i+1)
		in.Items[i].Question = strings.TrimSpace(q.Question)
		if in.Items[i].Question == "" || utf8.RuneCountInString(q.Question) > 200 || len(plainAnswer(q.Answer)) < 3 || len(q.Answer) > 200 {
			return nil, badField("invalid_question", f)
		}
		if k := strings.ToLower(in.Items[i].Question); seen[k] {
			return nil, badField("question_twice", f)
		} else {
			seen[k] = true
		}
		h, err := s.hashPassword(r.Context(), plainAnswer(q.Answer))
		if err != nil {
			return nil, err
		}
		hashes = append(hashes, h)
	}
	u := userOf(r)
	tx, err := s.Store.DB.BeginTx(r.Context(), nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(r.Context(), `DELETE FROM security_questions WHERE user_id=?`, u.ID); err != nil {
		return nil, err
	}
	for i, q := range in.Items {
		if _, err := tx.ExecContext(r.Context(), `INSERT INTO security_questions(user_id,n,question,answer_hash) VALUES(?,?,?,?)`, u.ID, i+1, q.Question, hashes[i]); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	if ss := sessionOf(r); ss == nil || ss.ImpersonatorID == 0 {
		if err := s.addKnownIP(r.Context(), u.ID, s.clientIP(r)); err != nil {
			return nil, err
		}
	}
	s.audit(r, "account.questions", u.Username, "", true)
	return s.questionsGet(w, r)
}

func (s *Server) knownIPAdd(w http.ResponseWriter, r *http.Request) (any, error) {
	var in KnownIPReq
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	u := userOf(r)
	if len(s.knownIPs(r.Context(), u.ID)) >= 200 {
		return nil, bad("too_many")
	}
	if err := s.addKnownIP(r.Context(), u.ID, in.IP); err != nil {
		return nil, err
	}
	s.audit(r, "account.known_ip", in.IP, "added", true)
	return s.questionsGet(w, r)
}

func (s *Server) knownIPDel(w http.ResponseWriter, r *http.Request) (any, error) {
	ip := r.URL.Query().Get("ip")
	if _, err := s.Store.DB.ExecContext(r.Context(), `DELETE FROM known_ips WHERE user_id=? AND ip=?`, userOf(r).ID, ip); err != nil {
		return nil, err
	}
	s.audit(r, "account.known_ip", ip, "removed", true)
	return s.questionsGet(w, r)
}

// ---- Host Access Control --------------------------------------------------------------

func (s *Server) hostAccessPut(_ http.ResponseWriter, r *http.Request) (any, error) {
	var in rpc.HostAccessSetParams
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if len(in.Rules) > netsec.MaxHostRules {
		return nil, bad("too_many")
	}
	for i, x := range in.Rules {
		c, err := netsec.CleanHostRule(x)
		if err != nil {
			return nil, badField("invalid_access_rule", "rule"+strconv.Itoa(i+1))
		}
		in.Rules[i] = c
	}
	// the address of the administrator keeps SSH and the administration panel
	if a, err := netip.ParseAddr(s.clientIP(r)); err == nil {
		for _, port := range []int{netsecSSHPort, s.Cfg.AdminPort} {
			if !netsec.HostAllows(in.Rules, a, port) {
				return nil, badMsg("fw_lockout", a.String()+" port "+strconv.Itoa(port))
			}
		}
	}
	var out rpc.HostAccess
	err := s.agentCall(r, rpc.MHostAccessSet, in, &out)
	s.audit(r, "security.host_access", "", string(mustJSON(in.Rules)), err == nil)
	return out, err
}
