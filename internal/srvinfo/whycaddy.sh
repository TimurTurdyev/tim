# Caddy. Программу не запускаем: она пишет на диск. Работающая настройка - в autosave.json, а Caddyfile могли не применить.

# take: первое значение каждого ключа из Want - в D. Кавычки посетителя Caddy экранирует, и сломать разметку он не может.
CADDY_LINE='function take(  i,k,z,n){ split("",D); if(index($0,"\\")){ gsub(/\\\\/,"\001"); gsub(/\\"/,"\002") } n=NF
  for(i=2;i<n;i+=2){ z=$(i+1); if(substr(z,1,1)!=":") continue; k=$i
    if(z==":"){ i+=2; if((k in Want) && !(k in D)) D[k]=$i }
    else if(z==":["){ if((k=="User-Agent" || k=="Referer") && !(k in D)) D[k]=$(i+2) }
    else if((k in Want) && !(k in D)){ z=substr(z,2); sub(/[^0-9.-].*/,"",z); D[k]=z } } }
function when(v,  o){ if(v ~ /^[0-9]+([.][0-9]+)?$/) return int(v)
  if(v !~ /^[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]([.][0-9]+)?(Z|[+-][0-9][0-9]:?[0-9][0-9])$/) return 0
  o=v; sub(/^.*T[0-9:.]+/,"",o); gsub(/:/,"",o); if(o=="Z") o="+0000"
  return civ(substr(v,1,4),substr(v,6,2),substr(v,9,2))*86400+substr(v,12,2)*3600+substr(v,15,2)*60+substr(v,18,2)-tz(o) }
function wants(l,  a,k,i){ k=split(l,a," "); for(i=1;i<=k;i++) Want[a[i]] }'

# caddy_admin: настройка из admin API. Порт 2019 может занять кто угодно, поэтому он должен быть у самого Caddy.
caddy_admin() {
  l=$(printf '%s\n' "$SOCKS" | awk '$4 ~ /:2019$/'); a=127.0.0.1; case $l in *'[::1]:2019'*) a='[::1]';; esac
  case $l in *"pid=$P,"*) [ "$(printf '%s\n' "$l" | wc -l)" -eq 1 ] || return 0;; *pid=*) return 0;;
  *) u=$(awk '$1=="Uid:"{print $2}' "/proc/$P/status" 2>/dev/null); [ -n "$u" ] && [ "$(awk '$4=="0A" && $2 ~ /:07E3$/{print $8}' /proc/net/tcp /proc/net/tcp6 2>/dev/null | sort -u)" = "$u" ] || return 0;; esac
  if command -v curl >/dev/null 2>&1; then curl -q -s -f -m 4 --noproxy '*' "http://$a:2019/config/" 2>/dev/null; else http_proxy='' $TO wget -q -T 3 -O - "http://$a:2019/config/" 2>/dev/null; fi
}
# caddy_fd <1|2>: куда на самом деле пишет Caddy, когда журнал идет в stdout или stderr.
caddy_fd() { [ -n "$P" ] || { echo "journal:$JU"; return; }
  l=$($S readlink "/proc/$P/fd/$1" 2>/dev/null); case $l in /dev/null) echo off;; /dev/*|pipe:*) echo special;; /*) echo "$l";; *) if [ -n "$JU" ]; then echo "journal:$JU"; else echo special; fi;; esac; }
caddy_conf() {
# Без sudo главный процесс не назван: спрашиваем systemd, а не служба - берем единственный caddy.
P=$PID; [ -n "$P" ] || [ -z "$ON" ] || P=$($TO systemctl show -p MainPID --value caddy 2>/dev/null); [ "$P" != 0 ] || P=
[ -n "$P" ] || [ -z "$ON" ] || P=$(grep -lx caddy /proc/[0-9]*/comm 2>/dev/null | tr -dc '0-9\n'); case $P in *[!0-9]*) P=;; esac
JU=caddy; [ -z "$P" ] || JU=$(sed -n 's#.*/\([^/]*\)\.service$#\1#p' "/proc/$P/cgroup" 2>/dev/null | head -1)
H=; XC=; XD=; if [ -n "$P" ]; then
  V=$($S cat "/proc/$P/environ" 2>/dev/null | tr '\000' '\n' | grep -E '^(HOME|XDG_CONFIG_HOME|XDG_DATA_HOME)=')
  H=$(printf '%s\n' "$V" | sed -n 's/^HOME=//p' | tail -1); XC=$(printf '%s\n' "$V" | sed -n 's/^XDG_CONFIG_HOME=//p' | tail -1); XD=$(printf '%s\n' "$V" | sed -n 's/^XDG_DATA_HOME=//p' | tail -1); V=
