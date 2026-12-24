#!/bin/bash
# xPanel end-to-end suite for List Accounts (runs INSIDE a disposable server as root):
# search, suspend lock, custom limits, move between partitions, rename, terminate.
# Makes a small XFS image and mounts it at /home2 when nothing is mounted there.
#   XP_ADMIN_PASS=… ./accounts.sh
cd "$(dirname "$0")"
source ./lib.sh
A="la${XP_TAG}"; B="ln${XP_TAG}"; R="lr${XP_TAG}"; DOM="$A.$XP_TLD"
PW="LaPass${RANDOM}x9"; MP="MailPass${RANDOM}y7"; FP="FtpPass${RANDOM}z5"; RP="RsPass${RANDOM}q3"
acc() { api admin "$1" "/api/v1/admin/accounts/{id}$2" "/api/v1/admin/accounts/$ID$2" "${3-}"; }
row() { api admin GET /api/v1/admin/accounts "/api/v1/admin/accounts?by=domain&q=$DOM"; echo "$BODY" | jq -r ".[0].$1"; }
job() { # waits for the job in BODY; prints the finished job
  local id; id=$(jqb .job_id); [ "$id" = null ] && { echo "no job: $BODY"; return 1; }
  for _ in $(seq 400); do api admin GET '/api/v1/jobs/{id}' "/api/v1/jobs/$id"; case "$(jqb .status)" in queued|running) sleep 2;; *) break;; esac; done
  echo "$BODY" >> "$XP_OUT/ev/account-jobs.json"; [ "$(jqb .status)" = succeeded ] || { echo "$BODY"; return 1; }
}
site() { curl -s --noproxy '*' -m 20 -H "Host: $DOM" http://127.0.0.1/who.php; }
site_is() { local o; o=$(site); [ "$o" = "$1 row-1 $SUM" ] || { echo "got: ${o:0:200} want: $1 row-1 $SUM"; return 1; }; }
imap() { curl -s -k -m 30 --noproxy '*' "imaps://127.0.0.1/INBOX" -u "info@$DOM:$MP" -X 'SEARCH ALL'; }
mail_in() { swaks --server 127.0.0.1 --from t@$DOM --to "info@$DOM" --header "Subject: $1" >/dev/null 2>&1; for _ in $(seq 40); do [ "$(imap | tr -d '\r' | wc -w)" -ge "$(($2 + 2))" ] && return 0; sleep 1; done; echo "mails: $(imap)"; return 1; }
ftp_up() { echo "$1" > /tmp/la.txt; curl -s -m 60 --noproxy '*' --ssl-reqd -k -T /tmp/la.txt "ftp://127.0.0.1/la.txt" --user "$FL:$FP" && grep -q "$1" "$(getent passwd "$2" | cut -d: -f6)/public_html/la.txt"; }
tree() { (cd "$1" && find . -path ./tmp -prune -o -path ./logs -prune -o -path ./mail -prune -o -type f -name 'f*.bin' -print0 | sort -z | xargs -0 sha256sum | sha256sum | cut -c1-16); }
sql() { mysql -N -h 127.0.0.1 -u "$DBU" -p"$FP" "$DB" -e 'SELECT v FROM t' 2>/dev/null; }

# after <user> <base>: everything the customer uses works
after() {
  local u=$1 base=$2 mails=$3 home=$2/$1
  check "$AREA" "home is $home, real directory owned by $u" bash -c "[ \"\$(getent passwd $u | cut -d: -f6)\" = $home ] && [ -d $home ] && [ ! -L $home ] && [ \"\$(stat -c %U $home)\" = $u ]"
  check "$AREA" "website: PHP runs as $u, reads its database and file" wait_for 30 site_is "$u"
  check "$AREA" "all files identical" bash -c "[ '$(tree "$home")' = '$TREE' ] || { echo '$(tree "$home") $TREE'; false; }"
  check "$AREA" "mail arrives and is read over IMAP" mail_in "after $AREA" "$mails"
  check "$AREA" "FTPS upload works ($FL)" ftp_up "ftp $AREA" "$u"
  check "$AREA" "PHP writes the account's error log" bash -c "echo '<?php error_log(\"$AREA\");' > $home/public_html/el.php; chown $u:$u $home/public_html/el.php; curl -s --noproxy '*' -o /dev/null -H 'Host: $DOM' http://127.0.0.1/el.php; grep -q $AREA $home/logs/php-error.log"
  check "$AREA" "cron job kept" bash -c "crontab -l -u $u | grep -q la-cron"
  check "$AREA" "SELinux labels as on a normal home" bash -c "! selinuxenabled 2>/dev/null || { a=\$(ls -Zd $home/public_html | cut -d: -f3); b=\$(matchpathcon -n /home/$u/public_html | cut -d: -f3); [ \"\$a\" = \"\$b\" ] || { echo \$a \$b; false; }; }"
  check "$AREA" "web server configuration valid, nothing left behind" bash -c "nginx -t 2>&1 | grep -q successful && [ -z \"\$(ls /etc/xpanel/relocate 2>/dev/null)\" ] && [ -z \"\$(ls -A /home/.xpanel-moving /home2/.xpanel-moving 2>/dev/null | grep -v : )\" ]"
}

ROLE_OF_SESSION=admin login admin admin "$XP_ADMIN_USER" "$XP_ADMIN_PASS"; check la-setup "admin login" code_is 200
if ! mountpoint -q /home2; then
  mkdir -p /home2; truncate -s 1500M /var/tmp/home2.img; mkfs.xfs -q /var/tmp/home2.img; mount -o loop,uquota /var/tmp/home2.img /home2
fi
check la-setup "/home2 is a separate filesystem" mountpoint /home2
api admin GET /api/v1/admin/partitions /api/v1/admin/partitions; check la-setup "both partitions offered" bash -c "[ \"\$(echo '$BODY' | jq -r '[.partitions[].path]|join(\",\")')\" = /home,/home2 ] || { echo '$BODY'; false; }"
api admin POST /api/v1/admin/packages /api/v1/admin/packages "{\"name\":\"la1-$XP_TAG\",\"disk_mb\":300,\"bandwidth_mb\":10000,\"max_domains\":3,\"max_subdomains\":5,\"max_aliases\":3,\"max_email\":10,\"max_db\":3,\"max_ftp\":3,\"mail_quota_mb\":100}"; check la-setup "package 1" code_2xx
api admin POST /api/v1/admin/packages /api/v1/admin/packages "{\"name\":\"la2-$XP_TAG\",\"disk_mb\":500,\"bandwidth_mb\":10000,\"max_domains\":3,\"max_subdomains\":5,\"max_aliases\":3,\"max_email\":10,\"max_db\":3,\"max_ftp\":3,\"mail_quota_mb\":100}"
api admin GET /api/v1/admin/packages /api/v1/admin/packages; P1=$(jqb "[.[]|select(.name==\"la1-$XP_TAG\")][0].id"); P2=$(jqb "[.[]|select(.name==\"la2-$XP_TAG\")][0].id")
api admin POST /api/v1/admin/accounts /api/v1/admin/accounts "{\"username\":\"$R\",\"domain\":\"$R.$XP_TLD\",\"email\":\"r@$XP_TLD\",\"password\":\"$RP\",\"package_id\":$P1,\"role\":\"reseller\",\"max_accounts\":5,\"reseller_disk_mb\":5000}"; check la-setup "reseller" code_is 200; RID=$(jqb .account.id)
api admin POST /api/v1/admin/accounts /api/v1/admin/accounts "{\"username\":\"$A\",\"domain\":\"$DOM\",\"email\":\"o@$XP_TLD\",\"password\":\"$PW\",\"package_id\":$P1,\"role\":\"user\"}"; check la-setup "account $A" code_is 200; ID=$(jqb .account.id)
login u user "$A" "$PW"; check la-setup "user login" code_is 200
api u POST /api/v1/user/databases /api/v1/user/databases '{"name":"shop"}'; check la-setup "database" code_2xx
api u GET /api/v1/user/databases /api/v1/user/databases; DB=$(jqb '[..|objects|select(.name?|strings|endswith("_shop"))][0].name'); DBID=$(jqb '[..|objects|select(.name?|strings|endswith("_shop"))][0].id')
api u POST /api/v1/user/db-users /api/v1/user/db-users "{\"name\":\"app\",\"password\":\"$FP\"}"; DBC=$CODE; DBB=$BODY
api u GET /api/v1/user/databases /api/v1/user/databases; DBU=$(jqb '[..|objects|select(.name?|strings|endswith("_app"))][0].name'); DUID=$(jqb '[..|objects|select(.name?|strings|endswith("_app"))][0].id')
api u POST /api/v1/user/db-grants /api/v1/user/db-grants "{\"db_id\":$DBID,\"user_id\":$DUID,\"privileges\":[\"ALL\"]}"; check la-setup "database user and grant ($DBC)" code_2xx
api u POST /api/v1/user/email/accounts /api/v1/user/email/accounts "{\"domain\":\"$DOM\",\"local\":\"info\",\"password\":\"$MP\",\"quota_mb\":50}"; check la-setup "mailbox" code_2xx
api u POST /api/v1/user/ftp /api/v1/user/ftp "{\"login\":\"up\",\"domain\":\"$DOM\",\"password\":\"$FP\",\"dir\":\"public_html\",\"quota_mb\":50}"; check la-setup "FTP account" code_2xx
api u GET /api/v1/user/ftp /api/v1/user/ftp; FL=$(jqb '[..|objects|select(.login?!=null)|.login][0]')
api u POST /api/v1/user/cron /api/v1/user/cron '{"minute":"3","hour":"3","dom":"*","month":"*","dow":"*","command":"echo la-cron >/dev/null"}'; check la-setup "cron job" code_2xx
H=/home/$A
runuser -u "$A" -- bash -c "mkdir -p $H/public_html/d/e; for i in 1 2 3 4 5 6; do head -c 9000000 /dev/urandom > $H/public_html/d/e/f\$i.bin; done; for i in \$(seq 300); do echo \$i > $H/public_html/d/f_\$i.bin; done; ln -s $H/public_html/d $H/public_html/link; chmod 600 $H/public_html/d/e/f1.bin"
SUM=$(sha256sum "$H/public_html/d/e/f2.bin" | cut -c1-12)
mysql -h 127.0.0.1 -u "$DBU" -p"$FP" "$DB" -e "CREATE TABLE t(v VARCHAR(20)); INSERT INTO t VALUES('row-1')" 2>/dev/null
cat > "$H/public_html/who.php" <<P
<?php \$m=new mysqli('localhost','$DBU','$FP','$DB'); echo trim(shell_exec('id -un')).' '.\$m->query('SELECT v FROM t')->fetch_row()[0].' '.substr(hash_file('sha256',__DIR__.'/link/e/f2.bin'),0,12);
P
chown "$A:$A" "$H/public_html/who.php"
TREE=$(tree "$H"); AREA=la-before; after "$A" /home 1

# ---- list ----
AREA=la-list
for by in domain username user_domain ip package; do
  case $by in domain) q=$DOM;; username|user_domain) q=$A;; ip) q=$(row ip);; package) q=la1-$XP_TAG;; esac
  api admin GET /api/v1/admin/accounts "/api/v1/admin/accounts?by=$by&q=$q&limit=1000&sort=disk&dir=desc"; check $AREA "search by $by" bash -c "echo '$(jqb '[.[].username]|join(" ")')' | grep -qw $A"
