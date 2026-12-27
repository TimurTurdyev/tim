# Что на сервере происходит с одним сайтом. Только чтение, без временных файлов. SITE, PAGE, ADDR, SINCE, CODE и NET задает tim.
# NET: 0 - TLS прошел, 1 - не соединиться, 2 - не принят сертификат. PAST=1: нужны все сбои за это время, а не только нынешний.
export LC_ALL=C PATH="$PATH:/usr/sbin:/sbin"
S=; if [ "$(id -u)" != 0 ]; then sudo -n true 2>/dev/null && S="sudo -n" || echo @@nosudo; fi
NOW=$(date +%s); FROM=$((NOW - SINCE)); OFF=$(date +%z); SELF=${SSH_CLIENT%% *}
if command -v timeout >/dev/null 2>&1; then TO="timeout 4"; else TO=''; fi
NICE="nice -n 10"
left() { echo $((${LIMIT:-25} - $(date +%s) + NOW)); }
late() { [ "$(left)" -gt 0 ] && return 1; echo "src|$1|late"; }
# Журналом бывает файл или journal:<служба>.
# state <журнал>: можно ли читать. Канал или /dev/stdout читать нельзя: такое чтение не кончится.
state() {
  case $1 in journal:*) if [ -n "$S" ] || [ "$(id -u)" = 0 ] || id -nG | grep -qwE 'adm|systemd-journal|wheel'; then echo ok; else echo denied; fi; return;; esac
  if [ -f "$1" ] || { [ -n "$S" ] && $S test -f "$1" 2>/dev/null; }; then
    if [ -r "$1" ] || [ -n "$S" ]; then echo ok; else echo denied; fi
  elif [ -e "$1" ]; then echo special
  elif [ -x "$(dirname "$1")" ] || [ -n "$S" ]; then echo none; else echo denied; fi
}
# Старое идет первым: если время вышло, пропало самое свежее, и об этом говорит метка \001late.
# У журнала службы нет размера, поэтому берем последние строки. KEEP - сколько секунд оставить тому, что читают после.
rd() { [ "$(state "$1")" = ok ] || return 0; LONG=; if [ -n "$TO" ]; then LONG=$(left); case $1 in journal:*) LONG=$((LONG - ${KEEP:-0}));; esac; [ "$LONG" -gt 0 ] || { printf '\n\001late\n'; return 0; }; LONG="timeout $LONG"; fi
  case $1 in journal:*) $LONG $S $NICE journalctl -q --no-pager -o cat -u "${1#journal:}" -n $(($2 / 800));;
  *) if [ -r "$1" ]; then $LONG $NICE tail -c "$2" "$1"; else $S $LONG $NICE tail -c "$2" "$1"; fi;; esac 2>/dev/null; case $? in 124|137|143) printf '\n\001late\n';; esac; }
# prev <журнал> <сколько байт>: вчерашний файл после ротации, если он еще о нужном времени.
prev() { case $1 in journal:*) return 0;; esac; [ "$2" -gt 0 ] || return 0; o=$($S sh -c 'ls -td "$1".1 "$1".1.gz "$1"-2[0-9]* 2>/dev/null' sh "$1" 2>/dev/null | grep -E '[.-][0-9]+(\.gz)?$' | head -1); [ "$WEB" != caddy ] || o=$(caddy_prev "$1"); [ -n "$o" ] || return 0
  o_at=$({ stat -c %Y "$o" || $S stat -c %Y "$o"; } 2>/dev/null); [ "${o_at:-0}" -ge "$FROM" ] || return 0
  case $o in *.gz) $TO $S $NICE zcat "$o" 2>/dev/null | tail -c "$2";; *) rd "$o" "$2";; esac; }
size() { case $1 in journal:*) echo 0; return;; esac; { stat -c %s "$1" || $S stat -c %s "$1"; } 2>/dev/null || echo 0; }
CIV='function civ(y,m,d){y+=0;m+=0;d+=0;if(m<3){y--;m+=12} return 365*y+int(y/4)-int(y/100)+int(y/400)+int((153*(m-3)+2)/5)+d-719469}
function tz(o){return (substr(o,1,1)=="-"?-1:1)*(substr(o,2,2)*3600+substr(o,4,2)*60)}
function clean(s){gsub(/[\001-\037\177|]/," ",s); return s}'
# add и sums: одинаковые ошибки - одной строкой со счетом. mine - наша ли (2 - похоже), app - пишет ли ее само приложение, win - номер прошлого сбоя.
ADD='function add(m,u,t,mine,app,  q,v){ m=substr(m,1,260); q=(mine?"m":"o") substr(m,1,200); v=PAST?win:""; gsub(/[0-9]+/,"N",q); if(match(u,/:\/\/(unix:[^:]*|[^\/]*)/)) q=q substr(u,RSTART,RLENGTH); q=v "|" q
  if(!(q in n)){ if(++d>300){split("",n);split("",a);split("",w);split("",z);split("",y);d=1} a[q]=t } w[q]=clean(m u); y[q]=mine "|" app; n[q]++; z[q]=t }
function sums(  q){ for(q in n) print (PAST?"p|" substr(q,1,index(q,"|")-1):"e") "|" a[q] "|" z[q] "|" n[q] "|" y[q] "|" w[q] }'
# pcre: регулярка nginx словами awk; "?" - так не перевести. На чужом синтаксисе awk падает, поэтому разбираем каждый знак.
# atom - где начался последний кусок, к нему относится {8,}: старые awk такого не знают, и кусок повторяем сами.
PCRE='function pcre(s,  r,i,c,d,n,m,x,q,in1,dash,pr,at,g,G){ r=""; at=0; g=0; in1=0; n=length(s)
  for(i=1;i<=n;i++){ c=substr(s,i,1); d=substr(s,i+1,1)
    if(in1){ if(c=="]"){ if(pr=="") return "?"; r=r (dash?"-":"") "]"; in1=0; continue }
      if(c=="["){ if(d ~ /[:.=]/) return "?"; r=r c; pr="x"; continue }
      if(c=="\\"){ i++; if(d=="d") r=r "0-9"; else if(d=="w") r=r "A-Za-z0-9_"; else if(d=="s") r=r " \t"; else if(d=="-") dash=1; else if(d ~ /[]\\^A-Za-z0-9]/ || d=="") return "?"; else r=r d; pr=d ~ /[dws-]/ ? "class" : "x"; continue }
      if(c=="-"){ if(pr=="" || pr=="class" || pr=="end" || d=="]"){ dash=1; if(pr=="") pr="class"; continue } if(d ~ /[\\[]/) return "?"; r=r c d; i++; pr="end"; continue }
      if(c=="^") return "?"; r=r c; pr="x"; continue }
    if(c=="["){ at=length(r)+1; r=r c; if(d=="^"){ r=r d; i++ } in1=1; dash=0; pr=""; continue }
    if(c=="("){ if(d=="?"){ x=substr(s,i+2); if(substr(x,1,1)==":") i+=2; else if(match(x,/^P?<[A-Za-z_][A-Za-z_0-9]*>/)) i+=1+RLENGTH; else return "?" } G[++g]=length(r)+1; r=r c; if(substr(s,i+1,1) ~ /[|)*+?{]/) return "?"; continue }
    if(c==")"){ if(!g || substr(r,length(r))=="|") return "?"; at=G[g--]; r=r c; continue }
    if(c ~ /[*+?{]/){ if(!at) return "?"; if(c!="{") r=r c; else { if(!match(substr(s,i),/^[{][0-9]+(,[0-9]*)?[}]/)) return "?"; q=substr(s,i+1,RLENGTH-2); i+=RLENGTH-1; m=q; sub(/,.*/,"",q); x=substr(r,at); r=substr(r,1,at-1); if(q+0>40) return "?"
        for(c=1;c<=q+0;c++) r=r x; if(index(m,",")){ sub(/.*,/,"",m); if(m=="") r=r x "*"; else { if(m-q>40) return "?"; for(c=q+1;c<=m+0;c++) r=r x "?" } } if(r=="") return "?" }
      at=0; d=substr(s,i+1,1); if(d=="?") i++; else if(d ~ /[*+{]/) return "?"; continue }
    if(c=="|"){ if(r=="" || substr(r,length(r)) ~ /[(|]/ || d=="") return "?"; r=r c; at=0; continue }
    at=length(r)+1
    if(c=="\\"){ i++; if(d=="d") r=r "[0-9]"; else if(d=="w") r=r "[A-Za-z0-9_]"; else if(d=="s") r=r "[ \t]"; else if(d=="D") r=r "[^0-9]"; else if(d=="W") r=r "[^A-Za-z0-9_]"; else if(d=="S") r=r "[^ \t]"; else if(d ~ /[A-Za-z0-9]/ || d=="" || d=="\\") return "?"; else r=r (d ~ /[].+*?()|${}[]/ ? "[" d "]" : d=="^" ? "\\^" : d); continue }
    if(c ~ /[]}]/) return "?"; r=r c; if(c ~ /[\^$]/) at=0 }
  return in1 || g || r=="" ? "?" : r }'

