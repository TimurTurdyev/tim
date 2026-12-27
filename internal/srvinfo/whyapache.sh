# Apache: его настройки, журнал ошибок и почему он не запустился. Функции зовет why.sh, все его переменные уже определены.
# Помощники awk: rep - замена куска текста без регулярных выражений, words - слова директивы, как их режет сам Apache.
APW='function rep(s,a,b,  i,o){ o=""; while(i=index(s,a)){ o=o substr(s,1,i-1) b; s=substr(s,i+length(a)) } return o s }
# hide: на месте неизвестной директивы бывает и кусок чужой строки с паролем. Показываем, только если это похоже на директиву.
function hide(s,  x){ if(match(s,/Invalid command \047/)){ x=substr(s,RSTART+RLENGTH); sub(/\047.*/,"",x); if(x !~ /^<?[A-Za-z][A-Za-z_]*>?$/ || length(x)>40) s=rep(s,"\047" x "\047","\047***\047") } return s }
function words(s,w,  n,c,i,q,x,k){ n=0; for(;;){ sub(/^[ \t]+/,"",s); if(s=="") return n; q=substr(s,1,1)
    if(q!="\"" && q!="\047"){ k=match(s,/[ \t]/)?RSTART:length(s)+1; w[++n]=rep(substr(s,1,k-1),"\\\\","\\"); s=substr(s,k); continue }
    x=""; for(i=2;i<=length(s);i++){ c=substr(s,i,1); if(c==q) break; if(c=="\\" && (substr(s,i+1,1)==q || substr(s,i+1,1)=="\\")) c=substr(s,++i,1); x=x c }
    w[++n]=x; s=substr(s,i+1) } }'

