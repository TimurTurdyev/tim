# Почему страница медленная. WATCH - текст съемки, SLOW - с какого времени ответ считать медленным, LOOK - сколько секунд смотреть.
# pool <имя> <настройка FPM>: предел процессов и журнал медленных запросов этого пула.
pool() { $S sh -c 'cat "$1"; echo; sed -n "s/^[ \t]*include[ \t]*=[ \t]*//p" "$1" | while read -r p; do for f in $p; do [ -f "$f" ] && { cat "$f"; echo; }; done; done' sh "$2" 2>/dev/null | awk -v P="$1" '
/^[ \t]*([;#]|$)/{ next }
/^[ \t]*\[/{ s=$0; gsub(/[^A-Za-z0-9_.-]/,"",s); next }
s==P && index($0,"="){ k=$0; sub(/=.*/,"",k); gsub(/[ \t]/,"",k); v=substr($0,index($0,"=")+1); sub(/[ \t]+;.*/,"",v); gsub(/^[ \t"]+|[ \t\r"]+$/,"",v); gsub(/\$pool/,P,v); V[k]=v }
END{ print "pool|" P "|" V["pm"] "|" V["pm.max_children"]+0 "|" V["request_slowlog_timeout"] "|" V["slowlog"] }'; }
# stuck <процесс> <с какого времени он занят нашим запросом>: журнал медленных запросов PHP со входа - где PHP застревал.
stuck() { awk -v PID="$1" -v BORN="$2" -v FROM="$FROM" -v OFF="$OFF" "$CIV"'
function put(  k){ if(!t || top=="") return; if(t>=FROM){ n++; if(!first) first=t; k=top "|" (app!=""?app:any); C[k]++; L[k]=t; if(pid==PID && t>=BORN) mine=k } t=0 }
BEGIN{ split("Jan Feb Mar Apr May Jun Jul Aug Sep Oct Nov Dec",a," "); for(i in a) M[a[i]]=i }
/^\[[0-9][0-9]-[A-Z][a-z][a-z]-[0-9][0-9][0-9][0-9] /{ put(); t=civ(substr($1,9,4),M[substr($1,5,3)],substr($1,2,2))*86400+substr($2,1,2)*3600+substr($2,4,2)*60+substr($2,7,2)-tz(OFF); pid=$NF; top=""; app=""; any=""; next }
/^\[0x[0-9a-f]+\] /{ f=clean($2); w=clean($3); if(top==""){ top=f; any=w } if(app=="" && w !~ /\/vendor\// && w ~ /^\//) app=w }
END{ put(); if(!n) exit; print "stuck|" n "|" first; if(mine!="") print "here|" mine; for(i=0;i<3;i++){ b=""; for(k in C) if(b=="" || C[k]>C[b] || C[k]==C[b] && k<b) b=k; if(b=="") break; print "at|" C[b] "|" L[b] "|" b; delete C[b] } }'; }
# watched <секунд>: строка @@ready уходит сразу, по ней tim открывает страницу еще раз. APPS - куда веб-сервер передает запросы сайта.
watched() { printf '%s\n' "$WATCH" | $S ${TO:+timeout $(($1 + 6))} $NICE sh -s "$ME" "$1" "${SLOW:-0}" /proc "$APPS" "$MPM" 2>/dev/null | while IFS= read -r l; do printf '%s\n' "$l"
  case $l in 'watch|'*) B=$(echo "$l" | awk -F'|' -v T="$(date +%s)" '{print T-int($4)}');;
  'fpm|'*) l=${l#fpm|}; pid=${l%%|*}; l=${l#*|}; PL=$(pool "${l%%|*}" "${l#*|}" </dev/null); printf '%s\n' "$PL"
    f=${PL##*|}; case $f in /*) rd "$f" 4194304 </dev/null | stuck "$pid" "$B";; esac;; esac; done; }
