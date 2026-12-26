# Что на сервере происходит с одним сайтом. Только чтение, без временных файлов. SITE, PAGE, SINCE, CODE и NET задает tim.
# NET: 0 - TLS прошел, 1 - не соединиться, 2 - не принят сертификат.
export LC_ALL=C PATH="$PATH:/usr/sbin:/sbin"
S=; if [ "$(id -u)" != 0 ]; then sudo -n true 2>/dev/null && S="sudo -n" || echo @@nosudo; fi
NOW=$(date +%s); FROM=$((NOW - SINCE)); OFF=$(date +%z); SELF=${SSH_CLIENT%% *}
if command -v timeout >/dev/null 2>&1; then TO="timeout 4"; else TO=''; fi
NICE="nice -n 10"
left() { echo $((25 - $(date +%s) + NOW)); }
late() { [ "$(left)" -gt 0 ] && return 1; echo "src|$1|late"; }
# state <путь>: можно ли читать. Канал или /dev/stdout читать нельзя: такое чтение не кончится.
state() {
  if [ -f "$1" ] || { [ -n "$S" ] && $S test -f "$1" 2>/dev/null; }; then
    if [ -r "$1" ] || [ -n "$S" ]; then echo ok; else echo denied; fi
  elif [ -e "$1" ]; then echo special
  elif [ -x "$(dirname "$1")" ] || [ -n "$S" ]; then echo none; else echo denied; fi
}
# tail отдает старое первым: если время вышло, пропало самое свежее, и об этом говорит метка \001late.
rd() { [ "$(state "$1")" = ok ] || return 0; LONG=; if [ -n "$TO" ]; then LONG=$(left); [ "$LONG" -gt 0 ] || { printf '\n\001late\n'; return 0; }; LONG="timeout $LONG"; fi
  if [ -r "$1" ]; then $LONG $NICE tail -c "$2" "$1"; else $S $LONG $NICE tail -c "$2" "$1"; fi 2>/dev/null; case $? in 124|137|143) printf '\n\001late\n';; esac; }
size() { { stat -c %s "$1" || $S stat -c %s "$1"; } 2>/dev/null || echo 0; }
CIV='function civ(y,m,d){y+=0;m+=0;d+=0;if(m<3){y--;m+=12} return 365*y+int(y/4)-int(y/100)+int(y/400)+int((153*(m-3)+2)/5)+d-719469}
function tz(o){return (substr(o,1,1)=="-"?-1:1)*(substr(o,2,2)*3600+substr(o,4,2)*60)}
function clean(s){gsub(/[\001-\037\177|]/," ",s); return s}'

