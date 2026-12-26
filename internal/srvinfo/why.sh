# Что на сервере происходит с одним сайтом. Только чтение, без временных файлов. SITE, PAGE, SINCE, NET и CODE задает tim.
export LC_ALL=C PATH="$PATH:/usr/sbin:/sbin"
S=; if [ "$(id -u)" != 0 ]; then sudo -n true 2>/dev/null && S="sudo -n" || echo @@nosudo; fi
NOW=$(date +%s); FROM=$((NOW - SINCE)); OFF=$(date +%z); SELF=${SSH_CLIENT%% *}
if command -v timeout >/dev/null 2>&1; then TO="timeout 4" LONG="timeout 20"; else TO='' LONG=''; fi
NICE="nice -n 10"
late() { if [ $(($(date +%s) - NOW)) -gt 25 ]; then echo "src|$1|late"; return 0; fi; return 1; }
# state <путь>: можно ли читать. Канал или /dev/stdout читать нельзя: такое чтение не кончится.
state() {
  if [ -f "$1" ] || { [ -n "$S" ] && $S test -f "$1" 2>/dev/null; }; then
    if [ -r "$1" ] || [ -n "$S" ]; then echo ok; else echo denied; fi
  elif [ -e "$1" ]; then echo special
  elif [ -x "$(dirname "$1")" ] || [ -n "$S" ]; then echo none; else echo denied; fi
}
rd() { [ "$(state "$1")" = ok ] || return 0; if [ -r "$1" ]; then $LONG $NICE tail -c "$2" "$1"; else $S $LONG $NICE tail -c "$2" "$1"; fi 2>/dev/null; }
size() { { stat -c %s "$1" || $S stat -c %s "$1"; } 2>/dev/null || echo 0; }
CIV='function civ(y,m,d){y+=0;m+=0;d+=0;if(m<3){y--;m+=12} return 365*y+int(y/4)-int(y/100)+int(y/400)+int((153*(m-3)+2)/5)+d-719469}
function tz(o){return (substr(o,1,1)=="-"?-1:1)*(substr(o,2,2)*3600+substr(o,4,2)*60)}
function clean(s){gsub(/[\001-\037\177|]/," ",s); return s}'

