# Почему страницы нет: какой location ответил и чего не хватает на диске. Строки loc и do пишет разбор настройки nginx.
# trace <адрес> [2 - это внутренний переход]: "loc|чем кончилось|путь или код|root|alias|index|пометки|коды под условием|error_page|образец".
# Чем: return, internal, try, file, page, kept, php, proxy, "?" - не понять.
trace() { URI="$1" $NICE awk -v START="${2:-1}" -v CODE="$CODE" "$PCRE"'
# rx: подходит ли адрес под регулярку; "?" - не понять.
function fits(s,ci){ s=pcre(s); return s=="?" ? s : (ci ? tolower(URI) : URI) ~ (ci ? tolower(s) : s) }
# Без (?!...) и ему подобных под регулярку подходит только больше адресов: не подошел так - не подойдет и с ним.
function rx(s,ci,  r,x){ r=fits(s,ci); if(r!="?") return r
  while(match(s,/[(][?]<?[!=]([^()\\[]|\\.|[(][^()\\[]*[)])*[)]/)){ x=substr(s,1,RSTART-1); s=substr(s,RSTART+RLENGTH); if(s ~ /^[*+?{]/) return r
    s=x s; gsub(/\\./,"",x); if(x ~ /\\$|\[[^]]*$/) return r; if(fits(s,ci)=="0") return 0 } return r }
# best: точное совпадение и регулярка решают сразу (sure). Приставка - самая длинная, потом вглубь, потом регулярки этого
# уровня по порядку, если у самой приставки нет ^~. Знак ^~ у вложенной на внешние регулярки не действует.
function best(up,  i,m,l,r,x){ m=0; l=-1
  for(i=1;i<=n;i++) if(P[i]==up){ if(K[i]=="=" && V[i]==URI){ sure=1; return i } if((K[i]=="-" || K[i]=="^~") && index(URI,V[i])==1 && length(V[i])>l){ m=i; l=length(V[i]) } }
  x=0; if(m){ x=best(m); if(x=="?" || sure) return x; if(!x) x=m; if(K[m]=="^~") return x }
  for(i=1;i<=n;i++) if(P[i]==up && K[i] ~ /^~/){ r=rx(V[i],K[i]=="~*"); if(r=="?") return "?"; if(r){ x=best(i); sure=1; return x=="?" ? x : (x?x:i) } }
  return x }
function up(X,m){ while(m && X[m]=="") m=P[m]; return m }
# tell: error_page со знаком = отдает решение приложению, без него код остается прежним, что бы оно ни ответило.
function tell(m,how,arg,  a,r,e){ a=up(Al,m); r=up(Rt,m); e=Ep[up(Ep,m)]
  if(how ~ /^(try|file)$/ || how=="return" && arg==CODE){ if(e ~ /^=(@|.*[.]php$)/) how="page"; else if(e ~ /^(@|\/index[.]php$)/) how="kept" }
  print "loc|" how "|" arg "|" Rt[r] "|" (a && a>=r ? Al[a] : "") "|" Ix[up(Ix,m)] "|" (La[up(La,m)]!=""?"a":"") (Le[up(Le,m)]!=""?"e":"") (Tr[m] ~ /[$]uri\//?"d":"") (Pa[m]!="" && Tr[m] ~ / =[0-9]+$/?"s":"") "|" cond "|" e "|" (m?(K[m] ~ /^[-@]$/?"":K[m] " ") V[m]:""); exit }
# where: какой файл ищет nginx. У alias от адреса отрезана приставка, а в регулярке от нее зависит подстановка. У PHP после
# имени файла в адресе бывает продолжение: /index.php/catalog.
function where(m,  a,r,u){ a=up(Al,m); r=up(Rt,m); u=URI; if(Pa[m]=="php" && Tr[m] !~ /[$](document_|request_)?uri/ && match(u,/[.]php\//)) u=substr(u,1,RSTART+3)
  if(a && a>=r) return K[a] ~ /^~/ || Al[a] ~ /\$/ ? "" : Al[a] substr(u,length(V[a])+1); return Rt[r] ~ /\$/ ? "" : Rt[r] u }
# moved: сработал ли rewrite из списка. Идем за ним, только если новый адрес назван прямо.
function moved(list,srv,  q,k,i,r,e,x){ k=split(list,q,"\n"); for(i=1;i<k;i++){ split("",e); split(q[i],e," "); r=rx(e[1],0); if(r=="?") return r; if(!r) continue
    x=e[2]; sub(/[?].*/,"",x); if(e[4]!="" || x !~ /^\/[^$]*$/ || e[3] ~ /^(redirect|permanent)$/ || e[3]=="break" && !srv) return "?"; URI=x; return 1 } return 0 }
BEGIN{ URI=ENVIRON["URI"]; gsub(/\/\/+/,"/",URI) }
$1=="loc"{ n=$2+0; P[n]=$3+0; K[n]=$4; x=$0; sub(/^loc [0-9]+ [0-9]+ [^ ]+ /,"",x); V[n]=x; next }
$1=="do"{ m=$2+0; x=$0; sub(/^do [0-9]+ /,"",x); w=x; sub(/ .*/,"",w); sub(/^[^ ]+ ?/,"",x)
  if(w=="if") If[m]=If[m] " " x; else if(w=="return") { if(Re[m]==""){ Re[m]=x; Rb[m]=Rw[m] } } else if(w=="internal") In[m]=1; else if(w=="try") Tr[m]=x; else if(w=="pass") Pa[m]=x
  else if(w=="root") Rt[m]=x; else if(w=="alias") Al[m]=x; else if(w=="index") Ix[m]=x; else if(w=="rewrite") Rw[m]=Rw[m] x "\n"; else if(w=="page404") Ep[m]=x; else if(w=="log") La[m]=1; else if(w=="elog") Le[m]=1; }
END{ cond=If[0]; if(START==1){ x=moved(Rb[0],1); if(x=="?") tell(0,x,""); if(Re[0]!="" && !x) tell(0,"return",Re[0]); if(!x && moved(Rw[0],1)=="?") tell(0,"?","") }
  for(r=START;r<=9;r++){ if(!jump){ sure=0; m=best(0) } jump=0; if(m=="?") tell(0,"?","")
    for(i=m;;i=P[i]){ if(Pa[i]=="other") tell(0,"?",""); if(!i) break }
    if(m){ cond=cond If[m]; x=moved(Rb[m],0); if(x=="?") tell(0,x,""); if(Re[m]!="" && !x) tell(m,"return",Re[m]); if(!x) x=moved(Rw[m],0); if(x=="?") tell(0,x,""); if(In[m] && r==1) tell(m,"internal",""); if(x) continue }
    if(Tr[m]!=""){ k=split(Tr[m],q," "); x=q[k]
      if(x ~ /^=/){ if(Pa[m]!="") tell(m,Pa[m],where(m)); if(k>1 && q[k-1] ~ /^\/[^$]*$/) URI=q[k-1]; tell(m,"try",where(m)) }
      if(x ~ /^@/){ m=0; for(i=1;i<=n;i++) if(K[i]=="@" && V[i]==x) m=i; if(!m) tell(0,"?",""); jump=1; continue }
      sub(/\?.*/,"",x); gsub(/\$uri/,URI,x); if(x ~ /\$/ || x !~ /^\//) tell(m,"?",""); URI=x; continue }
    if(Pa[m]!="") tell(m,Pa[m],Pa[m]=="php"?where(m):"")
    tell(m,"file",where(m)) }
  tell(0,"?","") }'; }
is() { $S test "$1" "$2" 2>/dev/null; }
# gone <путь>: первая часть пути, на которой он обрывается. Папка выше закрыта для нас, в том числе там, куда ведет ссылка, -
# это не "нет файла", а "не знаю".
gone() { p=; rest=${1#/}
  while [ -n "$rest" ]; do x=${rest%%/*}; case $rest in */*) rest=${rest#*/};; *) rest=;; esac; [ -n "$x" ] || continue; p=$p/$x
    is -e "$p" && continue
    if is -L "$p"; then t=$($S readlink "$p" 2>/dev/null); case $t in /*) x=$t;; *) x=${p%/*}/$t;; esac
      [ "${2:-0}" -gt 8 ] && g=denied || g=$(gone "$x" $((${2:-0} + 1))); case $g in none*|link*) echo "link|$1|$p|$t";; *) echo "denied|$1|${x%/*}";; esac
    elif is -x "${p%/*}/" || is -f "${p%/*}"; then echo "none|$1|$p"; else echo "denied|$1|${p%/*}"; fi; return
  done; echo "ok|$1"; }
main() { for x in $2; do case $x in */*|*'$'*) ;; *) is -f "$1/$x" && { echo "$x"; return; };; esac; done; }
# look <путь>: что лежит на месте страницы.
look() { g=$(gone "$1"); case $g in ok*) ;; *) echo "$g"; return;; esac
  if is -d "$1"; then echo "dir|$1|$(main "${1%/}" "$INDEX")"; elif is -r "$1"; then echo "ok|$1"; else echo "shut|$1"; fi; }
# born: когда запущен самый старый рабочий процесс веб-сервера. Уходящие не в счет: они доживают со старой настройкой.
born() { for w in /proc/[0-9]*; do { read -r l < "$w/stat"; } 2>/dev/null || continue; case ${l##*) } in ?" $PID "*) grep -q 'shutting down' "$w/cmdline" 2>/dev/null || echo "$l";; esac; done |
  awk -v B="$BOOT" '{ sub(/^.*\) /,""); t=int(B+$20/100); if(!m || t<m) m=t } END{ if(m) print m }'; }
at() { $S stat -c %Z "$1" 2>/dev/null; }
# decode <адрес>: без %20 и подобного.
decode() { case $1 in *%*) printf '%b' "$(printf '%s' "$1" | awk '{ h="0123456789abcdef"; while(match($0,/%[0-9A-Fa-f][0-9A-Fa-f]/)){ x=tolower(substr($0,RSTART+1,2)); r=r substr($0,1,RSTART-1) sprintf("\\0%03o",(index(h,substr(x,1,1))-1)*16+index(h,substr(x,2,1))-1); $0=substr($0,RSTART+3) } print r $0 }')";; *) printf '%s' "$1";; esac; }
# bytes: буквы не латиницы Apache пишет в журнал как \xd0\xbf.
bytes() { case $1 in *\\x*) printf '%b\n' "$(printf '%s\n' "$1" | awk '{ h="0123456789abcdef"; r=""; while(i=index($0,"\\")){ x=tolower(substr($0,i+1,3)); r=r substr($0,1,i-1); if(x ~ /^x[0-9a-f][0-9a-f]$/){ r=r sprintf("\\0%03o",(index(h,substr(x,2,1))-1)*16+index(h,substr(x,3,1))-1); $0=substr($0,i+4) } else { r=r "\\\\"; $0=substr($0,i+1) } } print r $0 }')";; *) printf '%s\n' "$1";; esac; }
lost() {
  Q=$(decode "${PAGE%%\?*}")
  case $Q in */../*|*/..|*'|'*) return;; esac
  PLAN=$(printf '%s\n' "$N" | grep '^loc \|^do '); INDEX='index.php index.html index.htm'; R=$ROOT; F=$ROOT$Q; EP=
  # Apache и Caddy разобраны раньше, вместе с главной страницей папки: их строка loc уже готова.
  L=$(printf '%s\n' "$N" | grep '^loc|'); if [ -n "$PLAN$L" ]; then
    if [ -n "$L" ]; then PLAN=; printf '%s\n' "$N" | grep '^rule|\|^front|\|^spare|'; else L=$(printf '%s\n' "$PLAN" | trace "$Q"); fi; part() { printf '%s' "$L" | cut -d'|' -f"$1"; }
    INDEX=$(part 6); INDEX=${INDEX:-index.html}; F=
    [ -n "$PLAN" ] || case $(part 2) in return|proxy|'?') ;; *) F=$(part 3);; esac
    # У папки nginx сам открывает ее главную страницу, и отвечает уже другой location.
    [ -z "$PLAN" ] || case $(part 2)$(part 7) in file*|php*|page*|kept*|try*d*) F=$(part 3); case $F in */) x=$(main "${F%/}" "$INDEX"); [ -z "$x" ] || { L=$(printf '%s\n' "$PLAN" | trace "${Q%/}/$x" 2); F=$(part 3); };; esac;; try*) F=$(part 3);; esac
    R=$(part 4); EP=$(part 9); echo "$L"
  fi
  case $R in /*) ;; *) R=$ROOT;; esac
  if [ -n "$R" ]; then
    R=${R%/}; r=${R:-/}; g=$(gone "$r"); case $g in ok*) if ! is -d "$r"; then g="file|$r"; elif ! { is -r "$r" && is -x "$r"; }; then g="shut|$r"; elif [ -z "$($S ls -A "$r" 2>/dev/null | head -1)" ]; then g="empty|$r"; fi;; esac
    echo "root|$g"
    case $g in ok*) i=$(main "$R" "$INDEX"); echo "index|${i:-none}"
      [ -n "$i" ] || { for d in public web www html htdocs httpdocs public_html dist build out; do i=$(main "$R/$d" "$INDEX index.php index.html"); [ -z "$i" ] || { echo "below|$d/$i"; break; }; done; i=$(main "$R" 'index.php index.html index.htm'); [ -z "$i" ] || echo "other|$i"; }
      for x in "$R/wp-includes:wordpress" "$R/../artisan:laravel" "$R/artisan:laravel" "$R/../symfony.lock:symfony" "$R/bitrix:bitrix"; do is -e "${x%:*}" && { echo "app|${x##*:}"; break; }; done
      is -f "$R/index.html" && $TO $S head -c 65536 "$R/index.html" 2>/dev/null | grep -qE 'id="?(app|root|__next|__nuxt)["> ]' && echo 'app|spa'
      for d in "$R/.." "$R"; do c=$d/bootstrap/cache/routes-v7.php; is -f "$c" && [ -n "$($TO $S find "$d/routes" -maxdepth 1 -name '*.php' -newer "$c" 2>/dev/null | head -1)" ] && echo routes; done;; esac
  fi
  # E - путь, который назвал сам nginx или PHP в ответ на наш запрос. Страницу ошибки nginx тоже ищет на диске, и о ней бывает
  # своя строка: это не наша страница.
  E=$(if [ "$WEB" = apache ]; then bytes "$(printf '%s\n' "$ER" | grep '^e|')"; else printf '%s\n' "$ER"; fi | Q="$Q" EP="${EP#=}" awk -F'|' 'BEGIN{ Q=ENVIRON["Q"]; EP=ENVIRON["EP"] } function tail(x,q){ return q!="" && length(x)>=length(q) && substr(x,length(x)-length(q)+1)==q }
    $1=="e" && $5==1{ if(match($0,/(open|stat|realpath)\(\) "[^"]*" failed \((2|20):/) || match($0,/"[^"]*" is not found \((2|20):/)){ split(substr($0,RSTART,RLENGTH),q,"\""); x=q[2] } else if(match($0,/primary script: [^ ]+ \(/)) x=substr($0,RSTART+16,RLENGTH-18)
    else if(match($0,/AH001(28|30): File does not exist: \/|unable to stat: \//)) x=substr($0,RSTART+RLENGTH-1); else if(match($0,/AH01264: stderr from \/[^ ]*: script not/)) x=substr($0,RSTART+21,RLENGTH-33); else if(match($0,/\] script \047\/[^\047]*\047 not found/)) x=substr($0,RSTART+10,RLENGTH-21); else next
    if(tail(x,Q)){ if(!sure) e=x; sure=1 } else if(tail(x,EP) || x ~ /\/(40[0-9x]|error)[.]html?$/) np=x; else if(e=="") e=x } END{ if(np!="") print "nopage|" np; if(e!="") print "e|" e }')
  case $E in nopage*) printf '%s\n' "$E" | head -1;; esac; E=$(printf '%s\n' "$E" | sed -n 's/^e|//p')
  [ -z "$F" ] || echo "file|$(look "$F")"
  case $E in /*) echo "err|$(look "$E")"; F=$E;; esac
  [ -z "$HINTS" ] || printf '%s\n' "$HINTS"
  # Адрес забрал Alias, а файл страницы лежит в папке сайта.
  [ "$WEB" != apache ] || [ -z "$L" ] || [ -z "$F" ] || [ -z "$(part 5)" ] || is -e "$F" || ! is -e "$R$Q" || echo "hidden|$R$Q"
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
  if [ -n "$PID" ] && [ -n "$f" ]; then b=$(printf '%s\n' "$N" | sed -n 's/^born //p'); case $b in *' '*) t=${b#* }; b=${b% *};; *) b=$(born); t=$({ at "$f"; $S stat -L -c %Z "$f"; } 2>/dev/null | sort -rn | head -1);; esac
    [ -z "$b" ] || [ -z "$t" ] || echo "conf|${t%[?]}|${b#[?]}|$f|${t##*[0-9]}"
  fi
}