done
api admin POST /api/v1/admin/accounts/usage /api/v1/admin/accounts/usage; check $AREA "measuring starts" code_is 200
usage_ok() { local b; b=$(row disk_bytes); [ "$b" -ge 50000000 ] || { echo "$b"; return 1; }; }
check $AREA "disk usage shown in the list" wait_for 90 usage_ok

# ---- suspend lock ----
AREA=la-suspend
login rs admin "$R" "$RP"; check $AREA "reseller login" code_is 200
api rs POST /api/v1/admin/packages /api/v1/admin/packages '{"name":"own","disk_mb":300,"bandwidth_mb":10000,"max_domains":3,"max_subdomains":5,"max_aliases":3,"max_email":10,"max_db":3,"max_ftp":3,"mail_quota_mb":100,"cpu_percent":100,"memory_mb":1024,"max_tasks":100}'; check $AREA "reseller makes a package" code_2xx
api rs GET /api/v1/admin/packages /api/v1/admin/packages; RP1=$(jqb "[.[]|select(.owner_id==$RID)][0].id")
acc PUT /modify "{\"owner_id\":$RID,\"package_id\":$RP1}"; check $AREA "account given to the reseller" code_is 200
acc POST /suspend '{"reason":"abuse","lock":true}'; check $AREA "administrator suspends with the lock" code_is 200
# nginx reloads gracefully, so an old worker may still answer for a moment
check $AREA "website is not served" bash -c "for i in 1 2 3 4 5 6 7 8 9 10; do B=\$(curl -s --noproxy '*' -m 20 -w ' http=%{http_code}' -H 'Host: $DOM' http://127.0.0.1/who.php); case \"\$B\" in *row-1*|*http=000) sleep 1;; *) exit 0;; esac; done; echo \"\$B\"; false"
api rs POST '/api/v1/admin/accounts/{id}/unsuspend' "/api/v1/admin/accounts/$ID/unsuspend"; check $AREA "reseller cannot unsuspend" bash -c "[ $CODE = 403 ] && echo '$BODY' | grep -q suspension_locked"
acc POST /unsuspend; check $AREA "administrator unsuspends" code_is 200; check $AREA "website is back" wait_for 30 site_is "$A"
api rs POST '/api/v1/admin/accounts/{id}/move' "/api/v1/admin/accounts/$ID/move" '{"partition":"/home2"}'; check $AREA "reseller cannot move accounts" code_is 403
api rs POST '/api/v1/admin/accounts/{id}/login' "/api/v1/admin/accounts/$ID/login"; check $AREA "reseller quick link" code_is 200

