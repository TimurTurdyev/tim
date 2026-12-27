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
# Почему страницы нет (403, 404, 410). Запрос проходит по маршрутам JSON так, как его вел бы Caddy, и на диск awk смотрит его глазами.
# Условие, которого отсюда не видно, считаем и выполненным, и нет: прогонов столько, сколько таких развилок, и ответ есть, если
# всем прогонам с этим кодом он один. Ответ - готовая строка loc для whylost.sh.
CADDY_LOST='
# wipe: path.Clean. tidy - он же, но с косой чертой в конце, если она была.
function wipe(p,  a,b,i,k,n,r){ n=split(p,a,"/"); k=0; for(i=1;i<=n;i++){ if(a[i]=="" || a[i]==".") continue; if(a[i]==".."){ if(k) k--; continue } b[++k]=a[i] }
  r=""; for(i=1;i<=k;i++) r=r "/" b[i]; return r=="" ? "/" : r }
function tidy(p,  r){ if(p=="") return "."; r=wipe(p); if(r!="/" && p ~ /\/$/) r=r "/"; return p ~ /^\// ? r : substr(r,2) }
function join(root,p,  r){ r=wipe(p); root=wipe(root); r=(root=="/" ? r : root (r=="/"?"":r)); return p ~ /.\/$/ && r!="/" ? r "/" : r }
# fill: подстановки, которые известны о нашем запросе. Неизвестная - знак \002.
function fill(s,  r,k,x,a,n){ r=""
  while(match(s,/[{][^{} ]+[}]/)){ k=substr(s,RSTART+1,RLENGTH-2); x="\002"
    if(k=="http.request.uri.path") x=U; else if(k=="http.request.uri") x=U (US==""?"":"?" US); else if(k=="http.request.uri.query") x=US
    else if(k=="http.request.uri.path.file"){ x=U; sub(/^.*\//,"",x) } else if(k=="http.request.uri.path.dir"){ x=U; sub(/[^\/]*$/,"",x) }
    else if(k=="http.request.orig_uri.path") x=U0; else if(k=="http.request.orig_uri") x=U0 (US0==""?"":"?" US0)
    else if(k=="http.request.host") x=SITE; else if(k ~ /^http[.]request[.]host[.]labels[.][0-9]+$/){ n=split(SITE,a,"."); sub(/^.*[.]/,"",k); x=(n-k in a) ? a[n-k] : "" }
    else if(k=="http.request.method") x=Me; else if(k=="http.request.scheme") x="https"
    else if(k=="http.matchers.file.relative") x=Fr; else if(k=="http.error.status_code" && Es!="") x=Es
    else if(k ~ /^http[.]vars[.]/){ k=substr(k,11); x=(k in Va) ? Va[k] : "" }
    r=r substr(s,1,RSTART-1) x; s=substr(s,RSTART+RLENGTH) }
  return r s }
function quote(x,  i,r){ r=""; while(i=index(x,"\047")){ r=r substr(x,1,i-1) "\047\\\047\047"; x=substr(x,i+1) } return "\047" r x "\047" }
function hear(c,  x){ x=""; c | getline x; close(c); sub(/\n.*/,"",x); return x }
# disk: f - файл, d - папка, s и c - то же, но Caddy их не прочесть, n - ничего нет, p - дальше его не пускают, где - в Shut.
# Если смотрим не его глазами (BLIND), закрытое для нас о нем ничего не говорит.
function disk(p,  x){ if(index(p,"\002") || p ~ /[\001-\037]/) return "?"; if(p in Dk) return Dk[p]; if(++looks>60 || ENVIRON["EYES"]=="" || ENVIRON["APART"]!="" && p ~ /^\/(tmp|var\/tmp|home|root|run)(\/|$)/) return "?"
  x=hear(ENVIRON["EYES"] " " quote(p) " 2>/dev/null"); if(x ~ /^l /) x=(hear(ENVIRON["ROOTS"] " " quote(substr(x,3)) " 2>/dev/null")=="y" ? "p " substr(x,3) : "n")
  Shut[p]=(x=="s" || x=="c" ? p : substr(x,3)); x=substr(x,1,1); return Dk[p]=(x=="" || x=="p" && ENVIRON["BLIND"]!="" ? "?" : x) }
function based(r){ r=fill(r); if(r=="" && ("root" in Va)) r=Va["root"]; if(r ~ /^\// || index(r,"\002")) return r; r=(r==""?".":r); return ENVIRON["CWD"]=="" ? "\002" : ENVIRON["CWD"] "/" r }
# guess: условие, которого не проверить. De - какими их считать в этом прогоне.
function guess(e,  k){ k=e SUBSEP U SUBSEP Es; if(k in Gs) return Gs[k]; if(++di>dn){ dn=di; De[di]=1 } return Gs[k]=De[di] }
# modern: новый ли это Caddy. По настройке этого не видно, а с путями на диске 2.11 и 2.6 обходятся по-разному.
function modern(){ if(Era=="") Era=guess("era"); return Era }
# real: строка из JSON, где обратная косая черта что-то значит: V хранит вместо нее "?".
function real(e,  x){ if(!(e in Raw)) return e ? V[e] : ""; x=Raw[e]; gsub(/\\\\/,"\004",x); if(x ~ /\\[a-z]/) return "?"; gsub(/\\/,"",x); gsub(/\004/,"\\",x); return x }
function globbed(w,x,  i,c,r){ if(w !~ /[*?]/) return w==x; r="^"; for(i=1;i<=length(w);i++){ c=substr(w,i,1); r=r (c=="*"?"[^/]*":c=="?"?"[^/]":c ~ /[A-Za-z0-9\/_ -]/?c:c=="^"?"\\^":"[" c "]") } return x ~ (r "$") }
function onpath(w,  x,s,n){ w=tolower(fill(w)); if(w=="*") return 2; if(index(w U,"\002") || w ~ /[%\\[]|\/\//) return 1; x=tolower(tidy(U)); s=w; n=gsub(/[*]/,"",s)
  if(w ~ /[^\001-\177]/ && x ~ /[^\001-\177]/ && w!=x) return 1
  if(n==2 && w ~ /^[*].*[*]$/) return s=="" || index(x,s) ? 2 : 0
  if(n==1 && w ~ /^[*]/) return length(x)>=length(s) && substr(x,length(x)-length(s)+1)==s ? 2 : 0
  if(n==1 && w ~ /[*]$/) return index(x,s)==1 ? 2 : 0
  return globbed(w,x) ? 2 : 0 }
function onregexp(w,x,  ci){ if(index(x,"\002")) return 1; if(ci=(w ~ /^\(\?i\)/)) w=substr(w,5); w=pcre(w); if(w=="?") return 1; return (ci?tolower(x):x) ~ (ci?tolower(w):w) ? 2 : 0 }
# ourhead: такого заголовка tim не шлет. Остальные мог добавить кто-то по дороге.
function ourhead(e,  k,x){ k=tolower(K[e]); if(Hd || k !~ /^(cookie|authorization|upgrade|content-type|origin|x-requested-with|sec-websocket-.*|accept|range|if-.*)$/) return 1; return T[e]=="v" && V[e]=="null" ? 2 : 0 }
function oncode(x){ gsub(/[ ()]/,"",x); if(Es=="") return 1; gsub(/[{]http[.]error[.]status_code[}]/,"C",x)
  if(x ~ /^Cin\[[0-9,]+\]$/) return index("," substr(x,5,length(x)-5) ",","," Es ",") ? 2 : 0; if(x ~ /^C==[0-9]+$/) return substr(x,4)==Es ? 2 : 0
  if(x ~ /^C>=[0-9]+&&C<=[0-9]+$/) return Es+0>=substr(x,4,3)+0 && Es+0<=substr(x,12,3)+0 ? 2 : 0; if(x ~ /^C>=[0-9]+$/) return Es+0>=substr(x,4)+0 ? 2 : 0; return 1 }
function meets(j,  e,q,x,k){ q=0; k=K[j]
  if(k=="host"){ for(e=F[j];e;e=X[e]){ x=hostfit(V[e]); if(x>q) q=x } return q>2 ? 2 : q }
  if(k=="path"){ for(e=F[j];e;e=X[e]){ x=(e in Raw) ? 1 : onpath(V[e]); if(x>q) q=x } return q }
  if(k=="path_regexp") return onregexp(real(kid(j,"pattern")),tidy(U))
  if(k=="method"){ for(e=F[j];e;e=X[e]) if(toupper(V[e])==Me) q=2; return q }
  if(k=="protocol") return V[j]=="https" ? 2 : V[j] ~ /^(http|grpc)$/ ? 0 : 1
  if(k=="query") return US!="" ? 1 : F[j] ? 0 : 2
  if(k=="header" || k=="header_regexp"){ q=2; for(e=F[j];e;e=X[e]){ x=ourhead(e); if(x<q) q=x } return q }
  if(k=="expression") return oncode(T[j]=="o" ? v(j,"expr") : V[j])
  if(k=="not"){ q=2; for(e=F[j];e;e=X[e]){ x=met(e); if(x==2) return 0; if(x!=0) q=1; else if(Fm!="") Nf=Fm } return q }
  return 1 }
# barred: файл есть, но Caddy к нему не пускают. Чего нет вовсе, тому и права не помогут. Shy - такой файл нашелся в try_files: из-за
# него запрос пошел другой дорогой и уперся в ту же закрытую папку.
function barred(p){ if(ENVIRON["BLIND"]=="") if(p==Shut[p] || hear(ENVIRON["ROOTS"] " " quote(p) " 2>/dev/null")=="y") Bar=Shut[p] }
# onfile: условие file и try_files. Отрицательное - список кончился кодом. Fm - чего не нашлось (путь, root, что закрыто, пометки), Fe - то же
# об общем входе, последнем в списке, Fk - в списке была и сама страница, Pf - что нашлось.
function onfile(j,  root,e,i,n,w,c,p,s,q,pol,at0,low,slash,loose,best){ pol=v(j,"try_policy"); if(v(j,"fs")!="" || pol !~ /^(first_exist|first_exist_fallback)?$/){ Fr="\002"; return 1 }
  loose=fill(v(j,"root"))=="" && !("root" in Va) ? "w" : ""; root=based(v(j,"root")); n=0; for(e=F[kid(j,"try_files")];e;e=X[e]) w[++n]=V[e]; if(!n) w[++n]="{http.request.uri.path}"
  Bar=""; Over=""; Dir=""; for(i=1;i<=n;i++){ if(w[i] ~ /\/$/) Dir="d"; if(index(w[i],"{http.request.")) Fk=1 }
  for(i=1;i<=n;i++){ if(w[i] ~ /^=[0-9]+$/) return -substr(w[i],2); c=fill(w[i]); if(w[i] ~ /[*?[\\]/ || index(c root,"\002") || c ~ /[*?[\\]/){ Fr="\002"; return 1 }
    slash=(c ~ /\/$/); c=wipe(c); low=tolower(c); for(e=F[kid(j,"split_path")];e;e=X[e]) if(at0=index(low,tolower(V[e]))){ p=at0+length(V[e])-1; if(p==length(c) || substr(c,p+1,1)=="/"){ c=substr(c,1,p); break } }
    p=join(root,c); s=disk(p); if(s=="?" || s ~ /[sc]/ && ENVIRON["BLIND"]!=""){ Fr="\002"; return 1 }
    # Старому хватает того, что файл есть, а новый его открывает, помнит о косой черте в конце адреса и не считает папкой сам root.
    if(w[i] ~ /\/$/) q=(s ~ /[dc]/ && (s=="d" && c!="/" || !modern())); else q=(s ~ /[fs]/ && (s=="f" && (!slash || c=="/") || !modern()))
    if(!q && s ~ /[scp]/){ barred(p); if(Bar!="") Shy=Bar } if(!q && s ~ /[dc]/ && c=="/" && w[i] ~ /\/$/) Over="top"
    if(q || i==n && pol=="first_exist_fallback"){ Fr=c (w[i] ~ /\/$/ && c!="/" ? "/" : ""); Fm=Fe=""; if(q) Pf=p; return 2 }
    e=index(w[i],"{http.request.") ? (s ~ /[dc]/ ? 2 : 3) : 1; if(e>best){ best=e; Fm=p "\001" wipe(root) "\001" Bar "\001" loose (e>1?"n":"") } Fe=(w[i] ~ /[{]|\/$/ || s!="n" && Bar=="" ? "" : p "\001" wipe(root) "\001" Bar "\001" loose) }
  return 0 }
# thrower: try_files с кодом в конце обрывает запрос, даже если соседнее условие не выполнено: порядок их проверки случаен.
function thrower(f,  e){ for(e=F[kid(f,"try_files")];e;e=X[e]) if(V[e] ~ /^=/) return 1; return 0 }
function met(s,  j,q,one,f){ one=2; f=0; Fk=0; Fm=Fe=Pf=""; for(j=F[s];j;j=X[j]){ if(K[j]=="file"){ f=j; continue } q=meets(j); if(q<one) one=q }
  if(!f) return one; if(!one && !thrower(f)) return 0; q=onfile(f); if(q<0) return one==2 || guess(f) ? q : 0; return q<one ? q : one }
function fits(r,  s,q){ Nf=Pf=""; s=F[kid(r,"match")]; if(!s) return 2; for(;s;s=X[s]){ Nf=""; q=met(s); if(q<0 || q==2) return q; if(q==1 && guess(s)) return 1 } return 0 }
# placed: образец, под который попал адрес. Соседние и слова регулярки, которых в адресе нет, не показываем: в них бывают ключи.
function placed(r,  s,e,x,q){ x=""; for(s=F[kid(r,"match")];s;s=X[s]){ for(e=F[kid(s,"path")];e;e=X[e]) if(V[e]!="*" && (q=(e in Raw)?1:onpath(V[e]))){ if(q==2) return V[e]; x="path ..." }
    if((e=dig(s,"path_regexp/pattern")) && (q=onregexp(real(e),tidy(U)))) return q==2 && bland(real(e)) ? real(e) : "path_regexp ..." } return x }
function bland(w){ w=tolower(w); gsub(/\[[^]]*\]/," ",w); while(match(w,/[a-z0-9_-][a-z0-9_-][a-z0-9_-][a-z0-9_-][a-z0-9_-][a-z0-9_-]+/)){ if(!index(tolower(U0),substr(w,RSTART,RLENGTH))) return 0; w=substr(w,RSTART+RLENGTH) } return 1 }
# door: нет общего входа из try_files. С параметрами во входе Caddyfile делит список на два маршрута одной группы (Dg).
function door(r,  h,g){ for(h=F[kid(r,"handle")];h;h=X[h]) if(v(h,"handler")=="rewrite" && index(v(h,"uri"),"{http.matchers.file.relative}")){ g=v(r,"group"); if(Fk) Dg=g; if(Fe!="" && (Fk || g!="" && g==Dg)) Door=Fe; return } }
# ends: чем кончился прогон и какие коды при этом возможны (* - любые).
function ends(how,arg,root,index0,flags,can,place,  l,b){ if(Es!=""){ Page="handle_errors"; Bar=Bb; Over=Bo }
  l="loc|" how "|" arg "|" root "|" (how=="proxy"?Sent:"") "|" index0 "|" flags "|\003|" Page "|" place; if(index(l,"\002")) l="loc|?|||||||" Page "|"; b=(Bar==""?"":"bar|" Bar "\n") (Lack==""?"":"nopage|" Lack "\n") (Over==""?"":Over "\n") (While==""?"":While "\n"); if(how ~ /^(proxy|php|swap|kept)$/) To[l]=Addr
  if(!(l in Res)){ Res[l]=can; Ad[l]=b; Seq[++all]=l } else if(index(" " Res[l] " "," " can " ")==0) Res[l]=Res[l] " " can; return 1 }
function lose(can){ return ends("?","","","",Inner?"x":"",can,"") }
# fail: обработчик вернул ошибку. Ее показывают error-маршруты - сначала своего блока, потом всего сервера, и там адрес снова прежний.
function fail(c,how,arg,root,index0,flags,  h){
  if(Es!=""){ if(ed) return lose("*"); if(how=="file") Lack=arg; return ends(Bh,Ba,Br,Bi,Bf,Es,Bp) }
  Es=c; Bh=how; Ba=arg; Br=root; Bi=index0; Bf=flags; Bp=Pl; Bb=Bar; Bo=Over
  if(ed){ h=Sc[ed--]; if(run(dig(h,"errors/routes"),0)) return 1; return lose("*") }
  if(F[dig(SRV,"errors/routes")]){ U=U0; US=US0; Me="GET"; if(run(dig(SRV,"errors/routes"),0)) return 1 }
  h=Es; Es=""; return ends(how,arg,root,index0,flags,h,Bp) }
# reply: веб-сервер отвечает сам. В маршрутах ошибок это страница той ошибки, с которой все началось.
function reply(c,flags,  a){ if(c !~ /^[0-9]+$/) return lose("*"); if(caught(c)) return lose("*"); if(Es==""){ if(!depends(a)) return ends("return",c,"","",flags,c,Pl); Bar=a[3]; return ends("file",a[1],a[2],Std,a[4] flags,c,Pl) }
  return c==Es ? ends(Bh,Ba,Br,Bi,Bf,c,Bp) : lose(c) }
# depends: ответ стоит под условием о файле. Если это файл самой страницы и его нет, причина в нем, а не в правиле.
function depends(a){ if(Cf=="") return 0; split(Cf,a,"\001"); if(a[4] ~ /n/) return 1; While="while|" (a[4]=="is"?"is":"no") "|" a[1]; return 0 }
# caught: ответ с таким кодом перехватит intercept.
function caught(c,  e,s,any){ for(e=F[kid(Ic,"handle_response")];Ic && e;e=X[e]){ any=1; for(s=F[dig(e,"match/status_code")];s;s=X[s]){ any=0; if(V[s]==c || V[s]==substr(c,1,1) || c=="*") return 1 } if(any) return 1 } return 0 }
function hidden(p,h,  e,w,a,i,n){ for(e=F[kid(h,"hide")];e;e=X[e]){ w=fill(V[e]); if(index(w,"\002") || w ~ /[[\\]/) return 1
    if(!index(w,"/")){ n=split(p,a,"/"); for(i=1;i<=n;i++) if(a[i]!="" && globbed(w,a[i])) return 2 } else { if(w !~ /^\//) w=ENVIRON["CWD"] "/" w; w=wipe(w); if(p==w || index(p,w "/")==1 || globbed(w,p)) return 2 } } return 0 }
function files(h,  root,p,s,e,q,i,x,ix,ix0,n,w,fl,c){ Bar=""; Over=""; if(v(h,"fs")!="") return lose("*"); fl="e" (v(h,"root")=="" && !("root" in Va) ? "w" : ""); root=based(v(h,"root")); p=join(root,U); if(p!="/") sub(/\/$/,"",p); s=disk(p)
  if(s=="?" || index(root,"\002")) return lose("*"); root=wipe(root)
  n=0; if(kid(h,"index_names")){ for(e=F[kid(h,"index_names")];e;e=X[e]) w[++n]=fill(V[e]) } else { w[1]="index.html"; w[2]="index.txt"; n=2 } ix0=p; ix=w[1]; for(i=2;i<=n;i++) ix=ix " " w[i]
  c=(CODE==403 || CODE==404) ? CODE : 403
  if(s ~ /[dc]/){ for(i=1;i<=n;i++){ x=join(p,w[i]); q=hidden(x,h); if(q==1) return lose("*"); if(q) continue; e=disk(x); if(e ~ /[?dc]/) return lose("*"); if(e=="n") continue
      if(e=="p"){ barred(x); if(Bar=="" && Shy==Shut[x]) Bar=Shy; return fail(c,"file",p,root,ix,fl) } p=x; s=e; break } }
  if(s=="c" && kid(h,"browse")) return lose("*"); if(s=="c") s="d"; if(s=="d" && kid(h,"browse")) s="f"
  if(s!="n" && s!="p" && (q=hidden(p,h))){ if(q==1) return lose("*"); if(v(h,"pass_thru")=="true") return 0; return fail(404,"hide",p,root,ix,fl) }
  if(s=="s" && ENVIRON["BLIND"]!="") return lose("*"); if(s=="p" || s=="s"){ barred(p); if(Bar=="" && Shy==Shut[p]) Bar=Shy; return fail(c,"file",p,root,ix,fl) }
  if(s=="f" && U ~ /\/$/ && ix0==p && CODE==404){ Over="slash"; s="n" } # новый Caddy перенаправит, а старый такого файла не найдет
  if(s=="n" || s=="d"){ if(v(h,"pass_thru")=="true") return 0; if(Es!="" || Door=="" || Over!="") return fail(404,"file",p,root,ix,fl); split(Door,w,"\001"); x=tolower(w[1]); sub(/^.*\//,"",x)
    if(x ~ /^([45][0-9x][0-9x]|error|not[-_]?found)/){ Lack=w[1]; return fail(404,"file",p,root,ix,fl) } Bar=w[3]; return fail(404,"file",w[1],w[2],ix,"eg" w[4]) }
  x=fill(v(h,"status_code")); if(x!="") return reply(x,""); if(Es=="" && caught(200)){ Inner=1; return lose("*") } return Es=="" ? ends("file",p,root,ix,fl,200,Pl) : reply(Es,"") }
# gate: служба входа. Caddy спрашивает ее отдельным GET и идет дальше, только если она ответила 2xx.
function gate(h,  e,x){ if(v(kid(h,"rewrite"),"method")!="GET") return 0; for(e=F[kid(h,"handle_response")];e;e=X[e]) for(x=F[dig(e,"match/status_code")];x;x=X[x]) if(V[x]=="2") return 1; return 0 }
function swapped(a,c,all){ if(c !~ /^[0-9]+$/) return ends("swap",a,"","","","*",Pl); return ends(all?"kept":"swap",all?"":a,"","","",c,Pl) }
# proxied: ответ программы. Код на нем Caddy может заменить (swap), а у intercept - и весь ответ.
function proxied(h,  e,x,a,root,p,i,fl,all){ a=""; for(e=F[kid(h,"upstreams")];e;e=X[e]){ x=v(e,"dial"); if(x ~ /^unix/){ sub(/^unix(\+h2c)?\//,"",x); x="unix:" x } a=a (a==""?"":" ") x } if(a=="" || kid(h,"dynamic_upstreams") || a ~ /[{]/) a=""
  Addr=(a==""?"?":a); fl=(gate(h)?"t":""); if(fl!="") Gates=1
  for(e=F[kid(h,"handle_response")];e;e=X[e]) if((all=!F[kid(e,"match")]) || guess(e)){ x=fill(v(e,"status_code")); if(x!=""){ if(Es!="") return lose("*"); return swapped(a,x,all) }
    if(F[kid(e,"routes")]){ if(fl=="") Inner=1; return run(kid(e,"routes"),1) } }
  if(F[dig(SRV,"errors/routes")] && Es=="" && !guess("bad" h)) return fail(502,"return",502,"","","")
  for(e=F[kid(Ic,"handle_response")];Ic && e;e=X[e]) if((all=!F[kid(e,"match")]) || guess("ic" e)){ x=fill(v(e,"status_code")); if(x=="" || Es!=""){ Inner=1; return lose("*") } return swapped(a,x,all) }
  if(Es!="") return Bh=="return" && Ba!=Es ? lose("*") : ends(U==U0?"page":Bh,Ba,Br,Bi,Bf,"*",Bp)
  if(v(h,"transport/protocol")=="fastcgi"){ root=based(v(h,"transport/root")); p=U; for(e=F[dig(h,"transport/split_path")];e;e=X[e]) if(i=index(tolower(p),tolower(V[e]))){ p=substr(p,1,i+length(V[e])-1); break }
    if(index(root p,"\002")) return ends("php","","","",fl,"*",Pl); return ends("php",join(root,p),wipe(root),"index.php index.html",fl,"*",Pl) }
  # Приложение получает адрес уже без начала. Сам адрес называем, только если это конец того, что открывали.
  if(fl=="") fl=(U==U0?"":length(U)<length(U0) && substr(U0,length(U0)-length(U)+1)==U ? "c" : "m"); Sent=fl!="c"?"":U==""?"/":U; return ends("proxy",a,"","",fl,"*",Pl) }
function strip(p,w,  x){ if(index(p w,"\002")) return "\002"; x=tidy(p); return tolower(substr(x,1,length(w)))==tolower(w) ? substr(x,length(w)+1) : x }
# swap: замена по регулярке. Где Go и awk могут выбрать разные куски, не берется.
function swap(x,w,by,  r){ r=onregexp(w,x); if(!r) return x; if(r==1 || w ~ /[|]|[*+?}][?]/ || by ~ /[$\\&{]/) return "\002"; w=pcre(w); if("" ~ w) return "\002"; gsub(w,by,x); return x }
function rewrites(h,  x,i,q,e,a,b){ Door=""; x=v(h,"method"); if(x!="") Me=toupper(x)
  x=v(h,"uri"); if(x!=""){ sub(/#.*/,"",x); i=index(x,"?"); q=i?substr(x,i+1):""; if(i) x=substr(x,1,i-1); e=(x ~ /%/)
    if(x!=""){ x=fill(x); if(a=index(x,"?")){ if(!i) q=substr(x,a+1); x=substr(x,1,a-1); i=1 } if(e) x="\002" } if(i) q=fill(q); if(x!="") U=x; if(i) US=q }
  if((x=v(h,"strip_path_prefix"))!=""){ x=fill(x); if(x !~ /^\//) x="/" x; U=strip(U,x); if(U !~ /^[\/\002]/ && modern()) U="/" U }
  if((x=v(h,"strip_path_suffix"))!=""){ x=fill(x); a=tidy(U); if(index(a x,"\002")) U="\002"; else if(length(a)>=length(x) && tolower(substr(a,length(a)-length(x)+1))==tolower(x)) U=substr(a,1,length(a)-length(x)) }
  for(e=F[kid(h,"uri_substring")];e;e=X[e]){ a=fill(v(e,"find")); b=fill(v(e,"replace")); if(index(a b,"\002") || v(e,"limit")!=""){ U="\002"; break } if(a=="") continue; x=tidy(U); q=""; while(i=index(x,a)){ q=q substr(x,1,i-1) b; x=substr(x,i+length(a)) } U=q x }
  for(e=F[kid(h,"path_regexp")];e;e=X[e]) U=swap(tidy(U),real(kid(e,"find")),real(kid(e,"replace")))
  if(kid(h,"query")) US="\002" }
# does: один обработчик. 1 - запрос кончился, 0 - идет дальше.
function does(h,deep,  n,e,c,a,x){ n=v(h,"handler")
  if(n=="subroute"){ if(F[dig(h,"errors/routes")]) Sc[++ed]=h; return run(kid(h,"routes"),deep+1) }
  if(n=="invoke"){ for(e=F[dig(SRV,"named_routes/" v(h,"name") "/handle")];e;e=X[e]) if(does(e,deep+1)) return 1; return 0 }
  if(n=="vars"){ for(e=F[h];e;e=X[e]) if(K[e]!="handler") Va[K[e]]=(T[e]=="s" ? fill(V[e]) : "\002"); return 0 }
  if(n=="rewrite"){ rewrites(h); return 0 }
  if(n=="headers"){ if(kid(h,"request")) Hd=1; return 0 }
  if(n=="reverse_proxy") return proxied(h)
  if(n=="file_server") return files(h)
  if(n=="static_response"){ if(v(h,"abort")=="true") return ends("return","","","","",0,Pl); c=fill(v(h,"status_code")); if(c==103) return 0; return reply(c=="" ? (Es==""?200:Es) : c, v(h,"body")==""?"":"b") }
  if(n=="error"){ c=fill(v(h,"status_code")); if(c=="") c=500; if(c !~ /^[0-9]+$/) return lose("*"); if(Es=="" && depends(a)){ Bar=a[3]; return fail(c,"file",a[1],a[2],Std,a[4] "er") } return fail(c,"return",c,"","","r") }
  if(n=="copy_response"){ if(Es!="") return lose("*"); c=fill(v(h,"status_code")); x=Addr=="?"?"":Addr; return c==""?ends("proxy",x,"","","","*",Pl):swapped(x,c,0) }
  if(n=="authentication") return fail(401,"return",401,"","","")
  if(n=="intercept"){ Ic=h; return 0 }
  if(n ~ /^(encode|templates|request_body|map|tracing|log_append|push|copy_response_headers)$/) return 0
  return guess(h) ? lose("*") : 0 }
# idle: на то, кто ответит, маршрут не влияет, и гадать о его условии незачем.
function idle(r,  h,s,n,any){ if(v(r,"group")!="" || v(r,"terminal")=="true") return 0; for(s=F[kid(r,"match")];s;s=X[s]) if(kid(s,"file")) return 0; any=0
  for(h=F[kid(r,"handle")];h;h=X[h]){ n=v(h,"handler"); if(n!="headers" && n!="encode" && n!="log_append" && n!="request_body") return 0; if(n=="headers" && kid(h,"request")) any=1 } if(any) Hd=1; return 1 }
function run(rs,deep,  r,h,q,pl,cf,a){ if(deep>20) return lose("*")
  for(r=F[rs];r;r=X[r]){ if(idle(r)) continue; q=fits(r); if(!q){ door(r); continue }
    if(q<0){ if(Fe!="" && Fk){ split(Fe,a,"\001"); return fail(-q,"try",a[1],a[2],"","eg" a[4]) } return fail(-q,"try",join(based(""),U),wipe(based("")),"","e" Dir) } q=v(r,"group"); if(q!=""){ if(q in Gr) continue; Gr[q] }
    pl=Pl; cf=Cf; if(Nf!="") Cf=Nf; else if(Pf!="") Cf=Pf "\001\001\001is"; else if(F[kid(r,"match")]) Cf=""; q=placed(r); if(q!="") Pl=q; for(h=F[kid(r,"handle")];h;h=X[h]) if(does(h,deep)) return 1
    if(v(r,"terminal")=="true") return Es=="" ? ends("none","","","","",200,"") : ends(Bh,Ba,Br,Bi,Bf,Es,Bp); Pl=pl; Cf=cf }
  return 0 }
function trace(  i,x,n,k,over,ret,who,add,same,shut,a,traded,gates){ U0=ENVIRON["WHERE"]; if(U0 !~ /^\// || U0 ~ /[|\001-\037]/) return; US0=ENVIRON["PAGE"]; if(!sub(/^[^?]*[?]/,"",US0)) US0=""; dn=0; Std="index.html index.txt"
  do { split("",Gs); split("",Gr); split("",Va); di=0; ed=0; Es=""; Page=""; Bar=""; Shy=""; Lack=""; Over=""; Sent=""; U=U0; US=US0; Me="GET"; Fr=""; Hd=0; Ic=0; Pl=""; Era=""; Cf=""; Door=""; Dg=""; While=""; Inner=0
    if(!run(kid(SRV,"routes"),0)) ends("none","","","","",200,"")
    if(++runs>=96){ over=1; break } while(dn>0 && !De[dn]) dn--; if(dn) De[dn]=0 } while(dn>0)
  # who - все программы, от которых мог прийти такой ответ; "" - мы знаем не всех.
  n=0; k=0; same=1; shut=""; who=" "; add=""; traded=0; gates=1; for(i=1;i<=all;i++){ x=Seq[i]; if(all>1 && !index(" " Res[x] " "," " CODE " ") && !index(" " Res[x] " "," * ")) continue
    split(x,a,"|"); if(a[2]=="swap" || a[2]=="kept" && all>1 || a[2]=="?" && a[7] ~ /x/) traded=1; if(a[2]=="?") who=""; else if((x in To) && who!=""){ if(!index(who," " To[x] " ")) who=who To[x] " "; if(a[7] !~ /t/) gates=0 }
    if(x ~ /^loc[|]return[|]/ && all>1){ k++; ret=x; continue } n++; if(!(x in To)) same=0; if(a[2]!="?" || add=="") add=x; x=Ad[x]; sub(/\n.*/,"",x); if(x !~ /^bar/ || a[2] !~ /^(file|try|hide|[?])$/ || shut!="" && shut!=x) x="no"; shut=x }
  if(over){ n=99; who="" } gsub(/^ | $/,"",who); if(who=="?") who=""; x=split(who,a," "); if(n>1 && shut ~ /^bar/) n=1; if(n>1 && same && !traded && !over){ n=1; add="loc|proxy|" who "||||" (x>1?"o":"") (gates?"t":"") "|\003||" }
  if(!n && k==1){ n=1; add=ret; k=0 } else if(!n && k>1){ n=1; add="loc|return|" CODE "|||||\003||"; k=0 }
  if(n!=1 || traded){ n=2; add="loc|?|" who "||||" (traded?"x":"") (Gates && (who=="" || gates)?"t":"") "||" (F[dig(SRV,"errors/routes")]?"handle_errors":"") "|" } who=add; sub(/\003/,(k?CODE:""),add); sub(/^loc[|]none[|]/,"loc|?|",add); x=(n==1?Ad[who]:""); print add; n=split(x,a,"\n"); for(k=1;k<n;k++) print "#lost " a[k] }
'
# caddy_eyes: чем смотреть на диск вместо Caddy. У службы свой пользователь, а бывает и свой /tmp.
caddy_eyes() {
  EYES=; ROOTS=; CWD=; APART=; BLIND=; in=; who=; [ -n "$P" ] || return 0
  CWD=$($S readlink "/proc/$P/cwd" 2>/dev/null); u=$(awk '$1=="Uid:"{print $3}' "/proc/$P/status" 2>/dev/null)
  a=$($S readlink "/proc/$P/ns/mnt" 2>/dev/null); if [ "$a" != "$(readlink /proc/self/ns/mnt)" ]; then if [ -n "$a" ] && $S nsenter -t "$P" -m true 2>/dev/null; then in="nsenter -t $P -m"; else APART=1; fi; fi
  if [ "${u:-0}" != 0 ]; then who="setpriv --reuid=$u --regid=$(awk '$1=="Gid:"{print $3}' "/proc/$P/status") $(awk '$1=="Groups:"{ $1=""; gsub(/^ +| +$/,""); gsub(/ +/,","); print ($0=="" ? "--clear-groups" : "--groups=" $0) }' "/proc/$P/status")"; $S $in $who true 2>/dev/null || who=; fi
  [ -n "$who" ] || [ "$($S id -u 2>/dev/null)" = "${u:-0}" ] || BLIND=1
  ROOTS="$S $in sh -c 'test -e \"\$1\" && echo y' sh"
  EYES="$S $in $who sh -c 'if test -d \"\$1\"; then test -r \"\$1\" && echo d || echo c; elif test -e \"\$1\"; then test -r \"\$1\" && echo f || echo s; else p=; r=\${1#/}; while test -n \"\$r\"; do x=\${r%%/*}; case \$r in */*) r=\${r#*/};; *) r=;; esac; test -n \"\$x\" || continue; if test -e \"\$p/\$x\"; then p=\$p/\$x; continue; fi; if test -L \"\$p/\$x\"; then echo \"l \$p/\$x\"; elif test -d \"\$p/\" && ! test -x \"\$p/\"; then echo \"p \${p:-/}\"; else echo n; fi; exit; done; fi' sh"
}
# caddy_dropped: файл настройки поправили, а Caddy работает с прежней. Прочесть новую без него самого нельзя, поэтому ищем в файле то,
# с чем он ответил: папку сайта, порт приложения или адрес из правила. Подстановка на этом месте - значит, не понять.
caddy_dropped() {
  c=$(printf '%s' "$CMD" | sed -n 's/.* --config[ =]*\([^ ]*\).*/\1/p'); case $c in /*) ;; *) return;; esac
  b=${SAVED:-0}; [ "$b" -gt 0 ] || return 0; [ "${began:-0}" -le "$b" ] || b=$began
  text=$($TO $S head -c 262144 "$c" 2>/dev/null); list=$c
  for x in $(printf '%s\n' "$text" | awk '$1=="import"{print $2}'); do case $text in *"($x)"*) continue;; esac; case $x in /*) ;; *) x=${c%/*}/$x;; esac
    more=$($S sh -c 'for f in $1; do test -f "$f" && echo "$f"; done' sh "$x" 2>/dev/null); [ -n "$more" ] || return 0; list="$list
$more"; done
  [ "$list" = "$c" ] || text="$text
$(printf '%s\n' "$list" | tail -n +2 | head -200 | while read -r f; do $TO $S head -c 65536 "$f" 2>/dev/null; echo; done | sed 's/^[[:space:]]*import /import ? /')"
  a=$(printf '%s\n' "$list" | while read -r f; do $S stat -L -c %Z "$f" 2>/dev/null; done | sort -rn | head -1); [ "${a:-0}" -gt $((b + 2)) ] || return 0
  x=$(printf '%s\n' "$text" | LOC="$(printf '%s\n' "$N" | grep '^loc|')" awk '
# has: стоит ли в строке слово x целиком; косая черта в конце пути ничего не меняет.
function has(s,x,digits,  i,z){ while(i=index(s,x)){ z=substr(s,i+length(x),2); if(digits ? z !~ /^[0-9]/ : z ~ /^\/?$/ || z ~ /^\/?[ \t"{},;]/) return 1; s=substr(s,i+length(x)) } return 0 }
BEGIN{ split(ENVIRON["LOC"],q,"|"); how=q[2]; if(how ~ /^(file|try|php|page|hide)$/){ kind="root"; x=q[4]; if(x !~ /^\/./ || q[7] ~ /w/) x="" }
  else if(how=="proxy" && q[7] !~ /o/ && q[3] !~ / /){ x=q[3]; if(x ~ /^unix:/) x=substr(x,6); else { digits=1; sub(/^.*:/,":",x); if(x !~ /^:[0-9]+$/ || x==":80" || x==":443") x="" } }
  else if(how=="return"){ x=q[10]; sub(/ .*/,"",x); if(x !~ /^[\/*][^|\\(\[?]*$/) x="" } if(x=="") exit }
{ sub(/(^|[ \t])#.*/,""); if($0 ~ /[{]([$]|env[.]|file[.]|args|block)/ || $1=="import" && $2=="?" || digits && /:[0-9]+-[0-9]/ || kind=="root" && /(^|[ \t"])root[ \t":]/ && (/[{][^ \t]/ || $0 !~ /[ \t"]\//)) no=1; if(has($0,x,digits)) no=1; if(NF) n++ }
END{ if(x!="" && n && !no) print digits ? substr(q[3],1) : x }')
  [ -z "$x" ] || printf 'conf|%s|%s|%s\ndrop|%s\n' "$a" "$b" "$c" "$x"
}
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
EYES=; case $CODE in 403|404|410) caddy_eyes;; esac
[ -z "$J" ] || { N=$(printf '%s\n' "$J" | PAGE="$PAGE" WHERE="$(decode "${PAGE%%\?*}")" EYES="$EYES" ROOTS="$ROOTS" CWD="$CWD" APART="$APART" BLIND="$BLIND" ERR="$(caddy_fd 2)" OUT="$(caddy_fd 1)" caddy_block); J=; HOW=$(printf '%s\n' "$N" | sed -n 's/^#how //p'); }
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
[ "$HOW" != files ] || SEES=$(printf '%s\n' "$N" | sed -n 's/^#sees //p' | sort -u); HINTS=$(printf '%s\n' "$N" | sed -n 's/^#lost //p'); N=$(printf '%s\n' "$N" | grep -v '^#'); case $N in *"
loc|"*) HINTS="$HINTS
$(caddy_dropped)";; esac
case $N in *journal:*) [ "$(state journal:x)" != ok ] || ! $TO $S journalctl -q --no-pager -o cat --since "@$((NOW - 180))" MESSAGE_ID=a596d6fe7bfa4994828e72309e95d61e 2>/dev/null | grep -qF " $JU.service" || N="$N
src|журнал ошибок|part";; esac
}
# caddy_apps: что съемке надо знать о приложениях сайта: "=" - запрос к нему виден, "^" - это служба входа, "~" - запросы внутри TLS, "!" - и то
# и другое, #N - сколько их всего. any - известны не все.
SEES=any
caddy_apps() { [ "$WEB" = caddy ] && [ -n "$SEES" ] || return 0; case $SEES in *any*) if printf '%s\n' "$SEES" | grep -qx any; then echo ' any'; return; fi;; esac
  printf ' #%s' "$(printf '%s\n' "$SEES" | wc -l | tr -d ' ')"; printf '%s\n' "$SEES" | while read -r x; do printf ' %s' "$x"; case $x in ?/*) r=$(readlink -f "${x#?}" 2>/dev/null); [ "${r:-${x#?}}" = "${x#?}" ] || printf ' %s' "${x%"${x#?}"}$r";; esac; done; }
# caddy_block: JSON со входа - в то, что достанется сайту. У узла T - вид, V - значение, K - ключ, F - первый внутри, X - следующий.
caddy_block() { $NICE awk -v SITE="$SITE" -v CODE="$CODE" '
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
function kid(e,k){ return ((e,k) in C) ? C[e,k] : 0 }
function dig(e,p,  a,i,n){ n=split(p,a,"/"); for(i=1;i<=n && e;i++) e=kid(e,a[i]); return e }
function v(e,p){ e=dig(e,p); return e ? V[e] : "" }
function out(l){ if(l!="" && !O[l]++) print l }
# hostfit: 3 - имя сайта, 2 - маска над ним, 1 - не понять, 0 - чужое.
function hostfit(w,  a,b,i,n){ w=tolower(w); if(w==SITE) return 3; if(w ~ /[^!-~]/) return 1; if(w !~ /[*{]/) return 0; n=split(w,a,"."); if(split(SITE,b,".")!=n) return index(w,"{") ? 1 : 0
  for(i=1;i<=n;i++) if(a[i]!="*" && a[i]!=b[i]) return index(a[i],"{") ? 1 : 0; return 2 }
function pathfit(w,  x,s){ x=PAGE; w=tolower(w); if(w=="*") return 2; if(REW || (w x) ~ /[{%\\]|\/\/|\/\./) return 1; if(w==x) return 2
  if(w ~ /^\*[^*]*\*$/) return index(x,substr(w,2,length(w)-2)) ? 2 : 0; if(w ~ /^[^*]*\*$/) return index(x,substr(w,1,length(w)-1))==1 ? 2 : 0
  if(w ~ /^\*[^*]*$/){ s=substr(w,2); return length(x)>=length(s) && substr(x,length(x)-length(s)+1)==s ? 2 : 0 } return index(w,"*") || index(w,"?") || index(w,"[") ? 1 : 0 }
# fit: подходит ли запросу маршрут: 2 - да, 1 - зависит от того, чего здесь не видно, 0 - нет.
function fit(r,  s,j,e,q,x,one,best){ s=F[kid(r,"match")]; if(!s) return 2; best=0
  for(;s;s=X[s]){ one=2; for(j=F[s];j && one;j=X[j]){ q=0
      if(K[j]=="host"){ for(e=F[j];e;e=X[e]){ x=hostfit(V[e]); if(x==3) x=2; if(x>q) q=x } }
      else if(K[j]=="path"){ for(e=F[j];e;e=X[e]){ x=pathfit(V[e]); if(x>q) q=x } }
      else if(K[j]=="method"){ for(e=F[j];e;e=X[e]) if(V[e]=="GET") q=2 }
      else q=1
      if(q<one) one=q }
    if(one>best) best=one } return best }
# own: где среди маршрутов имя сайта. BQ - насколько точно, NM - список имен того места, ALL - есть ответ для любых имен.
function own(rs,deep,  r,s,h,e,q,hosts,near){ if(deep>12) return
  for(r=F[rs];r;r=X[r]){ hosts=0; near=0; for(s=F[kid(r,"match")];s;s=X[s]){ h=kid(s,"host"); if(!h) continue; hosts=1; for(e=F[h];e;e=X[e]){ q=hostfit(V[e]); if(q) near=1; if(q>BQ){ BQ=q; NM=h } } }
    if(!hosts && !deep && F[kid(r,"handle")]) ALL=1
    if(!hosts || near) for(h=F[kid(r,"handle")];h;h=X[h]) if(v(h,"handler")=="subroute") own(kid(h,"routes"),deep+1) } }
function listens(s,p,  e){ for(e=F[kid(s,"listen")];e;e=X[e]) if(V[e] ~ (":" p "$")) return 1; return 0 }
function dial(d,how,safe){ if(d ~ /^unix(\+h2c)?\//){ sub(/^unix(\+h2c)?\//,"",d); d="unix:" d } gsub(/ /,"",d); out(how=="fastcgi" ? "fastcgi_pass " d : "proxy_pass " (safe?"https":"http") "://" d) }
# see: чего о приложении не увидит съемка. Запрос, который могут передать дальше, ищем и там, а где именно, по адресу страницы не понять.
function proxies(e,  x){ for(x=F[e];e && x;x=X[x]) if(K[x]=="handler" && V[x]=="reverse_proxy" || F[x] && proxies(x)) return 1; return 0 }
function see(h,  k,e,x,q){ k="="; for(e=F[kid(h,"handle_response")];e;e=X[e]){ if(proxies(e)) out("#sees any"); for(x=F[dig(e,"match/status_code")];x;x=X[x]) if(V[x]=="2") k="^" }
  q=dig(h,"transport/tls"); for(e=F[dig(h,"transport/versions")];e;e=X[e]) if(V[e]=="3") out("#sees any"); else if(V[e]!="1.1") q=1; if(q) k=(k=="^"?"!":"~"); if(kid(h,"dynamic_upstreams")) out("#sees any")
  for(e=F[kid(h,"upstreams")];e;e=X[e]){ x=v(e,"dial"); if(x ~ /[{ ]/ || ++seen>15) x="any"; else if(sub(/^unix\+h2c\//,"",x)) x=(k=="="?"~":k=="^"?"!":k) x; else { sub(/^unix\//,"",x); x=k x } out("#sees " x) } }
# act: один обработчик. 1 - дальше запрос точно не идет, даже если дошел сюда; MB - мог кончиться и раньше.
function act(h,e,deep,  n,u,x,k,last){ n=v(h,"handler"); last=(e==2); if(MB) e=1
  if(n=="subroute"){ if(F[x=dig(h,"errors/routes")]) MUTE=1; if(proxies(x)) out("#sees any"); return walk(kid(h,"routes"),last?2:e,deep+1) }
  if(n=="invoke"){ for(u=F[dig(SRV,"named_routes/" v(h,"name") "/handle")];u;u=X[u]) if(deep<12 && act(u,e,deep+1)) return 1; return 0 }
  if(n=="vars"){ x=v(h,"root"); if(x!="") ROOT=(e==2?x:""); if(v(h,"log_skip") v(h,"skip_log")!="" || kid(h,"access_logger_names")) SOFT=1; return 0 }
  if(n=="rewrite"){ REW=1; return 0 }
  if(n=="reverse_proxy"){ see(h); k=v(h,"transport/protocol"); for(u=F[kid(h,"upstreams")];u;u=X[u]) dial(v(u,"dial"),k,dig(h,"transport/tls"))
    if(x=kid(h,"dynamic_upstreams")) dial((v(x,"name")==""?"{dynamic}":v(x,"name")) (v(x,"port")==""?"":":" v(x,"port")),k,0)
    if(F[kid(h,"handle_response")]){ MB=1; return 0 } }
  else if(n=="static_response" || n=="error"){ x=v(h,"abort")=="true" ? "abort" : v(h,"status_code"); if(x ~ /^([45][0-9][0-9]|abort)$/) out((e==2 && !MB ? "answer " : "perhaps ") x); else if(index(x,"{")) out("perhaps any") }
  else if(n=="file_server"){ x=v(h,"root"); if(x!="") ROOT=(e==2?x:""); if(v(h,"pass_thru")=="true"){ MB=1; return 0 } }
  else { if(n !~ /^(headers|encode|templates|request_body|map|tracing|log_append|intercept|push|copy_response_headers)$/) MB=1; return 0 }
  if(e<2) MB=1; return last }
function walk(rs,f,deep,  r,e,h,q){ if(deep>12){ MB=1; return 0 }
  for(r=F[rs];r;r=X[r]){ q=v(r,"group"); if(q!="" && GR[rs,q]==2) continue; e=fit(r); if(!e) continue; if(f<e) e=f
    if(q!=""){ if(GR[rs,q]) e=1; GR[rs,q]=e }
    for(h=F[kid(r,"handle")];h;h=X[h]) if(act(h,e,deep)) return 1
    if(v(r,"terminal")=="true"){ if(e==2 && !MB) return 1; MB=1 } }
  return 0 }
# takes: берет ли журнал l записи с этим именем. Верх за самым длинным совпадением.
function takes(l,name,  e,a,r,i){ name=name "."; a=0; r=0; i=F[kid(l,"include")]
  for(e=i;e;e=X[e]) if(index(name,V[e] ".")==1 && length(V[e])>a) a=length(V[e])
  for(e=F[kid(l,"exclude")];e;e=X[e]) if(index(name,V[e] ".")==1 && length(V[e])>r) r=length(V[e])
  return a>r || !i && !r }
function dest(l,  o){ o=v(l,"writer/output"); if(o=="file"){ o=v(l,"writer/filename"); return o ~ /^\// ? o : "special" }
  return o=="" || o=="stderr" ? ENVIRON["ERR"] : o=="stdout" ? ENVIRON["OUT"] : o=="discard" ? "off" : o=="net" ? "syslog:" : "special" }
# shape: ok - строки как обычно, part - у них могли убрать поля, format - не прочесть.
function shape(l,  e,f,s){ e=kid(l,"encoder"); f=v(e,"format"); s="ok"; if(f=="filter" || f=="append"){ s="part"; e=kid(e,"wrap"); f=v(e,"format") } Df=v(e,"duration_format"); if(l && kid(l,"sampling")) s="part"
  if(f!="" && f!="json" || v(e,"message_key") v(e,"time_key") v(e,"level_key") v(e,"logger_key") v(e,"level_format")!="" || v(e,"time_format") !~ /^(unix_seconds_float|iso8601|rfc3339|rfc3339_nano)?$/) return "format"; return s }
# names: как называются журналы сайта: по имени, по маске, иначе общий.
function names(lg,  t,e,a,i,j,n,w){ t=kid(lg,"logger_names"); e=kid(t,SITE); LS=""; if(!e){ n=split(SITE,a,"."); for(i=1;i<=n && !e;i++){ a[i]="*"; w=a[1]; for(j=2;j<=n;j++) w=w "." a[j]; e=kid(t,w) } if(e){ SOFT=1; MAP=1 } }
  if(!e){ LS=" ." v(lg,"default_logger_name"); return } if(T[e]=="s") LS=" ." V[e]; for(e=F[e];e;e=X[e]) LS=LS " ." V[e] }
function skipped(lg,  e){ if(MAP || kid(kid(lg,"logger_names"),SITE)) return 0; for(e=F[kid(lg,"skip_hosts")];e;e=X[e]) if(hostfit(V[e])>1) return 1; return v(lg,"skip_unmapped_hosts")=="true" }
# shared: пишут ли в журнал l и другие имена, хотя бы и из того же блока.
function shared(l,  s,lg,h,e){ for(s=F[SV];s;s=X[s]){ lg=kid(s,"logs"); if(!lg) continue; if(v(lg,"skip_unmapped_hosts")!="true" && takes(l,"http.log.access." v(lg,"default_logger_name"))) return 1
    for(h=F[kid(lg,"logger_names")];h;h=X[h]) if(tolower(K[h])!=SITE){ if(T[h]=="s" && takes(l,"http.log.access." V[h])) return 1; for(e=F[h];e;e=X[e]) if(takes(l,"http.log.access." V[e])) return 1 } } return 0 }
function sinks(what,name,  l,d,q,low,n){ n=0; for(l=F[LG];1;l=X[l]){ if(!l){ if(kid(LG,"default")) break } else if(!takes(l,name)) continue
    d=dest(l); q=shape(l); low=tolower(v(l,"level")); n++
    if(what=="access"){ if(low ~ /^(warn|error|panic|fatal)$/) out("src|журнал запросов|level"); else if(d ~ /^journal:/ && q=="format") out("src|журнал запросов|format")
      else { out("access_log " d " caddy" (SOFT || q!="ok" ? " soft" : "")); if(d ~ /^(\/|journal:)/){ out("format " d " $msec $remote_addr $status $host \"$request\" \"$http_user_agent\" \"$http_referer\" " (Df=="" || Df ~ /^s(econds?)?$/ ? "$request_time" : "$other")); if(l==0 || d !~ /^\// || BQ==2 || shared(l)) out("common " d) } } }
    else { out("error_log " d " " (low==""?"error":low=="panic" || low=="fatal"?"crit":low)); if(what=="error"){ if(d=="off" || q!="ok") out("src|журнал ошибок|" (d=="off"?"off":q)); if(MUTE && low!="debug") out("src|журнал ошибок|muted") } }
    if(!l) break }
  if(!n && what=="error") out("src|журнал ошибок|off") }
BEGIN{ RS="\""; top="r"; T["r"]="a"; SITE=tolower(SITE); PAGE=tolower(ENVIRON["PAGE"]); sub(/\?.*/,"",PAGE) }
{ if(!inq){ mark($0); inq=1; s=""; next } s=s $0; if(match($0,/\\+$/) && RLENGTH%2){ s=s "\""; next } inq=0
  if(ask){ want=plain(s); ask=0 } else { q=node(key(),"s",plain(s)); if(index(s,"\\")) Raw[q]=s } }
END{ SV=dig(1,"apps/http/servers"); if(top!="r" || T[1]!="o" || !SV) exit
  p=v(1,"apps/http/https_port"); w=v(1,"apps/http/http_port"); if(w=="") w=80; for(s=F[SV];s;s=X[s]) if(listens(s,443)) p=443
  for(s=F[SV];s;s=X[s]){ BQ=0; ALL=0; own(kid(s,"routes"),0); if(p!="" && listens(s,p)){ if(BQ>bq || !SRV){ if(BQ>bq){ bq=BQ; nm=NM } SRV=s; all=ALL } } else { if(BQ && p!="" && !listens(s,w)) aside=1; else if(BQ>fq){ fq=BQ; fs=s; fn=NM } if(p=="" && BQ && ++many>1) aside=1 } if(!one) one=s }
  front=(bq<2 && fq>1)
  # Не понять, это ли имя, или сайт живет на порту, куда по https не приходят, или https отдает за него общий блок.
  if(bq==1 || !bq && (aside || front && all)){ print "#how unclear"; exit }
  if(front){ bq=fq; SRV=fs; nm=fn } if(!SRV) SRV=one; BQ=bq; if(!SRV) exit
  print "#how files"; print "block " (front ? "plain" : bq==3 ? "exact" : bq==2 ? "wild" : "default")
  for(e=F[nm];e;e=X[e]) if(hostfit(V[e])==bq) out("name " tolower(V[e])); for(e=F[nm];e;e=X[e]) out("name " tolower(V[e])); if(!nm && all) print "name _"
  for(r=F[dig(SRV,"errors/routes")];r;r=X[r]){ MUTE=1; if(fit(r) && proxies(r)) out("#sees any") } walk(kid(SRV,"routes"),2,0); gsub(/\{http\.request\.host\}/,SITE,ROOT); if(ROOT ~ /^\/[^{ ]*$/) out("root " ROOT)
  LG=dig(1,"logging/logs"); lg=kid(SRV,"logs"); LS=" ."; if(lg) names(lg); k=split(LS,a," ")
  if(!lg || skipped(lg)) print "access_log off"; else for(i=1;i<=k;i++) sinks("access","http.log.access" (a[i]=="."?"":a[i]))
  for(i=1;i<=k;i++) sinks("error","http.log.error" (a[i]=="."?"":a[i])); sinks("tls","tls.obtain")
  for(e=F[kid(SRV,"tls_connection_policies")];e;e=X[e]){ s=F[dig(e,"match/sni")]; q=!s; for(;s;s=X[s]) if(hostfit(V[s])>1) q=1; if(!q) continue
    for(s=F[dig(e,"certificate_selection/any_tag")];s;s=X[s]) for(h=F[dig(1,"apps/tls/certificates/load_files")];h;h=X[h]) for(q=F[kid(h,"tags")];q;q=X[q]) if(V[q]==V[s]) out("ssl_certificate " v(h,"certificate")); break }
  if(v(1,"storage/root")!="") print "#store " v(1,"storage/root"); if(CODE ~ /^4(03|04|10)$/) trace() }
'"$PCRE$CADDY_LOST"; }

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