# apache_read: по строкам "need <что> <аргумент>" со входа - ответы для apache_tree. Ответ начинается с \001.
# Из файлов берем только нужные директивы: правила ModSecurity - это мегабайты, а пароли из настроек нам ни к чему.
apache_read() {
  R=$(cat); NL='
'; want() { printf '%s\n' "$R" | sed -n "s/^need $1 //p"; }
  set -f; IFS=$NL; set -- $(want inc); unset IFS
  if [ $# -gt 0 ]; then
    # Закрытой бывает и папка выше по пути: тогда маска ничего не находит, и это не значит, что файлов нет.
    I=$($TO $S sh -c 'export LC_ALL=C; IFS="
"; for p; do printf "\001inc %s\n" "$p"; d=${p%/*}; up=1
  while [ -n "$d" ] && [ -n "$up" ]; do for x in $d; do [ -d "$x" ] || continue; up=; { [ -r "$x" ] && [ -x "$x" ]; } || { printf "\001closed %s\n" "$p"; break; }; done; d=${d%/*}; done
  for f in $p; do if [ -d "$f" ]; then find -L "$f" -type f 2>/dev/null || printf "\001closed %s\n" "$p"; elif [ -f "$f" ]; then printf "%s\n" "$f"; fi; done | tr / "\002" | sort | tr "\002" /; done' sh "$@" 2>/dev/null) || printf '\001broken list\n'
    printf '%s\n' "$I"
    IFS=$NL; set -- $(printf '%s\n' "$I" | awk '!/^\001/ && !s[$0]++'); unset IFS
    if [ -z "$S" ]; then L=; for x; do if [ -r "$x" ]; then L="$L$x$NL"; else printf '\001closed %s\n' "$x"; fi; done; IFS=$NL; set -- $L; unset IFS; fi
    [ $# = 0 ] || $TO $S awk -v MORE="${WAY:+$APMORE}" "$APUT" "$@" 2>/dev/null
  fi
  want has | while read -r x; do if $S test -e "$x" 2>/dev/null; then printf '\001has 1 %s\n' "$x"; else printf '\001has 0 %s\n' "$x"; fi; done
  # DNS бывает и молчит, а ждать его на каждом имени некогда: после первого молчания спрашиваем только /etc/hosts.
  ask() { r=0; O=$(getent -s files "$1" "$2" 2>/dev/null); [ -z "$O" ] && [ -z "$MUTE" ] && { O=$($TO getent "$1" "$2" 2>/dev/null); r=$?; }; case $r in 124|137|143) MUTE=1; printf '\001mute\n';; esac; }
  for x in $(want host); do ask ahosts "$x"; printf '\001host %s %s\n' "$x" "$(printf '%s\n' "$O" | awk 'NF && !s[$1]++{printf "%s ",$1}')"; done
  for x in $(want rdns); do ask hosts "$x"; printf '\001rdns %s %s\n' "$x" "$(printf '%s\n' "$O" | awk '{print $2; exit}')"; done
  want real | while read -r x; do printf '\001real %s\n%s\n' "$x" "$($S readlink -f "$x" 2>/dev/null)"; done
  # Имя машины Apache узнает так: обратное имя ее адреса, само имя, если в нем есть точка, иначе адрес.
  case $R in *"need self"*) h=$(hostname 2>/dev/null); ask ahosts "$h"; a=$(printf '%s\n' "$O" | awk '{print $1; exit}'); O=; [ -z "$a" ] || ask hosts "$a"; x=$(printf '%s\n' "$O" | awk '{print $2; exit}')
    case $x in *.*) ;; *) x=$h; case $h in *.*) ;; *) x=${a:-127.0.0.1};; esac;; esac; printf '\001host self %s\n' "$x";; esac
  # Журнал пишет rotatelogs или cronolog: нынешний файл - самый свежий из подходящих.
  want new | while read -r x; do printf '\001new %s\n%s\n' "$x" "$($TO $S sh -c 'IFS="
"; ls -td $1 2>/dev/null' sh "$x" 2>/dev/null | grep -v '\.gz$' | head -1)"; done
  set +f
}

# apache_tree: прочитанное со входа - в строки о блоке сайта, а чего не хватает - в строки "need". Строки с "+" - для самой apache_conf.
apache_tree() { $NICE awk -v H="$SITE" -v NET="$NET" -v ROOT="$RT" -v MAIN="$CONF" -v CMD="$CMD" -v IPS="$IPS" -v AT="$ADDR" -v CODE="${CODE:-0}" -v HELD="$1" -v ENVOK="$2" -v KEEP="$WAY" "$APW"'
# part: прочитано или понято не все. Hole - сколько блоков было до этого места: в их порядке мы уверены.
function part(shut){ if(!Part) Hole=b; Part=1; if(shut) Shut=1 }
function need(kind,x){ if(!((kind,x) in Asked)){ Asked[kind,x]; print "need " kind " " x } needs++ }
function var(s,  i,j,o,k){ o=""; while(i=index(s,"${")){ j=index(substr(s,i),"}"); if(!j) break; k=substr(s,i+2,j-3); o=o substr(s,1,i-1) ((k in D) ? D[k] : (k in Env) ? Env[k] : "${" k "}"); s=substr(s,i+j) } return o s }
function full(x){ if(x !~ /^\//) x=ROOT "/" x; while(match(x,/\/\.(\/|$)/)) x=substr(x,1,RSTART) substr(x,RSTART+3); while(match(x,/\/[^\/]+\/\.\.(\/|$)/) && substr(x,RSTART,4) != "/../") x=substr(x,1,RSTART) substr(x,RSTART+RLENGTH); return x }
# module: у каждого модуля два имени - свое и исходника. У обработчиков запросов и PHP 8 исходник назван не по файлу.
function module(id,f,  x){ Mod[id]; sub(/^.*\//,"",f); x=f; sub(/[.]so([.-].*)?$/,"",x); if(x ~ /^mod_mpm_/) x=substr(x,9); else if(x ~ /^libphp(8[0-9.]*)?$/) x="mod_php"; else if(x ~ /^libphp[57]/) x="mod_php" substr(x,7,1); Mod[x ".c"] }
function version(op,v,  a,c,i,k){ split(v,a,"."); k=split(Ver,c,"."); if(!k || v !~ /^[0-9.]+$/){ part(); return 0 }
  for(i=1;i<=3 && a[i]+0==c[i]+0;i++); k=i>3?0:(c[i]+0>a[i]+0?1:-1); return op=="="||op=="=="?!k:op==">"?k>0:op==">="?k>=0:op=="<"?k<0:op=="<="?k<=0:0 }
function cond(c,a,  no,r,w,k,op){ sub(/^[ \t]+/,"",a); no=sub(/^!/,"",a)
  if(c=="ifversion"){ k=match(a,/^[<>=~]+/)?RLENGTH:0; op=k?substr(a,1,k):"="; a=substr(a,k+1) } words(a,w); a=w[1]
  if(c=="ifmodule") r=(a in Mod); else if(c=="ifdefine") r=(a in D)
  else if(c=="iffile"){ if(!(full(a) in Has)){ need("has",full(a)); return 0 } r=Has[full(a)] }
  else { if(op ~ /~/ || a ~ /^\//){ part(); return 0 } r=version(op,a) }
  return no?!r:r }
# pass: куда отдают запросы. p - для каких страниц.
function pass(u,p,  k,x,fcgi){ if(u=="!" || u=="") return; fcgi=(u ~ /(^|[|])fcgi:/); if(u ~ /^unix:/){ x=u; sub(/[|].*/,"",x) } else { x=u; if(!sub(/^[a-z0-9]+:\/\//,"",x)) return; sub(/^[^\/@]*@/,"",x); sub(/\/.*/,"",x); if(x=="" || x ~ /[$%{]/) return
    if(u !~ /^balancer:/ && x !~ /:[0-9]+$/) x=x ":" (u ~ /^(https|wss|h2):/?443:fcgi?8000:u ~ /^ajp:/?8009:u ~ /^scgi:/?4000:80) }
  Ps[cur]=Ps[cur] (fcgi?"fastcgi_pass ":u ~ /^unix:/?"proxy_pass ":"proxy_pass http://") x "\n"; if(fcgi) Pf[cur]=1; if(p=="/" || p ~ /^\^\/?(\(?[.][*]\)?)?\$?$/) Pr[cur]=1 }
# run: содержимое файла или развернутого макроса f по порядку, как его исполняет Apache.
function run(f,d,  i,n,s,c,a,k,w,skip,mac,deep,x,z,p,q,maybe,old){ if(d>30){ part(); return } n=N[f]; old=Here; if(f !~ /^use /) Here=f
  for(i=1;i<=n;i++){ s=T[f,i]; c=s; sub(/[ \t>].*/,"",c); c=tolower(c)
    if(mac!=""){ if(c ~ /^<\/macro/ && !--deep){ mac=""; continue } if(c=="<macro") deep++; T["macro " mac,++N["macro " mac]]=s; continue }
    if(skip){ if(maybe && c !~ /^<(\/|if|directory|files|location|limit|require)/){ part(); maybe=0 } if(c ~ /^<\//) skip--; else if(c ~ /^</) skip++; continue }
    if(index(s,"${")){ s=var(s); c=s; sub(/[ \t>].*/,"",c); c=tolower(c) }
    if(c !~ /^<\/?(virtualhost|if)/) Uses[cur,Here]
    if(KEEP && c !~ /^(<\/?(virtualhost|macro|if(module|define|file|version|directive|section)|perl)|include.*|define|undefine|loadmodule|use|undefmacro|.*log|listen|server.*|sslcert.*)$/) Kp[cur,++Kn[cur]]=s
    a=substr(s,length(c)+1)
    if(c ~ /^<\//){ c=substr(c,3); if(c=="virtualhost") cur=0; else if(c !~ /^if(module|define|file|version)$/ && in_){ in_--; if(c=="proxy") bal=""; if(c ~ /^location/) loc="" } continue }
    if(c ~ /^</){ c=substr(c,2); x=0; for(k=length(a);k>0;k--) if(substr(a,k,1)==">"){ x=k; break } if(x) a=substr(a,1,x-1)
      if(c ~ /^if(module|define|file|version)$/){ if(!cond(c,a)) skip=1; continue }
      # Знает ли Apache такую директиву, не видно. Это важно, только если внутри есть что-то о сайтах.
      if(c ~ /^(ifdirective|ifsection|perl)$/){ skip=1; maybe=(c!="perl"); if(!maybe) part(); continue }
      if(c=="macro"){ k=words(a,w); mac=tolower(w[1]); deep=1; N["macro " mac]=0; Mp[mac]=k-1; for(x=2;x<=k;x++) Mv[mac,x-1]=w[x]; continue }
      if(c=="virtualhost"){ cur=++b; An[b]=k=words(a,w); for(x=1;x<=k;x++) addr(b,x,tolower(w[x])); continue }
      in_++; k=words(a,w); if(c ~ /^location/) loc=(w[1]=="~"?w[2]:w[1]); if(c=="proxy" && w[1] ~ /^balancer:/){ bal=substr(w[1],12); sub(/\/.*/,"",bal) } continue }
    k=words(a,w); for(x=k+1;x<=4;x++) w[x]=""
    if(c=="include" || c=="includeoptional"){ if(index(w[1],"${")){ if(!ENVOK) part(); continue } p=full(w[1]); while(p ~ /[^\/]\/$/) p=substr(p,1,length(p)-1); if(!(p in Inc)){ need("inc",p); continue }
      if(p in Closed) part(1); for(x=1;x<=Inc[p];x++){ z=Inf[p,x]; if(z in Closed || !(z in Seen_)) part(1); else run(z,d+1) } }
    else if(c=="define") D[w[1]]=w[2]
    else if(c=="undefine") delete D[w[1]]
    else if(c=="loadmodule") module(w[1],w[2])
    else if(c=="serverroot"){ ROOT=w[1]; sub(/\/+$/,"",ROOT) }
    else if(c=="undefmacro") delete Mp[tolower(w[1])]
    else if(c=="use"){ x=tolower(w[1]); if(!(x in Mp)) part(); else run(use(x,w),d+1) }
    else if(c=="listen"){ x=w[1]; sub(/^.*:/,"",x); if(!(x in Lp)){ Lp[x]; Lo[++ln]=x } }
    else if(c=="proxypass"){ if(loc!="") pass(w[1],loc); else pass(w[2],w[1]) }
    else if(c=="proxypassmatch"){ if(loc!="") pass(w[1],""); else pass(w[2],w[1]) }
    else if(c=="sethandler"){ if(w[1] ~ /^proxy:/) pass(substr(w[1],7),"") }
    else if(c=="balancermember"){ if(w[1] ~ /^balancer:/){ x=substr(w[1],12); sub(/\/.*/,"",x); z=w[2] } else { x=bal; z=w[1] } if(x!=""){ q=Ps[cur]; p=Pf[cur]; Ps[cur]=""; pass(z,""); z=Ps[cur]; Ps[cur]=q; Pf[cur]=p; sub(/^[a-z_]* (http:\/\/)?/,"",z); sub(/\n$/,"",z); if(z!="") Up[x]=Up[x] " " z } }
    else if(c=="rewriterule"){ if(w[3] ~ /[[,]P[],]/ || w[3] ~ /[[,]proxy[],]/) pass(w[2],w[1]); else if(!in_ && !fwd && w[1] ~ /^\^?\/?(\(\.\*\)|\.\*)?\$?$/ && w[2] ~ /^https:/) Bq[cur]=1; fwd=0 }
    else if(c=="rewritecond"){ if(tolower(w[1]) ~ /http:/) fwd=1 } # за чужим https перенаправления не будет
    else if(c=="proxyerroroverride") Po[cur]=tolower(w[1])
    else if(c=="errordocument"){ if(w[1]==CODE && w[2] ~ /^\// && w[2] !~ /[.](s?html?|txt)$/) Ed[cur]=w[2] }
    else if(c=="loglevel"){ for(x=1;x<=k;x++) if(tolower(w[x]) ~ /^((core|proxy|proxy_fcgi|proxy_http|authz_core|php)(_module)?:|mod_(proxy|proxy_fcgi|proxy_http|authz_core|php)[.]c:)?(crit|alert|emerg)$/) Lv[cur]="crit"; else if(!in_ && w[x] !~ /:/) Lv[cur]=tolower(w[x]) }
    else if(in_) continue
    else if(c=="servername"){ x=tolower(w[1]); sub(/^[a-z]+:\/\//,"",x); sub(/:[0-9]*$/,"",x); Sn[cur]=x }
    else if(c=="serveralias"){ if(cur) for(x=1;x<=k;x++) Sa[cur]=Sa[cur] " " tolower(w[x]) }
    else if(c=="documentroot") Dr[cur]=full(w[1])
    else if(c=="errorlog") El[cur]=w[1]
    else if(c=="errorlogformat") Ef[cur]=1
    else if(c=="customlog" || c=="globallog"){ z=(c=="globallog"?"g":cur); La[z,++Ln[z]]=w[1]; Lf[z,Ln[z]]=w[2]; Lc[z,Ln[z]]=(w[3]!="") }
    else if(c=="transferlog"){ La[cur,++Ln[cur]]=w[1]; Lf[cur,Ln[cur]]="\003"; Lc[cur,Ln[cur]]=0 }
    else if(c=="logformat"){ if(k>1) F[cur,w[2]]=w[1]; else F[cur,"\003"]=w[1] }
    else if(c=="bufferedlogs"){ if(tolower(w[1])=="on") soft=1 }
    else if(c=="hostnamelookups") Hl[cur]=tolower(w[1])
    else if(c=="usecanonicalname") Uc[cur]=tolower(w[1])
    else if(c=="redirect"){ if(k==2){ w[3]=w[2]; w[2]=w[1] } if(w[2]=="/" && w[3] ~ /^https:/) Bq[cur]=1 }
    else if(c=="redirectpermanent" || c=="redirecttemp"){ if(w[1]=="/" && w[2] ~ /^https:/) Bq[cur]=1 }
    else if(c=="redirectmatch"){ z=w[k-1]; if(z ~ /^\^?\/?(\(\.\*\)|\.\*)?\$?$/ && w[k] ~ /^https:/) Bq[cur]=1 }
    else if(c=="sslcertificatefile") Ct[cur]=Ct[cur] "ssl_certificate " full(w[1]) "\n" } Here=old }
# use: тело макроса m с подставленными значениями. Из двух имен параметров, подходящих в одном месте, берется длинное.
function use(m,w,  key,i,j,s,o,p,at,best){ key="use " (++uses); N[key]=N["macro " m]
  for(i=1;i<=N[key];i++){ s=T["macro " m,i]; o=""; for(;;){ best=0; for(j=1;j<=Mp[m];j++){ p=index(s,Mv[m,j]); if(p && (!best || p<at || p==at && length(Mv[m,j])>length(Mv[m,best]))){ best=j; at=p } }
      if(!best) break; o=o substr(s,1,at-1) w[best+1]; s=substr(s,at+length(Mv[m,best])) } T[key,i]=o s } return key }
function addr(i,k,x,  h,p){ p="*"; h=x; if(match(x,/\]:[^:]*$/)){ p=substr(x,RSTART+2); h=substr(x,1,RSTART) } else if(x !~ /^\[/ && match(x,/:[^:]*$/)){ p=substr(x,RSTART+1); h=substr(x,1,RSTART-1) }
  gsub(/[][]/,"",h); if(h=="_default_" || h=="*") h="*"; Ah[i,k]=h; Ap[i,k]=p }
# known: адреса, на которые указывает имя в VirtualHost. Apache узнает их при запуске, мы - сейчас. DNS промолчал - в выборе блока не уверены.
function known(h){ if(h=="*" || h ~ /^[0-9.]+$/ || h ~ /:/) return h; if(!(("n",h) in Host)){ need("host",h); return "" } if(mute && Host["n",h]=="") vague=1; return Host["n",h] }
function tier(i,A,P,  k,h,best,t){ best=0; for(k=1;k<=An[i];k++){ if(Ap[i,k]!="*" && Ap[i,k]!=P) continue; h=known(Ah[i,k]); t=(h=="*"?3:index(" " h " "," " A " ")?1:0); if(!t) continue; if(Ap[i,k]=="*") t++; if(!best || t<best) best=t } return best }
function nameof(i,  k,h){ if(Sn[i]!="") return Sn[i]; h=""; for(k=1;k<=An[i];k++) if(Ah[i,k]=="*") h="*"
  if(i && h=="*" || !i){ if(Sn[0]!="") return Sn[0]; if(!(("n","self") in Host)){ need("self",""); return "" } return tolower(Host["n","self"]) }
  h=known(Ah[i,1]); sub(/ .*/,"",h); if(h=="") return ""; if(!(("r",h) in Host)){ need("rdns",h); return "" } return Host["r",h]!=""?tolower(Host["r",h]):"bogus_host_without_reverse_dns" }
function glob(p,s,  c){ while(p!=""){ c=substr(p,1,1); if(c=="*"){ while(substr(p,1,1)=="*") p=substr(p,2); if(p=="") return 1; for(;;){ if(glob(p,s)) return 1; if(s=="") return 0; s=substr(s,2) } }
    if(s=="" || c!="?" && c!=substr(s,1,1)) return 0; p=substr(p,2); s=substr(s,2) } return s=="" }
# class: подходит ли блоку имя сайта: 2 - точно, 1 - по маске.
function class(i,  w,k,j,r){ if(nameof(i)==H) return 2; r=0; k=split(Sa[i],w," "); for(j=1;j<=k;j++){ if(w[j]==H) return 2; if(w[j] ~ /[*?]/ && glob(w[j],H)) r=1 } return r }
# choose: кто ответит на соединение с адресом A и портом P. Группа одна, самая точная; в ней первый с подходящим именем, потом
# тот, у кого это имя стоит вместо адреса в VirtualHost, иначе просто первый.
function choose(A,P,  i,k,t,best,first){ best=9; for(i=1;i<=b;i++){ t=tier(i,A,P); if(t && t<best) best=t } first=0; Cc=0
  if(best<9) for(i=1;i<=b;i++) if(tier(i,A,P)==best){ if(!first) first=i; if(Cc=class(i)) return i }
  if(best<9) for(i=1;i<=b;i++) if(tier(i,A,P)==best) for(k=1;k<=An[i];k++) if(tolower(Ah[i,k])==H && (Ap[i,k]=="*" || Ap[i,k]==P)){ Cc=2; return i }
  if(!first) Cc=(nameof(0)==H?2:0); return first }
# ask: то же, когда местный адрес соединения неизвестен. Если по имени подходят разные блоки, ответа нет.
function ask(P,  k,q,j,i){ Bb=-1; Bc=0; for(j=1;j<=la;j++){ i=choose(LA[j],P); if(Bb>=0 && i!=Bb){ if(Cc && Bc || !Cc && !Bc) dim=1; else vague=1 } if(Bb<0 || Cc && !Bc){ Bb=i; Bc=Cc } } return Bb }
# one: переменная журнала Apache словами nginx. Свои имена у того, чего в nginx нет.
function one(c,a,c_,old,m,  x){ x=tolower(a); if(c_) return "maybe"
  if(c=="h") return Hl[Hl[m]!=""?m:0] ~ /^(on|double)$/?"remote_host":"remote_addr"; if(c=="a") return a==""?"remote_addr":"peer"
  if(c=="r") return "request"; if(c=="s") return old?"connection":"status"; if(c=="m") return "request_method"; if(c=="H") return "server_protocol"
  if(c=="U") return "apache_path"; if(c=="q") return "args"; if(c=="u") return "remote_user"; if(c=="v" || c=="V" && Uc[Uc[m]!=""?m:0]=="on") return vh?"apache_vhost":"connection"; if(c=="V") return "host"
  if(c=="b" || c=="B") return "body_bytes_sent"; if(c=="O") return "apache_out"; if(c=="l") return ("ident_module" in Mod)?"ident":"pipe"
  if(c=="D" || c=="T" && x=="us") return "apache_us"; if(c=="T" && x ~ /^m?s?$/) return x=="ms"?"apache_ms":"apache_s"
  if(c ~ /^[AIkLPpSTX]$/) return "connection"; if(c=="i") return x=="user-agent"?"http_user_agent":"http_" under(x); if(c=="x" && x ~ /^ssl_(protocol|cipher)$/) return "pipe"
  if(c=="t"){ sub(/^(begin|end):/,"",a); if(a=="%d/%b/%Y:%H:%M:%S %z") return "time_local"; if(a=="%FT%T%z" || a=="%Y-%m-%dT%H:%M:%S%z") return "time_iso8601"; if(a=="sec" || a=="%s") return "sec"; if(a ~ /^(msec|usec)(_frac)?$/) return a; return "when" }
  return "apache_" under(tolower(c) "_" x) }
function under(x){ gsub(/[^A-Za-z0-9]/,"_",x); return x }
# translate: LogFormat - в строку log_format, по которой outages разбирает журнал.
function translate(f,m,  o,c,i,c_,a,old,last){ if(f=="?" || index(f,"$")) return "?"; o=""
  while(f!=""){ c=substr(f,1,1); if(c=="\\"){ c=substr(f,2,1); if(c=="n") return "?"; if(c=="t"){ o=o " "; f=substr(f,3) } else if(c=="\\"){ o=o c; f=substr(f,3) } else { o=o "\\"; f=substr(f,2) } continue }
    if(c!="%"){ i=match(f,/[%\\]/)?RSTART:length(f)+1; o=o substr(f,1,i-1); f=substr(f,i); continue }
    c_=0; a=""; last=0; f=substr(f,2); if(substr(f,1,1)=="%"){ o=o "%"; f=substr(f,2); continue }
    for(;;){ c=substr(f,1,1); if(c ~ /[0-9,!]/) c_=1; else if(c==">") last=1; else if(c=="{"){ i=index(f,"}"); if(!i) return "?"; a=substr(f,2,i-2); f=substr(f,i) } else if(c!="<") break; f=substr(f,2) }
    f=substr(f,2); if(c=="^"){ c=c substr(f,1,2); f=substr(f,3) } if(c=="") return "?"
    i="${" one(c,a,c_,c=="s" && !last && twice,m) "}"; o=o (c=="t" && a==""?"[${time_local}]":i) }
  o=rep(o,"${apache_path}${args}","${apache_path}"); return rep(rep(o,"${sec}.${msec_frac}","${msec}"),"${sec}.${usec_frac}","${msec}") }
function format(m,n,  f){ f=((m,n) in F)?F[m,n]:((0,n) in F)?F[0,n]:n=="\003" || n=="clf"?"%h %l %u %t \"%r\" %>s %b":n ~ /%/?n:"?"; twice=(f ~ /%[^ %]*>s/); return translate(f,m) }
# place: где лежит журнал. Пусто - читать нечего, и почему, сказано в Miss.
function place(x,  w,k,i,p,prog){ Miss=""; if(index(x,"${")){ part(); Miss="special"; return "" } if(x !~ /^[|]/ && x ~ /[ \t]/){ Miss="partly"; return "" } if(x !~ /^[|]/) return x ~ /^syslog(:|$)/?"syslog:":full(x)
  sub(/^[|]+[$]?/,"",x); k=words(x,w); for(i=1;i<=k;i++){ if(prog=="" ){ if(w[i] ~ /(^|\/)(rotatelogs|cronolog)[^\/]*$/) prog=w[i]; else if(w[i] !~ /^(exec|\/.*)$/) break; continue }
    if(w[i] ~ /^-/){ if(w[i]=="-n"){ prog=""; break } if(w[i] ~ /^-[LpSPHdx]$/) i++; continue } p=w[i]; break }
  if(prog=="" || p !~ /^\// ){ Miss="special"; return "" } if(p !~ /%/){ if(prog ~ /cronolog/) return p; p=p ".*" } else gsub(/%[A-Za-z]/,"*",p); gsub(/[*]+/,"*",p)
  if(!(p in New)){ need("new",p); return "" } if(New[p]==""){ Miss="none"; return "" } return New[p] }
function logs(i,  j,z,s){ s=""; z=Ln[i]?i:0; for(j=1;j<=Ln[z];j++) s=s z SUBSEP j "\n"; for(j=1;j<=Ln["g"];j++) s=s "g" SUBSEP j "\n"; return s }
function writes(i,x,  q,k,j){ k=split(logs(i),q,"\n"); for(j=1;j<k;j++) if(same(La[q[j]],x)) return 1; return 0 }
function home(i,  x){ x=Dr[i]!=""?Dr[i]:Dr[0]; return x ~ /^\// && !index(x,"${")?x:"" }
function errlog(i){ return El[i]!=""?El[i]:El[0]!=""?El[0]:"logs/error_log" }
function out(l){ if(l!="" && !O[l]++) print l }
function list(s,  w,k,i){ k=split(s,w,"\n"); for(i=1;i<k;i++) out(w[i]) }
# same: один ли это файл. В RHEL logs/ - ссылка на /var/log/httpd, поэтому одинаковые имена сверяем по настоящей папке.
function same(x,y,  p,q){ if(x==y) return 1; if(x ~ /^[|]/ || y ~ /^[|]/) return 0; x=full(x); y=full(y); if(x==y) return 1; p=x; q=y; sub(/^.*\//,"",p); sub(/^.*\//,"",q); if(p!=q) return 0
  sub(/\/[^\/]*$/,"",x); sub(/\/[^\/]*$/,"",y); if(!(x in Real)) need("real",x); if(!(y in Real)) need("real",y); return (x in Real) && Real[x]!="" && Real[x]==Real[y] }
# lone: порт, который слушают, а блока для любого адреса на нем нет: там отвечает основной сервер.
function lone(  i,k,p,ok){ for(p in Lp){ ok=0; for(i=1;i<=b;i++) for(k=1;k<=An[i];k++) if(Ah[i,k]=="*" && (Ap[i,k]=="*" || Ap[i,k]==p)) ok=1; if(!ok) return 1 } return 0 }
BEGIN{ cur=0; b=0; Mod["core_module"]; Mod["http_module"]; Mod["so_module"]; Mod["log_config_module"]
  k=split(CMD,w," "); for(i=2;i<=k;i++){ if(w[i]=="-D") D[w[++i]]=""; else if(w[i] ~ /^-D./) D[substr(w[i],3)]=""; else if(w[i]=="-c" || w[i]=="-C") part() } }
/^\001/{ k=index($0," "); c=k?substr($0,2,k-2):substr($0,2); v=k?substr($0,k+1):""; if(c!="closed"){ inc=""; src=""; fresh=""; real="" }
  if(c=="env"){ k=index(v,"="); Env[substr(v,1,k-1)]=substr(v,k+1) }
  else if(c=="static"){ x=v; Mod[x]; sub(/^mod_/,"",x); sub(/[.]c$/,"",x); if(x ~ /^(event|worker|prefork)$/) x="mpm_" x; if(x=="http_core") x="http"; Mod[x "_module"] }
  else if(c=="version") Ver=v
  else if(c=="inc"){ inc=v; Inc[v]=0 } else if(c=="closed") Closed[v]
  else if(c=="file"){ if(!(v in Seen_)){ src=v; Seen_[v]; N[v]=0 } }
  else if(c=="has"){ k=substr(v,3); if(!(k in Has)) Has[k]=substr(v,1,1)+0 }
  else if(c=="host" || c=="rdns"){ k=index(v," "); Host[c=="host"?"n":"r",substr(v,1,k-1)]=substr(v,k+1) }
  else if(c=="new"){ fresh=v; New[v]="" } else if(c=="real"){ real=v; Real[v]="" } else if(c=="mute") mute=1; else if(c=="broken") part()
  next }
inc!=""{ if($0!="") Inf[inc,++Inc[inc]]=$0; next }
src!=""{ T[src,++N[src]]=$0; next }
fresh!=""{ New[fresh]=$0; next }
real!=""{ Real[real]=$0; next }
END{ if(!(MAIN in Inc)){ need("inc",MAIN); exit } for(x in Inc) for(i=1;i<=Inc[x];i++) if(!(Inf[x,i] in Seen_) && !(Inf[x,i] in Closed)){ Seen_[Inf[x,i]]; N[Inf[x,i]]=0 } # пустой файл awk не показывает
  if(MAIN in Closed || !Inc[MAIN]){ print "+how part"; print "+why denied"; exit } run(MAIN,0); if(needs) exit
  if(!ln){ for(i=1;i<=b;i++) for(k=1;k<=An[i];k++) if(!(Ap[i,k] in Lp) && Ap[i,k]!="*"){ Lp[Ap[i,k]]; Lo[++ln]=Ap[i,k] } part() }
  # Адрес, на который пришел запрос, за NAT не виден: тогда годится любой свой, кроме мостов docker.
  k=split(IPS,w," "); la=0; for(i=1;i<=k;i++) if(w[i]==AT){ LA[la=1]=AT } if(!la){ for(i=1;i<=k;i++) if((AT=="" || (w[i] ~ /:/)==(AT ~ /:/)) && w[i] !~ /^172\.(1[7-9]|2[0-9]|3[01])\.[0-9]+\.1$/) LA[++la]=w[i]; if(HELD || !(443 in Lp) || !la) LA[++la]="127.0.0.1" }
  any=(443 in Lp); m=-1; c=0; front=0; also=-1; if(any){ m=ask(443); c=Bc }
  # Сайт бывает только на 80: тогда https за него принимает кто-то впереди, и имя важнее блока по умолчанию. Блок, который
  # лишь отправляет на https, сайтом не считается.
  if(!c && !(any && NET)){ pq=-1; for(i=0;i<=ln;i++){ p=i?Lo[i]:80; if(!(p in Lp) || p==443 || i && p==80) continue; k=ask(p); if(Bc>c && !Bq[k]){ if(any && also<0) also=m; m=k; c=Bc; front=any } else if(!any){ if(Bc>pc){ pq=k; pc=Bc } else if(m<0) m=k } }
    if(!c && pq>=0){ m=pq; c=pc } }
  if(needs) exit; if(m<0) m=0
  if(dim || c && Part && (Hole<m || !m)){ print "+how part"; if(Shut) print "+why denied"; exit }
  print "+how " (Part || vague?"part":"files"); if(Shut) print "+why denied"; out("block " (front?"plain":c==2?"exact":c?"wild":"default") (!c && Sn[m]==""?" unnamed":"")); vn=nameof(m); if(needs) exit
  out("name " (vn==""?"_":vn)); k=split(Sa[m],w," "); for(i=1;i<=k && i<=30;i++) if(w[i] !~ /[|]/) out("name " w[i]); if(also>=0) out("also " (Sn[also]==""?"_":Sn[also]))
  at=home(m); if(at!="") out("root " at)
  # Соседи: чьи еще строки попадают в журнал. Блок, который только отправляет на https, и блок с тем же сайтом - не соседи.
  live=lone(); vh=(vn!=""); for(i=0;i<=b;i++) if(i!=m && (i || live) && !Bq[i] && !class(i)){ near[i]; if(nameof(i)==vn) vh=0 }
  k=split(logs(m),q,"\n"); if(k<2) out("access_log off")
  for(j=1;j<k;j++){ x=La[q[j]]; p=place(x); if(p==""){ if(Miss!="") print "+src журнал запросов|" Miss; continue } if(p=="syslog:"){ out("access_log syslog:"); continue }
    f=Lf[q[j]]; out("access_log " p " " (f ~ /^[A-Za-z0-9_.-]+$/ && f!="soft"?f:"own") (soft || Lc[q[j]]?" soft":"")); out("format " p " " format(m,f)); z=0; web=any && !front
    for(i=0;i<=b;i++) if(writes(i,x)){ if(i in near) z=1; if(i){ for(h=1;h<=An[i];h++) if(Ap[i,h]!="443") web=0 } else if(live) web=0 }
    if(z) out("common " p); if(web) print "+tls " p }
  if((Po[m]!=""?Po[m]:Po[0])=="on"){ x=Ed[m]!=""?Ed[m]:Ed[0]; sub(/[?#].*/,"",x); if(x!="") print "+page " x; else if(at!="") print "+page ?" at "/.htaccess" }
  if(Ef[m] || Ef[0]) print "+src журнал ошибок|format"; else { x=errlog(m); p=place(x); if(p=="" && Miss!="") print "+src журнал ошибок|" Miss; if(p!=""){ out("error_log " p " " (Lv[m]!=""?Lv[m]:Lv[0]!=""?Lv[0]:"warn"))
    for(i=0;i<=b;i++) if((i in near) && same(errlog(i),x)){ print "+mixed " p; break } }
    if(!same(errlog(0),x)){ p=place(errlog(0)); if(p ~ /^\//) print "+main " p } }
  if(needs) exit; list(Ct[m]!=""?Ct[m]:Ct[0])
  # Чужую ошибку в общем журнале от своей отличают папка сайта и адрес приложения, если соседи их не делят.
  for(i in near){ x=home(i); if(at!="" && index(x "/",at "/")==1) print "+nest " x } k=split(Ps[m] Ps[0],w,"\n"); for(j=1;j<k;j++){ z=1; for(i in near) if(index("\n" Ps[i] Ps[0],"\n" w[j] "\n")) z=0; x=w[j]; sub(/^[a-z_]* (http:\/\/)?/,"",x); if(z) print "+solo " x }
  if("mpm_prefork_module" in Mod) print "+mpm prefork"; else if(("mpm_event_module" in Mod) || ("mpm_worker_module" in Mod)) print "+mpm threads"
  list(Ps[m]); if(m && !Pr[m] && !(Pf[m] && Pf[0])) list(Ps[0]); for(x in Up) out("up " x Up[x])
  if(KEEP){ for(x in Mod) print "+set mod " x; print "+set root " at; print "+set vhost " (m>0); if(any && !front) print "+set tls on"; x=(Lv[m]!=""?Lv[m]:Lv[0]); if(x ~ /^(info|debug|trace)/) print "+set loud " x
    for(k=1;k<=Kn[0];k++) print "+set cfg 0 " Kp[0,k]; if(m) for(k=1;k<=Kn[m];k++) print "+set cfg 1 " Kp[m,k]; for(x in Seen_) if(((0,x) in Uses) || ((m,x) in Uses)) print "+read " x; print "+life " place(errlog(0)) } }'; }

# apache_conf: дерево настроек читаем сами. Из программ Apache на диск точно не пишут только -v и -l, остальные ключи звать нельзя.
apache_conf() {
  # Путь запроса по настройке нужен, когда страницы нет и когда смотрим, кто собирает медленную.
  ASKED=; case $CODE in 403|404|410) ASKED=1;; esac; WAY=${ASKED:-${WATCH:+1}}
  key() { printf '%s\n' "$CMD" | sed -n "s/.* -$1 *\([^ ]*\).*/\1/p"; }
  B=$BIN; [ -n "$B" ] || for x in /usr/sbin/apache2 /usr/sbin/httpd /usr/local/apache2/bin/httpd; do [ -x $x ] && { B=$x; break; }; done
  D=$(key d); f=$(key f); case $f in ''|/*) ;; *) f="+$f";; esac; CONF=; HOW=none; N=
  case $B in */sbin/apache2) x='/etc/apache2|apache2.conf';; /usr/sbin/httpd) x='/etc/httpd|conf/httpd.conf /etc/apache2|conf/httpd.conf /etc/apache2|httpd.conf';; */bin/httpd|*/sbin/httpd) x="${B%/*bin/httpd}|conf/httpd.conf";; *) x='/etc/apache2|apache2.conf /etc/httpd|conf/httpd.conf';; esac
  for x in $x; do RT=${D:-${x%|*}}; c=${f:-$RT/${x#*|}}; case $c in +*) c="$RT/${c#+}";; esac; if [ -f "$c" ] || $S test -f "$c" 2>/dev/null; then CONF=$c; break; fi; done
  [ -n "$CONF" ] || return 0
  # Переменные вроде APACHE_LOG_DIR видны у самого процесса. Без root остается envvars, а это скрипт: понимаем в нем только простое.
  V=$([ -z "$PID" ] || $S cat "/proc/$PID/environ" 2>/dev/null | tr '\000' '\n'); known=1
  if [ -z "$V" ]; then known=; x=; case $RT in /etc/apache2-*) x=-${RT#/etc/apache2-};; esac; V=$({ $S cat "$RT/envvars" || cat "$RT/envvars"; } 2>/dev/null | sed -n "s/^[ 	]*export  *\([A-Za-z_][A-Za-z_0-9]*=\)/\1/p" | sed "s#[\$]SUFFIX#$x#; s#[\$]{SUFFIX}#$x#; s/=\"\(.*\)\"\$/=\1/" | grep -v '[$`]'); fi
  C=$(printf '%s\n' "$V" | grep '^[A-Za-z_][A-Za-z_0-9]*=' | sed "s/^/$(printf '\001')env /"
    [ -z "$B" ] || { $TO "$B" -l 2>/dev/null | sed -n "s/^ *\([a-z_0-9]*\.c\)\$/$(printf '\001')static \1/p"; $TO "$B" -v 2>/dev/null | sed -n "s#.*Apache/\([0-9.]*\).*#$(printf '\001')version \1#p"; })
  MUTE=; held=$(printf '%s\n' "$W" | grep -vE '"(apache2|httpd)"' | grep -c .); n=0
  while :; do n=$((n+1)); O=$(printf '%s\n' "$C" | apache_tree "$held" "$known"); x=$(printf '%s\n' "$O" | grep '^need ')
    [ -n "$x" ] || break
    [ $n -lt 15 ] && [ "$(left)" -gt 8 ] || { O='+how part'; break; }
    C="$C
$(printf '%s\n' "$x" | apache_read)"; case $C in *"$(printf '\001')mute"*) MUTE=1;; esac
  done
  up() { printf '%s\n' "$O" | sed -n "s/^+$1 //p"; }
  HOW=$(up how); HOW=${HOW:-none}; PARTLY=$(up why); PARTLY=${PARTLY:-partly}; N=$(printf '%s\n' "$O" | grep -v '^+')
  up src | sort -u | sed 's/^/src|/'; HTTPS=" $(up tls | tr '\n' ' ')"; INNER=$(up nest); SOLO=" $(up solo | tr '\n' ' ')"; MIXED=" $(up mixed | tr '\n' ' ')"; VHOST=$(printf '%s\n' "$N" | awk '$1=="name"{print $2; exit}')
  # С ProxyErrorOverride ошибку приложения заменяет страница ErrorDocument, и если она сама на PHP, их сообщения не различить.
  DOC=$(up page); case $DOC in '?'*) DOC=$($TO $S sed -n "s/^[[:space:]]*[Ee]rror[Dd]ocument[[:space:]]\{1,\}${CODE}[[:space:]]\{1,\}\(\/[^[:space:]?#]*\).*/\1/p" "${DOC#?}" 2>/dev/null | tail -1);; esac; case $DOC in *.html|*.htm|*.shtml|*.txt) DOC=;; esac
  # О пределе процессов Apache пишет только в основной журнал.
  CORE=$(up main); MPM=$(up mpm); [ -z "$CORE" ] || [ "$(state "$CORE")" != ok ] || N="$N
error_log $CORE warn"
  [ -z "$ASKED" ] || [ "$HOW" = none ] || apache_gone
  [ -z "$WATCH" ] || [ "$HOW" != files ] || apache_goes
  # У PHP бывает свой журнал, тогда в журнале Apache его ошибок нет. Его путь - в пуле, который слушает адрес из настроек.
  L=; for x in /etc/php-fpm.d/*.conf /etc/php/*/fpm/pool.d/*.conf /etc/opt/remi/php*/php-fpm.d/*.conf; do [ ! -f "$x" ] || L="$L $x"; done
  PLOG=; [ -z "$L" ] || for x in $(printf '%s\n' "$N" | sed -n 's/^fastcgi_pass \(unix:\)\{0,1\}//p'); do
    PLOG=$($TO $S awk -v U="$x" '
function done(){ if(on && f ~ /^\//) print f; on=0; f="" } FNR==1{ done(); p="" } { sub(/^[ \t]+/,"") } /^\[/{ done(); p=$0; gsub(/[][ \t]/,"",p) }
/^listen[ \t]*=/{ sub(/^[^=]*=[ \t]*/,""); sub(/[ \t]+$/,""); if($0==U || U ~ /^(127\.|localhost)/ && $0==substr(U,index(U,":")+1)) on=1 }
/^php_(admin_)?value\[error_log\][ \t]*=/{ sub(/^[^=]*=[ \t]*/,""); sub(/[ \t]+$/,""); gsub(/"/,""); f=$0; while(i=index(f,"$pool")) f=substr(f,1,i-1) p substr(f,i+5) } END{ done() }' $L 2>/dev/null | head -1)
    case $([ -z "$PLOG" ] || state "$PLOG") in ok|denied) N="$N
error_log $PLOG warn"; break;; esac; PLOG=; done
}

# Общее начало записи журнала ошибок. В d - время, mod и lvl - кто и насколько серьезно, k - процесс и поток, r - остальное.
AHEAD='function head(l,  h,i,d){ if(!match(l,/^\[[A-Z][a-z][a-z] [A-Z][a-z][a-z] [ 0-9][0-9] [0-9][0-9]:[0-9][0-9]:[0-9][0-9][.0-9]* [0-9][0-9][0-9][0-9]\] \[[a-z0-9_]*:[a-z0-9]+\] \[pid [0-9]+(:tid [0-9]+)?\] /)) return 0
  h=substr(l,1,RLENGTH); r=substr(l,RLENGTH+1); i=index(h,"]"); d=substr(h,6,15) substr(h,i-4,4)
  if(d!=pd){ pd=d; t=civ(substr(d,16,4),(index("JanFebMarAprMayJunJulAugSepOctNovDec",substr(d,1,3))+2)/3,substr(d,5,2))*86400+substr(d,8,2)*3600+substr(d,11,2)*60+substr(d,14,2)-tz(OFF) }
  mod=substr(h,i+3); sub(/\].*/,"",mod); lvl=mod; sub(/:.*/,"",mod); sub(/.*:/,"",lvl); k=h; sub(/.*\[pid /,"",k); sub(/\].*/,"",k); return 1 }'

# apache_faults: журнал ошибок $f со входа - в разные ошибки со счетом. В записи Apache нет ни сайта, ни страницы, зато есть referer: по
# метке в нем узнаем свой запрос. О прошлом метки нет, и чья запись, говорит адрес посетителя: в FALLS - кто и когда получал ошибку.
apache_faults() {
  [ "$f" != "$PLOG" ] || { apache_php; return; }
  what=own; case $MIXED in *" $f "*) what=mixed;; esac; [ "$f" != "$CORE" ] || what=core; soft=0; case "$N" in *" soft"*) soft=1;; esac
  { [ -z "$PAST" ] || printf '%s\n' "$FALLS" | sed -n "s/^[bgno]|/$(printf '\001')&/p"; cat; } | MARK="$MARK" ROOT="$ROOT" INNER="$INNER" SOLO="$SOLO" ONE="$(printf '%s\n' "$N" | sed -n 's/^fastcgi_pass //p' | sort -u | awk '{x=$0} END{if(NR==1) print x}')" $NICE awk -v FROM="$FROM" -v OFF="${NOFF:-$OFF}" -v PAST="${PAST:-0}" -v WINS="$WINS" -v WHAT="$what" -v SOFT="$soft" -v DOC="$DOC" -v FILE="$f" -v GONE="$ASKED" "$CIV$APW$ADD$AHEAD"'
BEGIN{ MARK=ENVIRON["MARK"]; ROOT=ENVIRON["ROOT"]; SOLO=ENVIRON["SOLO"]; ONE=ENVIRON["ONE"]; nn=split(ENVIRON["INNER"],Nest,"\n")
  if(PAST){ MARK=""; nw=split(WINS,W0," "); for(i=1;i<=nw;i++){ split(W0[i],w1,"-"); W2[i]=substr(W0[i],length(w1[1])+length(w1[2])+3); W0[i]=w1[1]; W1[i]=w1[2] } } }
# inside: в записи есть путь из папки этого сайта, но не из папки соседа внутри нее.
function inside(x,  i,j,p){ if(ROOT=="" || ROOT=="/") return 0; while(i=index(x,ROOT "/")){ p=substr(x,i); for(j=1;j<=nn;j++) if(Nest[j]!="" && index(p,Nest[j] "/")==1) break; if(j>nn) return 1; x=substr(p,length(ROOT)+1) } return 0 }
# author: чья это запись о прошлом. 0 - сбой ни при чем, 1 - того, кто тогда получил ошибку, 2 - не понять, 3 и 4 - он же открывал еще и
# страницу или получал отказ вроде 404. О самом Apache это все равно ошибка, а PHP пишет и на хороших страницах.
function author(cl,t,  i,b,a){ if(SOFT || cl=="" || over && t>=over) return 2; if(!(cl in Bad)) return 0
  if((cl,t) in Said){ Hit=Hits[cl,t]; return Said[cl,t] } for(b=t+1;b>=t-300 && !((cl,b) in B);b--); Hit=Hits[cl,t]=b; if(b<t-300) return Said[cl,t]=0
  a=1; for(i=t-10;i<=t+1;i++) if((cl,i) in G) return Said[cl,t]=3; else if((cl,i) in No) a=4; return Said[cl,t]=a }
# put: одна ошибка. u - адрес приложения, raw - вся запись, own - ее вызвал наш запрос. app=2: приложение писало это, когда Apache уже
# отказал сам, то есть собирало страницу ошибки. Без отказа ее выдает имя файла в сообщении.
function put(m,u,t,cl,app,raw,own,  a,i){ if(u!="") u=" -> " u
  if(own && app && !failed && DOC!="" && (index(m," in " ROOT DOC ":") || index(m," in " ROOT DOC " on line "))){ add(m,u,t,0,app); return }
  if(own){ if(app){ if(failed || DOC!="") app=2 } else failed=1; add(m,u,t,app==2 && !failed?2:1,app); return }
  if(WHAT=="mixed" && !inside(raw) && !(u!="" && index(SOLO," " substr(u,index(u,"://")+3) " "))){ blind=1; return }
  if(!PAST){ if(!(ah ~ /^AH0(1630|1797|1276|003[27]|0529|0132|0035|2032)/ || mod=="security2")) add(m,u,t,0,app); return } # чужие отказы чаще всего собирают сканеры
  for(win=nw;win>0;win--) if(W2[win]=="" && t>=W0[win]-10 && t<=W1[win]+10) break; if(!win) return
  a=author(cl,t); if(!a) return; if(a==2 || app && (a==3 || a==4 && m !~ /PHP (Fatal|Parse) error/)){ add(m,u,t,2,app); return }
  # Страница пишет и по нескольку одинаковых строк, поэтому считаем не строки, а соединения.
  i=substr(m,1,200) u; gsub(/[0-9]+/,"N",i); i=win SUBSEP cl SUBSEP (port?port:"b" Hit) SUBSEP i; if(i in Did) return; Did[i]; add(m,u,t,0,app) }
function un(s){ s=rep(s,"\\\\","\001"); s=rep(s,"\\n"," "); s=rep(s,"\\r"," "); s=rep(s,"\\t"," "); s=rep(s,"\\\"","\""); return rep(s,"\001","\\") }
# brief: у длинного сообщения PHP вырезаем середину: файл и строка стоят в конце.
function brief(x,  p){ if(length(x)<=250 || !match(x,/ in \/[^ ]+(:[0-9]+| on line [0-9]+)$/) || RLENGTH>150) return x; p=substr(x,RSTART); return substr(x,1,245-length(p)) "..." p }
# php: сообщения PHP из одной записи. Первое показываем всегда, остальные - только если они о причине. Трассу отрезаем.
function php(x,t,cl,raw,own,  P,i,n,some){ n=split(x,P,/PHP message: /); some=0
  for(i=1;i<=n;i++){ x=P[i]; if(i==1 && n>1){ if(!match(x,/PHP (Fatal|Parse) error/)) continue; x=substr(x,RSTART) } sub(/\\nStack trace:.*/,"",x); sub(/\\n#[0-9]+ .*/,"",x); x=un(x); sub(/ Stack trace:.*/,"",x); sub(/ #[0-9]+ ([\/{\[]|[a-z]+:\/\/).*/,"",x); sub(/[; ]+$/,"",x); if(x=="") continue
    if(!some || x ~ /PHP (Fatal|Parse) error|No space left|SQLSTATE|mysqli|HY000|Redis/){ put(brief("[error] " x),"",t,cl,1,raw,own); some=1 } } }
# where: адрес приложения из записи о соединении.
function where(m,  s){ s=(m ~ /FCGI:/?"fcgi://":"http://"); if(match(m,/Unix domain socket [^ ]+/)) return "fcgi://unix:" substr(m,RSTART+19,RLENGTH-19); if(match(m,/(attempt to connect to|remote server) [^ ]+/)){ m=substr(m,RSTART,RLENGTH); sub(/^.* /,"",m); if(m ~ /:[0-9]+$/) return s m } return "" }
function free(k,cl,own,  n,i,q){ n=split(Wait[k],q,"\001"); for(i=1;i<n;i++) put(q[i],where(q[i]),Wt[k],cl,0,"",own); delete Wait[k] }
/^\001/{ if($0=="\001late"){ late=1; next } split($0,q,"|"); if(q[1]=="\001o"){ if(!over || q[3]<over) over=q[3]+0 } else if(q[1]=="\001b"){ Bad[q[2]]; B[q[2],q[3]] } else if(q[1]=="\001n") No[q[2],q[3]]; else G[q[2],q[3]]; next }
{ if(!head($0)) next; if(!first) first=t; if(t<FROM) next; pre="[" mod ":" lvl "] "; er=""; cl=""; port=0; ah=""; own=(MARK!="" && index($0,MARK)>0)
  # Клиент стоит сразу после кода системной ошибки. Дальше в записи бывает любой текст посетителя.
  if(match(r,/^\((EAI )?-?[0-9]+\)[^:\[]*: /)){ er=substr(r,1,RLENGTH); r=substr(r,RLENGTH+1) }
  if(match(r,/^\[(client|remote) [0-9a-fA-F:.]+\] /)){ cl=substr(r,9,RLENGTH-10); r=substr(r,RLENGTH+1); if(match(cl,/:[0-9]+$/)){ port=substr(cl,RSTART+1)+0; cl=substr(cl,1,RSTART-1) } }
  if(match(r,/^AH[0-9][0-9][0-9][0-9][0-9]: /)) ah=substr(r,1,7)
  if(ah ~ /^AH0(0484|0161|0485|0288|3490|0052)$/){ if(!PAST) add(pre r,"",t,0,0); next } if(WHAT=="core") next
  if(ah=="AH00959") next; if(ah=="AH00957" || ah=="AH02454"){ if(cl==""){ Wait[k]=Wait[k] pre er r "\001"; Wt[k]=t; next } put(pre er r,where(r),t,cl,0,"",own); next }
  if(k in Wait){ free(k,cl,own); if(ah=="AH01079" || ah=="AH01114") next }
  # О файле, которого нет, Apache пишет только при LogLevel info. Чужих таких записей много, а своя называет сам файл.
  if(own && GONE && (ah ~ /^AH001(28|30)$/ || r ~ /^(AH0[0-9]+: )?(stderr from [^ ]*: )?script (\047.*\047 )?not found or unable to stat/)){ sub(/, referer: .*/,"",r); add(pre er un(r),"",t,1,0); next }
  script=(mod=="" || mod ~ /^(php[0-9]*|cgi|cgid|fcgid|wsgi|perl|lsapi|suphp)$/); if(!script && lvl !~ /^(error|crit|alert|emerg)$/) next
  # О самом сайте эти записи не говорят: пароль не подошел, посетитель не дослал запрос или ушел, не дождавшись ответа.
  if(ah ~ /^AH(01617|01618|01631|01095|01097|00127|00128|00244|10244|10159|02311)$/ || ah=="AH01075" && r ~ /passing brigade/ || r ~ /^SSL Library Error: / || script && r ~ /^script \047.*\047 not found or unable to stat/) next
  if(ah=="AH00898" && r ~ /Error reading from remote server/) next
  if((ah=="AH01070" || ah=="AH01075") && (k in Tail) && t-Tail[k]<=1) next
  if(ah=="AH01067" || ah=="AH01070" || r ~ /End of script output before headers/) Tail[k]=t
  # Длинный вывод PHP режется на записи по 8 КБ, следующий кусок пишет тот же поток. Метка есть только в последнем.
  if(ah=="AH01071" && match(r,/Got error \047/)){ long=length($0)>=8000; r=substr(r,RSTART+RLENGTH); if(!sub(/\047(, referer: .*)?$/,"",r)) sub(/, referer: [^,]*$/,"",r); if(k in Part) r=Part[k] r; delete Part[k]; if(long && length(r)<200000){ Part[k]=r; Pt[k]=t; Pc[k]=cl; Pp[k]=port; next } fcgi(r,t,cl,own); next }
  raw=r; if(i=index(r,", referer: ")) r=substr(r,1,i-1)
  if(mod=="security2"){ if(!own || r !~ /ModSecurity: Access denied/) next
    x=match(r,/\[id "[0-9]+"\]/)?" " substr(r,RSTART,RLENGTH):""; i=match(r,/ModSecurity: Access denied with (code [0-9]+|connection close)( \(phase [0-9]\))?/); put(pre substr(r,RSTART,RLENGTH) x,"",t,cl,0,raw,own); next }
  if(mod=="fcgid" && !sub(/^mod_fcgid: stderr: /,"",r)){ if(cl!="") put(pre er un(r),"",t,cl,0,raw,own); next }
  if(mod ~ /^cgid?$/ && ah=="AH01215") sub(/^AH01215: (stderr from [^:]*: )?/,"",r)
  if(script && !(r ~ /^AH/ || r ~ /^End of script output/)){ php(r,t,cl,raw,own); next }
  sub(/ returned by .*/,"",r); if(r ~ /^[^ ]*: Invalid command \047/) r=hide(r); else if(lvl=="alert") gsub(/\047[^\047]*\047/,"\047***\047",r)
  x=where(r); if(x=="" && ah ~ /^AH010(67|75)$/ && ONE!="") x="fcgi://" ONE
  put(pre er un(r),x,t,cl,mod !~ /^(core|http2?|ssl|proxy.*|auth.*|access_compat|autoindex|dir|rewrite|negotiation|alias|headers|mime|reqtimeout|mpm_.*|cache.*|deflate|include|dav.*|session.*|socache.*|log_config|unixd|slotmem.*|status|userdir|vhost_alias|lbmethod.*|setenvif|filter)$/,raw,own) }
# fcgi: что прислало приложение по FastCGI. Кроме сообщений PHP так приходит и ответ самого FPM, что файла нет или его не открыть.
function fcgi(x,t,cl,own){ sub(/\\n$/,"",x); if(x ~ /^Primary script unknown/ && WHAT!="mixed" || x ~ /^Unable to open primary script/){ put("[proxy_fcgi:error] " un(x),"",t,cl,0,x,own); return } php(x,t,cl,x,own) }
END{ ah=""; mod=""; for(k in Wait) free(k,"",0); for(k in Part){ port=Pp[k]; fcgi(Part[k],Pt[k],Pc[k],0) } if(late) print "src|журнал ошибок|timeout"; if(PAST){ print "esince|" first+0; if(blind) print "src|журнал ошибок " FILE "|shared" } sums() }'; }

# apache_php: журнал самого PHP. Ни клиента, ни страницы в нем нет: "наша" здесь 2 - похоже по времени и папке, но не улика.
# Похоже, только если такая запись есть на каждый плохой ответ, без плохих ответов ее не бывает и она не о другой странице из OPENED.
apache_php() {
  P=$(cat); z=$(printf '%s\n' "$P" | sed -n 's/^\[[0-9][^]]* \([A-Za-z_/+-]*[0-9:]*\)\] .*/\1/p' | tail -1); [ -f "/usr/share/zoneinfo/$z" ] || z=
  printf '%s\n' "$P" | ROOT="$ROOT" OPENED="$OPENED $DOC" $NICE awk -v FROM="$FROM" -v NOW="$NOW" -v OFF="$(TZ=$z date +%z)" -v SINCE="${BEGUN:-$((NOW - 30))}" -v FAILS="$FAILS" -v PAST="${PAST:-0}" "$CIV$ADD"'
function rec(x,  t){ if(b=="") return; t=civ(substr(b,9,4),(index("JanFebMarAprMayJunJulAugSepOctNovDec",substr(b,5,3))+2)/3,substr(b,2,2))*86400+substr(b,14,2)*3600+substr(b,17,2)*60+substr(b,20,2)-tz(OFF)
  x=b; sub(/^[^]]*[]] /,"",x); if(PAST || t<FROM || x !~ /^PHP ((Fatal|Parse) error|Warning: .*\(HY000\/)/ || ROOT=="" || !index(x,ROOT "/")) return; sub(/ Stack trace:.*/,"",x); x="[error] " x; m++; Pm[m]=x; Pt[m]=t; Pa[m]=other(x); gsub(/[0-9]+/,"N",x); Pk[m]=x; if(t<NOW-120) return; Pn[x]++; for(t=1;t<=all && !(Pt[m]>=q[t]-1 && Pt[m]<=q[t]+60);t++); if(all && t>all) Odd[x] }
function other(x,  i){ i=index(x," in " ROOT "/"); x=substr(x,i+4+length(ROOT)); return i && match(x,/[.]php/) && (substr(x,1,RSTART+3) in Op) }
BEGIN{ ROOT=ENVIRON["ROOT"]; all=split(FAILS,q," "); i=split(ENVIRON["OPENED"],a," "); while(i) Op[a[i--]] }
/^\[[0-9][0-9]-[A-Z][a-z][a-z]-[0-9][0-9][0-9][0-9] [0-9:]* /{ rec(); b=$0; next } b!="" && length(b)<6000{ b=b " " $0 } END{ rec(); for(i=1;i<=m;i++) add(Pm[i],"",Pt[i],Pt[i]>=SINCE-1 && Pn[Pk[i]]>=all && !(Pk[i] in Odd) && !Pa[i]?2:0,1); sums() }'; }

# apache_emerg: почему Apache не запустился. Причина бывает второй строкой, а о сертификатах - только в журнале ошибок.
apache_emerg() {
  R=$($TO $J -q --no-pager -o short-unix --since "@$FROM" -u "$UNIT" 2>/dev/null | awk "$APW"'{ t=$1; sub(/\..*/,"",t); who=$3; sub(/\[.*/,"",who); sub(/^[^ ]+ [^ ]+ [^ ]+ /,"") } who=="systemd" || who=="systemd:"{ if(/^Starting /){ m=""; open=0 } if(/^(Started|Reloaded) /) m=""; next }
/^(Action .* failed|The Apache error log may have|no listening sockets|AH0001[3-6]:|AH00558:|AH00557:|AH00112:|Usage:|See |Job for )/ || /^[ \t]*$/ || /AH00558:/{ next }
open{ m=m " " $0; open=0; next } m==""{ m=$0; at=t; open=/Syntax error on line [0-9]+ of [^ ]*:$/ } END{ if(m!=""){ gsub(/[|]/," ",m); print "n|" at "|" substr(hide(m),1,240) } }')
  [ -z "$R" ] || { printf '%s\n' "$R"; return; }
  L=; for x in $E; do [ "$x" = "$PLOG" ] || L="$L $x"; done; n=0
  while [ $n -lt 2 ] && [ -z "$R" ]; do n=$((n+1)); T=$(for x in $L; do [ "$(state "$x")" != ok ] || rd "$x" 65536; done)
    R=$(printf '%s\n' "$T" | awk -v OFF="${NOFF:-$OFF}" "$CIV$AHEAD"'head($0) && lvl=="emerg" && r !~ /^AH0(2311|0015|0016|0020)/{ m="[" mod ":emerg] " r; at=t } END{ if(m!="") print "n|" at "|" substr(clean(m),1,240) }')
    L=$(printf '%s\n' "$T" | sed -n 's/.*AH02311: .* See \([^ ]*\) for more information.*/\1/p' | tail -1); [ -n "$L" ] || break
  done; [ -z "$R" ] || printf '%s\n' "$R"
}