# ---- move ----
AREA=la-move
rm -f /tmp/la.stop
( while [ ! -f /tmp/la.stop ]; do printf '%s %s\n' "$(date +%s.%N)" "$(curl -s -o /dev/null -w '%{http_code}' --noproxy '*' -m 5 -H "Host: $DOM" http://127.0.0.1/who.php)"; sleep 0.5; done > "$XP_OUT/ev/move-uptime.txt" ) &
acc POST /move '{"partition":"/home2"}'; check $AREA "move to /home2 finished" job
sleep 3; touch /tmp/la.stop; wait
# longest possible interruption: last good answer before the first failure to the first good one after the last failure
DOWN=$(awk '$2==200{if(bad){e=$1;bad=0} else if(!a)g=$1} $2!=200{if(!a)a=(g?g:$1);bad=1;e=$1} END{printf "%.1f", a?e-a:0}' "$XP_OUT/ev/move-uptime.txt"); check $AREA "website interruption: ${DOWN}s" bash -c "[ ${DOWN%.*} -lt 120 ]"
after "$A" /home2 2
check $AREA "old path still works through a link" bash -c "[ -L /home/$A ] && [ -f /home/$A/public_html/who.php ]"
check $AREA "list shows home2" bash -c "[ '$(row partition)' = /home2 ]"
acc PUT /modify '{"limits":{"disk_mb":120}}'; check $AREA "custom quota 120 MB saved" code_is 200
check $AREA "quota enforced on /home2" bash -c "! runuser -u $A -- dd if=/dev/zero of=/home2/$A/big bs=1M count=200 2>/dev/null; s=\$(stat -c %s /home2/$A/big); rm -f /home2/$A/big; [ \$s -lt 125829120 ] || { echo \$s; false; }"
api admin GET /api/v1/auth/me /api/v1/auth/me; acc PUT /modify "{\"owner_id\":$(jqb .user.id)}"; check $AREA "account taken back from the reseller" code_is 200
acc PUT /package "{\"package_id\":$P2}"; check $AREA "change plan" code_is 200; check $AREA "plan replaced the custom quota" bash -c "[ '$(row quota_mb)' = 500 ]"
acc POST /move '{"partition":"/home2"}'; check $AREA "same partition refused" code_is 409
acc POST /move '{"partition":"/home"}'; check $AREA "move back to /home finished" job
after "$A" /home 3
check $AREA "no link or copy left on /home2" bash -c "[ ! -e /home2/$A/public_html ] || [ -L /home2/$A ]"