fi
[ -n "$H" ] || { H=$($TO systemctl show -p User --value caddy 2>/dev/null); H=$(getent passwd "${H:-caddy}" 2>/dev/null | cut -d: -f6); H=${H:-/var/lib/caddy}; }
f=${XC:-$H/.config}/caddy/autosave.json; J=; LACK=none
if [ -n "$ON" ] && [ -z "$P" ]; then LACK=denied
elif [ "$(state "$f")" = ok ]; then
  at=$({ stat -c %Y "$f" || $S stat -c %Y "$f"; } 2>/dev/null); began=0; SAVED=$at
  [ -z "$P" ] || began=$((${BOOT:-0} + $(sed 's/.*) //' "/proc/$P/stat" 2>/dev/null | cut -d' ' -f20) / 100 - 1))
  # С persist_config off файл остается от прежней настройки, и время его об этом не скажет.
  c=$(printf '%s' "$CMD" | sed -n 's/.* --config[ =]*\([^ ]*\).*/\1/p')
  if [ "${at:-0}" -lt "$began" ] || { [ -n "$c" ] && $S grep -qE 'persist_config|"persist"' "$c" 2>/dev/null; }; then LACK=stale; else J=$($TO $S cat "$f" 2>/dev/null); fi
elif [ -n "$P" ] && [ "$(state "$f")" = denied ]; then LACK=denied; fi
[ -n "$J" ] || [ -z "$P" ] || J=$(caddy_admin)
[ -z "$J" ] || { N=$(printf '%s\n' "$J" | PAGE="$PAGE" ERR="$(caddy_fd 2)" OUT="$(caddy_fd 1)" caddy_block); J=; HOW=$(printf '%s\n' "$N" | sed -n 's/^#how //p'); }
D=$(printf '%s\n' "$N" | sed -n 's/^#store //p'); [ -n "$D" ] || D=${XD:-$H/.local/share}/caddy
case ${HOW:-none} in files) LACK=
  # Остановленный Caddy помнит последнюю удачную настройку, и о том, чего в ней нет, она молчит.
  case "$P$N" in "#how files
block default"*) HOW=none; N=; LACK=stale;; esac
  case $N in *"