# outages <имя>: журнал запросов со входа - в сбои и посетителей
outages() { $NICE awk -F'"' -v FROM="$FROM" -v NOW="$NOW" -v CODE="$CODE" -v PAGE="$PAGE" -v FILE="$1" -v IPS="$IPS" -v SELF="$SELF" "$CIV"'
# j: r - ответы открытой страницы, p - ответы любых страниц. Сбой кончился, когда после него пошли хорошие ответы.
function flush(j,  c,q,z){ if(!g[j]) return; z=""; for(c in C){ split(c,q,SUBSEP); if(q[1]==j && q[2]==g[j]) z=z q[3] ":" C[c] " " }
  O[j,g[j]]="o|" j "|" from[j] "|" last[j] "|" nb[j] "|" gi[j]+0 "|" before[j]+0 "|" gs[j]+0 "|" lg[j]+0 "|" z }
# Посетителей помним до предела: при наплыве ботов память сервера дороже точного счета.
function keep(X,k){ if((k in X) || kept>=30000) return; X[k]; kept++ }
function saw(j,  q){
  if(c>=500 || c==CODE){
    if(!g[j] || gs[j]>=5 && s-last[j]>120 || gs[j]>0 && s-last[j]>3600){ flush(j); g[j]++; from[j]=s; before[j]=lg[j]; nb[j]=0; gi[j]=0 } else gi[j]+=gs[j]
    if(!run[j]){rs[j]=s; rb[j]=lg[j]}
    run[j]++; if(run[j]<5){Rc[j,run[j]]=c; Ri[j,run[j]]=ip}
    # Сайт в основном работал, а теперь одни ошибки: сбой считаем с начала сплошных.
    if(run[j]==5 && gi[j]>2*(nb[j]-4)){ flush(j); g[j]++; from[j]=rs[j]; before[j]=rb[j]; nb[j]=4; gi[j]=0; for(q=1;q<5;q++){C[j,g[j],Rc[j,q]]++; keep(B,j SUBSEP g[j] SUBSEP Ri[j,q])} }
    gs[j]=0; last[j]=s; nb[j]++; C[j,g[j],c]++; keep(B,j SUBSEP g[j] SUBSEP ip)
  } else if(c ~ /^2/){ run[j]=0; lg[j]=s; if(g[j]){gs[j]++; keep(G,j SUBSEP g[j] SUBSEP ip)} } }
function count(X,j,  x,q,k){ k=0; for(x in X){ split(x,q,SUBSEP); if(q[1]==j && q[2]==g[j] && (sh || !(q[3] in me))) k++ } return k }
function inner(a){ return a ~ /^(10\.|192\.168\.|172\.(1[6-9]|2[0-9]|3[01])\.|100\.(6[4-9]|[7-9][0-9]|1[01][0-9]|12[0-7])\.|f[cd])/ }
BEGIN{ split("Jan Feb Mar Apr May Jun Jul Aug Sep Oct Nov Dec",a," "); for(i in a) M[a[i]]=i; k=split(IPS,a," "); for(i=1;i<=k;i++) mine[a[i]]; lan=inner(SELF) }
{ all++; our=($0 ~ /\(Macintosh\) tim"|tim-audit/); i=index($1,"["); c=substr($3,2,3)
  split($1,w," "); ip=w[1]; if(ip !~ /^([0-9.]+|[0-9a-fA-F]*:[0-9a-fA-F:.]+)$/) ip=w[2]; if(our) me[ip]
  if(!i || c !~ /^[1-5][0-9][0-9]$/){bad++; next}
  k=substr($1,i+1,17)
  if(k!=pk){pk=k; t=civ(substr(k,8,4),M[substr(k,4,3)],substr(k,1,2))*86400+substr(k,13,2)*3600+substr(k,16,2)*60-tz(substr($1,i+22,5))}
  s=t+substr($1,i+19,2); if(s<FROM) next
  if(our){own++; ol=s; oc=c; next}
  # Проверки самого сервера ничего не говорят о том, пускает ли он людей.
  if(ip ~ /^127\./ || ip=="::1" || (ip in mine)) next
  if(s>NOW-900 && U[ip]<4){ k=ip SUBSEP substr($0,length($0)-60); if(!(k in UA) && kept<30000){keep(UA,k); U[ip]++} }
  if(lan || !inner(ip)){ seen++; if(!sf)sf=s; if(s>NOW-10800){ n3++; if(sl && s-sl>gap) gap=s-sl } sl=s }
  split($2,rq," "); p=tolower(rq[2])
  if(p ~ /\.(css|js|mjs|map|png|jpe?g|gif|svg|ico|webp|avif|woff2?|ttf|eot|txt|xml|mp4|webm|pdf|zip)(\?|$)/) next
  saw("p"); sub(/\?.*/,"",p); if(p==tolower(PAGE)) saw("r")
}
END{ print "log|" FILE "|" all+0 "|" bad+0; print "seen|" seen+0 "|" sf+0 "|" sl+0 "|" n3+0 "|" gap+0; print "own|" own+0 "|" ol+0 "|" oc+0
  for(i in me){ print "me|" i; if(U[i]>=4) sh=1 }
  split("r p",J," "); for(k=1;k<=2;k++){ j=J[k]; if(lg[j]) print "good|" j "|" lg[j]; flush(j); for(i=(g[j]>4?g[j]-3:1);i<=g[j];i++) print O[j,i]; if(g[j]) print "who|" j "|" count(B,j) "|" count(G,j) "|" sh+0 } }'; }
# faults: журнал ошибок со входа - в разные ошибки со счетом. Имена наших блоков в HU, "_" - блок без имени.
faults() { $NICE awk -v FROM="$FROM" -v NOW="$NOW" -v OFF="${NOFF:-$OFF}" -v H=" $HU " -v ME=" $ME " -v PAGE="$PAGE" "$CIV"'
function add(m,u,t,mine,  q){ m=substr(m,1,260); q=(mine?"m":"o") substr(m,1,200); gsub(/[0-9]+/,"N",q)
  if(!(q in n)){ if(++d>300){split("",n);split("",a);split("",w);split("",z);split("",y);d=1} a[q]=t } w[q]=clean(m u); y[q]=mine; n[q]++; z[q]=t }
function rec(m,  t,sv,cl,i,k,u,x,P,some,mine){ if(m=="") return
  t=civ(substr(m,1,4),substr(m,6,2),substr(m,9,2))*86400+substr(m,12,2)*3600+substr(m,15,2)*60+substr(m,18,2)-tz(OFF); if(t<FROM) return
  if(m ~ /open\(\) "[^"]*" failed \(2:/) return
  if(match(m,/, client: [^,]*/)) cl=substr(m,RSTART+10,RLENGTH-10)
  else { if(length(m)>=2000) cut=t; if(m !~ /^[^\[]*\[(crit|alert|emerg)\]/) return } # длинную запись nginx обрезает, и чья она - не видно
  if(match(m,/, server: [^,]*/)){ sv=substr(m,RSTART+10,RLENGTH-10); if(!index(H," " (sv==""?"_":sv) " ")) return }
  mine=(t>=NOW-120 && cl!="" && index(ME," " cl " ") && index(m,"request: \"GET " PAGE " ")) ? 1 : 0
  sub(/^[^\[]*/,"",m); sub(/\] [0-9#]+: /,"] ",m); sub(/\*[0-9]+ /,"",m)
  i=index(m,", client: "); if(i){ if(match(m,/, upstream: "[^"]*"/)) u=" -> " substr(m,RSTART+13,RLENGTH-14); m=substr(m,1,i-1) }
  sub(/\?.*/,"",u); sub(/"? while reading (response header|upstream).*/,"",m)
  if(!(i=index(m,"FastCGI sent in stderr: \""))){ add(m,u,t,mine); return }
  # Ответ PHP бывает разрезан на записи: кусок без своего начала - это хвост трассы, его не показываем.
  x=substr(m,i+25); k=split(x,P,/PHP message: /); some=0
  for(i=1;i<=k;i++){ x=P[i]; if(i==1 && !match(x,/PHP (Fatal|Parse) error/)) continue; if(i==1) x=substr(x,RSTART)
    sub(/ Stack trace:.*/,"",x); sub(/ #[0-9]+ .*/,"",x); sub(/[; "]+$/,"",x); if(x=="") continue
    if(!some || x ~ /PHP (Fatal|Parse) error|No space left|SQLSTATE|mysqli|HY000|Redis/){ add("[error] " x,u,t,mine); some=1 } }
  if(!some) add("[error] FastCGI sent in stderr",u,t,mine) }
/^[0-9][0-9][0-9][0-9]\/[0-9][0-9]\/[0-9][0-9] [0-9:]* \[[a-z]*\] [0-9]*#[0-9]*: /{ rec(b); b=$0; next }
{ if(b!="" && length(b)<6000) b=b " " $0 }
END{ rec(b); if(cut) print "cut|" cut; for(q in n) print "e|" a[q] "|" z[q] "|" n[q] "|" y[q] "|" w[q] }'; }

echo @@clock; echo "$NOW|$OFF|$(awk '/^btime/{print $2}' /proc/stat 2>/dev/null)"
echo @@load; echo "$(cut -d' ' -f1 /proc/loadavg 2>/dev/null)|$(nproc 2>/dev/null)|$(awk '/^MemTotal:/{t=$2} /^MemAvailable:/{a=$2} /^SwapTotal:/{s=$2} /^SwapFree:/{f=$2} END{print t "|" a "|" s "|" f}' /proc/meminfo 2>/dev/null)"

echo @@web
NG=; CMD=; INBOX='docker|containerd|kubepods|libpod|crio'
grep -qE "$INBOX" /proc/self/cgroup 2>/dev/null && INBOX='^$'
for p in /proc/[0-9]*; do
  { read -r c < "$p/comm"; } 2>/dev/null || continue
  [ "$c" = nginx ] || continue
  # nginx из контейнера виден и здесь, но настройки и журналы у него свои.
  grep -qE "$INBOX" "$p/cgroup" 2>/dev/null && continue
  NG=1; c=$(tr '\000' ' ' < "$p/cmdline" 2>/dev/null); case $c in *master*) CMD=$c; break;; esac
done
echo "nginx|${NG:+yes}"
IPS=$({ hostname -I || ip -o addr | awk '{sub(/\/.*/,"",$4); print $4}'; } 2>/dev/null | tr '\n' ' ')
echo "ip|$IPS"
SOCKS=; if command -v ss >/dev/null 2>&1; then
  SOCKS=$($TO $S ss -tlnpH 2>/dev/null); [ -n "$SOCKS" ] || SOCKS=$($TO ss -tlnH 2>/dev/null)
fi
if [ -n "$SOCKS" ]; then
  W=$(printf '%s\n' "$SOCKS" | awk '$4 ~ /:443$/')
  echo "443|$([ -n "$W" ] && echo listen || echo silent)|$(printf '%s' "$W" | sed -n 's/.*(("\([^"]*\)".*/\1/p' | head -1)"
else echo "443|unknown|"; fi

echo @@conf
# nginx -T здесь не годится: он создает недостающие журналы и pid. Файлы читаем сами, по include.
CONF=; PRE=$(printf '%s' "$CMD" | sed -n 's/.* -p *\([^ ]*\).*/\1/p'); c=$(printf '%s' "$CMD" | sed -n 's/.* -c *\([^ ]*\).*/\1/p'); case $c in ''|/*) ;; *) c="$PRE/$c";; esac
x=$(printf '%s' "$CMD" | sed -n 's/.*process \(\/[^ ]*\)\/sbin\/nginx.*/\1/p')
built() { printf '%s\n' "$V" | tr ' ' '\n' | sed -n "s/^--$1=//p" | head -1; }
V=$($TO "$(command -v "${x:+$x/sbin/}nginx" || echo /www/server/nginx/sbin/nginx)" -V 2>&1)
for f in "$c" "$(built conf-path)" "${x:+$x/conf/nginx.conf}" /etc/nginx/nginx.conf /usr/local/nginx/conf/nginx.conf /usr/local/openresty/nginx/conf/nginx.conf /www/server/nginx/conf/nginx.conf /usr/local/etc/nginx/nginx.conf; do
  [ -n "$f" ] && { [ -f "$f" ] || $S test -f "$f"; } 2>/dev/null && { CONF=$f; break; }
done
DIR=$(dirname "${CONF:-/etc/nginx/x}")
PR=${PRE:-$(built prefix)}; PR=${PR:-$(dirname "$DIR")}; PR=${PR%/}
DA=$(built http-log-path); DE=$(built error-log-path); DA=${DA:-$PR/logs/access.log}; DE=${DE:-$PR/logs/error.log}
# Строка с \001 - наша: из какого файла текст и что нашлось по каждому include.
PUT='FNR==1{print "\001file " FILENAME} {print}'
grab() {
  if [ -n "$S" ]; then $TO $S awk "$PUT" "$@" 2>/dev/null; return; fi
  r=; for f; do if [ -r "$f" ]; then r="$r $f"; else printf '\001unread %s\n' "$f"; fi; done
  [ -z "$r" ] || $TO awk "$PUT" $r 2>/dev/null
}
expand() { $TO $S sh -c 'for p; do r=; for f in $p; do [ -f "$f" ] && r="$r $f"; done; printf "\001inc %s%s\n" "$p" "$r"; done' sh "$@" 2>/dev/null; }
C=; n=0; level=$CONF; set -f
while [ -n "$level" ] && [ $n -lt 6 ]; do n=$((n+1))
  T=$(grab $level); C="$C
$T"
  P=$(printf '%s\n' "$T" | awk -v D="$DIR" '{ if(match($0,/(^|[ \t;{}])#/)) $0=substr($0,1,RSTART+RLENGTH-2); while(match($0,/(^|[ \t;{}])include[ \t]+[^;]+;/)){ x=substr($0,RSTART,RLENGTH); $0=substr($0,RSTART+RLENGTH); sub(/^.?include[ \t]+/,"",x); sub(/^ *include[ \t]+/,"",x); gsub(/[;"\047 \t]/,"",x); if(x !~ /^\//) x=D "/" x; if(!s[x]++) print x } }')
  [ -n "$P" ] || break
  I=$(expand $P); level=$(printf '%s\n%s\n' "$C" "$I" | awk '$1=="\001file"{s[$2]=1; next} $1=="\001inc"{for(i=3;i<=NF;i++) if(!s[$i]++) print $i}' | head -800)
  C="$C
$I"
done; set +f
HOW=none; [ -z "$CONF" ] || HOW=files; case $C in *"$(printf '\001unread')"*) HOW=part;; esac
echo "conf|$HOW"; [ "$HOW" != none ] || [ -z "$NG" ] || { echo "src|настройки nginx|none"; echo "src|журнал ошибок nginx|none"; }
# Выбираем блок server так же, как сам nginx: точное имя, маска, регулярное выражение, иначе блок по умолчанию.
N=$(printf '%s\n' "$C" | awk -v H="$SITE" -v MAIN="$CONF" -v DIR="$DIR" -v PR="$PR" -v DA="$DA" -v DE="$DE" '
function emit(e){ gsub(/[ \t]+/," ",cur); sub(/^ /,"",cur); sub(/ $/,"",cur); if(cur!="" || e=="}"){ n=++N[F]; T[F,n]=cur; E[F,n]=e } cur="" }
function feed(l,  c,p,prev){
  while(l!=""){
    if(qc!=""){ p=index(l,qc); if(!p){cur=cur l " "; return} c=(p>1 && substr(l,p-1,1)=="\\"); cur=cur substr(l,1,p); l=substr(l,p+1); if(!c) qc=""; continue }
    if(!match(l,RE)){ cur=cur l " "; return }
    c=substr(l,RSTART,1); cur=cur substr(l,1,RSTART-1); l=substr(l,RSTART+1); prev=substr(cur,length(cur),1)
    if(c=="#"){ if(prev=="" || prev==" " || prev=="\t"){cur=cur " "; return} cur=cur c; continue }
    if(c=="\"" || c=="\047"){ if(prev=="" || prev==" " || prev=="\t") qc=c; cur=cur c; continue }
    if(c=="{" && prev=="$"){ p=index(l,"}"); cur=cur "{" substr(l,1,p); l=substr(l,p+1); continue }
    emit(c) }
  cur=cur " " }
function bare(x){ gsub(/^["\047]|["\047]$/,"",x); return x }
function val(x,  i,a,z,k){ x=bare(x)
  for(i=0;i<6 && match(x,/\$\{?[A-Za-z_0-9]+\}?/);i++){ a=RSTART; z=RLENGTH; k=substr(x,a,z); gsub(/[${}]/,"",k)
    if(k in V) k=V[k]; else if(k=="host" || k=="http_host") k=H; else if(k=="server_name") k=first; else return x
    x=substr(x,1,a-1) k substr(x,a+z) }
  return x }
function under(w){ return substr(w,1,1)=="." && ("." H==w || length(H)>length(w) && substr(H,length(H)-length(w)+1)==w) }
# Регулярное имя проверяем, только если оно из простых знаков: на чужом синтаксисе awk падает.
function rx(s,  r){ sub(/^~\*?/,"",s); gsub(/\?P?<[A-Za-z_0-9]+>|\?:/,"",s); gsub(/\\d/,"[0-9]",s); gsub(/\\w/,"[A-Za-z0-9_]",s); gsub(/\+\?/,"+",s); gsub(/\*\?/,"*",s)
  if(s ~ /[^A-Za-z0-9^$.\\()|?+*_\[\]-]/ || s=="") return 0; return H ~ s }
# Сначала точное имя, потом маска подлиннее, потом первое подошедшее регулярное.
function class(w){ if(w==H || w=="." H) return 4000; if(substr(w,1,2)=="*." && w!="*." H && under(substr(w,2))) return 3000+length(w)-1; if(under(w)) return 3000+length(w)
  if(substr(w,length(w)-1)==".*" && index(H,substr(w,1,length(w)-1))==1) return 2000+length(w); if(substr(w,1,1)=="~" && rx(w)) return 1000; return 0 }
function logs(k,w,  i,f){ if(bare(w[2])=="off") return "off"; f=""; for(i=3;i<=k;i++) if(w[i] ~ /^(buffer=|gzip|flush=|if=)/) f=" soft"; return bare(w[2]) f }
function path(x){ return x ~ /^(\/|off$|syslog:|stderr$|memory:|\$)/ ? x : PR "/" x }
function shut(  i,k,w,c,t){ b++; first=""; c=0; k=split(names,w," "); for(i=1;i<=k;i++){ w[i]=tolower(bare(w[i])); if(i==1){ first=w[i]; sub(/^\./,"",first) } t=class(w[i]); if(t>c) c=t }
  Bc[b]=c; Bt[b]=tls; Bd[b]=def; Bn[b]=first; Bq[b]=quiet; Br[b]=val(root!=""?root:lroot); Bs[b]=pass; Bk[b]=certs; Bv[b]=soft
  Ba[b]=valued(acc); Be[b]=err; srv=0 }
function valued(s,  l,w,k,n,i,r){ r=""; n=split(s,l,"\n"); for(i=1;i<n;i++){ k=split(l[i],w," "); r=r path(val(w[1])) (k>1?" " w[2]:"") "\n" } return r }
function open(){ srv=depth; names=""; tls=0; def=0; quiet=0; root=""; lroot=""; acc=""; err=""; pass=""; certs=""; soft=0; split("",V) }
function level(k,w){ return path(val(w[2])) " " (k>2?w[3]:"error") }
function walk(f,d,  i,k,w,t,e,v,m,fl,x,loc){ if(d>8) return
  for(i=1;i<=N[f];i++){ t=T[f,i]; e=E[f,i]; k=split(t,w," ")
    if(e=="}"){ if(srv && srv==depth) shut(); if(depth>0){ctx[depth]=""; depth--} continue }
    if(e=="{"){ ctx[++depth]=t; if(w[1]=="server" && k==1 && !srv && ctx[1] !~ /^stream/) open(); continue }
    if(w[1]=="include"){ v=bare(w[2]); if(v !~ /^\//) v=DIR "/" v; m=split(INC[v],fl," "); for(x=1;x<=m;x++) walk(fl[x],d+1); continue }
    if(ctx[depth] ~ /^upstream /){ if(w[1]=="server"){ split(ctx[depth],fl," "); UP[fl[2]]=UP[fl[2]] " " w[2] } continue }
    if(!srv){ if(w[1]=="access_log" && ctx[depth]=="http") HA=HA logs(k,w) "\n"; if(w[1]=="error_log"){ if(ctx[depth]=="http") HE=level(k,w); else if(!depth) ME=level(k,w) } continue }
    if(w[1] ~ /^(fastcgi|proxy|uwsgi)_pass$/){ pass=pass w[1] " " val(w[2]) "\n"; continue }
    if(depth==srv){
      if(w[1]=="listen"){ if(t ~ /(^| |:)443( |$)| ssl( |$)/) tls=1; if(t ~ / default(_server)?( |$)/) def=1 }
      else if(w[1]=="server_name") names=names " " substr(t,13)
      else if(w[1]=="set") V[substr(w[2],2)]=val(w[3])
      else if(w[1]=="root") root=w[2]
      else if(w[1]=="access_log") acc=acc logs(k,w) "\n"
      else if(w[1]=="error_log") err=level(k,w)
      else if(w[1]=="ssl_certificate") certs=certs "ssl_certificate " val(w[2]) "\n"
      else if(w[1]=="return" && w[2] !~ /^2/) quiet=1
    } else { loc=ctx[depth]; if(w[1]=="root" && loc=="location /") lroot=w[2]; if(w[1]=="access_log" && (loc=="location /" || loc ~ /php/)) soft=1 } } }
function pick(tlsOnly,  i,m){ m=0; for(i=1;i<=b;i++) if((!tlsOnly || Bt[i]) && Bc[i]>(m?Bc[m]:0)) m=i; return m }
function base(tlsOnly,  i,m){ m=0; for(i=1;i<=b;i++) if(!tlsOnly || Bt[i]){ if(Bd[i]) return i; if(!m) m=i } return m }
function out(l){ if(l!="" && !O[l]++) print l }
function list(s,  w,k,i){ k=split(s,w,"\n"); for(i=1;i<k;i++) out(w[i]) }
BEGIN{ RE="[;{}\"\047#]"; split("regex wild wild exact",K," "); K[0]="default" }
$1=="\001file"{ F=$2; cur=""; qc=""; next }
$1=="\001inc"{ v=$2; $1=""; $2=""; INC[v]=$0; next }
$1=="\001unread"{ next }
F!=""{ feed($0); if(length(cur)>20000) cur="" }
END{ walk(MAIN,0); if(!b) exit
  any=0; split("",V); for(i=1;i<=b;i++){ if(Bt[i]) any=1; first=Bn[i]; if(Ba[i]=="") Ba[i]=valued(HA!=""?HA:DA "\n") }
  m=pick(any); if(!m) m=base(any); if(!m) exit
  out("block " K[int(Bc[m]/1000)]); out("name " (Bn[m]==""?"_":Bn[m])); for(i=1;i<=b;i++) if(Bc[m] && Bc[i]==Bc[m]) out("name " Bn[i])
  if(Br[m] ~ /^\//) out("root " Br[m])
  k=split(Ba[m],w,"\n"); for(i=1;i<k;i++) out("access_log " w[i] (Bv[m] && w[i] !~ / soft$/ ? " soft" : ""))
  out("error_log " (Be[m]!=""?Be[m]:(HE!=""?HE:(ME!=""?ME:DE " error"))))
  for(i=1;i<=b;i++) if(i!=m && !Bq[i] && Bc[i]<Bc[m]+!Bc[m]){ z="\n" Ba[i]; for(j=1;j<k;j++){ split(w[j],q," "); if(q[1] ~ /^\// && (index(z,"\n" q[1] "\n") || index(z,"\n" q[1] " "))) out("common") } }
  list(Bk[m]); list(Bs[m]); for(v in UP) out("up " v UP[v]) }')
# Часть файлов закрыта, и нужного блока среди открытых нет: чужой блок за него не выдаем.
case "$HOW $N" in "part block default"*) N=; echo "src|журнал ошибок nginx|denied";; esac
[ "$HOW" != part ] || echo "src|настройки nginx|denied"
printf '%s\n' "$N"
get() { printf '%s\n' "$N" | awk -v K="$1" '$1==K && $2 ~ /^\//{print $2}'; }
A=$(get access_log); E=$(get error_log); ROOT=$(get root | head -1)
case "$N" in *"access_log off"*) echo "src|журнал запросов|off";; *"access_log syslog"*) echo "src|журнал запросов|syslog";; esac
case "$N" in *"error_log syslog"*) echo "src|журнал ошибок nginx|syslog";; *"error_log stderr"*) echo "src|журнал ошибок nginx|special";; *"error_log "*" crit"*|*"error_log "*" alert"*|*"error_log "*" emerg"*) echo "src|журнал ошибок nginx|level";; esac
printf '%s\n' "$N" | awk '$1=="ssl_certificate" && $2 ~ /^\//{print $2}' | while read -r c; do
  T=$($TO $S openssl x509 -enddate -noout -in "$c" 2>/dev/null | cut -d= -f2); [ -z "$T" ] || echo "cert $c $(date -d "$T" +%s 2>/dev/null)"
done

echo @@disk
DIRS=$(for f in $A $E; do dirname "$f"; done | sort -u)
for o in k i; do
  $TO df -${o}P / /var /tmp ${ROOT:+"$ROOT"} $DIRS /var/lib/mysql /var/lib/docker /home 2>/dev/null | awk -v o=$o 'NR>1 && !s[$6]++{print o "|" $6 "|" $4 "|" $5+0}'
done
for d in $DIRS; do echo "logs|$($TO df -kP "$d" 2>/dev/null | awk 'NR==2{print $6}')"; done | sort -u

echo @@log
ME=$SELF
for f in $A; do
  late "$f" && break
  st=$(state "$f"); [ "$st" = ok ] || { echo "src|$f|$st"; continue; }
  R=$({ [ "$(size "$f")" -ge 67108864 ] || { [ -e "$f.1" ] && rd "$f.1" 33554432; }; rd "$f" 67108864; } | outages "$f")
  ME="$ME $(printf '%s\n' "$R" | sed -n 's/^me|//p' | tr '\n' ' ')"
  printf '%s\n' "$R" | grep -v '^me|'
done

echo @@errors
# В error.log пояса нет, а nginx живет с тем, с каким запустился: берем из журнала запросов.
NOFF=$(for f in $A; do rd "$f" 4096 | tail -n 1; done | sed -n 's/^[^[]*\[[^ ]* \([+-][0-9]\{4\}\)\].*/\1/p' | head -1)
HU=$(printf '%s\n' "$N" | awk '$1=="name"{printf "%s ",$2} $1=="block" && $2=="default"{printf "_ "}')
ER=$(for f in $E; do st=$(state "$f"); echo "src|$f|$st"; [ "$st" = ok ] || continue
rd "$f" 8388608 | faults | sort -t'|' -k5,5nr -k3,3nr | head -20
done)
printf '%s\n' "$ER"

echo @@up
UX=$($TO $S ss -xlpnH 2>/dev/null)
# Имя из upstream разворачиваем в адреса, свои адреса сервера проверяем как 127.0.0.1.
{ printf '%s\n' "$N" | awk '$1=="up"{print} $1 ~ /_pass$/{print "to " $2}'; printf '%s\n' "$ER" | sed -n 's/^e|.* -> \([a-z]*:\/\/[^ ]*\)$/to \1/p'; } |
awk 'function out(x){ if(x !~ /^unix:/ && x !~ /:[0-9]+$/) x=x ":80"; if(!s[x]++) print "a|" x }
$1=="up"{ for(i=3;i<=NF;i++) U[$2]=U[$2] " " $i; next }
{ a=$2; sub(/^[a-z]*:\/\//,"",a); if(a ~ /^unix:/) sub(/:$/,"",a); else sub(/[\/$].*/,"",a); if(a ~ /^unix:[^:]*:/){ match(a,/^unix:[^:]*/); a=substr(a,1,RLENGTH) } if(a=="") next
  if(a in U){ if(!s["g" a]++) print "g|" a "|" substr(U[a],2); k=split(U[a],q," "); for(i=1;i<=k;i++) out(q[i]) } else out(a) }' | head -20 | while IFS='|' read -r k u more; do
  [ "$k" = a ] || { echo "$k|$u|$more"; continue; }
  have=-; w=; st=unknown; host=${u%:*}
  case $u in
  unix:/*) q=${u#unix:}; real=$(readlink -f "$q" 2>/dev/null || echo "$q"); if [ -S "$q" ]; then have=yes; else have=no; fi
    if [ -n "$UX" ]; then st=silent; w=$(printf '%s\n' "$UX" | awk -v b="/${real##*/}" 'substr($5,length($5)-length(b)+1)==b' | while read -r l; do
      p=$(echo "$l" | awk '{print $5}'); [ "$(readlink -f "$p" 2>/dev/null || echo "$p")" = "$real" ] && echo "$l"; done | head -1); fi;;
  *) case " localhost 127.0.0.1 [::1] $IPS" in *" $host "*) if [ -n "$SOCKS" ]; then st=silent
      w=$(printf '%s\n' "$SOCKS" | awk -v h="$host" -v p=":${u##*:}" '{a=$4; if(substr(a,length(a)-length(p)+1)!=p) next; a=substr(a,1,length(a)-length(p)); sub(/%.*/,"",a)} a=="*" || a=="0.0.0.0" || a=="[::]" || a==h || h=="localhost" && (a=="127.0.0.1" || a=="[::1]"){print; exit}'); fi;; esac;;
  esac
  [ -z "$w" ] || st=listen
  pid=$(echo "$w" | sed -n 's/.*pid=\([0-9]*\).*/\1/p' | head -1)
  echo "l|$u|$have|$st|$(echo "$w" | sed -n 's/.*(("\([^"]*\)".*/\1/p' | head -1)|$([ -n "$pid" ] && $S sed -n 's/.*\/\([^/]*\.service\).*/\1/p' "/proc/$pid/cgroup" 2>/dev/null | head -1)"
done

echo @@units
if command -v systemctl >/dev/null 2>&1; then
  $TO systemctl list-units --all --plain --no-legend --type=service 'nginx*' '*php*' '*fpm*' 'mysql*' 'mariadb*' 'postgres*' 'redis*' 'memcached*' 'docker*' 'apache2*' 'httpd*' 'caddy*' 'haproxy*' 'angie*' 2>/dev/null | awk '$2=="loaded"{print "s|" $1 "|" $3 "|" $4}'
fi
if ! command -v journalctl >/dev/null 2>&1; then echo "src|журнал системы|none"
elif [ -z "$S" ] && [ "$(id -u)" != 0 ] && ! id -nG | grep -qwE 'adm|systemd-journal|wheel'; then echo "src|журнал системы|denied"
elif ! late "журнал системы"; then
  J="$S journalctl"
  R=$($TO $J -q --no-pager -o json --output-fields=UNIT,MESSAGE_ID,UNIT_RESULT --since "@$FROM" _PID=1 MESSAGE_ID=39f53479d3a045ac8e11786248231fbf MESSAGE_ID=9d1aaa27d60140bd96365438aad20286 MESSAGE_ID=be02cf6855d2428ba40df7e9d022f03d MESSAGE_ID=d9b373ed55a64feb8242e02dbe79a49c MESSAGE_ID=fe6faa94e7774663a0da52717891d8ef 2>/dev/null); [ $? != 124 ] || echo "src|журнал системы|timeout"
  printf '%s\n' "$R" | awk '
function g(k){ return match($0,"\"" k "\":\"[^\"]*\"") ? substr($0,RSTART+length(k)+4,RLENGTH-length(k)-5) : "" }
BEGIN{ split("39f53479d3a045ac8e11786248231fbf start 9d1aaa27d60140bd96365438aad20286 stop be02cf6855d2428ba40df7e9d022f03d startfail d9b373ed55a64feb8242e02dbe79a49c fail fe6faa94e7774663a0da52717891d8ef oom",a," "); for(i=1;i in a;i+=2) K[a[i]]=a[i+1] }
{ u=g("UNIT"); k=K[g("MESSAGE_ID")]; if(u !~ /\.service$/ || u ~ /^(user@|user-runtime-dir@|session-)/) next
  if(k!="start") hot[u]=1; e[++n]=u; l[n]="u|" substr(g("__REALTIME_TIMESTAMP"),1,10) "|" k "|" u "|" g("UNIT_RESULT") }
END{ for(i=1;i<=n;i++) if(e[i] in hot) print l[i] }' | tail -n 80
  $TO $J -q --no-pager -o short-unix --since "@$FROM" _TRANSPORT=kernel 2>/dev/null | grep -E 'Killed process|oom-kill:|I/O error|EXT4-fs error|emounting filesystem read-only|nf_conntrack: table full|SYN flooding' | tail -n 40 | awk '
{ t=$1; sub(/\..*/,"",t); sub(/^[^ ]+ [^ ]+ kernel: /,"")
  if(/^oom-kill:/){ cg=match($0,/task_memcg=[^,]*/)?substr($0,RSTART+11,RLENGTH-11):""; next }
  if(/Killed process/){ lim=/^Memory cgroup/?"limit":"all"; sub(/ total-vm.*anon-rss:/," rss "); sub(/,.*/,""); print "k|" t "|" $0 "|" substr(cg,length(cg)>90?length(cg)-89:1) "|" lim; cg=""; next }
  print "k|" t "|" substr($0,1,200) "||" }'
  [ -n "$NG" ] || $TO $J -q --no-pager -o short-unix --since "@$FROM" -u nginx 2>/dev/null | grep '\[emerg\]' | tail -n 1 | awk '{ t=$1; sub(/\..*/,"",t); sub(/^.*\[emerg\] /,""); sub(/^[0-9#]+: /,""); sub(/ \(SSL: .*/,""); gsub(/\|/," "); print "n|" t "|" substr($0,1,240) }'
fi

echo @@apt
if ! late "история apt" && [ -e /var/log/apt/history.log ]; then
f=/var/log/apt/history.log; { [ -s $f ] || $TO zcat -f $f.1.gz 2>/dev/null; rd $f 262144; } | awk -v FROM="$FROM" -v OFF="$OFF" "$CIV"'
function ep(d,h){ return civ(substr(d,1,4),substr(d,6,2),substr(d,9,2))*86400+substr(h,1,2)*3600+substr(h,4,2)*60+substr(h,7,2)-tz(OFF) }
$1=="Start-Date:"{ t=ep($2,$3); p="" }
$1 ~ /^(Install|Upgrade|Remove|Purge|Reinstall|Downgrade):$/{ l=$0; sub(/^[A-Za-z]+: /,"",l); gsub(/\([^)]*\)/,"",l); gsub(/:[a-z0-9]+ /,"",l); gsub(/ /,"",l); p=p $1 substr(l,1,300) " " }
$1=="End-Date:"{ e=ep($2,$3); if(e>=FROM) print "a|" t "|" e "|" p }' | tail -n 20
fi

echo @@site
if [ -n "$ROOT" ]; then
  for f in "$ROOT/.maintenance" "$ROOT/../storage/framework/down" "$ROOT/storage/framework/down"; do T=$($TO $S stat -c %Y "$f" 2>/dev/null) && echo "maint|$T|$f"; done
  for d in "$ROOT/../storage/logs" "$ROOT/storage/logs" "$ROOT/../var/log" "$ROOT/wp-content/debug.log" "$ROOT/bitrix"; do $S test -e "$d" 2>/dev/null && echo "applog|$d"; done
fi
if [ "$NET" = 1 ] && [ -n "$SELF" ]; then
  command -v fail2ban-client >/dev/null 2>&1 && $TO $S fail2ban-client banned 2>/dev/null | tr '{' '\n' | grep -v "'sshd'" | grep -qwF "$SELF" && echo "ban|fail2ban"
  # Правило с "!" или с нашим адресом как целью никого не закрывает, а чужой порт сайту не мешает.
  { $TO $S nft list ruleset || $TO $S iptables -S; } 2>/dev/null | grep -wF "$SELF" | grep -iE 'drop|reject' | grep -vE '! -s|saddr !=|-d |daddr' | awk '!/dport/ || /(^|[^0-9])443([^0-9]|$)/{f=1} END{if(f) print "ban|файрвол"}'
fi

echo @@docker
if command -v docker >/dev/null 2>&1 && ! late docker; then
  D=docker; I=$($TO $D ps -aq 2>/dev/null); r=$?
  [ $r = 0 ] || [ $r = 124 ] || [ -z "$S" ] || { D="$S docker"; I=$($TO $D ps -aq 2>/dev/null); r=$?; }
  case $r in 0) [ -z "$I" ] || $TO $D inspect -f 'x|{{slice .ID 0 12}}|{{.Name}}|{{.State.Status}}|{{.State.StartedAt}}|{{.State.FinishedAt}}|{{.State.OOMKilled}}|{{.State.ExitCode}}|{{.RestartCount}}|{{range $p,$b := .HostConfig.PortBindings}}{{range $b}}{{.HostPort}} {{end}}{{end}}|{{range .NetworkSettings.Networks}}{{.IPAddress}} {{end}}' $(echo "$I" | head -60) 2>/dev/null;;
  124) echo "src|docker|timeout";; *) if [ -n "$S" ] || [ "$(id -u)" = 0 ]; then echo "src|docker|down"; else echo "src|docker|denied"; fi;; esac
fi
echo @@end
