package main

// Commands a WHM server runs here over SSH when its Transfer Tool scans this
// server: it reads their output. The layout of the output is theirs, so it
// must not change.

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/xmarthost/x-panel/internal/compat"
)

// The versions of the commands WHM asks for: with an older one, or none, it
// copies its own programs here, and those need parts of its panel.
const (
	analyzeVersion = "1.6"
	dumpDBVersion  = "1.2"
	pkgacctVersion = "5.0"
)

// quotaUse reads "repquota -aup": kilobytes and number of files of every user.
func quotaUse(out string) (kb, files map[string]int64) {
	kb, files = map[string]int64{}, map[string]int64{}
	for l := range strings.Lines(out) {
		f := strings.Fields(l)
		if len(f) < 8 || len(f[1]) != 2 || strings.Trim(f[1], "+-") != "" {
			continue
		}
		k, err1 := strconv.ParseInt(f[2], 10, 64)
		n, err2 := strconv.ParseInt(f[6], 10, 64)
		if err1 == nil && err2 == nil { // one line for every file system
			kb[f[0]] += k
			files[f[0]] += n
		}
	}
	return kb, files
}

// diskUse is the use of every account: from the quotas, and where they are
// off from the numbers the panel has (without the number of files).
func diskUse() (kb, files map[string]int64, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	out, _ := exec.CommandContext(ctx, "repquota", "-aup").Output() // also fails when one of the file systems has no quotas
	kb, files = quotaUse(string(out))
	d, err := compatWHM("listaccts", nil)
	if err != nil {
		return nil, nil, err
	}
	use, n := map[string]int64{}, map[string]int64{}
	l, _ := d["acct"].([]any)
	for _, x := range l {
		a, _ := x.(map[string]any)
		u := fmt.Sprint(a["user"])
		if _, ok := kb[u]; ok {
			use[u], n[u] = kb[u], files[u]
			continue
		}
		mb, err := strconv.ParseInt(strings.TrimSuffix(fmt.Sprint(a["diskused"]), "M"), 10, 64)
		if err == nil {
			use[u] = mb * 1024
		}
	}
	return use, n, nil
}

func dumpUse(name string) func(scriptArgs) error {
	return func(scriptArgs) error {
		kb, files, err := diskUse()
		if err != nil {
			return err
		}
		if name == "dumpinodes" {
			kb = files
		}
		users := make([]string, 0, len(kb))
		for u := range kb {
			users = append(users, u)
		}
		sort.Strings(users)
		fmt.Printf("# %s v1\n", name)
		for _, u := range users {
			fmt.Printf("%s=%d\n", u, kb[u])
		}
		return nil
	}
}

var reMajor = regexp.MustCompile(`^[0-9]+\.[0-9]+`)

// analyzeConfig tells what matters for copying accounts from here.
func analyzeConfig(o scriptArgs) error {
	if o.has("version") {
		fmt.Println("analyze_config VERSION", analyzeVersion)
		return nil
	}
	fmt.Print("\nmysql-host: localhost\n")
	var ips []string
	l, err := net.InterfaceAddrs()
	if err != nil {
		return err
	}
	for _, a := range l {
		if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && !n.IP.IsLoopback() {
			ips = append(ips, n.IP.String())
		}
	}
	fmt.Println("ips:", strings.Join(ips, ","))
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	client := "mysql"
	if _, err := exec.LookPath("mariadb"); err == nil {
		client = "mariadb"
	}
	if b, err := exec.CommandContext(ctx, client, "-N", "-B", "-e", "SELECT @@open_files_limit, @@max_allowed_packet, VERSION()").Output(); err == nil {
		if f := strings.Fields(string(b)); len(f) >= 3 {
			fmt.Printf("mysql-open-files-limit:%s\nmysql-max-allowed-packet:%s\nmysql-version: %s\n", f[0], f[1], reMajor.FindString(f[2]))
		}
	}
	var st syscall.Statfs_t
	if err := syscall.Statfs("/home", &st); err != nil {
		return err
	}
	fmt.Printf("pkgacct-target: /home\npkgacct-target-blocks_free: %d\npkgacct-target-inodes_free: %d\n", st.Bavail*uint64(st.Bsize)/1024, st.Ffree)
	return nil
}

type dbOwner struct {
	Owner string `json:"owner"`
}

// dumpDatabases lists all databases and database users with their accounts.
func dumpDatabases(o scriptArgs) error {
	if o.has("version") {
		fmt.Println("dump_databases_and_users VERSION", dumpDBVersion)
		return nil
	}
	if err := compat.TakePackers(); err != nil { // the scan has just brought them
		fmt.Fprintln(os.Stderr, err)
	}
	type set map[string]map[string]dbOwner
	out := map[string]set{"dbs": {"MYSQL": {}, "PGSQL": {}}, "users": {"MYSQL": {}, "PGSQL": {}}}
	d, err := compatWHM("list_databases", nil)
	if err != nil {
		return err
	}
	l, _ := d["payload"].([]any)
	for _, x := range l {
		m, _ := x.(map[string]any)
		kind := "MYSQL"
		if fmt.Sprint(m["engine"]) == "postgresql" {
			kind = "PGSQL"
			out["users"][kind][fmt.Sprint(m["name"])] = dbOwner{fmt.Sprint(m["cpuser"])} // its user has the same name
		}
		out["dbs"][kind][fmt.Sprint(m["name"])] = dbOwner{fmt.Sprint(m["cpuser"])}
	}
	maps, _ := filepath.Glob(compat.Var + "/databases/*.json")
	for _, f := range maps {
		var m struct {
			MYSQL struct {
				Owner string         `json:"owner"`
				Users map[string]any `json:"dbusers"`
			}
		}
		b, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(b, &m); err != nil {
			return fmt.Errorf("%s: %w", f, err)
		}
		for u := range m.MYSQL.Users {
			out["users"]["MYSQL"][u] = dbOwner{m.MYSQL.Owner}
		}
	}
	b, err := json.Marshal(out)
	if err != nil {
		return err
	}
	fmt.Print(string(b))
	return nil
}

// confTool: settings of services are not handed over in the format of that
// command, so it names no module; the Transfer Tool then offers none.
func confTool(o scriptArgs) error {
	if o.has("query-module-info") {
		fmt.Println("--- {}")
		return nil
	}
	return fmt.Errorf("the settings of services cannot be copied with this command here")
}