# outages <имя>: журнал запросов со входа - в сбои и посетителей
# FMT: log_format этого журнала, если он свой, "?" - разбирать нельзя; пусто - обычный combined. COMMON: в него пишут и соседи.
outages() { PAGE="$PAGE" FMT="$FMT" SITE="$SITE" $NICE awk -F'"' -v FROM="$FROM" -v NOW="$NOW" -v CODE="$CODE" -v FILE="$1" -v IPS="$IPS" -v SELF="$SELF" -v COMMON="${COMMON:-0}" "$CIV"'
# loose: сколько в слове переменных, где бывает не ровно одно слово. Их задает посетитель, и считать слова после них нельзя.
function loose(x,  v,c){ c=0; while(match(x,/\$[{]?[A-Za-z0-9_]+/)){ v=substr(x,RSTART+1,RLENGTH-1); if(!(v in Plain)) c++; x=substr(x,RSTART+RLENGTH) } return c }
# seek: где в строке стоит переменная: кусок между кавычками, слово в нем и что к ней приклеено.
function seek(n,names,  v,a,i,j,k,w,p,e,z,sum,was){ k=split(names,a," "); for(v=1;v<=k;v++) for(i=1;i<=ns;i++){ p=split(S[i],w," "); sum=loose(S[i]); was=0
    for(j=1;j<=p && (!was || sum==1);j++){ e=index(w[j],"$" a[v]); z=substr(w[j],e+length(a[v])+1,1)
      if(e && !index(substr(w[j],1,e-1),"$") && z !~ /[A-Za-z0-9_$]/){ Qs[n]=i; Qw[n]=j; Qp[n]=substr(w[j],1,e-1); Qe[n]=z; Qv[n]=a[v]; if(sum<=1) Sn[i]=p; return 1 }
      was+=loose(w[j]) } }
  return 0 }
function get(n,  x,q){ if(!(n in Qs)) return ""; if(Qs[n]!=cs){ cs=Qs[n]; cn=split($cs,wd," ") } if((cs in Sn) && cn!=Sn[cs]) return ""; x=wd[Qw[n]]
  if(Qp[n]!=""){ if(index(x,Qp[n])!=1) return ""; x=substr(x,length(Qp[n])+1) }
  if(n=="ip" && Qe[n]==":") sub(/:[^:]*$/,"",x); else if(Qe[n]!="" && (q=index(x,Qe[n]))) x=substr(x,1,q-1); return x }
function whole(v,  i){ for(i=1;i<=ns;i++) if(S[i]==v) return i; return 0 }
BEGIN{ PAGE=ENVIRON["PAGE"]; FMT=ENVIRON["FMT"]; SITE=ENVIRON["SITE"]; way=(FMT==""?"usual":"none")
  k=split("time_iso8601 time_local zone msec remote_addr remote_port status bytes_sent body_bytes_sent request_time request_length request_method server_protocol scheme host server_port connection connection_requests pipe request_id",a," "); for(i=1;i<=k;i++) Plain[a[i]]
  while(match(FMT,/\$[{][A-Za-z0-9_]+[}]/)){ z=substr(FMT,RSTART+RLENGTH); FMT=substr(FMT,1,RSTART-1) "$" substr(FMT,RSTART+2,RLENGTH-3) (z ~ /^[A-Za-z0-9_]/ ? "\002" : "") z }
  gsub(/\$time_local/,"$time_local $zone",FMT); ns=split(FMT,S,"\"")
  if(seek("time","time_iso8601 time_local msec") && seek("ip","remote_addr") && seek("code","status") && ((Rq=whole("$request")) || seek("url","request_uri"))) way="own"
  else if(S[1] ~ /\[\$time_local \$zone\] *$/ && S[2]=="$request" && S[3] ~ /^ \$status( |$)/) way="usual"
  if(way=="own"){ seek("proto","server_protocol"); Ua=whole("$http_user_agent"); byhost=COMMON && seek("host","host http_host") } }
function local(x,z){ zone=z; if(x!=pk){ pk=x; t=civ(substr(x,8,4),M[substr(x,4,3)],substr(x,1,2))*86400+substr(x,13,2)*3600+substr(x,16,2)*60-tz(z) } }
# own: строка в своем формате. Посетитель может прислать что угодно, поэтому форма строки сверяется целиком.
function own(  x,z){ if(index($0,"\\\"")){ gsub(/\\\\/,""); gsub(/\\"/,"") } if(NF!=ns) return 0; cs=0; ip=get("ip"); c=get("code"); x=get("time")
  if(ip !~ /^([0-9.]+|[0-9a-fA-F]*:[0-9a-fA-F:.]+)$/ || c !~ /^[1-5][0-9][0-9]$/) return 0
  if(Qv["time"]=="msec"){ if(x !~ /^[0-9]+[.][0-9]+$/) return 0; s=int(x) }
  else if(Qv["time"]=="time_local"){ z=substr(wd[Qw["time"]+1],1,5); if(x !~ /^[0-9][0-9]\/[A-Z][a-z][a-z]\/[0-9][0-9][0-9][0-9]:[0-9][0-9]:[0-9][0-9]:[0-9][0-9]$/ || z !~ /^[+-][0-9][0-9][0-9][0-9]$/) return 0; local(substr(x,1,17),z); s=t+substr(x,19,2) }
  else { if(x !~ /^[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9][+-][0-9][0-9]:[0-9][0-9]$/) return 0; zone=substr(x,20,3) substr(x,24,2)
    if(substr(x,1,16) zone!=pk){ pk=substr(x,1,16) zone; t=civ(substr(x,1,4),substr(x,6,2),substr(x,9,2))*86400+substr(x,12,2)*3600+substr(x,15,2)*60-tz(zone) } s=t+substr(x,18,2) }
  if(Rq){ split($Rq,rq," "); url=rq[2]; h2=$Rq ~ / HTTP\/2/ } else { url=get("url"); h2=get("proto") ~ /^HTTP\/2/ }
  ua=Ua?$Ua:""; if(!Ua) short++; if(!byhost) return 1
  host=tolower(get("host")); if(host=="") return 0; sub(/:[0-9]+$/,"",host); sub(/[.]$/,"",host); return 1 }
# usual: combined, в том числе с именем сайта впереди.
function usual(  i,w){ if(NF<6) short++; i=match($1,/\[[0-9][0-9]\/[A-Z][a-z][a-z]\/[0-9][0-9][0-9][0-9]:/); c=substr($3,2,3)
  split($1,w," "); ip=w[1]; if(ip !~ /^([0-9.]+|[0-9a-fA-F]*:[0-9a-fA-F:.]+)$/) ip=w[2]; if(!i || c !~ /^[1-5][0-9][0-9]$/) return 0
  local(substr($1,i+1,17),substr($1,i+22,5)); s=t+substr($1,i+19,2); split($2,rq," "); url=rq[2]; h2=$2 ~ / HTTP\/2/; ua=$6; return 1 }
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
BEGIN{ split("Jan Feb Mar Apr May Jun Jul Aug Sep Oct Nov Dec",a," "); for(i in a) M[a[i]]=i; k=split(IPS,a," "); for(i=1;i<=k;i++) mine[a[i]]; mine[SELF]; PP=tolower(PAGE); sub(/\?.*/,"",PP) }
$0=="\001late"{ late=1; next }
{ late=0; all++; our=($0 ~ /\(Macintosh\) tim"|tim-audit/); good=way=="own"?own():way=="usual"?usual():0; if(our) me[ip]; if(!good){bad++; next}
  if(our && s>=NOW-120) near[ip]
  alien=byhost && host!=SITE; if(!alien) here=1
  if(s<FROM) next
  same=url==PAGE && (c==CODE || !CODE && (c==499 || c==444))
  # Наш запрос под чужим именем: CDN подменил Host, и сказать, что его здесь не было, нельзя.
  if(our){ if(alien){ if(same && s>=NOW-120) odd=1; next } ours++; ol=s; oc=c; if(same) hit=s; next }
  # Проверки самого сервера ничего не говорят о том, пускает ли он людей.
  if(ip ~ /^127\./ || ip=="::1" || (ip in mine) && ip!=SELF) next
  # Что 443 открыт для людей, доказывает только HTTP/2: по HTTP/1.1 ходят и на 80, и балансировщик изнутри. Соседи годятся тоже.
  if(h2 && !inner(ip) && !(ip in mine)){ seen++; if(!sf)sf=s; if(s>NOW-10800){ n3++; if(sl && s-sl>gap) gap=s-sl } sl=s; if(!alien) site=s }
  if(alien) next
  if(s>NOW-900 && U[ip]<4){ k=ip SUBSEP (length(ua)>60?substr(ua,length(ua)-60):ua); if(!(k in UA) && kept<30000){keep(UA,k); U[ip]++} }
  p=tolower(url)
  if(p ~ /\.(css|js|mjs|map|png|jpe?g|gif|svg|ico|webp|avif|woff2?|ttf|eot|txt|xml|mp4|webm|pdf|zip)(\?|$)/) next
  saw("p"); sub(/\?.*/,"",p); if(p==PP) saw("r")
}
END{ if(zone) print "zone|" zone; if(late){ print "src|журнал запросов " FILE "|timeout"; exit }
  print "log|" FILE "|" all+0 "|" bad+0 "|" byhost+0; print "seen|" seen+0 "|" sf+0 "|" sl+0 "|" n3+0 "|" gap+0 "|" site+0; print "own|" ours+0 "|" ol+0 "|" hit+0 "|" oc+0 "|" (short*2>all || byhost && (odd || !here))
  for(i in near) print "me|" i; for(i in me) if(U[i]>=4) sh=1
  split("r p",J," "); for(k=1;k<=2;k++){ j=J[k]; if(lg[j]) print "good|" j "|" lg[j]; flush(j); for(i=(g[j]>4?g[j]-3:1);i<=g[j];i++) print O[j,i]; if(g[j]) print "who|" j "|" count(B,j) "|" count(G,j) "|" sh+0 } }'; }
# faults: журнал ошибок со входа - в разные ошибки со счетом. Имена наших блоков в HU, "_" - блок без имени.
# Имена идут через окружение: в -v awk разбирает обратную косую черту, а она бывает в регулярном имени.
faults() { H=" $HU " AU=" $AU " ME=" $ME " PAGE="$PAGE" $NICE awk -v FROM="$FROM" -v NOW="$NOW" -v OFF="${NOFF:-$OFF}" -v NET="$NET" "$CIV"'
BEGIN{ H=ENVIRON["H"]; AU=ENVIRON["AU"]; ME=ENVIRON["ME"]; PAGE=ENVIRON["PAGE"] }
function add(m,u,t,mine,app,  q){ m=substr(m,1,260); q=(mine?"m":"o") substr(m,1,200); gsub(/[0-9]+/,"N",q); if(match(u,/:\/\/(unix:[^:]*|[^\/]*)/)) q=q substr(u,RSTART,RLENGTH)
  if(!(q in n)){ if(++d>300){split("",n);split("",a);split("",w);split("",z);split("",y);d=1} a[q]=t } w[q]=clean(m u); y[q]=mine "|" app; n[q]++; z[q]=t }
function rec(m,  t,sv,cl,i,k,u,x,P,some,mine,hand,next_,r){ if(m=="") return
  t=civ(substr(m,1,4),substr(m,6,2),substr(m,9,2))*86400+substr(m,12,2)*3600+substr(m,15,2)*60+substr(m,18,2)-tz(OFF); if(t<FROM) return
  if(m ~ /open\(\) "[^"]*" failed \(2:/) return
  # r - что дописал сам nginx: клиент, сервер, запрос. Раньше в записи бывает любой текст приложения.
  if(match(m,/, client: [^, ]+, server: /) || match(m,/, client: [^, ]+$/)){ r=substr(m,RSTART); m=substr(m,1,RSTART-1); cl=substr(r,11); sub(/,.*/,"",cl) }
  else { if(length(m)>=2000) cut=t; if(m !~ /^[^\[]*\[(crit|alert|emerg)\]/) return } # длинную запись nginx обрезает, и чья она - не видно
  hand=(m ~ /while SSL handshaking$/)
  if(match(r,/, server: [^,]*/)){ sv=" " (RLENGTH>10?substr(r,RSTART+10,RLENGTH-10):"_") " "; if(!hand && !index(H,sv)){ if(!index(AU,sv)) return; next_=1 } }
  mine=(t>=NOW-120 && cl!="" && index(ME," " cl " ") && (hand || index(r,"request: \"GET " PAGE " "))) ? 1 : 0
  if(next_ && !mine) return # это блок соседнего сайта, и чужие ошибки в нем не о нас
  if(hand && (!mine || NET!=1)) return # чужие рукопожатия о сайте не говорят: в них нет имени
  sub(/^[^\[]*/,"",m); sub(/\] [0-9#]+: /,"] ",m); sub(/\*[0-9]+ /,"",m)
  if(match(r,/, upstream: "[^"]*"/)) u=" -> " substr(r,RSTART+13,RLENGTH-14)
  sub(/\?.*/,"",u); sub(/"? while reading (response header|upstream).*/,"",m)
  if(!(i=index(m,"FastCGI sent in stderr: \""))){ add(m,u,t,mine,0); return }
  # Ответ PHP бывает разрезан на записи: кусок без своего начала - это хвост трассы, его не показываем.
  x=substr(m,i+25); k=split(x,P,/PHP message: /); some=0
  for(i=1;i<=k;i++){ x=P[i]; if(i==1 && !match(x,/PHP (Fatal|Parse) error/)) continue; if(i==1) x=substr(x,RSTART)
    sub(/ Stack trace:.*/,"",x); sub(/ #[0-9]+ ([\/{\[]|[a-z]+:\/\/).*/,"",x); sub(/[; "]+$/,"",x); if(x=="") continue
    if(!some || x ~ /PHP (Fatal|Parse) error|No space left|SQLSTATE|mysqli|HY000|Redis/){ add("[error] " x,u,t,mine,1); some=1 } }
  if(!some) add("[error] FastCGI sent in stderr",u,t,mine,1) }
$0=="\001late"{ late=1; next }
/^[0-9][0-9][0-9][0-9]\/[0-9][0-9]\/[0-9][0-9] [0-9:]* \[[a-z]*\] [0-9]*#[0-9]*: /{ rec(b); b=$0; next }
{ if(b!="" && length(b)<6000) b=b " " $0 }
END{ rec(b); if(late) print "src|журнал ошибок nginx|timeout"; if(cut) print "cut|" cut; for(q in n) print "e|" a[q] "|" z[q] "|" n[q] "|" y[q] "|" w[q] }'; }
# bans: правила iptables -S или nft со входа. Адрес запрещен, только если правило относится к 443 и до него доходит очередь.
bans() { awk -v IP="$SELF" '
function web(l,  p,k,i,q,z){ if(!match(l,/dports? /)) return 1
  p=substr(l,RSTART+RLENGTH); sub(/ (-|[a-z]).*/,"",p); k=split(p,q,/[ ,{}]+/); for(i=1;i<=k;i++){ if(split(q[i],z,/[:-]/)==2 ? (z[1]+0<=443 && z[2]+0>=443) : q[i]=="443") return 1 } return 0 }
function him(l,  k,i,q){ if(!match(l,/ -s |saddr /)) return 0; l=substr(l,RSTART+RLENGTH)
  sub(/^\{/,"",l) ? sub(/\}.*/,"",l) : sub(/ .*/,"",l); k=split(l,q,/[ ,]+/); for(i=1;i<=k;i++) if(q[i]==IP || q[i]==IP "/32" || q[i]==IP "/128") return 1; return 0 }
# act: что делает правило, если условий, кроме адреса, tcp, порта и нового соединения, в нем нет. Иначе пусто: о чем оно, мы не знаем.
function act(l,  w,k){ gsub(/"[^"]*"/,"Q",l); gsub(/ -m (tcp|multiport|comment|state|conntrack)/,"",l); gsub(/ (--)?comment [^ ]+/,"",l)
  gsub(/ (--ctstate|--state|ct state) (\{[^}]*(NEW|new)[^}]*\}|[^ ]*(NEW|new)[^ ]*)/,"",l); gsub(/ -p tcp| --reject-with [^ ]+| --dports? [^ ]+| -s [^ ]+/,"",l)
  gsub(/ tcp dport (\{[^}]*\}|[^ ]+)/,"",l); gsub(/ ip6? saddr (\{[^}]*\}|[^ ]+)/,"",l); gsub(/ meta l4proto tcp| ip protocol tcp| counter packets [0-9]+ bytes [0-9]+| counter/,"",l); sub(/ reject with .*/," reject",l)
  k=split(l,w," "); if(k==1 && w[1] ~ /^(drop|reject|accept|return)$/) return toupper(w[1]); if(k==2 && w[1] ~ /^(-j|-g|jump|goto)$/) return w[2]; return "" }
function rule(c,l){ n++; C[n]=c; L[n]=" " l " " }
# walk: проход по цепочке сверху вниз. 1 - адрес запрещен, 2 - судьба решена раньше, и не из-за адреса.
function walk(c,deep,  i,r,a,own){ if(deep>6) return 0
  for(i=1;i<=n;i++) if(C[i]==c && web(L[i])){ a=act(L[i]); own=him(L[i]); if(a=="" || !own && L[i] ~ / -s |saddr /) continue
    if(a=="DROP" || a=="REJECT") return own ? 1 : 2; if(a=="ACCEPT") return 2; if(a=="RETURN") return 0
    r=walk(a,deep+1); if(r) return r } return 0 }
$1=="-A"{ x=$2; $1="";$2=""; rule(x,$0); next }
$1=="chain"{ ch=$2; next }
/hook (input|prerouting)/{ on[ch]=1; next }
ch!="" && /(drop|reject|accept|jump|goto|return)/{ $1=$1; rule(ch,$0) }
END{ on["INPUT"]=1; for(c in on) if(walk(c,0)==1){ print "ban|файрвол"; exit } }'; }

echo @@clock; echo "$NOW|$OFF|$(awk '/^btime/{print $2}' /proc/stat 2>/dev/null)"
echo @@load; echo "$(cut -d' ' -f1 /proc/loadavg 2>/dev/null)|$(nproc 2>/dev/null)|$(awk '/^MemTotal:/{t=$2} /^MemAvailable:/{a=$2} /^SwapTotal:/{s=$2} /^SwapFree:/{f=$2} END{print t "|" a "|" s "|" f}' /proc/meminfo 2>/dev/null)"

echo @@web
SOCKS=; if command -v ss >/dev/null 2>&1; then
  SOCKS=$($TO $S ss -tlnpH 2>/dev/null); [ -n "$SOCKS" ] || SOCKS=$($TO ss -tlnH 2>/dev/null)
fi
W=$(printf '%s\n' "$SOCKS" | awk '$4 ~ /:443$/')
NG=; CMD=; BIN=; INBOX='docker|containerd|kubepods|libpod|crio'
grep -qE "$INBOX" /proc/self/cgroup 2>/dev/null && INBOX='^$'
for p in /proc/[0-9]*; do
  { read -r c < "$p/comm"; } 2>/dev/null || continue
  [ "$c" = nginx ] || continue
  # nginx из контейнера виден и здесь, но настройки и журналы у него свои.
  grep -qE "$INBOX" "$p/cgroup" 2>/dev/null && continue
  NG=1; c=$(tr '\000' ' ' < "$p/cmdline" 2>/dev/null); case $c in *master*) ;; *) continue;; esac
  # Имя и командную строку подделает любой. Верим процессу root, у которого и сам файл - nginx, а путь берем только у файла.
  [ "$(stat -c %u "$p" 2>/dev/null)" = 0 ] || continue
  x=$($S readlink "$p/exe" 2>/dev/null); x=${x% (deleted)}; case $x in */nginx) ;; *) continue;; esac
  own=; case $W in *"pid=${p#/proc/},"*) own=1;; esac
  [ -z "$BIN" ] || [ -n "$own" ] || continue
  CMD=$c; BIN=$x; [ -z "$own" ] || break
done
echo "nginx|${NG:+yes}"
IPS=$({ hostname -I || ip -o addr | awk '{sub(/\/.*/,"",$4); print $4}'; } 2>/dev/null | tr '\n' ' ')
echo "ip|$IPS"
if [ -n "$SOCKS" ]; then echo "443|$([ -n "$W" ] && echo listen || echo silent)|$(printf '%s' "$W" | sed -n 's/.*(("\([^"]*\)".*/\1/p' | head -1)"
else echo "443|unknown|"; fi

echo @@conf
# nginx -T здесь не годится: он создает недостающие журналы и pid. Файлы читаем сами, по include.
CONF=; PRE=$(printf '%s' "$CMD" | sed -n 's/.* -p *\([^ ]*\).*/\1/p'); c=$(printf '%s' "$CMD" | sed -n 's/.* -c *\([^ ]*\).*/\1/p'); case $c in ''|/*) ;; *) c="$PRE/$c";; esac
x=${BIN%/sbin/nginx}; [ "$x" != "$BIN" ] || x=
built() { printf '%s\n' "$V" | tr ' ' '\n' | sed -n "s/^--$1=//p" | head -1; }
V=$($TO "$(command -v "${BIN:-nginx}" || command -v nginx || echo /www/server/nginx/sbin/nginx)" -V 2>&1)
for f in "$c" "$(built conf-path)" "${x:+$x/conf/nginx.conf}" /etc/nginx/nginx.conf /usr/local/nginx/conf/nginx.conf /usr/local/openresty/nginx/conf/nginx.conf /www/server/nginx/conf/nginx.conf /usr/local/etc/nginx/nginx.conf; do
  [ -n "$f" ] && { [ -f "$f" ] || $S test -f "$f"; } 2>/dev/null && { CONF=$f; break; }
done
DIR=$(dirname "${CONF:-/etc/nginx/x}")
PR=${PRE:-$(built prefix)}; PR=${PR:-$(dirname "$DIR")}; PR=${PR%/}
DA=$(built http-log-path); DE=$(built error-log-path); DA=${DA:-$PR/logs/access.log}; DE=${DE:-$PR/logs/error.log}
# Строка с \001 - наша: из какого файла текст и что нашлось по каждому include.
PUT='FNR==1{print "\001file " FILENAME} {sub(/\r$/,""); print}'
grab() {
  if [ -n "$S" ]; then $TO $S awk "$PUT" "$@" 2>/dev/null; return; fi
  r=; for f; do if [ -r "$f" ]; then r="$r $f"; else printf '\001unread %s\n' "$f"; fi; done
  [ -z "$r" ] || $TO awk "$PUT" $r 2>/dev/null
}
# Закрытой бывает и папка выше по пути: тогда звездочка ничего не находит, и это не значит, что файлов нет.
expand() { $TO $S sh -c 'for p; do r=; d=${p%/*}; up=1
  while [ -n "$d" ] && [ -n "$up" ]; do for x in $d; do [ -d "$x" ] || continue; up=; { [ -r "$x" ] && [ -x "$x" ]; } || { printf "\001unread %s\n" "$p"; break; }; done; d=${d%/*}; done
  for f in $p; do [ -f "$f" ] && r="$r $f"; done; printf "\001inc %s%s\n" "$p" "$r"; done' sh "$@" 2>/dev/null; }
C=; n=0; level=$CONF; set -f
while [ -n "$level" ] && [ $n -lt 6 ]; do n=$((n+1))
  T=$(grab $level); C="$C
$T"
  P=$(printf '%s\n' "$T" | awk -v D="$DIR" '{ if(match($0,/(^|[ \t;{}])#/)) $0=substr($0,1,RSTART+RLENGTH-2); while(match($0,/(^|[ \t;{}])include[ \t]+[^;]+;/)){ x=substr($0,RSTART,RLENGTH); $0=substr($0,RSTART+RLENGTH); sub(/^.?include[ \t]+/,"",x); sub(/^ *include[ \t]+/,"",x); gsub(/[;"\047 \t]/,"",x); if(x !~ /^\//) x=D "/" x; if(!s[x]++) print x } }')
  [ -n "$P" ] || break
  I=$(expand $P); all=$(printf '%s\n%s\n' "$C" "$I" | awk '$1=="\001file"{s[$2]=1; next} $1=="\001inc"{for(i=3;i<=NF;i++) o[++n]=$i} END{for(i=1;i<=n;i++) if(!s[o[i]]++) print o[i]}')
  level=$(printf '%s\n' "$all" | head -2000); [ "$(printf '%s\n' "$all" | wc -l)" -le 2000 ] || I="$I
$(printf '\001unread many')"
  C="$C
$I"
done; set +f
HOW=none; [ -z "$CONF" ] || HOW=files; case $C in *"$(printf '\001unread')"*) HOW=part;; esac
echo "conf|$HOW"; [ "$HOW" != none ] || [ -z "$NG" ] || { echo "src|настройки nginx|none"; echo "src|журнал ошибок nginx|none"; }
# Выбираем блок server так же, как сам nginx: точное имя, маска, регулярное выражение, иначе блок по умолчанию.
N=$(printf '%s\n' "$C" | awk -v H="$SITE" -v NET="$NET" -v MAIN="$CONF" -v DIR="$DIR" -v PR="$PR" -v DA="$DA" -v DE="$DE" '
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
function logs(k,w,  i,f,n){ if(bare(w[2])=="off") return "off"; f=""; n="combined"; for(i=3;i<=k;i++) if(w[i] ~ /^(buffer=|gzip|flush=|if=)/) f=" soft"; else n=bare(w[i]); return bare(w[2]) " " n f }
# format: строка log_format, склеенная из кусков в кавычках. С escape=none посетитель может дописать в журнал что угодно.
function format(t,  r,c,p){ if(t ~ /^log_format [^ ]+ escape=none /) return "?"; sub(/^log_format [^ ]+ (escape=[a-z]+ )?/,"",t); gsub(/\\"/,"\001",t); gsub(/\\t/," ",t); r=""
  while(t!=""){ c=substr(t,1,1); if(c==" "){ t=substr(t,2); continue }
    if(c=="\"" || c=="\047"){ t=substr(t,2); p=index(t,c); if(!p) return "" } else p=index(t " "," ")
    r=r substr(t,1,p-1); t=substr(t,p+1) }
  gsub(/\001/,"\"",r); return r }
function path(x){ return x ~ /^(\/|off$|syslog:|stderr$|memory:|\$)/ ? x : PR "/" x }
function shut(  i,k,w,c,t){ b++; if(quiet<0) quiet=(pass==""); first=""; c=0; k=split(names,w," "); for(i=1;i<=k;i++){ w[i]=tolower(bare(w[i])); if(i==1){ first=w[i]; sub(/^\./,"",first) } t=class(w[i]); if(t>c) c=t }
  Bc[b]=c; Bt[b]=tls; Bd[b]=def; Bn[b]=first; Bq[b]=quiet; Br[b]=val(root!=""?root:lroot); Bs[b]=pass; Bk[b]=certs; Bv[b]=soft
  Ba[b]=valued(acc); Be[b]=err; srv=0 }
function valued(s,  l,w,k,n,i,r){ r=""; n=split(s,l,"\n"); for(i=1;i<n;i++){ k=split(l[i],w," "); r=r path(val(w[1])) (k>1?" " w[2]:"") (k>2?" " w[3]:"") "\n" } return r }
function open(){ srv=depth; names=""; tls=0; def=0; quiet=0; root=""; lroot=""; acc=""; err=""; pass=""; certs=""; soft=0; split("",V) }
function level(k,w,  x){ x=val(w[2]); return path(x=="off"?PR "/off":x) " " (k>2?w[3]:"error") }
function walk(f,d,  i,k,w,t,e,v,m,fl,x,loc){ if(d>8) return
  for(i=1;i<=N[f];i++){ t=T[f,i]; e=E[f,i]; k=split(t,w," ")
    if(e=="}"){ if(srv && srv==depth) shut(); if(depth>0){ctx[depth]=""; depth--} continue }
    if(e=="{"){ ctx[++depth]=t; if(w[1]=="server" && k==1 && !srv && ctx[1] !~ /^stream/) open(); continue }
    if(w[1]=="include"){ v=bare(w[2]); if(v !~ /^\//) v=DIR "/" v; m=split(INC[v],fl," "); for(x=1;x<=m;x++) walk(fl[x],d+1); continue }
    if(ctx[depth] ~ /^upstream /){ if(w[1]=="server" && t !~ / down( |$)/){ split(ctx[depth],fl," "); UP[fl[2]]=UP[fl[2]] " " w[2] } continue }
    if(!srv){ if(w[1]=="log_format" && ctx[depth]=="http") LF[bare(w[2])]=format(t); if(w[1]=="access_log" && ctx[depth]=="http") HA=HA logs(k,w) "\n"; if(w[1]=="error_log"){ if(ctx[depth]=="http") HE=level(k,w); else if(!depth) ME=level(k,w) } continue }
    if(w[1] ~ /^(fastcgi|proxy|uwsgi)_pass$/){ pass=pass w[1] " " val(w[2]) "\n"; continue }
    if(depth==srv){
      if(w[1]=="listen"){ if(t ~ /( |:)443( |$)/) tls=2; else if(!tls && t ~ / ssl( |$)/) tls=1; if(t ~ / default(_server)?( |$)/) def=1 }
      else if(w[1]=="server_name") names=names " " substr(t,13)
      else if(w[1]=="set") V[substr(w[2],2)]=val(w[3])
      else if(w[1]=="root") root=w[2]
      else if(w[1]=="access_log") acc=acc logs(k,w) "\n"
      else if(w[1]=="error_log") err=level(k,w)
      else if(w[1]=="ssl_certificate") certs=certs "ssl_certificate " val(w[2]) "\n"
      else if(w[1]=="return" && w[2] !~ /^2/) quiet=(w[2] ~ /^5/ ? 2 : 1)
      else if(w[1]=="rewrite" && w[2] ~ /^\^?\/?(\(\.\*\)|\.\*)?\$?$/ && w[3] ~ /^"?https:/) quiet=1
    } else { loc=ctx[depth]; if(!quiet && w[1]=="return" && loc=="location /" && (w[2] ~ /^"?https:/ || w[3] ~ /^"?https:/)) quiet=-1; if(w[1]=="root" && loc=="location /") lroot=w[2]; if(w[1]=="access_log" && (loc=="location /" || loc ~ /php/)) soft=1 } } }
# lo: 2 - только блоки на 443, 1 - любые с ssl, 0 - все; busy - без тех, что лишь отправляют на https.
function pick(lo,busy,  i,m){ m=0; for(i=1;i<=b;i++) if(Bt[i]>=lo && !(busy && Bq[i]) && Bc[i]>(m?Bc[m]:0)) m=i; return m }
function base(lo,  i,m){ m=0; for(i=1;i<=b;i++) if(Bt[i]>=lo){ if(Bd[i]) return i; if(!m) m=i } return m }
function out(l){ if(l!="" && !O[l]++) print l }
function list(s,  w,k,i){ k=split(s,w,"\n"); for(i=1;i<k;i++) out(w[i]) }
BEGIN{ RE="[;{}\"\047#]"; split("regex wild wild exact",K," "); K[0]="default" }
$1=="\001file"{ F=$2; cur=""; qc=""; next }
$1=="\001inc"{ v=$2; $1=""; $2=""; INC[v]=$0; next }
$1=="\001unread"{ next }
F!=""{ feed($0); if(length(cur)>20000) cur="" }
END{ walk(MAIN,0); if(!b) exit
  any=0; split("",V); for(i=1;i<=b;i++){ if(Bt[i]>any) any=Bt[i]; first=Bn[i]; if(Ba[i]=="") Ba[i]=valued(HA!=""?HA:DA "\n") }
  # Сайт бывает только на 80: тогда https за него принимает кто-то впереди, и имя важнее блока по умолчанию. Блок, который
  # лишь отправляет на https, сайтом не считается.
  m=pick(any,0); front=0; if(!m && !NET){ m=pick(0,1); front=m } if(!m) m=base(any); if(!m) exit
  out("block " (front?"plain":K[int(Bc[m]/1000)])); out("name " (Bn[m]==""?"_":Bn[m])); for(i=1;i<=b;i++) if(Bc[m] && Bc[i]==Bc[m]) out("name " Bn[i])
  if(front && any){ i=base(any); out("also " (Bn[i]==""?"_":Bn[i])) }
  if(!front && any && !NET){ i=pick(0,1); if(i && Bc[i]>Bc[m]) out("also " Bn[i]) } # CDN ходит и на 80, а там имя точнее
  if(Br[m] ~ /^\//) out("root " Br[m])
  k=split(Ba[m],w,"\n"); for(i=1;i<k;i++){ z=w[i]; sub(/ combined( |$)/," ",z); sub(/ $/,"",z); out("access_log " z (Bv[m] && z !~ / soft$/ ? " soft" : "")) }
  for(i=1;i<k;i++){ split(w[i],q," "); if(LF[q[2]]!="") out("format " q[1] " " LF[q[2]]) }
  out("error_log " (Be[m]!=""?Be[m]:(HE!=""?HE:(ME!=""?ME:DE " error"))))
  for(i=1;i<=b;i++) if(i!=m && Bq[i]!=1 && Bc[i]<Bc[m]+!Bc[m]){ z="\n" Ba[i]; for(j=1;j<k;j++){ split(w[j],q," "); if(q[1] ~ /^\// && (index(z,"\n" q[1] "\n") || index(z,"\n" q[1] " "))) out("common " q[1]) } }
  list(Bk[m]); list(Bs[m]); for(v in UP) out("up " v UP[v]) }')
# Часть файлов закрыта, и нужного блока среди открытых нет: чужой блок за него не выдаем.
case "$HOW $N" in "part block default"*|"part block plain"*) N=; echo "src|журнал ошибок nginx|denied";; esac
[ "$HOW" != part ] || echo "src|настройки nginx|denied"
printf '%s\n' "$N"
get() { printf '%s\n' "$N" | awk -v K="$1" '$1==K && $2 ~ /^\//{print $2}'; }
A=$(get access_log); E=$(get error_log); ROOT=$(get root | head -1)
case "$N" in *"access_log off"*) echo "src|журнал запросов|off";; *"access_log syslog"*) echo "src|журнал запросов|syslog";; esac
case "$N" in *"error_log syslog"*) echo "src|журнал ошибок nginx|syslog";; *"error_log stderr"*|*"error_log memory:"*) echo "src|журнал ошибок nginx|special";; *"error_log "*" crit"*|*"error_log "*" alert"*|*"error_log "*" emerg"*) echo "src|журнал ошибок nginx|level";; esac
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
ME=$SELF; NOFF= # пояс для error.log: nginx живет с тем, с каким запустился, а виден он только в журнале запросов
for f in $A; do
  late "журнал запросов" && break
  st=$(state "$f"); [ "$st" = ok ] || { echo "src|журнал запросов $f|$st"; continue; }
  FMT=$(printf '%s\n' "$N" | awk -v F="$f" '$1=="format" && $2==F{print substr($0,length(F)+9); exit}')
  COMMON=$(printf '%s\n' "$N" | grep -cxF "common $f")
  R=$({ [ "$(size "$f")" -ge 67108864 ] || { [ -e "$f.1" ] && rd "$f.1" 33554432; }; rd "$f" 67108864; } | outages "$f")
  ME="$ME $(printf '%s\n' "$R" | sed -n 's/^me|//p' | tr '\n' ' ')"
  Z=$(printf '%s\n' "$R" | sed -n 's/^zone|//p'); NOFF=${NOFF:-$Z}
  printf '%s\n' "$R" | grep -v '^me|\|^zone|'
done

echo @@errors
HU=$(printf '%s\n' "$N" | awk '$1=="name"{printf "%s ",$2} $1=="block" && $2=="default"{printf "_ "}')
AU=$(printf '%s\n' "$N" | awk '$1=="also"{printf "%s ",$2}')
ER=$(for f in $E; do st=$(state "$f"); [ "$st" = ok ] || { echo "src|журнал ошибок nginx $f|$st"; continue; }
R=$(rd "$f" 8388608 | faults); printf '%s\n' "$R" | grep -v '^e|'; printf '%s\n' "$R" | grep '^e|' | sort -t'|' -k5,5nr -k3,3nr | head -20
done)
printf '%s\n' "$ER"

echo @@up
UX=$($TO $S ss -xlpnH 2>/dev/null)
# Имя из upstream разворачиваем в адреса, свои адреса сервера проверяем как 127.0.0.1.
{ printf '%s\n' "$N" | awk '$1=="up"{print} $1 ~ /_pass$/{to=to "to " $2 "\n"} END{printf "%s",to}'; printf '%s\n' "$ER" | sed -n 's/^e|.* -> \([a-z]*:\/\/[^ ]*\)$/er \1/p'; } |
awk 'function out(x){ if(x !~ /^unix:/ && x !~ /:[0-9]+$/) x=x ":80"; if(!s[x]++) print "a|" x }
$1=="up"{ for(i=3;i<=NF;i++) U[$2]=U[$2] " " $i; next }
{ a=$2; sub(/^[a-z]*:\/\//,"",a); if(a ~ /^unix:/) sub(/:$/,"",a); else sub(/[\/$].*/,"",a); if(a ~ /^unix:[^:]*:/){ match(a,/^unix:[^:]*/); a=substr(a,1,RLENGTH) } if(a=="" || $1=="er" && !(a in U) && a !~ /^unix:|:[0-9]+$/) next
  if(a in U){ if(!s["g" a]++) print "g|" a "|" substr(U[a],2); k=split(U[a],q," "); for(i=1;i<=k;i++) out(q[i]) } else out(a) }' | head -20 | while IFS='|' read -r k u more; do
  [ "$k" = a ] || { echo "$k|$u|$more"; continue; }
  have=-; w=; st=unknown; host=${u%:*}
  case $u in
  unix:/*) q=${u#unix:}; real=$(readlink -f "$q" 2>/dev/null || echo "$q"); if [ -S "$q" ]; then have=yes; else have=no; fi
    if [ -n "$UX" ]; then st=silent; w=$(printf '%s\n' "$UX" | awk -v b="/${real##*/}" 'substr($5,length($5)-length(b)+1)==b' | while read -r l; do
      p=$(echo "$l" | awk '{print $5}'); [ "$(readlink -f "$p" 2>/dev/null || echo "$p")" = "$real" ] && echo "$l"; done | head -1); fi;;
  *) case " localhost 127.0.0.1 [::1] $IPS" in *" $host "*) if [ -n "$SOCKS" ]; then st=silent
      w=$(printf '%s\n' "$SOCKS" | awk -v h="$host" -v p=":${u##*:}" '{a=$4; if(substr(a,length(a)-length(p)+1)!=p) next; a=substr(a,1,length(a)-length(p)); sub(/%.*/,"",a)} a=="*" || a=="0.0.0.0" && h !~ /^\[/ || a=="[::]" || a==h || h=="localhost" && (a=="127.0.0.1" || a=="[::1]"){print; exit}'); fi;; esac;;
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
{ u=g("UNIT"); k=K[g("MESSAGE_ID")]; if(u !~ /\.service$/ || u ~ /^(user@|user-runtime-dir@|session-|atop)/) next # atop сам перезапускается каждую полночь
  if(k!="start") hot[u]=1; if(k=="oom") oom[u]; e[++n]=u; l[n]="u|" substr(g("__REALTIME_TIMESTAMP"),1,10) "|" k "|" u "|" g("UNIT_RESULT") }
# Служба "сообщить@другая.service" запускается сразу после сбоя другой и причиной быть не может.
END{ for(i=1;i<=n;i++){ u=e[i]; split(l[i],q,"|"); if(q[3]!="start") fell[u]=q[2]; if(!(u in hot) || u ~ /\.service\.service$/) continue
  if(!(u in oom) && sub(/^[^@]*@/,"",u) && (u in fell) && q[2]-fell[u]<=5) continue; print l[i] } }' | tail -n 80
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
  # WordPress сам забывает о своем режиме через 10 минут, а файл остается.
  T=; [ "$(state "$ROOT/.maintenance")" != ok ] || T=$($TO $S head -c 4096 "$ROOT/.maintenance" 2>/dev/null | sed -n 's/.*upgrading *= *\([0-9]\{9,\}\).*/\1/p' | head -1); M=$ROOT/.maintenance; [ $((NOW - ${T:-$NOW})) -lt 600 ] || M=
  for f in "$M" "$ROOT/../storage/framework/down" "$ROOT/storage/framework/down"; do T=$($TO $S stat -c %Y "$f" 2>/dev/null) && echo "maint|$T|$f"; done
  for d in "$ROOT/../storage/logs" "$ROOT/storage/logs" "$ROOT/../var/log" "$ROOT/wp-content/debug.log" "$ROOT/bitrix"; do $S test -e "$d" 2>/dev/null && echo "applog|$d"; done
fi
if [ "$NET" = 1 ] && [ -n "$SELF" ]; then
  # Почтовая или ssh-клетка сайту не мешает.
  command -v fail2ban-client >/dev/null 2>&1 && $TO $S fail2ban-client banned 2>/dev/null | tr '{' '\n' | grep -iE "^'([^']*(nginx|apache|http|wordpress|wp-|php|recidive)|([^']*[-_])?web[-_'])" | grep -qwF "$SELF" && echo "ban|fail2ban"
  case $SELF in *:*) R=$($TO $S ip6tables -S 2>/dev/null | bans);; *) R=$($TO $S iptables -S 2>/dev/null | bans);; esac
  [ -n "$R" ] || R=$($TO $S nft list ruleset 2>/dev/null | bans); [ -z "$R" ] || echo "$R"