ssl_certificate "*) ;; *) c=$($TO $S sh -c 'ls "$1"/certificates/*/"$2/$2.crt" "$1"/certificates/*/"wildcard_.$3/wildcard_.$3.crt"' sh "$D" "$SITE" "${SITE#*.}" 2>/dev/null | sed 's/^/ssl_certificate /'); [ -z "$c" ] || N="$N
$c";; esac;;
unclear) HOW=none; LACK=unclear;; *) HOW=none;; esac
# Настройка неизвестна, но ошибки Caddy обычно пишет в stderr, и ошибка на наш запрос говорит сама за себя.
[ "$HOW" != none ] || [ -z "$JU" ] || N="error_log $(caddy_fd 2) error"
N=$(printf '%s\n' "$N" | grep -v '^#')
case $N in *journal:*) [ "$(state journal:x)" != ok ] || ! $TO $S journalctl -q --no-pager -o cat --since "@$((NOW - 180))" MESSAGE_ID=a596d6fe7bfa4994828e72309e95d61e 2>/dev/null | grep -qF " $JU.service" || N="$N
src|журнал ошибок|part";; esac
}
# caddy_block: JSON со входа - в то, что достанется сайту. У узла T - вид, V - значение, K - ключ, F - первый внутри, X - следующий.
caddy_block() { $NICE awk -v SITE="$SITE" '
function node(k,t,v){ T[++m]=t; V[m]=v; K[m]=k; C[top,k]=m; if(top in L) X[L[top]]=m; else F[top]=m; L[top]=m; return m }
function key(){ return T[top]=="a" ? I[top]++ : want }
function mark(t,  c){ gsub(/[ \t\r\n]/,"",t); while(t!=""){ c=substr(t,1,1)
    if(c=="{" || c=="["){ c=node(key(),(c=="{"?"o":"a"),""); Up[c]=top; top=c; ask=(T[c]=="o") }
    else if(c=="}" || c=="]"){ top=Up[top]; ask=0 }
    else if(c==",") ask=(T[top]=="o")
    else if(c==":") ask=0
    else { match(t,/^[^],:{}[]+/); node(key(),"v",substr(t,1,RLENGTH)); t=substr(t,RLENGTH) }
    t=substr(t,2) } }
function plain(x){ if(index(x,"\\")){ gsub(/\\\\/,"?",x); gsub(/\\"/,"\"",x); gsub(/\\u0026/,"\\&",x); gsub(/\\u003c/,"<",x); gsub(/\\u003e/,">",x); gsub(/\\[a-z]/," ",x) } return x }
function g(e,k){ return ((e,k) in C) ? C[e,k] : 0 }
function at(e,p,  a,i,n){ n=split(p,a,"/"); for(i=1;i<=n && e;i++) e=g(e,a[i]); return e }
function v(e,p){ e=at(e,p); return e ? V[e] : "" }
function out(l){ if(l!="" && !O[l]++) print l }
# hostfit: 3 - имя сайта, 2 - маска над ним, 1 - не понять, 0 - чужое.
function hostfit(w,  a,b,i,n){ w=tolower(w); if(w==SITE) return 3; if(w ~ /[^!-~]/) return 1; if(w !~ /[*{]/) return 0; n=split(w,a,"."); if(split(SITE,b,".")!=n) return index(w,"{") ? 1 : 0
  for(i=1;i<=n;i++) if(a[i]!="*" && a[i]!=b[i]) return index(a[i],"{") ? 1 : 0; return 2 }
function pathfit(w,  x,s){ x=PAGE; w=tolower(w); if(w=="*") return 2; if(REW || (w x) ~ /[{%\\]|\/\/|\/\./) return 1; if(w==x) return 2
  if(w ~ /^\*[^*]*\*$/) return index(x,substr(w,2,length(w)-2)) ? 2 : 0; if(w ~ /^[^*]*\*$/) return index(x,substr(w,1,length(w)-1))==1 ? 2 : 0
  if(w ~ /^\*[^*]*$/){ s=substr(w,2); return length(x)>=length(s) && substr(x,length(x)-length(s)+1)==s ? 2 : 0 } return index(w,"*") || index(w,"?") || index(w,"[") ? 1 : 0 }
# fit: подходит ли запросу маршрут: 2 - да, 1 - зависит от того, чего здесь не видно, 0 - нет.
function fit(r,  s,j,e,q,x,one,best){ s=F[g(r,"match")]; if(!s) return 2; best=0
  for(;s;s=X[s]){ one=2; for(j=F[s];j && one;j=X[j]){ q=0
      if(K[j]=="host"){ for(e=F[j];e;e=X[e]){ x=hostfit(V[e]); if(x==3) x=2; if(x>q) q=x } }
      else if(K[j]=="path"){ for(e=F[j];e;e=X[e]){ x=pathfit(V[e]); if(x>q) q=x } }
      else if(K[j]=="method"){ for(e=F[j];e;e=X[e]) if(V[e]=="GET") q=2 }
      else q=1
      if(q<one) one=q }
    if(one>best) best=one } return best }
# own: где среди маршрутов имя сайта. BQ - насколько точно, NM - список имен того места, ALL - есть ответ для любых имен.
function own(rs,deep,  r,s,h,e,q,hosts,near){ if(deep>12) return
  for(r=F[rs];r;r=X[r]){ hosts=0; near=0; for(s=F[g(r,"match")];s;s=X[s]){ h=g(s,"host"); if(!h) continue; hosts=1; for(e=F[h];e;e=X[e]){ q=hostfit(V[e]); if(q) near=1; if(q>BQ){ BQ=q; NM=h } } }
    if(!hosts && !deep && F[g(r,"handle")]) ALL=1
    if(!hosts || near) for(h=F[g(r,"handle")];h;h=X[h]) if(v(h,"handler")=="subroute") own(g(h,"routes"),deep+1) } }
function listens(s,p,  e){ for(e=F[g(s,"listen")];e;e=X[e]) if(V[e] ~ (":" p "$")) return 1; return 0 }
function dial(d,how,safe){ if(d ~ /^unix(\+h2c)?\//){ sub(/^unix(\+h2c)?\//,"",d); d="unix:" d } gsub(/ /,"",d); out(how=="fastcgi" ? "fastcgi_pass " d : "proxy_pass " (safe?"https":"http") "://" d) }
# act: один обработчик. 1 - дальше запрос точно не идет; MB - мог кончиться и раньше.
function act(h,e,deep,  n,u,x,k){ n=v(h,"handler"); if(MB) e=1
  if(n=="subroute"){ if(F[at(h,"errors/routes")]) MUTE=1; return walk(g(h,"routes"),e,deep+1) }
  if(n=="invoke"){ for(u=F[at(SRV,"named_routes/" v(h,"name") "/handle")];u;u=X[u]) if(deep<12 && act(u,e,deep+1)) return 1; return 0 }
  if(n=="vars"){ x=v(h,"root"); if(x!="") ROOT=(e==2?x:""); if(v(h,"log_skip") v(h,"skip_log")!="" || g(h,"access_logger_names")) SOFT=1; return 0 }
  if(n=="rewrite"){ REW=1; return 0 }
  if(n=="reverse_proxy"){ k=v(h,"transport/protocol"); for(u=F[g(h,"upstreams")];u;u=X[u]) dial(v(u,"dial"),k,at(h,"transport/tls"))
    if(x=g(h,"dynamic_upstreams")) dial((v(x,"name")==""?"{dynamic}":v(x,"name")) (v(x,"port")==""?"":":" v(x,"port")),k,0)
    if(F[g(h,"handle_response")]){ MB=1; return 0 } }
  else if(n=="static_response" || n=="error"){ x=v(h,"abort")=="true" ? "abort" : v(h,"status_code"); if(x ~ /^([45][0-9][0-9]|abort)$/) out((e==2 && !MB ? "answer " : "perhaps ") x); else if(index(x,"{")) out("perhaps any") }
  else if(n=="file_server"){ x=v(h,"root"); if(x!="") ROOT=(e==2?x:""); if(v(h,"pass_thru")=="true"){ MB=1; return 0 } }
  else { if(n !~ /^(headers|encode|templates|request_body|map|tracing|log_append|intercept|push|copy_response_headers)$/) MB=1; return 0 }
  if(e<2) MB=1; return e==2 }
function walk(rs,f,deep,  r,e,h,q){ if(deep>12){ MB=1; return 0 }
  for(r=F[rs];r;r=X[r]){ q=v(r,"group"); if(q!="" && GR[rs,q]==2) continue; e=fit(r); if(!e) continue; if(f<e) e=f
    if(q!=""){ if(GR[rs,q]) e=1; GR[rs,q]=e }
    for(h=F[g(r,"handle")];h;h=X[h]) if(act(h,e,deep)) return 1
    if(v(r,"terminal")=="true"){ if(e==2 && !MB) return 1; MB=1 } }
  return 0 }
# takes: берет ли журнал l записи с этим именем. Верх за самым длинным совпадением.
function takes(l,name,  e,a,r,i){ name=name "."; a=0; r=0; i=F[g(l,"include")]
  for(e=i;e;e=X[e]) if(index(name,V[e] ".")==1 && length(V[e])>a) a=length(V[e])
  for(e=F[g(l,"exclude")];e;e=X[e]) if(index(name,V[e] ".")==1 && length(V[e])>r) r=length(V[e])
  return a>r || !i && !r }
function dest(l,  o){ o=v(l,"writer/output"); if(o=="file"){ o=v(l,"writer/filename"); return o ~ /^\// ? o : "special" }
  return o=="" || o=="stderr" ? ENVIRON["ERR"] : o=="stdout" ? ENVIRON["OUT"] : o=="discard" ? "off" : o=="net" ? "syslog:" : "special" }
# shape: ok - строки как обычно, part - у них могли убрать поля, format - не прочесть.
function shape(l,  e,f,s){ e=g(l,"encoder"); f=v(e,"format"); s="ok"; if(f=="filter" || f=="append"){ s="part"; e=g(e,"wrap"); f=v(e,"format") } Df=v(e,"duration_format"); if(l && g(l,"sampling")) s="part"
  if(f!="" && f!="json" || v(e,"message_key") v(e,"time_key") v(e,"level_key") v(e,"logger_key") v(e,"level_format")!="" || v(e,"time_format") !~ /^(unix_seconds_float|iso8601|rfc3339|rfc3339_nano)?$/) return "format"; return s }
# names: как называются журналы сайта: по имени, по маске, иначе общий.
function names(lg,  t,e,a,i,j,n,w){ t=g(lg,"logger_names"); e=g(t,SITE); LS=""; if(!e){ n=split(SITE,a,"."); for(i=1;i<=n && !e;i++){ a[i]="*"; w=a[1]; for(j=2;j<=n;j++) w=w "." a[j]; e=g(t,w) } if(e){ SOFT=1; MAP=1 } }
  if(!e){ LS=" ." v(lg,"default_logger_name"); return } if(T[e]=="s") LS=" ." V[e]; for(e=F[e];e;e=X[e]) LS=LS " ." V[e] }
function skipped(lg,  e){ if(MAP || g(g(lg,"logger_names"),SITE)) return 0; for(e=F[g(lg,"skip_hosts")];e;e=X[e]) if(hostfit(V[e])>1) return 1; return v(lg,"skip_unmapped_hosts")=="true" }
# shared: пишут ли в журнал l и другие имена, хотя бы и из того же блока.
function shared(l,  s,lg,h,e){ for(s=F[SV];s;s=X[s]){ lg=g(s,"logs"); if(!lg) continue; if(v(lg,"skip_unmapped_hosts")!="true" && takes(l,"http.log.access." v(lg,"default_logger_name"))) return 1
    for(h=F[g(lg,"logger_names")];h;h=X[h]) if(tolower(K[h])!=SITE){ if(T[h]=="s" && takes(l,"http.log.access." V[h])) return 1; for(e=F[h];e;e=X[e]) if(takes(l,"http.log.access." V[e])) return 1 } } return 0 }
function sinks(what,name,  l,d,q,low,n){ n=0; for(l=F[LG];1;l=X[l]){ if(!l){ if(g(LG,"default")) break } else if(!takes(l,name)) continue
    d=dest(l); q=shape(l); low=tolower(v(l,"level")); n++
    if(what=="access"){ if(low ~ /^(warn|error|panic|fatal)$/) out("src|журнал запросов|level"); else if(d ~ /^journal:/ && q=="format") out("src|журнал запросов|format")
      else { out("access_log " d " caddy" (SOFT || q!="ok" ? " soft" : "")); if(d ~ /^(\/|journal:)/){ out("format " d " $msec $remote_addr $status $host \"$request\" \"$http_user_agent\" \"$http_referer\" " (Df=="" || Df ~ /^s(econds?)?$/ ? "$request_time" : "$other")); if(l==0 || d !~ /^\// || BQ==2 || shared(l)) out("common " d) } } }
    else { out("error_log " d " " (low==""?"error":low=="panic" || low=="fatal"?"crit":low)); if(what=="error"){ if(d=="off" || q!="ok") out("src|журнал ошибок|" (d=="off"?"off":q)); if(MUTE && low!="debug") out("src|журнал ошибок|muted") } }
    if(!l) break }
  if(!n && what=="error") out("src|журнал ошибок|off") }
BEGIN{ RS="\""; top="r"; T["r"]="a"; SITE=tolower(SITE); PAGE=tolower(ENVIRON["PAGE"]); sub(/\?.*/,"",PAGE) }
{ if(!inq){ mark($0); inq=1; s=""; next } s=s $0; if(match($0,/\\+$/) && RLENGTH%2){ s=s "\""; next } inq=0
  if(ask){ want=plain(s); ask=0 } else node(key(),"s",plain(s)) }
END{ SV=at(1,"apps/http/servers"); if(top!="r" || T[1]!="o" || !SV) exit
  p=v(1,"apps/http/https_port"); w=v(1,"apps/http/http_port"); if(w=="") w=80; for(s=F[SV];s;s=X[s]) if(listens(s,443)) p=443
  for(s=F[SV];s;s=X[s]){ BQ=0; ALL=0; own(g(s,"routes"),0); if(p!="" && listens(s,p)){ if(BQ>bq || !SRV){ if(BQ>bq){ bq=BQ; nm=NM } SRV=s; all=ALL } } else { if(BQ && p!="" && !listens(s,w)) aside=1; else if(BQ>fq){ fq=BQ; fs=s; fn=NM } if(p=="" && BQ && ++many>1) aside=1 } if(!one) one=s }
  front=(bq<2 && fq>1)
  # Не понять, это ли имя, или сайт живет на порту, куда по https не приходят, или https отдает за него общий блок.
  if(bq==1 || !bq && (aside || front && all)){ print "#how unclear"; exit }
  if(front){ bq=fq; SRV=fs; nm=fn } if(!SRV) SRV=one; BQ=bq; if(!SRV) exit
  print "#how files"; print "block " (front ? "plain" : bq==3 ? "exact" : bq==2 ? "wild" : "default")
  for(e=F[nm];e;e=X[e]) if(hostfit(V[e])==bq) out("name " tolower(V[e])); for(e=F[nm];e;e=X[e]) out("name " tolower(V[e])); if(!nm && all) print "name _"
  if(F[at(SRV,"errors/routes")]) MUTE=1; walk(g(SRV,"routes"),2,0); gsub(/\{http\.request\.host\}/,SITE,ROOT); if(ROOT ~ /^\/[^{ ]*$/) out("root " ROOT)
  LG=at(1,"logging/logs"); lg=g(SRV,"logs"); LS=" ."; if(lg) names(lg); k=split(LS,a," ")
  if(!lg || skipped(lg)) print "access_log off"; else for(i=1;i<=k;i++) sinks("access","http.log.access" (a[i]=="."?"":a[i]))
  for(i=1;i<=k;i++) sinks("error","http.log.error" (a[i]=="."?"":a[i])); sinks("tls","tls.obtain")
  for(e=F[g(SRV,"tls_connection_policies")];e;e=X[e]){ s=F[at(e,"match/sni")]; q=!s; for(;s;s=X[s]) if(hostfit(V[s])>1) q=1; if(!q) continue
    for(s=F[at(e,"certificate_selection/any_tag")];s;s=X[s]) for(h=F[at(1,"apps/tls/certificates/load_files")];h;h=X[h]) for(q=F[g(h,"tags")];q;q=X[q]) if(V[q]==V[s]) out("ssl_certificate " v(h,"certificate")); break }
  if(v(1,"storage/root")!="") print "#store " v(1,"storage/root") }'; }

# caddy_prev <журнал>: старый файл Caddy называет сам: shop-2026-12-26T20-33-24.071.log.gz, в новых версиях с причиной в конце.
caddy_prev() { $S sh -c 'ls -td "$1"-2[0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T* 2>/dev/null' sh "${1%.*}" 2>/dev/null | head -1; }
# caddy_requests: журнал запросов со входа - в строки того вида, который назвал caddy_block.
caddy_requests() { $NICE awk -F'"' -v FILE="$f" "$CIV$CADDY_LINE"'
# junk: такого имени файла не бывает, и 2.6.2 отвечает на него кодом 500. О самом сайте этот код не говорит.
function junk(u,  a,i,n){ sub(/\?.*/,"",u); if(u ~ /%00/ || length(u)>3500) return 1; n=split(u,a,"/"); for(i=1;i<=n;i++){ gsub(/%[0-9A-Fa-f][0-9A-Fa-f]/,"x",a[i]); if(length(a[i])>255) return 1 } return 0 }
BEGIN{ wants("ts msg remote_ip method host uri proto status duration") }
$0=="\001late"{ print; next }
!/^\{"level":"[a-z]+","ts":("[^"]*"|[0-9.]+),("logger":"[^"]*",)?"msg":".*\}$/{ if(FILE !~ /^journal:/) print; next }
$10 !~ /^http\.log\.access([.]|$)/ && $12 !~ /^http\.log\.access([.]|$)/{ next }
{ take(); if(D["msg"]=="NOP") next # имени нет в настройке, посетитель получил пустой ответ
  t=when(D["ts"]); if(!t || D["status"]==""){ print "?"; next }
  # 501 не на GET - приложение не знает такого метода: сбоем сайта это не бывает.
  u=D["uri"]; if(D["User-Agent"] !~ /\(Macintosh\) tim$/ && (D["status"]==501 && D["method"]!="GET" || D["status"]==500 && junk(u))) next; sub(/^[A-Za-z]+:\/\/[^\/]*/,"",u); gsub(/\002/,"%22",u); gsub(/[|]/,"%7C",u); gsub(/[\001-\040\177]/,"_",u); a=D["User-Agent"]; gsub(/[\001-\037\177]/,"_",a); r=D["Referer"]; gsub(/[\001-\037\177]/,"_",r)
  h=D["host"]; gsub(/[^A-Za-z0-9.:_-]/,"_",h); m=D["method"]; gsub(/[^A-Za-z-]/,"_",m)
  printf "%d.000 %s %s %s \"%s %s %s\" \"%s\" \"%s\" %s\n",t,D["remote_ip"],(D["status"]+0?D["status"]:499),(h==""?"-":h),m,(u==""?"/":u),D["proto"],a,(r==""?"-":r),(D["duration"] ~ /^[0-9.]+$/?sprintf("%.3f",D["duration"]):"-") }'; }

# caddy_faults: журнал Caddy со входа - в ошибки сайта и t|первый отказ|последний|дело|издатель|текст, если сертификата так и нет.
caddy_faults() { ONLY=$(printf '%s\n' "$N" | awk '$1 ~ /_pass$/{n++; a=$2} END{if(n==1) print a}') PAGE="$PAGE" MARK="$MARK" $NICE awk -F'"' -v SITE="$SITE" -v FROM="$FROM" -v NOW="$NOW" -v CODE="$CODE" -v PAST="${PAST:-0}" -v WINS="$WINS" -v ME=" $ME " "$CIV$CADDY_LINE"'
BEGIN{ wants("ts logger msg remote_ip method host uri status error err_trace upstream identifier issuer body REQUEST_URI"); PAGE=ENVIRON["PAGE"]; gsub(/"/,"\002",PAGE); MARK=ENVIRON["MARK"]
  if(PAST){ nw=split(WINS,W0," "); for(i=1;i<=nw;i++){ split(W0[i],w1,"-"); W2[i]=substr(W0[i],length(w1[1])+length(w1[2])+3); W0[i]=w1[1]; W1[i]=w1[2]; if(W2[i]!="") Lone[W2[i]] } } }
function add(m,u,t,mine,app,  q,v){ m=substr(m,1,260); q=(mine?"m":"o") substr(m,1,200); v=nw?win:""; gsub(/[0-9]+/,"N",q); q=v "|" q u
  if(!(q in n)){ if(++d>300){split("",n);split("",a);split("",w);split("",z);split("",y);d=1} a[q]=t } w[q]=clean(m (u==""?"":" -> " u)); y[q]=mine "|" app; n[q]++; z[q]=t }
# show: чужое бывает в кавычках, а в нем свои кавычки, с \001 впереди.
function show(x){ gsub(/\002([^\001\002]|\001.)*\002?/,"\"...\"",x); gsub(/\001/,"?",x); gsub(/\002/,"?",x); return x }
# said: слова прокси. Ответ приложения в них - после malformed и от первой кавычки до последней.
function said(x){ if(match(x,/malformed [A-Za-z ]*[A-Za-z]/)) x=substr(x,1,RSTART+RLENGTH-1); sub(/\002.*\002/,"\002\002",x); return show(x) }
# where: адрес приложения из текста ошибки. Без него - единственный из настройки.
function where(m,  x){ if(match(m,/dial unix [^ ]+: /)){ x=substr(m,RSTART+10,RLENGTH-12); return "http://unix:" x } if(match(m,/read unix [^ ]*->[^ ]+: /)){ x=substr(m,RSTART,RLENGTH-2); sub(/^.*->/,"",x); return "http://unix:" x }
  if(match(m,/dial (tcp|udp)[46]? [^ ]+:[0-9]+: /)){ x=substr(m,RSTART,RLENGTH-2); sub(/^.* /,"",x); return "http://" x } if(match(m,/lookup [^ :]+( |:)/)) return "http://" substr(m,RSTART+7,RLENGTH-8)
  if(match(m,/(read|write) (tcp|udp)[46]? [^ ]*->[^ ]+:[0-9]+: /)){ x=substr(m,RSTART,RLENGTH-2); sub(/^.*->/,"",x); return "http://" x }
  x=ENVIRON["ONLY"]; return x ~ /^unix:/ ? "http://" x : x=="" || x ~ /:\/\// ? x : "http://" x }
# cert: отказ для маски - о нашем сайте, только если за своим именем Caddy не ходил вовсе.
function cert(  id,m){ id=tolower(D["identifier"]); m=SITE; sub(/^[^.]*/,"*",m); if(id==m ? alone : id!=SITE) return
  if(id==SITE && !alone){ alone=1; cf=0 }
  if(D["msg"] ~ /^certificate (obtained|renewed) successfully/){ cf=0; return }
  if(D["msg"]!="could not get certificate from issuer" || D["error"] ~ /context canceled/) return
  if(!cf){ cf=t; ci="" } cl=t; m=D["issuer"]; if(ci=="" || m==ci || m ~ /letsencrypt/){ ci=m; ct=show(D["error"]); gsub(/ ?\[mailto:[^]]*\]/,"",ct); cw=D["logger"] } }
$0=="\001late"{ late=1; next }
!first && /^\{"level":"[a-z]+","ts":/{ wants("ts"); take(); first=when(D["ts"]) }
!/^\{"level":"[a-z]+","ts":("[^"]*"|[0-9.]+),"logger":"(http\.log\.error[".]|http\.handlers\.reverse_proxy"|http\.reverse_proxy\.transport\.fastcgi"|tls\.(obtain|renew)")/{ next }
{ take(); t=when(D["ts"]); if(t<FROM) next; lg=D["logger"]; if(lg ~ /^tls/){ cert(); next }
  h=tolower(D["host"]); sub(/:[0-9]+$/,"",h); if(h!=SITE) next
  # php_fastcgi переписывает адрес на index.php, а каким он был, помнит REQUEST_URI.
  m=D["msg"]; st=D["status"]; p=(lg ~ /fastcgi$/ ? D["REQUEST_URI"] : D["uri"]); sub(/^[A-Za-z]+:\/\/[^\/]*/,"",p); ours=MARK!="" && D["method"]=="GET" && index(D["Referer"],"?tim=" MARK)
  q=PAGE; sub(/\?.*/,"",q); x=p; sub(/\?.*/,"",x)
  if(!ours && !index(ME," " D["remote_ip"] " ") && x==q && st>=500 && st==CODE && t>=NOW-120 && !(D["remote_ip"] in Hurt)){ Hurt[D["remote_ip"]]; hurt++ }
  mine=(ours && p==PAGE && t>=NOW-120 && (st=="" || !CODE || CODE>=520 || st==CODE)) ? 1 : 0
  if(PAST && nw){ x=tolower(p); sub(/\?.*/,"",x); if(!(x in Lone)) x=""; for(win=nw;win>0;win--) if(W2[win]==x && t>=W0[win]-10 && t<=W1[win]+10) break; if(!win) next }
  if(lg ~ /fastcgi$/){ if(m!="stderr") next; u=where(""); some=0; x=D["body"]; gsub(/\\[nrt]/," ",x); gsub(/\002/,"\"",x); gsub(/\001/,"\\",x); k=split(x,P,/PHP message: /)
    for(i=1;i<=k;i++){ x=P[i]; if(i==1 && !match(x,/PHP (Fatal|Parse) error/)) continue; if(i==1) x=substr(x,RSTART)
      sub(/ Stack trace:.*/,"",x); sub(/ #[0-9]+ ([\/{\[]|[a-z]+:\/\/).*/,"",x); sub(/[; "]+$/,"",x); if(x!=""){ add("[error] " x,u,t,mine,1); some=1 } }
    if(!some) add("[error] FastCGI sent in stderr",u,t,mine,1); next }
  if(lg ~ /reverse_proxy$/){ if(m!="aborting with incomplete response" || D["error"] ~ /context canceled/) next
    x=D["upstream"]; sub(/^unix\//,"unix:",x); add(m ": " said(D["error"]),(x==""?where(D["error"]):"http://" x),t,CODE?0:mine,0); next }
  # Дословно - только слова прокси. В ошибке чтения файла стоит адрес страницы, а его пишет посетитель: оставляем начало и
  # код системы. Имя, которого не бывает, - беда адреса, а не сайта. Директива error и шаблоны пишут сюда текст сайта.
  if(D["err_trace"] ~ /^reverseproxy\./){ if(!nw && m ~ /^(invalid byte in chunk length|malformed chunked encoding|too much data|chunked line too long)/){ odd++; next } add(said(m),where(m),t,mine,0) }
  else if(D["err_trace"] ~ /^fileserver\./ && match(m,/: [a-z][a-z \/]*$/)){ x=substr(m,RSTART); if(!mine && x ~ /^: (invalid argument|file name too long)$/){ odd++; next }
    sub(/[^a-z].*/,"",m); add(m " ..." x,"",t,mine,0) }
  else { x=D["err_trace"]; sub(/ .*/,"",x); add("status " st " (" x ")","",t,mine,0) } }
END{ if(late) print "src|журнал ошибок|timeout"; print "esince|" first+0; if(cf) print "t|" cf "|" cl "|" (cw ~ /renew/?"renew":"obtain") "|" clean(ci) "|" clean(substr(ct,1,500)); if(hurt) print "hurt|" hurt; if(odd) print "odd|" odd
  for(q in n) print (PAST && nw?"p|" substr(q,1,index(q,"|")-1):"e") "|" a[q] "|" z[q] "|" n[q] "|" y[q] "|" w[q] }'; }

# caddy_emerg: почему не запустился (n) или не перечитал настройку (r). В тексте бывают пароли: слова в кавычках скрыты.
caddy_emerg() {
  R='"msg":"(adapting|loading initial|loading new|reading|sending) config|"msg":"(load complete|serving initial configuration|autosaved config)|^[0-9.]+ [^ ]+ [^ ]+\[[0-9]+\]: Error: (adapting|loading|reading|sending)'
  # Журнал Caddy бывает без строк об удаче, но о ней помнят systemd и время сохраненной настройки.
  l=$($TO $S journalctl -q --no-pager -r -n 1 -o short-unix --since "@$FROM" MESSAGE_ID=7b05ebc668384222baa8881179cfda54 UNIT=caddy.service JOB_RESULT=done 2>/dev/null); l=${l%%.*}; case $l in ''|*[!0-9]*) l=0;; esac
  [ "${SAVED:-0}" -le "$l" ] || l=$SAVED; [ -n "$ON" ] || l=0
  { $TO $S journalctl -q --no-pager -r -o short-unix --since "@$FROM" -u caddy 2>/dev/null | grep -m 20 -E "$R"
    for f in $E; do case $f in /*) rd "$f" 262144 | grep -E "$R" | tail -n 20 | awk '{L[NR]=$0} END{for(i=NR;i;i--) print L[i]}';; esac; done; } | awk -v ON="$ON" -v at="$l" '
# known: слово похоже на директиву Caddyfile, а не на чужой текст.
function known(x){ return x ~ /^[a-z_]+$/ && index(" abort acme_server admin auto_https basic_auth basicauth bind copy_response debug default_ email encode error file_server forward_auth fs handle header import intercept invoke key_type local_certs log map method metrics on_demand order persist_config php_fastcgi push redir request_ respond reverse_proxy rewrite root route servers skip_ storage templates tls tracing transport try_files uri vars "," " substr(x,1,3)) }
{ t=$1; sub(/[.].*/,"",t); m=$0; if(match(m,/"ts":[0-9]+/)) t=substr(m,RSTART+5,RLENGTH-5); if(t<=at) next
  if(m ~ /"msg":"(load complete|serving initial|autosaved)/){ at=t; bad=""; next }
  if(match(m,/"msg":"/)){ if(m !~ /"level":"error"/) next; m=substr(m,RSTART+7); sub(/"[,}][^"]*$|"$/,"",m) } else sub(/^.*Error: /,"",m)
  at=t; bad=m }
END{ if(bad=="") exit; m=bad; gsub(/\\+u0026/,"\\&",m); gsub(/\\+n/," ",m); gsub(/\\+"/,"\"",m); sub(/^.*loading (new|initial) config: /,"",m); sub(/^adapting config using caddyfile: /,"",m); sub(/ using &?logging\.FileWriter\{.*\}:/,":",m); sub(/,? import chain:.*$/,"",m); sub(/[ }"]+$/,"",m)
  r=""; while(match(m,/\047[^\047]*\047|"[^"]*"/)){ x=substr(m,RSTART+1,RLENGTH-2); q=substr(m,RSTART,1); if(!known(x) && x !~ /^([{}]|log[0-9]+|[a-z_]+([.][a-z0-9_]+)+)$/) x="***"; r=r substr(m,1,RSTART-1) q x q; m=substr(m,RSTART+RLENGTH) } m=r m
  if(match(m,/directive:? |option:? /)){ x=substr(m,RSTART+RLENGTH); if(!known(x)) m=substr(m,1,RSTART+RLENGTH-1) "***" }
  k=split(m,W," "); m=""; for(i=1;i<=k;i++){ x=W[i]; if(length(x)>=8 && x ~ /[0-9]/ && x ~ /[A-Za-z]/ && x !~ /[\/.:]/) x="***"; m=m (i>1?" ":"") x }
  gsub(/[|\001-\037]/," ",m); print (ON==""?"n|":"r|") at "|" substr(m,1,240) }'; }