# ---- not enough space: nothing changes ----
AREA=la-nospace
fallocate -l "$(( $(df --output=avail -B1 /home2 | tail -1) - 20000000 ))" /home2/filler
acc POST /move '{"partition":"/home2"}'; job > /tmp/la.job; check $AREA "refused with not_enough_space" grep -q not_enough_space /tmp/la.job
rm -f /home2/filler; check $AREA "account unchanged and working" site_is "$A"; check $AREA "still on /home" bash -c "[ '$(row partition)' = /home ] && [ '$(row busy)' = false ]"

# ---- rename ----
AREA=la-rename
acc POST /rename "{\"username\":\"root\"}"; check $AREA "reserved name refused" code_4xx
acc POST /rename "{\"username\":\"$R\"}"; check $AREA "used name refused" code_is 409
acc POST /rename "{\"username\":\"$B\"}"; check $AREA "$A -> $B finished" job; check $AREA "no warnings" bash -c "[ '$(jqb '.result.warnings|length')' = 0 ] || { echo '$(jqb -c .result.warnings)'; false; }"
api u GET /api/v1/user/ftp /api/v1/user/ftp; check $AREA "old session ended" code_is 401
login u user "$A" "$PW"; check $AREA "old name cannot log in" code_4xx
login u user "$B" "$PW"; check $AREA "new name logs in" code_is 200
api u GET /api/v1/user/ftp /api/v1/user/ftp; FL=$(jqb '[..|objects|select(.login?!=null)|.login][0]')
after "$B" /home 4
check $AREA "old system user is gone" bash -c "! getent passwd $A"
api u POST /api/v1/user/databases /api/v1/user/databases '{"name":"two"}'; check $AREA "new database can be made" code_2xx
api admin POST /api/v1/admin/accounts /api/v1/admin/accounts "{\"username\":\"$A\",\"domain\":\"x$DOM\",\"email\":\"o@$XP_TLD\",\"password\":\"$PW\",\"package_id\":$P1,\"role\":\"user\"}"; check $AREA "the former name is not given to somebody else" code_4xx