fi

echo @@docker
# Остановленный docker не трогаем: любой вопрос к его сокету запустил бы и службу, и контейнеры.
if ! command -v docker >/dev/null 2>&1; then :
elif ! systemctl is-active -q docker 2>/dev/null && ! $S sh -c 'grep -qsx dockerd /proc/[0-9]*/comm' && ! docker --version 2>/dev/null | grep -qi podman; then echo "src|docker|off"
elif ! late docker; then
  D=docker; I=$($TO $D ps -aq 2>/dev/null); r=$?
  [ $r = 0 ] || [ $r = 124 ] || [ -z "$S" ] || { D="$S docker"; I=$($TO $D ps -aq 2>/dev/null); r=$?; }
  case $r in 0) [ -z "$I" ] || $TO $D inspect -f 'x|{{slice .ID 0 12}}|{{.Name}}|{{.State.Status}}|{{.State.StartedAt}}|{{.State.FinishedAt}}|{{.State.ExitCode}}|{{range $p,$b := .HostConfig.PortBindings}}{{range $b}}{{.HostPort}} {{end}}{{end}}|{{range .NetworkSettings.Networks}}{{.IPAddress}} {{end}}' $(echo "$I" | head -60) 2>/dev/null;;
  124) echo "src|docker|timeout";; *) if [ -n "$S" ] || [ "$(id -u)" = 0 ]; then echo "src|docker|down"; else echo "src|docker|denied"; fi;; esac
fi
echo @@spent; echo "$(($(date +%s) - NOW))"
echo @@end
