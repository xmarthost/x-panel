# xPanel: EasyApache 4 packages through the dnf library. Called with a fixed
# command and a JSON object on standard input; answers with JSON.
#   list               all packages of the source, installed or not
#   plan   {install,remove,upgrade}   what a transaction would do
#   apply  {install,remove,upgrade}   the same, carried out (log on stderr)
import glob, json, os, sys
import dnf, dnf.callback, dnf.exceptions, dnf.transaction

REPO = "EA4"
# CloudLinux lists its packages for EasyApache here, one name per line
MORE = "/etc/cpanel/ea4/additional-pkg-prefixes/*"
# where these come from; the many "rollout" sources are left out, they are slow
CL = ("cl-ea4", "cloudlinux-x86_64-server", "alt-common", "alt-php", "php-els")


def more():
    out = set()
    for f in glob.glob(MORE):
        with open(f, encoding="utf-8", errors="replace") as h:
            out.update(l.strip() for l in h if l.startswith("alt-php"))
    return out


def base(all_repos):
    b = dnf.Base()
    b.conf.read()
    # /etc/dnf/vars: CloudLinux's sources have $almalinux_releasever in their address
    b.conf.substitutions.update_from_etc(b.conf.installroot, b.conf.varsdir)
    b.conf.assumeyes = True
    b.conf.best = False
    b.conf.install_weak_deps = False
    if all_repos:
        b.init_plugins(disabled_glob=["*"], enable_plugins=["post-transaction-actions"])
        b.pre_configure_plugins()
    b.read_all_repos()
    if REPO not in b.repos:
        raise SystemExit("ea4_no_source")
    if not all_repos:
        for r in b.repos.iter_enabled():
            if r.id != REPO and (not r.id.startswith(CL) or "rollout" in r.id):
                r.disable()
            elif r.id != REPO:
                r.skip_if_unavailable = True
    if all_repos:
        b.configure_plugins()
    b.fill_sack(load_system_repo=True)
    return b


def evr(p):
    return p.version + "-" + p.release


def listing():
    b = base(False)
    q = b.sack.query()
    extra = more()
    inst = {p.name: p for p in q.installed().filter(name__glob="ea-*")}
    inst.update({p.name: p for p in q.installed().filter(name__glob="alt-php[0-9][0-9]*") if p.name in extra})
    out = {}
    found = list(q.available().filter(name__glob="ea-*", arch__neq="src").latest())
    if extra:
        found += q.available().filter(name=list(extra), arch__neq="src").latest()
    for p in found:
        if p.name.endswith(("-debuginfo", "-debugsource")) or p.name in out:
            continue
        i = inst.pop(p.name, None)
        out[p.name] = {"name": p.name, "version": evr(p), "summary": p.summary, "installed": evr(i) if i else "",
                       "update": bool(i and p.evr_gt(i))}
    for n, i in inst.items():
        out[n] = {"name": n, "version": evr(i), "summary": i.summary, "installed": evr(i), "update": False}
    return {"packages": sorted(out.values(), key=lambda x: x["name"])}


def fitting(b, req):
    """Leaves out of the removals what a package that stays or comes needs."""
    gone = {p.name: p for p in b.sack.query().installed().filter(name=req.get("remove") or [])}
    inst = b.sack.query().installed()
    new = b.sack.query().available().filter(name=req.get("install") or []).latest()
    while True:
        needed = []
        for n, p in gone.items():
            users = {x.name for x in inst.filter(requires=[p])} - set(gone) | {x.name for x in new.filter(requires=[p])}
            if users - {n}:
                needed.append(n)
        if not needed:
            return list(gone)
        for n in needed:
            del gone[n]


def resolve(b, req):
    missing = []
    if req.get("fit"):
        req["remove"] = fitting(b, req)
    for n in req.get("remove") or []:
        try:
            b.remove(n)
        except dnf.exceptions.MarkingError:
            pass  # not there any more
    for n in req.get("install") or []:
        try:
            b.install(n)
        except dnf.exceptions.MarkingError:
            missing.append(n)
    if req.get("upgrade"):
        for p in b.sack.query().installed().filter(name__glob=["ea-*", "alt-php[0-9][0-9]*"]):
            try:
                b.upgrade(p.name)
            except dnf.exceptions.MarkingError:
                pass
    if missing:
        return {"missing": missing}
    b.resolve(allow_erasing=True)
    res = {"install": [], "remove": [], "upgrade": [], "missing": [], "download": 0}
    new = {i.pkg.name for i in b.transaction if i.action in dnf.transaction.FORWARD_ACTIONS}
    for i in b.transaction:
        p = {"name": i.pkg.name, "version": evr(i.pkg)}
        if i.action == dnf.transaction.PKG_INSTALL:
            res["install"].append(p)
        elif i.action in (dnf.transaction.PKG_UPGRADE, dnf.transaction.PKG_DOWNGRADE):
            res["upgrade"].append(p)
        elif i.action in (dnf.transaction.PKG_REMOVE, dnf.transaction.PKG_OBSOLETED) and i.pkg.name not in new:
            res["remove"].append(p)
        if i.action in dnf.transaction.FORWARD_ACTIONS:
            res["download"] += i.pkg.downloadsize
    for k in ("install", "remove", "upgrade"):
        res[k].sort(key=lambda x: x["name"])
    return res


def say(*a):
    print(*a, file=sys.stderr, flush=True)


class Down(dnf.callback.DownloadProgress):
    def start(self, total_files, total_size, total_drpms=0):
        self.n, self.all = 0, total_files

    def end(self, payload, status, msg):
        self.n += 1
        say("[%d/%d] %s%s" % (self.n, self.all, payload, " - " + str(msg) if msg else ""))


class Trans(dnf.callback.TransactionProgress):
    seen = None

    def progress(self, package, action, ti_done, ti_total, ts_done, ts_total):
        k = (str(package), action)
        if k != self.seen and package is not None:
            self.seen = k
            say("(%s/%s) %s %s" % (ts_done, ts_total, dnf.transaction.ACTIONS.get(action, ""), package))

    def scriptout(self, msgs):
        if msgs:
            say(str(msgs).rstrip())

    def error(self, message):
        say("error: " + str(message))


def apply(b, req):
    res = resolve(b, req)
    if res["missing"]:
        say("not in the package source: " + " ".join(res["missing"]))
        raise SystemExit("ea4_unknown_package")
    if not b.transaction:
        return {"changed": False, "id": 0}
    b.download_packages(b.transaction.install_set, Down())
    for p in b.transaction.install_set:
        r, err = b.package_signature_check(p)
        if r == 1:
            b.package_import_key(p)
        elif r != 0:
            say(err)
            raise SystemExit("ea4_bad_signature")
    tid = b.do_transaction(Trans())
    return {"changed": True, "id": int(tid or 0)}


def main():
    cmd = sys.argv[1]
    req = json.load(sys.stdin) if cmd != "list" else {}
    try:
        if cmd == "list":
            out = listing()
        elif cmd == "plan":
            out = resolve(base(True), req)
        elif cmd == "apply":
            out = apply(base(True), req)
        else:
            raise SystemExit("bad command")
    except dnf.exceptions.DepsolveError as e:
        out = {"conflict": str(e)}
    except dnf.exceptions.Error as e:
        say(str(e))
        raise SystemExit("ea4_source_failed")
    print(json.dumps(out))
    sys.stdout.flush()
    os._exit(0)  # the library's own clean-up is slow and not needed


main()