# ---- move + terminate ----
AREA=la-end
acc POST /move '{"partition":"/home2"}'; check $AREA "renamed account moves too" job
after "$B" /home2 5
DBS=$(mysql -N -e "SHOW DATABASES" | grep -c "^${A}_\|^${B}_")
api admin POST /api/v1/account/reauth /api/v1/account/reauth "$(jq -nc --arg p "$XP_ADMIN_PASS" '{password:$p}')"
acc DELETE ""; check $AREA "terminate" code_is 200; sleep 3
check $AREA "user, homes, links, databases and web configuration are gone (had $DBS databases)" bash -c "! getent passwd $B && [ ! -e /home2/$B ] && [ ! -L /home/$B ] && [ ! -L /home/$A ] && [ ! -L /home2/$A ] && ! mysql -N -e 'SHOW DATABASES' | grep -q '^${A}_\|^${B}_' && ! grep -rlq '$DOM' /etc/nginx/xpanel.d/ || { ls -ld /home*/$A /home*/$B; mysql -N -e 'SHOW DATABASES' | grep '$A\|$B'; grep -rl '$DOM' /etc/nginx/xpanel.d/; false; }"
api admin DELETE '/api/v1/admin/accounts/{id}' "/api/v1/admin/accounts/$RID"; check $AREA "terminate the reseller" code_is 200
echo "== $(grep -c "	PASS	" "$RESULTS") PASS, $(grep -c "	FAIL	" "$RESULTS") FAIL"