# outages <имя>: журнал запросов со входа - в сбои и посетителей
# FMT: log_format этого журнала, если он свой, "?" - разбирать нельзя; пусто - обычный combined. COMMON: в него пишут и соседи.
# TLS: в этот журнал пишут только блоки на 443. APACHE: у него свои имена полей и нет кода для ушедшего посетителя.
outages() { PAGE="$PAGE" MARK="$MARK" FMT="$FMT" SITE="$SITE" VHOST="$VHOST" $NICE awk -v TLS="${TLS:-0}" -v APACHE="$([ "$WEB" != apache ] || echo 1)" -F'"' -v FROM="$FROM" -v NOW="$NOW" -v CODE="$CODE" -v FILE="$1" -v IPS="$IPS" -v SELF="$SELF" -v COMMON="${COMMON:-0}" -v PAST="${PAST:-0}" -v BOOT="${BOOT:-0}" -v SLOW="${SLOW:-0}" "$CIV"'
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
# folder: в %U вместо папки уже ее главная страница.
function folder(u){ return match(u,/\/(index|default|home)[.][a-z0-9]+(\?|$)/) ? substr(u,1,RSTART) (substr(u,RSTART+RLENGTH-1,1)=="?"?substr(u,RSTART+RLENGTH-1):"") : u }
function whole(v,  i){ for(i=1;i<=ns;i++) if(S[i]==v) return i; return 0 }
# named: место слова не посчитать, но у него есть имя: rt=$request_time. tagged верит ему, только если такое имя в куске одно.
function named(v,  i,j,k,w,e){ for(i=1;i<=ns;i++){ k=split(S[i],w," "); for(j=1;j<=k;j++){ e=index(w[j],"$" v); if(e>1 && substr(w[j],e)=="$" v && substr(w[j],1,e-1) ~ /^[A-Za-z_]+[=:]$/){ Ni=i; Nv=v; Np=substr(w[j],1,e-1); return 1 } } } return 0 }
function tagged(  j,k,w,n,r){ k=split($Ni,w," "); for(j=1;j<=k;j++) if(index(w[j],Np)==1){ n++; r=substr(w[j],length(Np)+1) } return n==1?r:"" }
BEGIN{ PAGE=ENVIRON["PAGE"]; MARK=ENVIRON["MARK"]; FMT=ENVIRON["FMT"]; SITE=ENVIRON["SITE"]; way=(FMT==""?"usual":"none")
  k=split("time_iso8601 time_local zone msec remote_addr remote_port status bytes_sent body_bytes_sent request_time request_length request_method server_protocol scheme host server_port connection connection_requests pipe request_id apache_vhost apache_out apache_us apache_ms apache_s",a," "); for(i=1;i<=k;i++) Plain[a[i]]
  while(match(FMT,/\$[{][A-Za-z0-9_]+[}]/)){ z=substr(FMT,RSTART+RLENGTH); FMT=substr(FMT,1,RSTART-1) "$" substr(FMT,RSTART+2,RLENGTH-3) (z ~ /^[A-Za-z0-9_]/ ? "\002" : "") z }
  gsub(/\$time_local/,"$time_local $zone",FMT); ns=split(FMT,S,"\"")
  if(seek("time","time_iso8601 time_local msec") && seek("ip","remote_addr") && seek("code","status") && ((Rq=whole("$request")) || seek("url","request_uri apache_path"))) way="own"
  else if(S[1] ~ /\[\$time_local \$zone\] *$/ && S[2]=="$request" && S[3] ~ /^ \$status( |$)/) way="usual"
  if(way=="own"){ if(Qv["url"]=="apache_path") PAGE=folder(PAGE); timed=seek("rt","request_time upstream_response_time apache_us apache_ms apache_s") || named("request_time") || APACHE && (named("apache_us") || named("apache_ms") || named("apache_s")); z=Ni?Nv:Qv["rt"]; Div=z=="apache_us"?1000000:z=="apache_ms"?1000:z=="apache_s"?1:0; Rf=whole("$http_referer"); seek("proto","server_protocol"); Ua=whole("$http_user_agent"); byhost=COMMON && seek("host","host http_host apache_vhost"); if(Qv["host"]=="apache_vhost") SITE=ENVIRON["VHOST"]; seek("out","apache_out") } }
function local(x,z){ zone=z; if(x!=pk){ pk=x; t=civ(substr(x,8,4),M[substr(x,4,3)],substr(x,1,2))*86400+substr(x,13,2)*3600+substr(x,16,2)*60-tz(z) } }
# own: строка в своем формате. Посетитель может прислать что угодно, поэтому форма строки сверяется целиком.
function own(  x,z){ if(index($0,"\\\"")){ gsub(/\\\\/,""); gsub(/\\"/,"") } if(NF!=ns) return 0; cs=0; ip=get("ip"); c=get("code"); x=get("time")
  if(ip !~ /^([0-9.]+|[0-9a-fA-F]*:[0-9a-fA-F:.]+)$/ || c !~ /^[1-5][0-9][0-9]$/) return 0
  if(Qv["time"]=="msec"){ if(x !~ /^[0-9]+[.][0-9]+$/) return 0; s=int(x) }
  else if(Qv["time"]=="time_local"){ z=substr(wd[Qw["time"]+1],1,5); if(x !~ /^[0-9][0-9]\/[A-Z][a-z][a-z]\/[0-9][0-9][0-9][0-9]:[0-9][0-9]:[0-9][0-9]:[0-9][0-9]$/ || z !~ /^[+-][0-9][0-9][0-9][0-9]$/) return 0; local(substr(x,1,17),z); s=t+substr(x,19,2) }
  else { if(APACHE && length(x)==24) x=substr(x,1,22) ":" substr(x,23); if(x !~ /^[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9][+-][0-9][0-9]:[0-9][0-9]$/) return 0; zone=substr(x,20,3) substr(x,24,2)
    if(substr(x,1,16) zone!=pk){ pk=substr(x,1,16) zone; t=civ(substr(x,1,4),substr(x,6,2),substr(x,9,2))*86400+substr(x,12,2)*3600+substr(x,15,2)*60-tz(zone) } s=t+substr(x,18,2) }
  rt=timed?(Ni?tagged():get("rt")):""; rt=rt ~ /^[0-9]+[.][0-9]+$/?rt+0:Div && rt ~ /^[0-9]+$/?rt/Div:""; if(Div==1 && rt!="" && rt<SLOW && rt+1>SLOW) rt=""; if(Rq){ split($Rq,rq," "); url=rq[2]; h2=$Rq ~ / HTTP\/2/ } else { url=get("url"); h2=get("proto") ~ /^HTTP\/2/ }
  if(Qv["url"]=="apache_path") url=folder(url)
  if(h2 && get("out")=="0") c=(c==200?499:c ~ /^5/?0:c) # HTTP/2 без единого байта: посетитель ушел, а 5xx - вторая строка о том же запросе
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
  if(LOST ? c==404 || c==410 : SLOW ? rt>=SLOW : c>=500 || c==CODE){
    if(!g[j] || gs[j]>=5 && s-last[j]>120 || gs[j]>0 && s-last[j]>3600){ flush(j); g[j]++; from[j]=s; before[j]=lg[j]; nb[j]=0; gi[j]=0 } else gi[j]+=gs[j]
    if(!run[j]){rs[j]=s; rb[j]=lg[j]}
    run[j]++; if(run[j]<5){Rc[j,run[j]]=c; Ri[j,run[j]]=ip}
    # Сайт в основном работал, а теперь одни ошибки: сбой считаем с начала сплошных.
    if(run[j]==5 && gi[j]>2*(nb[j]-4)){ flush(j); g[j]++; from[j]=rs[j]; before[j]=rb[j]; nb[j]=4; gi[j]=0; for(q=1;q<5;q++){C[j,g[j],Rc[j,q]]++; keep(B,j SUBSEP g[j] SUBSEP Ri[j,q])} }
    gs[j]=0; last[j]=s; nb[j]++; C[j,g[j],c]++; keep(B,j SUBSEP g[j] SUBSEP ip)
  } else if(c ~ /^2/ || LOST && c==304){ run[j]=0; lg[j]=s; if(g[j]){gs[j]++; keep(G,j SUBSEP g[j] SUBSEP ip)} } }
function count(X,j,  x,q,k){ k=0; for(x in X){ split(x,q,SUBSEP); if(q[1]==j && q[2]==g[j] && (sh || !(q[3] in me))) k++ } return k }
# Прошлые сбои. Сбой - ошибки, между которыми меньше пяти хороших ответов подряд; en - первый хороший ответ после него.
# TB и TG - сколько всего было плохих и хороших: разность на концах сбоя и есть его счет, даже если он склеен из двух.
# Короткие вспышки ошибок рядом - один сбой, а два настоящих сбоя с паузой между ними остаются двумя.
function shut(  x,m,more){ if(eb>=3 && eb>=eg && (em || np>1)){ more=Ne && TB-B0[Ne]<g1-G0[Ne]
    if(Ne && (es-Ez[Ne]<30 && !more || es-Ez[Ne]<120 && (Fl[Ne] || El[Ne]-Ef[Ne]<10) && el-es<10)) Fl[Ne]+=more; else { Ne++; Ef[Ne]=es; Ew[Ne]=ek; B0[Ne]=b0; G0[Ne]=g0 }
    El[Ne]=el; Ez[Ne]=en; B1[Ne]=TB; G1[Ne]=g1; if(em) Em[Ne]=1; for(x in Ec) EC[Ne,x]+=Ec[x]; for(x in Ei) EI[Ne,x]; for(x in Eu) EU[Ne,x] }
  else if(eb){ m=int(es/600); Sb[m]+=eb; if(!(m in Sf)) Sf[m]=es; Sl[m]=el; if(em) Sh[m]; for(x in Ec) SC[m,x]+=Ec[x]; for(x in Ei) SI[m,x]; for(x in Eu) SU[m,x] }
  eb=0; eg=0; egs=0; en=0; em=0; np=0; split("",Ec); split("",Ei); split("",Eu) }
# sole: страница, которая не открывается, пока остальные работают. Ее ошибки к сбою сайта не относятся.
function sole(){ if(p==PP || !(ok || lbp==p || (p in Pb) && Pb[p]>=3 && TG-Pg[p]>=5)) return 0
  if(!(p in Pb)){ if(kept>=30000) return 0; kept++; Pf[p]=s; Pg[p]=TG } Pb[p]++; Pl[p]=s; Pc[p]=c
  if(Pb[p]<3 || TG-Pg[p]<5) return 0
  if(!((p SUBSEP ip) in Pi) && kept<30000){ Pi[p SUBSEP ip]; Pu[p]++; kept++ } return 1 }
function again(q,t){ if(Pb[q]>=3 && TG-Pg[q]>=5 && Pu[q]){ no++; Po[no]=Pf[q] "|" Pl[q] "|" t "|" Pb[q] "|" Pc[q] "|" Pu[q] "|" q; Pt[no]=Pb[q] } delete Pb[q]; delete Pf[q]; delete Pg[q]; delete Pl[q]; delete Pc[q]; delete Pu[q] }
function past(){ if(c>=500){ if(sole()) return; lbp=p; ok=0
    if(eb && (s-el>3600 || egs>0 && s-el>600)) shut()
    if(!eb){ es=s; ek=elg; b0=TB; g0=TG }
    eb++; TB++; g1=TG; eg+=egs; egs=0; en=0; el=s; Ec[c]++; if(p==PP) em=1
    if(kept<30000){ if(!(ip in Ei)){ Ei[ip]; kept++ } if(!(p in Eu)){ Eu[p]; np++; kept++ } } else np=2 }
  else if(c ~ /^2/){ ok=1; if(p in Pb) again(p,s); elg=s; TG++; Gm[int(s/600)]++; if(eb){ if(!egs) en=s; if(++egs>=5) shut() } } }
# trace: кто и когда получал ошибку (b) и что еще открывал незадолго до нее и после: страницу (g) или отказ вроде 404 (n). В записи
# Apache об ошибке есть только адрес посетителя, и по этому списку видно, от сбоя ли она. Сверх предела не помним ничего.
function trace(  k){ if(over) return; if(c>=500){ fell("b",s); if((("g",ip) in Lg) && s-Lg["g",ip]<=10) fell("g",Lg["g",ip]); if((("n",ip) in Lg) && s-Lg["n",ip]<=10) fell("n",Lg["n",ip]); Lb[ip]=s; return }
  k=(c<400 || c==499)?"g":"n"; if((ip in Lb) && s-Lb[ip]<=310) fell(k,s); if(!((k,ip) in Lg) && ++nl>30000) over=s; Lg[k,ip]=s }
function fell(k,t){ if((k,ip,t) in Tr) return; if(++nt>60000){ over=t; return } Tr[k,ip,t]; print "fall|" k "|" ip "|" t }
# beat: запросы ко всем сайтам по минутам и паузы от двух минут. Тишина что-то значит, только если до и после нее шли без пауз.
function beat(){ PM[int(s/60)]++; if(bl && s-bl>=120 && ng<200){ Ga[++ng]=bl; Gb[ng]=s } if(BOOT>FROM){ if(s<BOOT) lb=s; else if(!fb) fb=s } if(s>bl) bl=s }
function busy(a,b,  m,k){ k=0; for(m=int(a/60);m<=int(b/60);m++){ if(!((m) in PM)) return 0; k+=PM[m] } return k>=100 }
# part: десять минут за десятью ошибку получает заметная доля запросов, хотя подряд ошибки не идут. a и b - первая и последняя десятка.
function part(a,b,  m,x,q,c,z,n,g,h,k,u,I,U){ for(m=a;m<=b;m++){ n+=Sb[m]; g+=Gm[m]; if(m in Sh) h=1 }
  for(x in SC){ split(x,q,SUBSEP); if(q[1]>=a && q[1]<=b) c[q[2]]+=SC[x] } for(x in c) z=z x ":" c[x] " "
  for(x in SI){ split(x,q,SUBSEP); if(q[1]>=a && q[1]<=b && !(q[2] in I)){ I[q[2]]; k++ } } for(x in SU){ split(x,q,SUBSEP); if(q[1]>=a && q[1]<=b && !(q[2] in U)){ U[q[2]]; u++ } }
  if(!h && u<2) return; for(m=a;m<=b;m++) Hot[m]; print "ep|" Sf[a] "|" Sl[b] "|" Sl[b] "|0|" n "|" g+0 "|" z "|" k+0 "|" u+0 "|" h+0 }
function told(  i,x,q,k,u,z,T,m,a){ for(i=1;i<=ng;i++) if(busy(Ga[i]-1800,Ga[i]) && busy(Gb[i],Gb[i]+1800>bl?bl:Gb[i]+1800) && bl-Gb[i]>=300) print "quiet|" Ga[i] "|" Gb[i]
  print "since|" fst+0; if(BOOT>FROM) print "boot|" lb+0 "|" fb+0
  if(COMMON && !byhost) return; if(eb) shut()
  a=0; for(m=int(FROM/600);m<=int(NOW/600)+1;m++){ if((m in Sb) && Sb[m]>=5 && Sb[m]*20>=Sb[m]+Gm[m]){ if(!a) a=m } else if(a){ part(a,m-1); a=0 } }
  for(m in Sb) if(!(m in Hot)){ stray+=Sb[m]; if(!yf || Sf[m]<yf) yf=Sf[m]; if(Sl[m]>yl) yl=Sl[m] }
  for(i=(Ne>20?Ne-19:1);i<=Ne;i++){ z=""; for(x in EC){ split(x,q,SUBSEP); if(q[1]==i) z=z q[2] ":" EC[x] " " }
    k=0; for(x in EI){ split(x,q,SUBSEP); if(q[1]==i) k++ } u=0; for(x in EU){ split(x,q,SUBSEP); if(q[1]==i) u++ }
    print "ep|" Ef[i] "|" El[i] "|" Ez[i]+0 "|" Ew[i]+0 "|" B1[i]-B0[i] "|" G1[i]-G0[i] "|" z "|" k "|" u "|" Em[i]+0 }
  k=0; for(x in Pb) T[++k]=x; for(i=1;i<=k;i++) again(T[i],0)
  for(k=0;k<5;k++){ u=0; for(i=1;i<=no;i++) if(Pt[i]>(u?Pt[u]:0)) u=i; if(!u) break; print "sole|" Po[u]; Pt[u]=0 }
  print "stray|" stray+0 "|" yf+0 "|" yl+0 "|" (Ne>20?Ne-20:0) }
# pace: сколько собирались страницы. Страницу называем, только если ее открывали трое: в адресе бывает личное.
function pace(){ if(!(p in Vn)){ if(kept>=30000) return; kept++ } Vn[p]++; if(rt>=(SLOW?SLOW:2)){ Vs[p]++; Vt[p]+=rt; if(rt>Vm[p]) Vm[p]=rt; Vl[p]=s; if(Vi[p]<3 && !((p SUBSEP ip) in Vp)){ Vp[p SUBSEP ip]; Vi[p]++ } } }
function paces(  k,x,z){ for(k=0;k<5;k++){ z=""; for(x in Vs) if(Vs[x]>=3 && Vi[x]>=3 && (z=="" || Vt[x]>Vt[z] || Vt[x]==Vt[z] && x<z)) z=x; if(z=="") return; print "pace|" Vn[z] "|" Vs[z] "|" Vt[z] "|" Vm[z] "|" Vl[z] "|" z; delete Vs[z] } }
function still(p){ return p ~ /\.(css|js|mjs|map|png|jpe?g|gif|svg|ico|webp|avif|woff2?|ttf|eot|txt|xml|mp4|webm|pdf|zip)(\?|$)/ }
function inner(a){ return a ~ /^(10\.|192\.168\.|172\.(1[6-9]|2[0-9]|3[01])\.|100\.(6[4-9]|[7-9][0-9]|1[01][0-9]|12[0-7])\.|f[cd])/ }
# missed: названная страница, которой нет. Регистр важен. Ссылки на нее: со своего сайта - страница, с чужого - только имя.
function missed(  r,h,q){ if(ip ~ /^127\./ || ip=="::1" || (ip in mine) && ip!=SELF) return; q=url; sub(/\?.*/,"",q); if(whole1 ? url!=PAGE : q!=PE) return; asked++; saw("r"); if(c!=404 && c!=410) return
  r=way=="own"?(Rf?$Rf:""):$4; if(r !~ /^https?:\/\/[A-Za-z0-9.-]+(:[0-9]+)?(\/|$)/) return; sub(/^https?:\/\//,"",r); h=tolower(r); sub(/[:\/].*/,"",h); sub(/^[^\/]*/,"",r); sub(/[?#].*/,"",r)
  if(h==SITE || h=="www." SITE || "www." h==SITE){ if(r=="") r="/"; if(r==PE) return; r="ref|" r } else { if(h !~ /[.][a-z][a-z]+$/ || h ~ /[.](local|lan|internal|corp|home|test)$/) return; r="from|" h }
  if(!((r SUBSEP ip) in Fs) && kept<30000){ Fs[r SUBSEP ip]; Fn[r]++; kept++ } }
BEGIN{ LOST=CODE==404 || CODE==410; PE=PAGE; sub(/\?.*/,"",PE); whole1=index(PAGE,"?"); split("Jan Feb Mar Apr May Jun Jul Aug Sep Oct Nov Dec",a," "); for(i in a) M[a[i]]=i; k=split(IPS,a," "); for(i=1;i<=k;i++) mine[a[i]]; mine[SELF]; PP=tolower(PAGE); sub(/\?.*/,"",PP) }
$0=="\001late"{ late=1; next }
{ late=0; all++; our=($0 ~ /\(Macintosh\) tim"|tim-audit/); good=way=="own"?own():way=="usual"?usual():0; if(our) me[ip]; if(!good){bad++; next}
  if(!fst) fst=s
  if(LOST && !our && !(byhost && host!=SITE)) missed()
  if(our && s>=NOW-120) near[ip]
  alien=byhost && host!=SITE; if(!alien) here=1
  # Когда начался наш запрос, когда сайт отвечал ошибкой и что еще открывали: в журнале самого PHP ни страницы, ни посетителя нет.
  sent=s>=NOW-120 && MARK!="" && index($0,MARK); if(sent) begun=s
  if(APACHE && s>=NOW-120){ if(!sent && url==PAGE && !alien && (our || !COMMON && ip==SELF) && s>last_) last_=s; if(!alien && c>=500 && nf<500){ nf++; fails=fails s " " }
    z=url; sub(/\?.*/,"",z); if(!alien && z ~ /^\/[A-Za-z0-9_.\/-]*[.]php$/ && z !~ /\/index[.]php$/ && tolower(z)!=PP && !(z in Op) && nop<300){ Op[z]; nop++; opened=opened z " " } }
  if(s<FROM) next
  if(!c) next
  same=url==PAGE && (c==CODE || !CODE && (c==499 || c==444 || APACHE))
  # Наш запрос под чужим именем: CDN подменил Host, и сказать, что его здесь не было, нельзя.
  if(our){ if(alien){ if(same && s>=NOW-120) odd=1; next } ours++; ol=s; oc=c; if(same){ hit=s; ot=Div==1?"":rt } next }
  # Проверки самого сервера ничего не говорят о том, пускает ли он людей.
  if(ip ~ /^127\./ || ip=="::1" || (ip in mine) && ip!=SELF) next
  # Что 443 открыт для людей, доказывает только HTTP/2: по HTTP/1.1 ходят и на 80, и балансировщик изнутри. Соседи годятся тоже.
  if((h2 || TLS) && !inner(ip) && !(ip in mine)){ seen++; if(!sf)sf=s; if(s>NOW-10800){ n3++; if(sl && s-sl>gap) gap=s-sl } sl=s; if(!alien) site=s }
  if(PAST) beat()
  if(alien) next
  if(s>NOW-900 && U[ip]<4){ k=ip SUBSEP (length(ua)>60?substr(ua,length(ua)-60):ua); if(!(k in UA) && kept<30000){keep(UA,k); U[ip]++} }
  if(LOST || SLOW && rt=="") next
  p=tolower(url); if(sub(/^https?:\/\/[^\/?]*/,"",p) && p !~ /^\//) p="/" p # так просят прокси и боты
  if(still(p)) next
  if(PAST && APACHE) trace()
  sub(/\?.*/,"",p); if((SLOW || PAST) && rt!="" && c ~ /^2/) pace()
  if(PAST){ past(); next }
  saw("p"); if(p==PP) saw("r")
}
END{ if(zone) print "zone|" zone; if(late){ print "src|журнал запросов " FILE "|timeout"; exit }
  print "log|" FILE "|" all+0 "|" bad+0 "|" byhost+0; print "seen|" seen+0 "|" sf+0 "|" sl+0 "|" n3+0 "|" gap+0 "|" site+0; print "own|" ours+0 "|" ol+0 "|" hit+0 "|" oc+0 "|" (short*2>all || byhost && (odd || !here)) (SLOW ? "|" ot : "")
  if(timed && (SLOW || PAST)){ print "timed"; paces() }
  if(PAST) told()
  if(LOST){ print "asked|" fst+0 "|" asked+0; for(k=0;k<3;k++){ z=""; for(i in Fn) if(Fn[i]>=3 && (z=="" || Fn[i]>Fn[z] || Fn[i]==Fn[z] && i<z)) z=i; if(z=="") break; print z "|" Fn[z]; delete Fn[z] } }
  if(begun || last_) print "begun|" (begun?begun:last_); if(fails) print "fails|" fails; if(opened) print "opened|" opened; if(over) print "fall|o||" over
  for(i in near) print "me|" i; for(i in me) if(U[i]>=4) sh=1
  split("r p",J," "); for(k=1;k<=2;k++){ j=J[k]; if(lg[j]) print "good|" j "|" lg[j]; flush(j); for(i=(g[j]>4?g[j]-3:1);i<=g[j];i++) print O[j,i]; if(g[j]) print "who|" j "|" count(B,j) "|" count(G,j) "|" sh+0 } }'; }
# turns: записи systemd со входа - в остановки, падения и запуски служб.
turns() { awk -v BOOT="${BOOT:-0}" '
function g(k){ return match($0,"\"" k "\":\"[^\"]*\"") ? substr($0,RSTART+length(k)+4,RLENGTH-length(k)-5) : "" }
BEGIN{ split("39f53479d3a045ac8e11786248231fbf start 9d1aaa27d60140bd96365438aad20286 stop be02cf6855d2428ba40df7e9d022f03d startfail d9b373ed55a64feb8242e02dbe79a49c fail fe6faa94e7774663a0da52717891d8ef oom",a," "); for(i=1;i in a;i+=2) K[a[i]]=a[i+1] }
{ u=g("UNIT"); k=K[g("MESSAGE_ID")]; if(u !~ /\.service$/ || u ~ /^(user@|user-runtime-dir@|session-|atop)/) next # atop сам перезапускается каждую полночь
  if(k!="start") hot[u]=1; if(k=="oom") oom[u]; e[++n]=u; l[n]="u|" substr(g("__REALTIME_TIMESTAMP"),1,10) "|" k "|" u "|" g("UNIT_RESULT") }
# Служба "сообщить@другая.service" запускается сразу после сбоя другой и причиной быть не может.
END{ for(i=1;i<=n;i++){ u=e[i]; split(l[i],q,"|"); if(q[3]!="start") fell[u]=q[2]; if(!(u in hot) || u ~ /\.service\.service$/) continue
  if(!(u in oom) && sub(/^[^@]*@/,"",u) && (u in fell) && q[2]-fell[u]<=5) continue; u=e[i]; if(q[3]=="start" && was[u]=="start" && (at[u]+0>=BOOT+0 || q[2]+0<BOOT+0)) continue; was[u]=q[3]; at[u]=q[2]; L[++m]=l[i]; U[m]=u }
  # Служба по таймеру пишет "start" при каждом срабатывании: это не запуск после остановки, и веб-сервер вытеснять не должно.
  for(i=m;i;i--) if(U[i] ~ /^(nginx|apache2|httpd|caddy|angie|haproxy|php|mysql|maria|postgres|redis|memcached|docker)|fpm/ ? ++c[U[i]]<=60 : ++c[U[i]]<=12 && ++b<=200) keep[i]
  for(i=1;i<=m;i++) if(i in keep) print L[i] }'; }
# plans: таймеры, запуски служб и строки cron со входа - в редкие задания. Команду не отдаем: в ней бывает пароль.
plans() { $NICE awk '
function word(c,  w,i,k,x,f){ k=split(c,w,/[^A-Za-z0-9_.\/=-]+/); for(i=1;i<=k;i++){ x=w[i]; sub(/^.*\//,"",x); if(x ~ /^[A-Za-z0-9_][A-Za-z0-9_.-]*[.](sh|php|py|pl|rb|js)$/) return x; if((x in Tool) && (f=="" || Tool[x]<Tool[f])) f=x } return f }
BEGIN{ k=split("mysqldump mariadb-dump mariabackup xtrabackup pg_dump pg_dumpall mongodump redis-cli rsync rclone restic borg borgmatic tar zip gzip duplicity mysqlcheck mysql psql vacuumdb certbot logrotate reboot shutdown aide rkhunter clamscan freshclam apt apt-get yum dnf unattended-upgrade updatedb goaccess artisan wp drush composer npm git docker systemctl service find",a," "); for(i=1;i<=k;i++) Tool[a[i]]=i }
$1=="timer"{ T[$2]; next }
/^[{]/{ if(!match($0,/"UNIT":"[^"]*"/)) next; u=substr($0,RSTART+8,RLENGTH-9); if(!(u in T) || !match($0,/"__REALTIME_TIMESTAMP":"[0-9]*/)) next; t=substr($0,RSTART+24,10); sub(/[.]service$/,"",u); key="timer " u; name=u; who="" }
!/^[{]/{ if(!match($0,/: \([^)]*\) CMD \(/)) next; t=substr($1,1,10); who=substr($0,RSTART+3,RLENGTH-10); key=substr($0,RSTART); c=substr($0,RSTART+RLENGTH); name=word(c); if(index(c,"/run/systemd/system")) next # это двойник таймера, он сразу выходит
  if(match(c,/run-parts.*cron[.](hourly|daily|weekly|monthly)/)){ name=substr(c,RSTART,RLENGTH); sub(/.*cron/,"cron",name) } }
{ C[key]++; K[++n]=key; L[n]="j|" t "|" name "|" who }
# Мелкие задания самой системы сайту не мешают.
END{ for(i=1;i<=n;i++) if(C[K[i]]<=12 && L[i] !~ /[|](motd-news|update-notifier-[a-z]*|sysstat-[a-z]*|sa[12]|systemd-tmpfiles-clean|atop-rotate|e2scrub_[a-z]*|dpkg-db-backup|fwupd-refresh|cron[.]hourly)[|]/) print L[i] }'; }
# faults: журнал ошибок со входа - в разные ошибки со счетом. Имена наших блоков в HU, "_" - блок без имени.
# Имена идут через окружение: в -v awk разбирает обратную косую черту, а она бывает в регулярном имени.
faults() { H=" $HU " AU=" $AU " ME=" $ME " PAGE="$PAGE" MARK="$MARK" $NICE awk -v MARKED="${BEGUN:+1}" -v FROM="$FROM" -v NOW="$NOW" -v OFF="${NOFF:-$OFF}" -v NET="$NET" -v PAST="${PAST:-0}" -v WINS="$WINS" -v CODE="$CODE" "$CIV$ADD"'
BEGIN{ if(PAST){ nw=split(WINS,W0," "); for(i=1;i<=nw;i++){ split(W0[i],w1,"-"); W2[i]=substr(W0[i],length(w1[1])+length(w1[2])+3); W0[i]=w1[1]; W1[i]=w1[2]; if(W2[i]!="") Lone[W2[i]] } }
  H=ENVIRON["H"]; AU=ENVIRON["AU"]; ME=ENVIRON["ME"]; PAGE=ENVIRON["PAGE"]; MARK=ENVIRON["MARK"] }
function rec(m,  t,sv,cl,i,k,u,x,P,some,mine,hand,next_,r,nofile,tag){ if(m=="") return
  t=civ(substr(m,1,4),substr(m,6,2),substr(m,9,2))*86400+substr(m,12,2)*3600+substr(m,15,2)*60+substr(m,18,2)-tz(OFF); if(!first) first=t; if(t<FROM) return
  if(PAST){ x=match(m,/, request: "[A-Z]+ [^ "?]*/)?tolower(substr(m,RSTART,RLENGTH)):""; sub(/^.* /,"",x); if(!(x in Lone)) x=""
    for(win=nw;win>0;win--) if(W2[win]==x && t>=W0[win]-10 && t<=W1[win]+10) break; if(!win) return }
  if(m ~ /\[warn\].* is buffered to a temporary file/) return # так nginx отмечает любой большой запрос и ответ
  nofile=(m ~ /open\(\) "[^"]*" failed \(2:/); if(nofile && (CODE<400 || CODE>=500)) return
  # r - что дописал сам nginx: клиент, сервер, запрос. Раньше в записи бывает любой текст приложения.
  if(match(m,/, client: [^, ]+, server: /) || match(m,/, client: [^, ]+$/)){ r=substr(m,RSTART); m=substr(m,1,RSTART-1); cl=substr(r,11); sub(/,.*/,"",cl) }
  else { if(length(m)>=2000) cut=t; if(m !~ /^[^\[]*\[(crit|alert|emerg)\]/) return } # длинную запись nginx обрезает, и чья она - не видно
  hand=(m ~ /while SSL handshaking$/)
  if(match(r,/, server: [^,]*/)){ sv=" " (RLENGTH>10?substr(r,RSTART+10,RLENGTH-10):"_") " "; if(!hand && !index(H,sv)){ if(!index(AU,sv)) return; next_=1 } }
  # Referer nginx дописывает к каждой записи о запросе: 1 - наша метка, 2 - метка прошлой проверки. Без метки судим по адресу, если
  # в журнале запросов она не попалась: Referer бывает и вырезан по дороге.
  tag=index(r,"?tim=") ? (MARK!="" && index(r,"?tim=" MARK "\"") ? 1 : 2) : 0
  mine=(t>=NOW-120 && cl!="" && (tag==1 || !tag && (hand || !MARKED) && index(ME," " cl " ")) && (hand || index(r,"request: \"GET " PAGE " "))) ? 1 : 0
  if(nofile && !mine) return # чужие ищут что угодно
  if(next_ && !mine) return # это блок соседнего сайта, и чужие ошибки в нем не о нас
  if(hand && (!mine || NET!=1)) return # чужие рукопожатия о сайте не говорят: в них нет имени
  sub(/^[^\[]*/,"",m); sub(/\] [0-9#]+: /,"] ",m); sub(/\*[0-9]+ /,"",m)
  if(match(r,/, upstream: "[^"]*"/)) u=" -> " substr(r,RSTART+13,RLENGTH-14)
  sub(/\?.*/,"",u); sub(/"? while reading (response header|upstream).*/,"",m)
  if(!(i=index(m,"FastCGI sent in stderr: \""))){ add(m,u,t,mine,0); return }
  # Ответ PHP бывает разрезан на записи: кусок без своего начала - это хвост трассы, его не показываем.
  x=substr(m,i+25); if(match(x,/Primary script unknown|Unable to open primary script: [^ ]+ \([^)]*\)|Access to the script .[^ ]+ has been denied/)){ add("[error] " substr(x,RSTART,RLENGTH),u,t,mine,0); return }
  k=split(x,P,/PHP message: /); some=0
  for(i=1;i<=k;i++){ x=P[i]; if(i==1 && !match(x,/PHP (Fatal|Parse) error/)) continue; if(i==1) x=substr(x,RSTART)
    sub(/ Stack trace:.*/,"",x); sub(/ #[0-9]+ ([\/{\[]|[a-z]+:\/\/).*/,"",x); sub(/[; "]+$/,"",x); if(x=="") continue
    if(!some || x ~ /PHP (Fatal|Parse) error|No space left|SQLSTATE|mysqli|HY000|Redis/){ add("[error] " x,u,t,mine,1); some=1 } }
  if(!some) add("[error] FastCGI sent in stderr",u,t,mine,1) }
$0=="\001late"{ late=1; next }
/^[0-9][0-9][0-9][0-9]\/[0-9][0-9]\/[0-9][0-9] [0-9:]* \[[a-z]*\] [0-9]*#[0-9]*: /{ rec(b); b=$0; next }
{ if(b!="" && length(b)<6000) b=b " " $0 }
END{ rec(b); if(late) print "src|журнал ошибок|timeout"; if(PAST) print "esince|" first+0; if(cut) print "cut|" cut; sums() }'; }
# Журналы Apache и Caddy приводят к общему виду функции из whyapache.sh и whycaddy.sh.
requests() { case $WEB in caddy) caddy_requests;; *) cat;; esac; }
mistakes() { case $WEB in apache) apache_faults;; caddy) caddy_faults;; *) faults;; esac; }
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

BOOT=$(awk '/^btime/{print $2}' /proc/stat 2>/dev/null)
echo @@clock; echo "$NOW|$OFF|$BOOT"
echo @@load; echo "$(cut -d' ' -f1 /proc/loadavg 2>/dev/null)|$(nproc 2>/dev/null)|$(awk '/^MemTotal:/{t=$2} /^MemAvailable:/{a=$2} /^SwapTotal:/{s=$2} /^SwapFree:/{f=$2} END{print t "|" a "|" s "|" f}' /proc/meminfo 2>/dev/null)"

echo @@web
SOCKS=; if command -v ss >/dev/null 2>&1; then
  SOCKS=$($TO $S ss -tlnpH 2>/dev/null); [ -n "$SOCKS" ] || SOCKS=$($TO ss -tlnH 2>/dev/null)
fi
W=$(printf '%s\n' "$SOCKS" | awk '$4 ~ /:443$/')
# Веб-серверы этой машины. О сайте спрашиваем того, кто держит 443, а если его держит кто-то другой - по порядку.
# WEB: nginx, apache или caddy; ON - он работает; CMD, BIN и PID - его главный процесс.
WEB=; ON=; CMD=; BIN=; PID=; best=0; INBOX='docker|containerd|kubepods|libpod|crio'
grep -qE "$INBOX" /proc/self/cgroup 2>/dev/null && INBOX='^$'
for p in /proc/[0-9]*; do
  { read -r c < "$p/comm"; } 2>/dev/null || continue
  case $c in nginx) k=nginx; n=3;; apache2|httpd) k=apache; n=2;; caddy) k=caddy; n=1;; *) continue;; esac
  # Веб-сервер из контейнера виден и здесь, но настройки и журналы у него свои.
  grep -qE "$INBOX" "$p/cgroup" 2>/dev/null && continue
  case $W in *"pid=${p#/proc/},"*) n=$((n+10));; esac
  [ $n -ge $best ] || continue
  [ $n = $best ] || { best=$n; WEB=$k; ON=1; CMD=; BIN=; PID=; }
  [ -z "$BIN" ] || continue
  # Имя и командную строку подделает любой. Верим процессу root, у которого и сам файл - веб-сервер, а путь берем только
  # у файла. Caddy работает не от root, поэтому он должен держать 443 или быть службой.
  c=$(tr '\000' ' ' < "$p/cmdline" 2>/dev/null); u=$(stat -c %u "$p" 2>/dev/null)
  case $k in nginx) case $c in *master*) ;; *) continue;; esac; [ "$u" = 0 ] || continue;; apache) [ "$u" = 0 ] || continue;;
  caddy) [ $n -gt 10 ] || [ "$u" = 0 ] || grep -qE '/system\.slice/caddy[a-z-]*\.service$' "$p/cgroup" 2>/dev/null || continue;; esac
  x=$($S readlink "$p/exe" 2>/dev/null); x=${x% (deleted)}; case ${x##*/} in nginx|apache2|httpd|caddy) ;; *) continue;; esac
  CMD=$c; BIN=$x; PID=${p#/proc/}
done
# Работает, но не держит ни 443, ни 80: впереди мог стоять другой, который за эти сутки остановился. Верим, если 443 пуст и к
# сайту не соединиться или если имя сайта есть в его настройке.
x=$(printf '%s\n' "$SOCKS" | awk '$4 ~ /:80$/'); case $x in *'"nginx"'*|*'"apache2"'*|*'"httpd"'*|*'"caddy"'*) x=no;; ''|*users:*) x=;; esac
if [ $best -gt 0 ] && [ $best -lt 10 ] && [ -n "$SOCKS" ] && [ -z "$x" ]; then was=0; up=$(cut -d. -f1 /proc/uptime 2>/dev/null)
  for x in nginx:nginx:/etc/nginx apache:apache2:/etc/apache2 apache:httpd:/etc/httpd caddy:caddy:/etc/caddy; do k=${x%%:*}; c=${x##*:}; x=${x#*:}
    [ -d "$c" ] || continue
    x=$($TO systemctl show -p ActiveState -p UnitFileState -p InactiveEnterTimestampMonotonic "${x%:*}" 2>/dev/null | sort | tr '\n' ' ')
    case $x in "ActiveState=active "*|"ActiveState=reloading "*) continue;; *" UnitFileState=enabled"*) ;; *) continue;; esac
    x=${x#*Monotonic=}; x=${x%% *}; case $x in ''|*[!0-9]*) x=0;; esac; x=$((x / 1000000)); [ $x -gt $was ] && [ $((up - x)) -lt "$SINCE" ] || continue
    { [ -z "$W" ] && [ "$NET" = 1 ]; } || $TO $S grep -rqsF -- "$SITE" "$c" || continue
    was=$x; WEB=$k; ON=; CMD=; BIN=; PID=
  done
fi
# Ни один не работает: тот, что запускается сам, иначе тот, чьи настройки здесь лежат.
[ -n "$WEB" ] || for x in nginx:nginx apache:apache2 apache:httpd caddy:caddy; do [ "$($TO systemctl is-enabled "${x#*:}" 2>/dev/null)" = enabled ] && { WEB=${x%:*}; break; }; done
[ -n "$WEB" ] || for x in nginx:/etc/nginx/nginx.conf apache:/etc/apache2/apache2.conf apache:/etc/httpd/conf/httpd.conf caddy:/etc/caddy/Caddyfile; do [ -f "${x#*:}" ] && { WEB=${x%%:*}; break; }; done
UNIT=$WEB; [ "$WEB" != apache ] || { UNIT=apache2; case $BIN in */httpd) UNIT=httpd;; '') [ -d /etc/apache2 ] || UNIT=httpd;; esac; }
echo "web|$WEB|${ON:+yes}|$UNIT"
IPS=$({ hostname -I || ip -o addr | awk '{sub(/\/.*/,"",$4); print $4}'; } 2>/dev/null | tr '\n' ' ')
echo "ip|$IPS"
if [ -n "$SOCKS" ]; then echo "443|$([ -n "$W" ] && echo listen || echo silent)|$(printf '%s' "$W" | sed -n 's/.*(("\([^"]*\)".*/\1/p' | head -1)|$(printf '%s\n' "$W" | awk '$2+0>q || !l{q=$2+0; l=$3+0} END{print q+0 "|" l+0}')"
else echo "443|unknown|"; fi

echo @@conf
N=; HOW=none; GOES=; MPM=; HINTS=; LACK= # LACK: чего не хватило, если у веб-сервера есть своя причина
nginx_conf() {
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
# Выбираем блок server так же, как сам nginx: точное имя, маска, регулярное выражение, иначе блок по умолчанию.
N=$(printf '%s\n' "$C" | awk -v H="$SITE" -v NET="$NET" -v MAIN="$CONF" -v DIR="$DIR" -v PR="$PR" -v DA="$DA" -v DE="$DE" -v CODE="$CODE" "$PCRE"'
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
function rx(s){ sub(/^~\*?/,"",s); s=pcre(tolower(s)); return s=="?" ? 0 : H ~ s }
# Сначала точное имя, потом маска подлиннее, потом первое подошедшее регулярное.
function class(w){ if(w==H || w=="." H) return 4000; if(substr(w,1,2)=="*." && w!="*." H && under(substr(w,2))) return 3000+length(w)-1; if(under(w)) return 3000+length(w)
  if(substr(w,length(w)-1)==".*" && index(H,substr(w,1,length(w)-1))==1) return 2000+length(w); if(substr(w,1,1)=="~" && rx(w)) return 1000; return 0 }
# dead: имя, которое nginx отбросил: на этом адресе оно уже занято. ".example.com" после "example.com" пропадает вместе с поддоменами.
function dead(w,  x){ if(w ~ /^~/) return 0; if(w ~ /^[.]./){ x=substr(w,2); if(("=" x) in Nm) return 1; Nm["=" x]; x="*." x } else x=(w ~ /^[*][.]|[.][*]$/ ? "" : "=") w; if(x in Nm) return 1; Nm[x]; return 0 }
function logs(k,w,  i,f,n){ if(bare(w[2])=="off") return "off"; f=""; n="combined"; for(i=3;i<=k;i++) if(w[i] ~ /^(buffer=|gzip|flush=|if=)/) f=" soft"; else n=bare(w[i]); return bare(w[2]) " " n f }
# format: строка log_format, склеенная из кусков в кавычках. С escape=none посетитель может дописать в журнал что угодно.
function format(t,  r,c,p){ if(t ~ /^log_format [^ ]+ escape=none /) return "?"; sub(/^log_format [^ ]+ (escape=[a-z]+ )?/,"",t); gsub(/\\"/,"\001",t); gsub(/\\t/," ",t); r=""
  while(t!=""){ c=substr(t,1,1); if(c==" "){ t=substr(t,2); continue }
    if(c=="\"" || c=="\047"){ t=substr(t,2); p=index(t,c); if(!p) return "" } else p=index(t " "," ")
    r=r substr(t,1,p-1); t=substr(t,p+1) }
  gsub(/\001/,"\"",r); return r }
function path(x){ return x ~ /^(\/|off$|syslog:|stderr$|memory:|\$)/ ? x : PR "/" x }
function shut(  i,k,w,c,t){ b++; if(quiet<0) quiet=(pass==""); first=""; c=0; k=split(names,w," "); for(i=1;i<=k;i++){ w[i]=tolower(bare(w[i])); if(i==1){ first=w[i]; sub(/^\./,"",first) } t=any4 && dead(w[i]) ? 0 : class(w[i]); if(t>c) c=t }
  Bc[b]=c; Bt[b]=tls; Bd[b]=def; Bn[b]=first; Bq[b]=quiet; Br[b]=val(root!=""?root:lroot); Bs[b]=pass; Bk[b]=certs; Bv[b]=soft
  Ba[b]=valued(acc); Be[b]=err; Bl[b]="file " F0 "\ndo 0 index " idx "\ndo 0 root " (root!=""?full(val(root)):"") "\n" locs; srv=0 }
function valued(s,  l,w,k,n,i,r){ r=""; n=split(s,l,"\n"); for(i=1;i<n;i++){ k=split(l[i],w," "); r=r path(val(w[1])) (k>1?" " w[2]:"") (k>2?" " w[3]:"") "\n" } return r }
function open(){ F0=F1; srv=depth; names=""; any4=0; tls=0; def=0; quiet=0; root=""; lroot=""; acc=""; err=""; pass=""; certs=""; soft=0; idx=""; locs=""; nl=0; split("",V) }
# place и rule: location и правила в них, по ним видно, кто и почему ответил 404.
function place(w,k,  p,i,q){ p=substr(T[F1,I1],10); q="-"; if(match(p,/^(\^~|~\*|~|=)/)){ q=substr(p,1,RLENGTH); p=substr(p,RLENGTH+1); sub(/^ /,"",p) } else if(substr(p,1,1)=="@") q="@"
  i=node(depth-1); At[depth]=++nl; locs=locs "loc " nl " " i " " q " " bare(p) "\n" }
function node(d){ for(;d>srv;d--) if(At[d]) return At[d]; return 0 }
function full(x){ return x ~ /^[\/$]/ ? x : PR "/" x }
function rule(k,w,t,  x,i,c,f){ x=w[1]; c=""; f=""; for(i=srv+1;i<=depth;i++) if(ctx[i] ~ /^if /){ c="if "; if(ctx[i] !~ /^if \( ?!-[efd] \$request_filename ?\)$/) f=" if" }
  if(x=="return") x=c (w[2] ~ /^[0-9]+$/ ? w[2] : 302); else if(x=="try_files") x="try" substr(t,10); else if(x ~ /^(proxy|grpc|uwsgi|scgi)_pass$/) x="pass proxy"; else if(x=="fastcgi_pass") x="pass php"; else if(x ~ /_pass$|^(content|access|rewrite)_by_lua|^(js_content|perl)$/ || x=="passenger_enabled" && w[2]=="on") x="pass other"
  else if(x=="alias" || x=="root" && depth>srv) x=x " " full(val(w[2])); else if(x=="index" && depth>srv) x="index" substr(t,6); 
  else if(x=="rewrite") x="rewrite " bare(w[2]) " " bare(w[3]) " " (w[4]==""?"-":w[4]) f; else if(x=="error_page" && t ~ (" " CODE " ")){ i=w[k]; sub(/[?].*|[$]is_args.*/,"",i); x="page404 " (t ~ / =[0-9]* / ? "=" : "") val(i) } else if(x=="access_log" && depth>srv) x="log"; else if(x=="error_log" && depth>srv || x=="log_not_found" && w[2]=="off") x="elog"; else if(x!="internal") return
  if(w[1]=="return" && !c) x="return " x; locs=locs "do " node(depth) " " x "\n" }
function level(k,w,  x){ x=val(w[2]); return path(x=="off"?PR "/off":x) " " (k>2?w[3]:"error") }
function walk(f,d,  i,k,w,t,e,v,m,fl,x,loc){ if(d>8) return
  for(i=1;i<=N[f];i++){ t=T[f,i]; e=E[f,i]; k=split(t,w," ")
    if(e=="}"){ if(srv && srv==depth) shut(); if(depth>0){ctx[depth]=""; depth--} continue }
    if(e=="{"){ ctx[++depth]=t; At[depth]=0; F1=f; I1=i; if(w[1]=="server" && k==1 && !srv && ctx[1] !~ /^stream/) open(); else if(srv && lost && w[1]=="location") place(w,k); continue }
    if(w[1]=="include"){ v=bare(w[2]); if(v !~ /^\//) v=DIR "/" v; m=split(INC[v],fl," "); for(x=1;x<=m;x++) walk(fl[x],d+1); continue }
    if(ctx[depth] ~ /^upstream /){ if(w[1]=="server" && t !~ / down( |$)/){ split(ctx[depth],fl," "); UP[fl[2]]=UP[fl[2]] " " w[2] } continue }
    if(!srv){ if(ctx[depth]=="http"){ if(w[1]=="root") HR=val(w[2]); if(w[1]=="index") HI=substr(t,7) } if(w[1]=="log_format" && ctx[depth]=="http") LF[bare(w[2])]=format(t); if(w[1]=="access_log" && ctx[depth]=="http") HA=HA logs(k,w) "\n"; if(w[1]=="error_log"){ if(ctx[depth]=="http") HE=level(k,w); else if(!depth) ME=level(k,w) } continue }
    if(lost) rule(k,w,t)
    if(w[1] ~ /^(fastcgi|proxy|uwsgi)_pass$/){ pass=pass w[1] " " val(w[2]) "\n"; continue }
    if(depth==srv){
      if(w[1]=="listen"){ if(w[2] ~ /^([*]:|0[.]0[.]0[.]0:)?443$/) any4=1; if(t ~ /( |:)443( |$)/) tls=2; else if(!tls && t ~ / ssl( |$)/) tls=1; if(t ~ / default(_server)?( |$)/) def=1 }
      else if(w[1]=="server_name") names=names " " substr(t,13)
      else if(w[1]=="set") V[substr(w[2],2)]=val(w[3])
      else if(w[1]=="root") root=w[2]
      else if(w[1]=="index") idx=substr(t,7)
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
BEGIN{ lost=CODE>=400 && CODE<500; RE="[;{}\"\047#]"; split("regex wild wild exact",K," "); K[0]="default" }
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
  if(Br[m]=="") Br[m]=HR; if(Br[m] ~ /^\//) out("root " Br[m])
  if(lost){ k=split(Bl[m],w,"\n"); for(i=1;i<k;i++){ z=w[i]; if(z=="do 0 index ") z=z (HI!=""?HI:"index.html"); if(z=="do 0 root ") z=z full(HR!=""?HR:"html"); print z } }
  k=split(Ba[m],w,"\n"); for(i=1;i<k;i++){ z=w[i]; sub(/ combined( |$)/," ",z); sub(/ $/,"",z); out("access_log " z (Bv[m] && z !~ / soft$/ ? " soft" : "")) }
  for(i=1;i<k;i++){ split(w[i],q," "); if(LF[q[2]]!="") out("format " q[1] " " LF[q[2]]) }
  out("error_log " (Be[m]!=""?Be[m]:(HE!=""?HE:(ME!=""?ME:DE " error"))))
  for(i=1;i<=b;i++) if(i!=m && Bq[i]!=1 && Bc[i]<Bc[m]+!Bc[m]){ z="\n" Ba[i]; for(j=1;j<k;j++){ split(w[j],q," "); if(q[1] ~ /^\// && (index(z,"\n" q[1] "\n") || index(z,"\n" q[1] " "))) out("common " q[1]) } }
  list(Bk[m]); list(Bs[m]); for(v in UP) out("up " v UP[v]) }')
# Конец настроек nginx.
}
case $WEB in apache) apache_conf;; caddy) caddy_conf;; *) nginx_conf;; esac
echo "conf|$HOW"; [ "$HOW" != none ] || [ -z "$ON" ] || { echo "src|настройки веб-сервера|${LACK:-none}"; [ -n "$N" ] || echo "src|журнал ошибок|none"; }
# Часть файлов закрыта, и нужного блока среди открытых нет: чужой блок за него не выдаем.
case "$HOW $N" in "part block default"*|"part block plain"*) N=; echo "src|журнал ошибок|${PARTLY:-denied}";; esac
[ "$HOW" != part ] || echo "src|настройки веб-сервера|${PARTLY:-denied}"
printf '%s\n' "$N" | grep -v '^loc[ |]\|^do \|^file \|^born \|^rule|\|^front|\|^spare|'
get() { printf '%s\n' "$N" | awk -v K="$1" '$1==K && $2 ~ /^(\/|journal:)/{print $2}'; }
A=$(get access_log); E=$(get error_log); ROOT=$(printf '%s\n' "$N" | sed -n 's/^root \(\/.*\)/\1/p' | head -1)
case "$N" in *"access_log off"*) echo "src|журнал запросов|off";; *"access_log syslog"*) echo "src|журнал запросов|syslog";; esac
case "$N" in *"error_log syslog"*) echo "src|журнал ошибок|syslog";; *"error_log stderr"*|*"error_log memory:"*) echo "src|журнал ошибок|special";; *"error_log "*" crit"*|*"error_log "*" alert"*|*"error_log "*" emerg"*) echo "src|журнал ошибок|level";; esac
printf '%s\n' "$N" | awk '$1=="ssl_certificate" && $2 ~ /^\//{print $2}' | while read -r c; do
  T=$($TO $S openssl x509 -enddate -noout -in "$c" 2>/dev/null | cut -d= -f2); [ -z "$T" ] || echo "cert $c $(date -d "$T" +%s 2>/dev/null)"
done

echo @@disk
DIRS=$(for f in $A $E; do case $f in /*) dirname "$f";; esac; done | sort -u)
for o in k i; do
  $TO df -${o}P / /var /tmp ${ROOT:+"$ROOT"} $DIRS /var/lib/mysql /var/lib/docker /home 2>/dev/null | awk -v o=$o 'NR>1 && !s[$6]++{print o "|" $6 "|" $4 "|" $5+0}'
done
for d in $DIRS; do echo "logs|$($TO df -kP "$d" 2>/dev/null | awk 'NR==2{print $6}')"; done | sort -u

echo @@log
MOST=67108864; JOUR=$MOST; [ -z "$PAST" ] || { MOST=268435456; JOUR=134217728; } # за сутки пишут больше, чем за последние часы, а журнал службы читается медленнее файла
ME=$SELF; WINS=; BEGUN=; FAILS=; OPENED=; FALLS=; NOFF= # пояс для error.log: nginx живет с тем, с каким запустился, а виден он только в журнале запросов
for f in $A; do
  late "журнал запросов" && break
  st=$(state "$f"); [ "$st" = ok ] || { echo "src|журнал запросов $f|$st"; continue; }
  FMT=$(printf '%s\n' "$N" | awk -v F="$f" '$1=="format" && $2==F{print substr($0,length(F)+9); exit}')
  COMMON=$(printf '%s\n' "$N" | grep -cxF "common $f")
  case ${HTTPS:-} in *" $f "*) TLS=1;; *) TLS=;; esac
  M=$MOST; case $f in journal:*) M=$JOUR;; esac
  R=$({ prev "$f" $((M - $(size "$f"))); KEEP=9; rd "$f" "$M"; } | requests | outages "$f")
  BEGUN=${BEGUN:-$(printf '%s\n' "$R" | sed -n 's/^begun|//p')}
  FAILS=$FAILS$(printf '%s\n' "$R" | sed -n 's/^fails|//p')
  OPENED=$OPENED$(printf '%s\n' "$R" | sed -n 's/^opened|//p')
  FALLS="$FALLS$(printf '%s\n' "$R" | sed -n 's/^fall|//p')
"
  ME="$ME $(printf '%s\n' "$R" | sed -n 's/^me|//p' | tr '\n' ' ')"
  Z=$(printf '%s\n' "$R" | sed -n 's/^zone|//p'); NOFF=${NOFF:-$Z}
  WINS="$WINS$(printf '%s\n' "$R" | awk -F'|' '$1=="ep"{print $2 "-" $3 "-"} $1=="sole"{print $2 "-" $3 "-" $8}' | tr '\n' ' ')"
  printf '%s\n' "$R" | grep -v '^me|\|^zone|\|^begun|\|^fails|\|^opened|\|^fall|'
done

echo @@errors
HU=$(printf '%s\n' "$N" | awk '$1=="name"{printf "%s ",$2} $1=="block" && $2=="default"{printf "_ "}')
AU=$(printf '%s\n' "$N" | awk '$1=="also"{printf "%s ",$2}')
ER=$(for f in $E; do st=$(state "$f"); [ "$st" = ok ] || { echo "src|журнал ошибок $f|$st"; continue; }
# В журнале службы рядом с ошибками лежат и запросы, поэтому строк нужно больше.
if [ -n "$PAST" ]; then M=$((MOST / 4)); else M=8388608; fi; case $f in journal:*) M=$JOUR;; esac
if [ -n "$PAST" ]; then R=$({ prev "$f" $((M - $(size "$f"))); rd "$f" "$M"; } | mistakes); else R=$(rd "$f" "$M" | mistakes); fi
printf '%s\n' "$R" | grep -v '^[ep]|'; printf '%s\n' "$R" | grep '^e|' | sort -t'|' -k5,5nr -k3,3nr | head -20; printf '%s\n' "$R" | grep '^p|' | sort -t'|' -k2,2n -k5,5nr | awk -F'|' '++c[$2]<=6'
done)
printf '%s\n' "$ER"

echo @@up
UX=$($TO $S ss -xlpnH 2>/dev/null); UE=; TE=
# Пока ответа нет, Apache о запросе не пишет. Тогда смотрим, сколько запросов сейчас ждет ответа от приложения.
[ "$WEB$CODE" != apache0 ] || { UE=$($TO ss -xnH state connected 2>/dev/null); TE=$($TO ss -tinH state established 2>/dev/null); }
# waits <адрес>: по сокету видны только сами соединения, по TCP - еще и что после запроса уже 3 с ничего не пришло.
waits() { case $1 in localhost:*) set -- "127.0.0.1:${1#*:}";; esac; case $1 in unix:*) printf '%s\n' "$UE" | awk -v p="${1#unix:}" -v r="$real" '$4==p || $5==p || $4==r || $5==r{n++} END{print n+0}';;
  *) printf '%s\n' "$TE" | awk -v p="$1" '/^[0-9]/{ on=($4==p); next } on && match($0,/lastsnd:[0-9]+/){ s=substr($0,RSTART+8,RLENGTH-8)+0; r=match($0,/lastrcv:[0-9]+/)?substr($0,RSTART+8,RLENGTH-8)+0:0; if(s>=3000 && (s<r || !/bytes_received:/)) n++ } END{print n+0}';; esac; }
# Имя из upstream разворачиваем в адреса, свои адреса сервера проверяем как 127.0.0.1.
UL=$({ printf '%s\n' "$N" | awk '$1=="up"{print} $1 ~ /_pass$/{to=to "to " $2 "\n"} END{printf "%s",to}'; printf '%s\n' "$ER" | sed -n 's/^e|.* -> \([a-z]*:\/\/[^ ]*\)$/er \1/p'; } |
awk 'function out(x){ if(x !~ /^unix:/ && x !~ /:[0-9]+$/) x=x ":80"; if(!s[x]++) print "a|" x }
$1=="up"{ for(i=3;i<=NF;i++) U[$2]=U[$2] " " $i; next }
{ a=$2; sub(/^[a-z]*:\/\//,"",a); if(a ~ /^unix:/) sub(/:$/,"",a); else sub(/[\/$].*/,"",a); if(a ~ /^unix:[^:]*:/){ match(a,/^unix:[^:]*/); a=substr(a,1,RLENGTH) } if(a=="" || $1=="er" && !(a in U) && a !~ /^unix:|:[0-9]+$/) next
  if(a in U){ if(!s["g" a]++) print "g|" a "|" substr(U[a],2); k=split(U[a],q," "); for(i=1;i<=k;i++) out(q[i]) } else out(a) }' | head -20)
printf '%s\n' "$UL" | while IFS='|' read -r k u more; do
  [ "$k" = a ] || { [ -z "$k" ] || echo "$k|$u|$more"; continue; }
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
  echo "l|$u|$have|$st|$(echo "$w" | sed -n 's/.*(("\([^"]*\)".*/\1/p' | head -1)|$([ -n "$pid" ] && $S sed -n 's/.*\/\([^/]*\.service\).*/\1/p' "/proc/$pid/cgroup" 2>/dev/null | head -1)$(full=$(echo "$w" | awk '$1=="LISTEN" && $2+0>$3+0 || $2=="LISTEN" && $3+0>$4+0{print "full"}'); hold=; [ -z "$UE$TE" ] || hold=$(waits "$u"); [ -z "$full${hold#0}" ] || echo "|$full|$hold")"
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
  printf '%s\n' "$R" | turns
  $TO $J -q --no-pager -o short-unix --since "@$FROM" _TRANSPORT=kernel 2>/dev/null | grep -E 'Killed process|oom-kill:|I/O error|EXT4-fs error|emounting filesystem read-only|nf_conntrack: table full|SYN flooding' | tail -n 40 | awk '
{ t=$1; sub(/\..*/,"",t); sub(/^[^ ]+ [^ ]+ kernel: /,"")
  if(/^oom-kill:/){ cg=match($0,/task_memcg=[^,]*/)?substr($0,RSTART+11,RLENGTH-11):""; next }
  if(/Killed process/){ lim=/^Memory cgroup/?"limit":"all"; sub(/ total-vm.*anon-rss:/," rss "); sub(/,.*/,""); print "k|" t "|" $0 "|" substr(cg,length(cg)>90?length(cg)-89:1) "|" lim; cg=""; next }
  print "k|" t "|" substr($0,1,200) "||" }'
  { $TO $J -q --no-pager -o short-unix --since "@$FROM" SYSLOG_IDENTIFIER=CRON + SYSLOG_IDENTIFIER=CROND 2>/dev/null | grep ') CMD ('
    $TO systemctl list-timers --all --no-legend --no-pager 2>/dev/null | awk '{print "timer " $NF}'
    $TO $J -q --no-pager -o json --output-fields=UNIT --since "@$FROM" _PID=1 MESSAGE_ID=7d4958e842da4a758f6c1cdc7b36dcc5 2>/dev/null; } | plans | tail -n 200
  case $WEB in apache) [ -n "$ON" ] || apache_emerg;; caddy) caddy_emerg;; esac
  [ -n "$ON" ] || [ "$WEB" != nginx ] || $TO $J -q --no-pager -o short-unix --since "@$FROM" -u nginx 2>/dev/null | grep '\[emerg\]' | tail -n 20 | awk '/still could not bind/{ next } { l=$0 } END{ $0=l; if(l=="") exit; t=$1; sub(/\..*/,"",t); sub(/^.*\[emerg\] /,""); sub(/^[0-9#]+: /,""); sub(/ \(SSL: .*/,""); gsub(/\|/," "); print "n|" t "|" substr($0,1,240) }'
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
  # Apache не нашел главную страницу. Файлы при этом бывают на месте, а неверен список DirectoryIndex.
  d=$(printf '%s\n' "$ER" | sed -n 's/^e|[^|]*|[^|]*|[^|]*|1|.*AH01276: Cannot serve directory \(\/.*\): No matching DirectoryIndex.*/\1/p' | head -1)
  [ -z "$d" ] || $TO $S sh -c 'cd "$1" && set -- * && { [ -e "$1" ] || shift; } && printf "index|%s|" $# && for x; do case $x in [Ii]ndex.*|[Dd]efault.*|[Hh]ome.*) [ ! -f "$x" ] || printf "%s " "$x";; esac; done; echo' sh "$d" 2>/dev/null
  for d in "$ROOT/../storage/logs" "$ROOT/storage/logs" "$ROOT/../var/log" "$ROOT/wp-content/debug.log" "$ROOT/bitrix"; do $S test -e "$d" 2>/dev/null && echo "applog|$d"; done
fi
if [ "$NET" = 1 ] && [ -n "$SELF" ]; then
  # Почтовая или ssh-клетка сайту не мешает.
  command -v fail2ban-client >/dev/null 2>&1 && $TO $S fail2ban-client banned 2>/dev/null | tr '{' '\n' | grep -iE "^'([^']*(nginx|apache|http|wordpress|wp-|php|recidive)|([^']*[-_])?web[-_'])" | grep -qwF "$SELF" && echo "ban|fail2ban"
  case $SELF in *:*) R=$($TO $S ip6tables -S 2>/dev/null | bans);; *) R=$($TO $S iptables -S 2>/dev/null | bans);; esac
  [ -n "$R" ] || R=$($TO $S nft list ruleset 2>/dev/null | bans); [ -z "$R" ] || echo "$R"
fi

echo @@lost
case $CODE in 403|404|410) late "папка сайта" || (lost);; esac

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
echo @@watch
if [ -z "$WATCH" ]; then :
elif [ -z "$S" ] && [ "$(id -u)" != 0 ]; then echo "src|процессы сервера|denied"
elif [ -z "$SOCKS" ]; then echo "src|процессы сервера|none"
elif [ "$(left)" -lt 6 ]; then echo "src|процессы сервера|late"
else
  # У Apache страница бывает и не у приложения. Чья она, не поняли - чужие запросы за свой не выдаем. С prefork их и не спутать.
  [ "$WEB" != apache ] || case ${GOES:-?} in '?') [ "$MPM" = prefork ] || UL=;; -) UL=;; *) UL=$(printf '%s\n' "$GOES" | sed 's/^/a|/');; esac
  APPS=$(printf '%s\n' "$UL" | sed -n 's/^a|\(unix:\)*//p' | while read -r u; do case $u in /*) u="$u $(readlink -f "$u" 2>/dev/null)";;
    [0-9[]*|localhost:*) ;; *) x=; [ "$WEB" != apache ] || x=$($TO getent ahosts "${u%:*}" 2>/dev/null | awk -v P="${u##*:}" '!s[$1]++{ printf "%s ",($1 ~ /:/ ? "[" $1 "]" : $1) ":" P }'); u=${x:-$u};; esac; printf '%s ' "$u"; done)
  [ -n "$APPS" ] || { [ "$HOW" != files ] && [ "$WEB$MPM" != apachethreads ]; } || APPS=-
  APPS=$APPS$(caddy_apps)
  [ "$LOOK" -lt "$(left)" ] || LOOK=$(($(left) - 1)); watched "$LOOK"
fi
echo @@spent; echo "$(($(date +%s) - NOW))"
echo @@end
