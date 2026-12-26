# Почему страницы нет: какой location ответил и чего не хватает на диске. Строки loc и do пишет разбор настройки nginx.
# trace <адрес>: "loc|чем кончилось|путь или код|root|alias|index|пометки|код под условием|образец".
# Чем: return, internal, try, file, page, php, proxy, "?" - не понять.
trace() { URI="$1" $NICE awk '
# rx: подходит ли адрес под регулярку. Непростую не берем: "?".
function rx(s,ci){ if(s ~ /\(\?[^:<P]/ || s ~ /[{}]/ || s ~ /\\[^dwsWDS.\/_-]/) return "?"
  gsub(/\?P?<[A-Za-z_0-9]+>|\?:/,"",s); gsub(/\\d/,"[0-9]",s); gsub(/\\w/,"[A-Za-z0-9_]",s); gsub(/\\s/,"[ \t]",s); if(s ~ /\\[WDS]/) return "?"
  gsub(/\\\//,"/",s); gsub(/\\-/,"-",s); gsub(/\\_/,"_",s); gsub(/\+\?/,"+",s); gsub(/\*\?/,"*",s); if(s ~ /\?\?/ || s ~ /[+*]\+/) return "?"
  return (ci ? tolower(URI) : URI) ~ (ci ? tolower(s) : s) }
# best: точное совпадение и регулярка решают сразу (sure). Приставка - самая длинная, потом вглубь, потом регулярки этого
# уровня по порядку, если у самой приставки нет ^~. Знак ^~ у вложенной на внешние регулярки не действует.
function best(up,  i,m,l,r,x){ m=0; l=-1
  for(i=1;i<=n;i++) if(P[i]==up){ if(K[i]=="=" && V[i]==URI){ sure=1; return i } if((K[i]=="-" || K[i]=="^~") && index(URI,V[i])==1 && length(V[i])>l){ m=i; l=length(V[i]) } }
  x=0; if(m){ x=best(m); if(x=="?" || sure) return x; if(!x) x=m; if(K[m]=="^~") return x }
  for(i=1;i<=n;i++) if(P[i]==up && K[i] ~ /^~/){ r=rx(V[i],K[i]=="~*"); if(r=="?") return "?"; if(r){ x=best(i); sure=1; return x=="?" ? x : (x?x:i) } }
  return x }
function up(X,m){ while(m && X[m]=="") m=P[m]; return m }
function tell(m,how,arg,  a,r){ a=up(Al,m); r=up(Rt,m); if(how ~ /^(try|file)$/ && Ep[up(Ep,m)] ~ /[.]php$|^@/) how="page"
  print "loc|" how "|" arg "|" Rt[r] "|" (a && a>=r ? Al[a] : "") "|" Ix[up(Ix,m)] "|" (La[up(La,m)]!=""?"a":"") (Le[up(Le,m)]!=""?"e":"") (Tr[m] ~ /[$]uri\//?"d":"") (Pa[m]!="" && Tr[m] ~ / =[0-9]+$/?"s":"") "|" cond "|" (m?(K[m] ~ /^[-@]$/?"":K[m] " ") V[m]:""); exit }
# where: какой файл ищет nginx. У alias от адреса отрезана приставка, а в регулярке от нее зависит подстановка.
function where(m,  a,r){ a=up(Al,m); r=up(Rt,m); if(a && a>=r) return K[a] ~ /^~/ || Al[a] ~ /\$/ ? "" : Al[a] substr(URI,length(V[a])+1); return Rt[r] ~ /\$/ ? "" : Rt[r] URI }
function moved(m,  q,k,i,r){ k=split(Rw[m],q,"\n"); for(i=1;i<k;i++){ r=rx(q[i],0); if(r) return 1 } return 0 }
BEGIN{ URI=ENVIRON["URI"]; gsub(/\/\/+/,"/",URI) }
$1=="loc"{ n=$2+0; P[n]=$3+0; K[n]=$4; x=$0; sub(/^loc [0-9]+ [0-9]+ [^ ]+ /,"",x); V[n]=x; next }
$1=="do"{ m=$2+0; x=$0; sub(/^do [0-9]+ /,"",x); w=x; sub(/ .*/,"",w); sub(/^[^ ]+ ?/,"",x)
  if(w=="if") If[m]=x; else if(w=="return") { if(Re[m]=="") Re[m]=x } else if(w=="internal") In[m]=1; else if(w=="try") Tr[m]=x; else if(w=="pass") Pa[m]=x
  else if(w=="root") Rt[m]=x; else if(w=="alias") Al[m]=x; else if(w=="index") Ix[m]=x; else if(w=="rewrite") Rw[m]=Rw[m] x "\n"; else if(w=="page404") Ep[m]=x; else if(w=="log") La[m]=1; else if(w=="elog") Le[m]=1; }
END{ cond=If[0]; if(Re[0]!="") tell(0,"return",Re[0]); if(moved(0)) tell(0,"?","")
  for(r=1;r<=5;r++){ if(!jump){ sure=0; m=best(0) } jump=0; if(m=="?") tell(0,"?","")
    if(Re[m]!="") tell(m,"return",Re[m]); if(moved(m)) tell(m,"?",""); if(In[m] && r==1) tell(m,"internal",""); if(If[m]!="") cond=If[m]
    if(Tr[m]!=""){ k=split(Tr[m],q," "); x=q[k]
      if(x ~ /^=/){ if(Pa[m]!="") tell(m,Pa[m],where(m)); tell(m,"try",where(m)) }
      if(x ~ /^@/){ m=0; for(i=1;i<=n;i++) if(K[i]=="@" && V[i]==x) m=i; if(!m) tell(0,"?",""); jump=1; continue }
      sub(/\?.*/,"",x); gsub(/\$uri/,URI,x); if(x ~ /\$/ || x !~ /^\//) tell(m,"?",""); URI=x; continue }
    if(Pa[m]!="") tell(m,Pa[m],Pa[m]=="php"?where(m):"")
    tell(m,"file",where(m)) }
  tell(0,"?","") }'; }
is() { $S test "$1" "$2" 2>/dev/null; }
# gone <путь>: первая часть пути, на которой он обрывается. Папка выше закрыта для нас - это не "нет файла", а "не знаю".
gone() { p=; rest=${1#/}
  while [ -n "$rest" ]; do x=${rest%%/*}; case $rest in */*) rest=${rest#*/};; *) rest=;; esac; [ -n "$x" ] || continue; p=$p/$x
    is -e "$p" && continue
    if is -L "$p"; then echo "link|$1|$p|$($S readlink "$p" 2>/dev/null)"; elif is -x "${p%/*}/" || is -f "${p%/*}"; then echo "none|$1|$p"; else echo "denied|$1|${p%/*}"; fi; return
  done; echo "ok|$1"; }
main() { for x in $2; do case $x in */*|*'$'*) ;; *) is -f "$1/$x" && { echo "$x"; return; };; esac; done; }
# look <путь>: что лежит на месте страницы.
look() { g=$(gone "$1"); case $g in ok*) ;; *) echo "$g"; return;; esac
  if is -d "$1"; then echo "dir|$1|$(main "${1%/}" "$INDEX")"; elif is -r "$1"; then echo "ok|$1"; else echo "shut|$1"; fi; }
# born: когда запущен самый старый рабочий процесс веб-сервера. Уходящие не в счет: они доживают со старой настройкой.
born() { for w in /proc/[0-9]*; do { read -r l < "$w/stat"; } 2>/dev/null || continue; case ${l##*) } in ?" $PID "*) grep -q 'shutting down' "$w/cmdline" 2>/dev/null || echo "$l";; esac; done |
  awk -v B="$BOOT" '{ sub(/^.*\) /,""); t=int(B+$20/100); if(!m || t<m) m=t } END{ if(m) print m }'; }
at() { $S stat -c %Z "$1" 2>/dev/null; }
lost() {
  Q=${PAGE%%\?*}; case $Q in *%*) Q=$(printf '%b' "$(printf '%s' "$Q" | awk '{ h="0123456789abcdef"; while(match($0,/%[0-9A-Fa-f][0-9A-Fa-f]/)){ x=tolower(substr($0,RSTART+1,2)); r=r substr($0,1,RSTART-1) sprintf("\\0%03o",(index(h,substr(x,1,1))-1)*16+index(h,substr(x,2,1))-1); $0=substr($0,RSTART+3) } print r $0 }')");; esac
  case $Q in */../*|*/..|*'|'*) return;; esac
  PLAN=$(printf '%s\n' "$N" | grep '^loc \|^do '); INDEX=index.html; R=$ROOT; F=$ROOT$Q
  if [ -n "$PLAN" ]; then
    L=$(printf '%s\n' "$PLAN" | trace "$Q"); part() { printf '%s' "$L" | cut -d'|' -f"$1"; }
    INDEX=$(part 6); INDEX=${INDEX:-index.html}; F=
    # У папки nginx сам открывает ее главную страницу, и отвечает уже другой location.
    case $(part 2)$(part 7) in file*|php*|page*|try*d*) F=$(part 3); case $F in */) x=$(main "${F%/}" "$INDEX"); [ -z "$x" ] || { L=$(printf '%s\n' "$PLAN" | trace "${Q%/}/$x"); F=$(part 3); };; esac;; try*) F=$(part 3);; esac
    R=$(part 4); echo "$L"
  fi
  case $R in /*) ;; *) R=$ROOT;; esac
  if [ -n "$R" ]; then
    R=${R%/}; g=$(gone "$R"); case $g in ok*) if ! is -d "$R"; then g="file|$R"; elif ! { is -r "$R" && is -x "$R"; }; then g="shut|$R"; elif [ -z "$($S ls -A "$R" 2>/dev/null | head -1)" ]; then g="empty|$R"; fi;; esac
    echo "root|$g"
    case $g in ok*) i=$(main "$R" "$INDEX"); echo "index|${i:-none}"
      [ -n "$i" ] || { for d in public web www html htdocs httpdocs public_html dist build out; do i=$(main "$R/$d" "$INDEX index.php index.html"); [ -z "$i" ] || { echo "below|$d/$i"; break; }; done; i=$(main "$R" 'index.php index.html index.htm'); [ -z "$i" ] || echo "other|$i"; }
      for x in "$R/wp-includes:wordpress" "$R/../artisan:laravel" "$R/artisan:laravel" "$R/../symfony.lock:symfony" "$R/bitrix:bitrix"; do is -e "${x%:*}" && { echo "app|${x##*:}"; break; }; done
      is -f "$R/index.html" && $TO $S head -c 65536 "$R/index.html" 2>/dev/null | grep -qE 'id="?(app|root|__next|__nuxt)["> ]' && echo 'app|spa'
      for d in "$R/.." "$R"; do c=$d/bootstrap/cache/routes-v7.php; is -f "$c" && [ -n "$($TO $S find "$d/routes" -maxdepth 1 -name '*.php' -newer "$c" 2>/dev/null | head -1)" ] && echo routes; done;; esac
  fi
  # E - путь, который назвал сам nginx или PHP в ответ на наш запрос.
  E=$(printf '%s\n' "$ER" | Q="$Q" awk -F'|' 'BEGIN{ Q=ENVIRON["Q"] } $1=="e" && $5==1{ if(match($0,/(open|stat|realpath)\(\) "[^"]*" failed \((2|20):/) || match($0,/"[^"]*" is not found \((2|20):/)){ split(substr($0,RSTART,RLENGTH),q,"\""); x=q[2] } else if(match($0,/primary script: [^ ]+ \(/)) x=substr($0,RSTART+16,RLENGTH-18); else next
    # Страницу ошибки nginx тоже ищет на диске, и о ней бывает своя строка.
    if(length(x)>=length(Q) && substr(x,length(x)-length(Q)+1)==Q){ e=x; exit } if(e=="") e=x } END{ if(e!="") print e }')
  [ -z "$F" ] || echo "file|$(look "$F")"
  case $E in /*) echo "err|$(look "$E")"; F=$E;; esac
  g=$(gone "${F:-/}"); case $g in none*) x=${g##*|}; b=${x##*/}; D=${x%/*}
    if is -f "$D"; then echo slash
    elif [ -n "$D" ]; then echo "dep|$(at "$D")|in|$D"
      [ "$x" != "${F%/}" ] || for x in .html .php .htm; do is -f "$D/$b$x" && echo "near|$b$x"; done
      $S ls -A "$D" 2>/dev/null | head -5000 | B="$b" awk 'BEGIN{ b=ENVIRON["B"] } tolower($0)==tolower(b) && $0!=b{ print "case|" $0; exit }'
    fi;; esac
  # Когда менялись файлы сайта. Время файла после rsync и tar бывает старым, поэтому смотрим время записи о нем.
  if [ -n "$R" ]; then
    p=; rest=${R#/}; while [ -n "$rest" ]; do x=${rest%%/*}; case $rest in */*) rest=${rest#*/};; *) rest=;; esac; p=$p/$x; is -L "$p" && echo "dep|$(at "$p")|link|$p"; done
    x=$(at "$R"); [ -z "$x" ] || echo "dep|$x|dir|$R"
    for d in "$R" "$R/.."; do l=$($TO $S tail -n 1 "$d/.git/logs/HEAD" 2>/dev/null | awk '{ if(match($0,/> [0-9]+ [+-][0-9]+\t[a-z]+/)){ x=substr($0,RSTART+2,RLENGTH-2); t=x; sub(/ .*/,"",t); sub(/^.*\t/,"",x); print t "|git " x } }'); [ -z "$l" ] || { echo "dep|$l|"; break; }; done
  fi
  # Настройку поправили, а веб-сервер ее не перечитал: рабочие процессы старше файла.
  f=$(printf '%s\n' "$N" | sed -n 's/^file //p' | head -1)
  if [ -n "$PID" ] && [ -n "$f" ]; then b=$(born); t=$({ at "$f"; $S stat -L -c %Z "$f"; } 2>/dev/null | sort -rn | head -1)
    [ -z "$b" ] || [ -z "$t" ] || echo "conf|$t|$b|$f"
  fi
}
