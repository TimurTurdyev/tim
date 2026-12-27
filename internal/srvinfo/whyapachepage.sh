# Apache: чем кончается адрес страницы, которой нет. Повторяем путь запроса по настройке, .htaccess и диску; чего не поняли - "?".
# APMORE: директивы, которые нужны только для этого. Остальные apache_read читает и так.
APMORE='^(alias|scriptalias|rewrite|allowoverride|accessfilename|options|directoryindex|directoryslash|directorycheckhandler|fallbackresource|addhandler|removehandler|addtype|removetype|forcetype|action|acceptpathinfo|virtualdocumentroot|virtualscriptalias|userdir|checkspelling|require|deny|allow|mergeslashes|wsgiscriptalias|passengerenabled|jkmount|jkautoalias|perl|setenvif|browsermatch)'
# APUT: одна строка настройки. Чужое пропускаем: там бывают и пароли.
APUT='function put(s,  k){ sub(/^[ \t]+/,"",s); sub(/[ \t]+$/,"",s); if(s=="" || substr(s,1,1)=="#") return; k=tolower(s); if(k ~ /^<macro[ \t>]/) m++
  if(m || k ~ /^(<|include|define|undefine|loadmodule|serverroot|use[ \t]|undefmacro|servername|serveralias|errorlog|customlog|globallog|transferlog|logformat|bufferedlogs|loglevel|documentroot|listen|sslcertificatefile|proxypass|proxyerroroverride|errordocument|sethandler|balancermember|redirect|rewriterule|rewritecond|hostnamelookups|usecanonicalname|[$][{])/ || MORE!="" && k ~ MORE) print s; if(k ~ /^<\/macro/) m-- }
FNR==1{ put(b); b=""; m=0; print "\001file " FILENAME }
{ sub(/\r$/,""); s=b $0; b=""; k=length(s); if(substr(s,k)=="\\"){ if(substr(s,k-1,1)!="\\"){ b=substr(s,1,k-1); next } s=substr(s,1,k-1) } put(s) }
END{ put(b); print "\001read" }'

# ARX: регулярки PCRE со скобками и возвратами, одинаково в любом awk. Регулярка разбирается в дерево (Nt, Na, Nb), дерево - в
# команды (Op, Ox, Oy), go идет по ним. rx отвечает 1, 0 или "?" - такую не понимаем; скобки остаются в Gm.
ARX='function node(t,a,b){ Nt[++nn]=t; Na[nn]=a; Nb[nn]=b; return nn }
function alt(  a){ a=seq(); while(substr(rs,rp,1)=="|"){ rp++; a=node("|",a,seq()) } return a }
function seq(  a,b,c){ a=0; while(!bad && rp<=length(rs) && (c=substr(rs,rp,1))!="|" && c!=")"){ b=many(); a=a?node(".",a,b):b } return a }
function many(  a,c,x,lo,hi,z){ a=atom(); while(!bad){ c=substr(rs,rp,1); if(c=="*"){ lo=0; hi=-1 } else if(c=="+"){ lo=1; hi=-1 } else if(c=="?"){ lo=0; hi=1 }
    else if(c=="{" && match(substr(rs,rp),/^[{][0-9]+(,[0-9]*)?[}]/)){ x=substr(rs,rp+1,RLENGTH-2); rp+=RLENGTH-1; lo=x+0; hi=(x !~ /,/ ? lo : x ~ /,$/ ? -1 : substr(x,index(x,",")+1)+0); if(lo>60 || hi>60) bad=1 } else break
    rp++; z=0; c=substr(rs,rp,1); if(c=="?"){ z=1; rp++ } else if(c=="+") bad=1; a=node("*",a,lo " " hi " " z) } return a }
function atom(  c,n,a,x){ c=substr(rs,rp++,1); if(c==".") return node("a",0,0); if(c=="^" || c=="$") return node(c,0,0); if(c=="[") return node("[",class(),0)
  if(c=="("){ if(++deep>20){ bad=1; return 0 } n=-1; if(substr(rs,rp,1)=="?"){ x=substr(rs,rp+1,1); rp+=2; if(x=="=" || x=="!"){ a=alt(); deep--; if(substr(rs,rp++,1)!=")") bad=1; return node(x,a,0) } if(x!=":"){ bad=1; return 0 } } else n=++groups
    a=alt(); deep--; if(substr(rs,rp++,1)!=")") bad=1; return node("(",a,n) }
  if(c=="\\"){ c=substr(rs,rp++,1); if(c ~ /[dDwWsS]/) return node("[",kinds(c),0); if(c ~ /[1-9]/) return node("n",c,0); if(c=="b" || c=="B") return node(c,0,0); if(c=="x") return node("c",byte(),0); if(c=="" || c ~ /[A-Za-z0-9]/) bad=1; return node("c",fold?tolower(c):c,0) }
  if(c ~ /[*+?)]/) bad=1; return node("c",fold?tolower(c):c,0) }
# byte: \xC2. Буквы не латиницы идут в адресе по байтам, а такие байты awk понимают по-разному: far - без них не решить.
function byte(  n){ n=substr(rs,rp,2); rp+=2; if(n !~ /^[0-9A-Fa-f][0-9A-Fa-f]$/){ bad=1; return "" } n=tolower(n); n=(index(Hex,substr(n,1,1))-1)*16+index(Hex,substr(n,2,1))-1; if(n>=128){ far=1; return "far" } if(n<32 || n>126) bad=1; return fold?tolower(substr(Ascii,n-31,1)):substr(Ascii,n-31,1) }
# kinds: \d, \w и \s. Первый знак набора: "+" - любой из них, "-" - любой, кроме них.
function kinds(c){ return (c ~ /[DWS]/ ? "-" : "+") (tolower(c)=="d" ? "0123456789" : tolower(c)=="w" ? "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_" : " \t\r\n\f\013") }
function class(  o,s,c,d,i,j,first){ s="+"; if(substr(rs,rp,1)=="^"){ s="-"; rp++ } o=""; first=1
  for(;;){ c=substr(rs,rp++,1); if(c==""){ bad=1; return s } if(c=="]" && !first) break; first=0; if(c=="[" && substr(rs,rp,1) ~ /[:.=]/) bad=1
    if(c=="\\"){ c=substr(rs,rp++,1); if(c ~ /[dws]/){ o=o substr(kinds(c),2); continue } if(c=="t") c="\t"; else if(c=="x") c=byte(); else if(c=="" || c ~ /[A-Za-z0-9]/) bad=1 }
    if(substr(rs,rp,1)=="-" && (d=substr(rs,rp+1,1))!="]" && d!=""){ rp+=2; if(d=="\\"){ d=substr(rs,rp++,1); if(d=="x") d=byte(); else if(d ~ /[A-Za-z0-9]/) bad=1 } if(c=="far" && d=="far") continue; i=index(Ascii,c); j=index(Ascii,d); if(!i || !j || j<i) bad=1; o=o substr(Ascii,i,j-i+1) } else if(c!="far") o=o c }
  return s (fold ? tolower(o) toupper(o) : o) }
function emit(o,x,y){ Op[++pc]=o; Ox[pc]=x; Oy[pc]=y; return pc }
# gen и go обходятся без глубокой рекурсии: у mawk на нее не хватает стека.
function gen(n,  t,a,i,k,q,p){ if(!n) return; if(pc-Pc>20000){ bad=1; return } t=Nt[n]
  if(t=="."){ for(a=n;Nt[a]==".";a=Na[a]) q[++k]=Nb[a]; gen(a); for(;k>0;k--) gen(q[k]) }
  else if(t=="|"){ for(a=n;Nt[a]=="|";a=Na[a]) q[++k]=Nb[a]; q[k+1]=a; for(k++;k>1;k--){ a=emit("s",pc+2,0); gen(q[k]); p=p emit("j",0,0) " "; Oy[a]=pc+1 } gen(q[1]); t=split(p,q," "); for(i=1;i<=t;i++) Ox[q[i]]=pc+1 }
  else if(t=="("){ if(Nb[n]<0) gen(Na[n]); else { emit("v","s" Nb[n],0); gen(Na[n]); emit("v","e" Nb[n],0) } }
  else if(t=="=" || t=="!"){ a=emit(t,0,0); gen(Na[n]); emit("m",0,0); Ox[a]=pc+1 }
  else if(t=="*"){ split(Nb[n],q," "); k=q[3]; t=q[2]; for(i=1;i<=q[1];i++) gen(Na[n])
    if(t<0){ a=emit("s",0,0); gen(Na[n]); emit("j",a,0); Ox[a]=k?pc+1:a+1; Oy[a]=k?a+1:pc+1 }
    else { for(;i<=t;i++){ p=p emit("s",0,0) " "; gen(Na[n]) } t=split(p,q," "); for(i=1;i<=t;i++){ a=q[i]; Ox[a]=k?pc+1:a+1; Oy[a]=k?a+1:pc+1 } } }
  else emit(t,Na[n],0) }
function word(i){ return i>0 && i<=sl && index(substr(kinds("w"),2),substr(Raw,i,1))>0 }
# go: Bp, Bs и Bt - куда вернуться, если дальше не подошло; Uk и Uv - какими были скобки до этого.
function go(p,s,  o,x,ok,old,base,low){ base=Bn; low=Un; for(;;){ if(++steps>60000){ bad=1; Bn=base; return 0 } o=Op[p]; x=Ox[p]; ok=1
    if(o=="m"){ Gend=s; Bn=base; return 1 } else if(o=="c"){ if(s>sl || substr(Sub,s,1)!=x) ok=0; s++; p++ } else if(o=="a"){ if(s>sl) ok=0; s++; p++ }
    else if(o=="["){ if(s>sl || (index(substr(x,2),substr(Sub,s,1))>0)!=(substr(x,1,1)=="+")) ok=0; s++; p++ }
    else if(o=="^"){ if(s!=1) ok=0; p++ } else if(o=="$"){ if(s<=sl) ok=0; p++ } else if(o=="j") p=x
    else if(o=="s"){ Bp[++Bn]=Oy[p]; Bs[Bn]=s; Bt[Bn]=Un; p=x }
    else if(o=="v"){ Uk[++Un]=x; Uv[Un]=Cap[x]; Cap[x]=s; p++ }
    else if(o=="n"){ old=Cap["e" x]?substr(Sub,Cap["s" x],Cap["e" x]-Cap["s" x]):"\001"; if(old!="" && substr(Sub,s,length(old))!=old) ok=0; s+=length(old); p++ }
    else if(o=="b" || o=="B"){ if((word(s-1)!=word(s))!=(o=="b")) ok=0; p++ }
    else if(o=="=" || o=="!"){ old=go(p+1,s); if(bad){ Bn=base; return 0 } if(old!=(o=="=")) ok=0; p=x }
    if(ok) continue; x=(Bn>base ? Bt[Bn] : low); for(;Un>x;Un--) Cap[Uk[Un]]=Uv[Un]; if(Bn==base) return 0; p=Bp[Bn]; s=Bs[Bn--] } }
function rx(re,s,ci,  k,i,n){ k=ci SUBSEP re; if(!(k in Prog)){ rs=re; rp=1; bad=0; far=0; groups=0; nn=0; deep=0; fold=ci; i=alt(); if(rp<=length(rs)) bad=1; n=pc+1; Pc=pc; if(!bad){ gen(i); emit("m",0,0) } Prog[k]=bad?0:n; Pn[k]=groups; Pf_[k]=far }
  split("",Gm); if(!Prog[k] || length(s)>500 || Pf_[k] && s ~ /[^\001-\177]/) return "?"; Raw=s; Sub=ci?tolower(s):s; sl=length(s); steps=0; bad=0
  for(i=1;i<=sl+1;i++){ split("",Cap); Bn=0; Un=0; if(go(Prog[k],i)){ Gm[0]=substr(s,i,Gend-i); for(k=Pn[k];k>0;k--) Gm[k]=Cap["e" k]?substr(s,Cap["s" k],Cap["e" k]-Cap["s" k]):""; return 1 } if(bad) return "?" } return 0 }
BEGIN{ Hex="0123456789abcdef"; Ascii=""; for(i=32;i<127;i++) Ascii=Ascii sprintf("%c",i) }'

# apache_disk: по строкам "need <что> <путь>" - что там лежит: d папка, f файл, z пустой файл, o другое, n нет, "?" - не видно;
# второй буквой l - если это ссылка. need ht - еще и сами директивы этого .htaccess, need kin - есть ли файлы с тем же именем.
apache_disk() {
  R=$(cat); NL='
'; want() { printf '%s\n' "$R" | sed -n "s/^need $1 //p"; }
  set -f; IFS=$NL; set -- $(want is; want ht); unset IFS
  L=$([ $# = 0 ] || $TO $S sh -c 'near() { d=$1; while :; do d=${d%/*}; [ -n "$d" ] || return 0; [ -e "$d" ] && break; [ ! -L "$d" ] || { t=$(readlink "$d"); case $t in /*) ;; *) t=${d%/*}/$t;; esac; near "$t" || return 1; }; done; [ ! -d "$d" ] || [ -x "$d" ]; }
for p; do l=; [ ! -L "$p" ] || l=l; if [ -d "$p" ]; then k=d; elif [ -f "$p" ]; then k=f; [ -s "$p" ] || k=z; elif [ -e "$p" ]; then k=o; else k=n; { near "$p" && { [ -z "$l" ] || { t=$(readlink "$p"); case $t in /*) ;; *) t=${p%/*}/$t;; esac; near "$t"; }; }; } || k="?"; fi
[ $k != f ] || [ -r "$p" ] || k=fx; printf "%s%s %s\n" $k "$l" "$p"; done' sh "$@" 2>/dev/null)
  printf '%s\n' "$L" | sed "s/^./$(printf '\001')is &/"
  IFS=$NL; set -- $(want ht | while read -r x; do printf '%s\n' "$L" | grep -qxF -e "f $x" -e "fl $x" && printf '%s\n' "$x"; done); unset IFS
  [ $# = 0 ] || $TO $S awk -v MORE="$APMORE" "$APUT" "$@" 2>/dev/null
  want kin | while read -r x; do $S test -e "${x%/*}" 2>/dev/null; $S ls -A "${x%/*}" 2>/dev/null | B="${x##*/}." awk 'index($0,ENVIRON["B"])==1{ n=1 } END{ exit !n }' && printf '\001kin 1 %s\n' "$x" || printf '\001kin 0 %s\n' "$x"; done
  set +f
}

# apache_page <1 - журнал ошибок не прочитать> <1 - нужно только, кто собирает страницу>: по строкам set от apache_tree и ответам
# apache_disk - готовые строки для lost или "need".
apache_page() { URI="$Q" RAW="$PAGE" $NICE awk -v SITE="$SITE" -v CODE="$CODE" -v BLIND="$1" -v WHO="$2" -v MORE="$APMORE" "$APW$ARX"'
function need(kind,x){ if(!((kind,x) in Asked)){ Asked[kind,x]; print "need " kind " " x } needs++ }
function end(h,a,s){ Hw=h; Ha=a; Hs=s; return h }
function dunno(){ Lost=1; return end("?","","") }
# is: что лежит по пути, одной буквой. Пока ответа нет, считаем путь папкой: так за один вопрос узнаем больше.
function toolong(p,  i,n,q){ n=split(p,q,"/"); for(i=1;i<=n;i++) if(length(q[i])>255) return 1; return 0 }
function is(p,  x){ gsub(/\/\/+/,"/",p); if(p ~ /[^\/]\/$/){ x=is(substr(p,1,length(p)-1)); return x ~ /[fz]/?"n":x } if(p=="") p="/"; if(length(p)>255 && toolong(p)) return "?"; Seen=p; if(p in Is) return substr(Is[p],1,1); need("is",p); return "d" }
function has(id){ return (id in Mod) || Fm && id ~ /^(mod_rewrite[.]c|rewrite_module)$/ }
function first(s){ sub(/[ \t>].*/,"",s); return tolower(s) }
# piece: кусок настройки: srv - сам сервер, dir, fil и loc - разделы, ht - .htaccess, may - условие, которого мы не считаем.
function piece(k,p,re,up){ Sk[++sn]=k; Sp[sn]=p; Sr[sn]=re; Su[sn]=up; Sw[sn]=up?Sw[up]:""; Sz[sn]=0; Rn[sn]=0; return sn }
function line(x){ Sl[Cu,++Sz[Cu]]=x }
function feed(s,  c,a,w,k,x,no,i){ c=first(s); a=substr(s,length(c)+1)
  if(skip){ if(within=="proxy"){ if(c ~ /^(redirect|rewriterule)/) Pxr=1; if(c ~ /^(require|deny)$/ && tolower(a) !~ /all +granted/) Pxl=1 } if(c ~ /^<\//) skip--; else if(c ~ /^</) skip++; if(!skip) within=""; return } if(c ~ /^<\//){ if(dp) Cu=Sv[dp--]; return }
  if(c ~ /^</){ for(x=length(a);x>0 && substr(a,x,1)!=">";x--); if(x) a=substr(a,1,x-1); c=substr(c,2); k=words(a,w)
    if(c=="ifmodule"){ x=w[1]; no=sub(/^!/,"",x); if(has(x)==no) skip=1; else Sv[++dp]=Cu; return }
    if(c ~ /^(directory|files|location)(match)?$/){ no=(c ~ /match$/); x=w[1]; if(x=="~"){ no=1; x=w[2] } Sv[++dp]=Cu; Cu=piece(substr(c,1,3),x,no,Cu); return }
    if(c ~ /^limit/){ x=0; for(i=1;i<=k;i++) if(toupper(w[i])=="GET") x=1; if((c=="limit")!=x) skip=1; else Sv[++dp]=Cu; return }
    if(c ~ /^(require|proxy|macro|authn|authz)/){ if(c ~ /^require/) line("require ?"); if(c ~ /^proxy/) within="proxy"; skip=1; return }
    Sv[++dp]=Cu; Cu=piece("may","",0,Cu); return }
  if(c !~ /^(proxypass(match)?|proxyerroroverride|errordocument|sethandler|redirect.*|rewrite.*)$/ && c !~ MORE) return
  if(c=="proxyerroroverride"){ k=words(tolower(a),w); Over=(w[1]=="on" && k==1); if(w[1]=="on") for(i=2;i<=k;i++) if(w[i]==CODE) Over=1; return }
  if(c ~ /^(setenvif|browsermatch)/){ Names=Names " " s; return }
  if(Sk[Cu]=="may"){ x=Cu; while(Sk[Cu]=="may") Cu=Su[Cu]; line("may"); Cu=x; return }
  if(c=="rewritecond"){ args(a,w); x=Rn[Cu]+1; k=++Cn[Cu,x]; C1[Cu,x,k]=w[1]; C2[Cu,x,k]=w[2]; Co[Cu,x,k]=flags(w[3]); return }
  if(c=="rewriterule"){ args(a,w); x=++Rn[Cu]; Rp[Cu,x]=w[1]; Rs[Cu,x]=w[2]; Rf[Cu,x]=flags(w[3]); Rt[Cu,x]=s; if(x==1) line("rules"); return }
  line(s) }
# args: слова RewriteRule и RewriteCond. Их Apache режет иначе: обратная черта прячет пробел и сама остается.
function args(s,w,  n,q,i,c){ w[1]=w[2]=w[3]=""; for(n=1;n<=3;n++){ sub(/^[ \t]+/,"",s); q=substr(s,1,1); if(q=="\"" || q=="\047") s=substr(s,2); else q=""
    for(i=1;i<=length(s);i++){ c=substr(s,i,1); if(c=="\\" && (substr(s,i+1,1) ~ /[ \t]/ || q!="" && substr(s,i+1,1)==q)){ i++; continue } if(q=="" ? c ~ /[ \t]/ : c==q) break } w[n]=substr(s,1,i-1); s=substr(s,i+1) } }
# flags: [L,R=404] - в ",l,r=404,", длинные имена - в короткие.
function flags(x,  w,k,i,o,n,v){ if(x=="") return ","; gsub(/^\[|\]$/,"",x); k=split(x,w,","); o=","; for(i=1;i<=k;i++){ n=w[i]; gsub(/^[ \t]+|[ \t]+$/,"",n); v=""; if(match(n,/=/)){ v=substr(n,RSTART); n=substr(n,1,RSTART-1) } n=tolower(n); o=o ((n in Short)?Short[n]:n) v "," } return o }
function flag(f,n){ return index(f,"," n ",")>0 }
function given(f,n,  i,x){ i=index(f,"," n "="); if(!i) return ""; x=substr(f,i+length(n)+2); return substr(x,1,index(x,",")-1) }
# ht: разобранный .htaccess папки d; 0 - его нет.
function ht(d,  p,k,i,x){ p=(d=="/"?"":d) "/" Afn; k=p SUBSEP Fm; if(k in Hid) return Hid[k]; if(!(p in Is)){ need("ht",p); return 0 } x=Is[p]; if(x ~ /^([?]|fx)/){ Lost=1; return 0 } if(x !~ /^f/) return Hid[k]=0
  if(!(p in Hn)){ need("ht",p); return 0 } dp=0; skip=0; Cu=piece("ht",d,0,0); Sw[Cu]=p; Hid[k]=Cu; for(i=1;i<=Hn[p];i++) feed(Hl[p,i]); return Hid[k] }
# under: сколько знаков адреса u занимает приставка f, как ее сравнивают Alias, Redirect и ProxyPass; 0 - не подходит.
function under(u,f){ if(f=="" || index(u,f)!=1) return 0; return f ~ /\/$/ || length(u)==length(f) || substr(u,length(f)+1,1)=="/" ? length(f) : 0 }
# glob: маска раздела. Звездочка через косую черту не проходит.
function glob(p,s,  c){ if(p ~ /\[/){ Lost=1; return 0 } while(p!=""){ c=substr(p,1,1); if(c=="*"){ while(substr(p,1,1)=="*") p=substr(p,2); for(;;){ if(glob(p,s)) return 1; if(s=="" || substr(s,1,1)=="/") return 0; s=substr(s,2) } }
    if(s=="" || (c=="?" ? substr(s,1,1)=="/" : c!=substr(s,1,1))) return 0; p=substr(p,2); s=substr(s,2) } return s=="" }
function lay(id){ Ly[++nl]=id }
function start(  i){ nl=0; lay(Srv[0]); lay(Srv[1]); for(i=1;i<=nc;i++) lay(Lc[i]); eff() }
function base(p){ sub(/^.*\//,"",p); return p }
# subst: $1 из найденного регуляркой.
function subst(x,  o,c){ o=""; while(x!=""){ c=substr(x,1,1); if(c=="\\"){ o=o substr(x,2,1); x=substr(x,3) } else if(c=="&"){ o=o Gm[0]; x=substr(x,2) } else if(c=="$" && substr(x,2,1) ~ /[0-9]/){ o=o Gm[substr(x,2,1)+0]; x=substr(x,3) } else { o=o c; x=substr(x,2) } } return o }
# target: запрос уходит приложению x, u - остаток адреса.
function target(x,u,  p){ To=x; if(x !~ /(^|[|])fcgi:/) return end("proxy","",""); p=x; sub(/^.*fcgi:\/\//,"",p); p=(index(p,"/")?substr(p,index(p,"/")):"") u; gsub(/\/\/+/,"/",p); if(match(p,/[.]php\//)) p=substr(p,1,RSTART+3); return end("php",p,"") }
# redirect: ответ директивы Redirect: код отказа, "ext" - отправит дальше, "" - не о том. here - она стоит в разделе Location, и адреса в ней может не быть.
function redirect(s,here,src,  w,k,c,st,i,r){ k=words(s,w); c=tolower(w[1]); i=2; st=302
  if(c=="redirectpermanent") st=301; else if(c!="redirecttemp" && tolower(w[2]) ~ /^([0-9]+|permanent|temp|seeother|gone)$/){ st=tolower(w[2]); st=st=="permanent"?301:st=="temp"?302:st=="seeother"?303:st=="gone"?410:st+0; i=3 }
  if(k-i+1==(st>=300 && st<400)) r=here; else r=c=="redirectmatch"?rx(w[i],U,0):under(U,w[i])>0
  if(r=="?") return r; if(!r) return ""; if(st>=300 && st<400) return "ext"; Rule=s; From=src; return st }
# ordered: первая из директив сервера, которой подошел адрес: сначала свой блок сайта, потом общая настройка.
function ordered(re,fn,  k,id,j,x){ for(k=1;k>=0;k--){ id=Srv[k]; for(j=1;j<=Sz[id];j++) if(first(Sl[id,j]) ~ re){ x=fn=="r"?redirect(Sl[id,j],0,""):fn=="p"?proxied(Sl[id,j]):aliased(Sl[id,j]); if(x!="") return x } } return "" }
function proxied(s,  w,r){ words(s,w); if(tolower(w[1])=="proxypass"){ r=under(U,w[2]); if(!r) return ""; if(w[3]=="!") return "no"; target(w[3],substr(U,r+1)); return "done" }
  r=rx(w[2],U,0); if(r!=1) return r?r:""; if(w[3]=="!") return "no"; r=subst(w[3]); target(r,r==w[3]?U:""); return "done" }
function aliased(s,  w,r,c,x){ words(s,w); c=tolower(w[1]); x=w[3]; if(c ~ /^(wsgi|virtual)/) return c ~ /match$/ || under(U,w[2]) ? "?" : ""
  if(c ~ /match$/){ r=rx(w[2],U,0); if(r!=1) return r?r:""; x=subst(x) } else { r=under(U,w[2]); if(!r) return ""; Cp=w[2]; Cr=x; sub(/\/$/,"",Cp); sub(/\/$/,"",Cr); Al=x; Af=w[2]; x=x substr(U,r+1) }
  if(x !~ /^\//) return "?"; cgi=(c ~ /^script/); F=x; return "done" }
# walk: Apache идет по папкам до первой части пути, которой нет или которая не папка; остальное - PI. По дороге собирает разделы и .htaccess.
function walk(  q,k,i,d,x,s,j,r){ PI=""; Ov=" none "; gsub(/\/\/+/,"/",F); k=split(substr(F,2),q,"/"); nl=0; lay(Srv[0]); lay(Srv[1]); x=""; for(i=1;i<=k;i++) if(q[i]!=""){ x=x "/" q[i]; is(x) }
  d=""; s="d"; dirs("/",0); for(i=1;i<=k;i++){ if(q[i]=="") continue; x=d "/" q[i]; s=is(x); if(s=="?"){ Lost=1; return } d=x; if(s!="d") break; dirs(d,i) }
  if(s=="d"){ if(F ~ /\/$/) d=d "/" } else for(i++;i<=k;i++) PI=PI "/" q[i]
  F=d; St=s; D=F; if(St!="d" || F ~ /\/$/) sub(/\/[^\/]*$/,"",D)
  for(j=1;j<=sn;j++) if(Sk[j]=="dir" && Sr[j] && Su[j] && Sk[Su[j]]=="srv"){ r=rx(Sp[j],D,0); if(r=="?" || r!=rx(Sp[j],D "/",0) || St!="d" && r!=rx(Sp[j],F,0)){ Lost=1; return } if(r) lay(j) }
  x=St=="d"?"":base(F); s=nl; for(i=1;i<=s;i++) for(j=1;j<=sn;j++) if(Sk[j]=="fil" && Su[j]==Ly[i]){ r=Sr[j]?rx(Sp[j],x,0):glob(Sp[j],x); if(r=="?"){ Lost=1; return } if(r) lay(j) }
  for(i=1;i<=nc;i++) lay(Lc[i]) }
# dirs: разделы Directory и .htaccess папки d, до которой от корня n частей.
function dirs(d,n,  k,j,p,i,w,m,x,ov){ for(k=0;k<=1;k++) for(j=1;j<=sn;j++) if(Sk[j]=="dir" && !Sr[j] && Su[j]==Srv[k]){ p=Sp[j]; if(p ~ /[^\/]\/$/) sub(/\/$/,"",p); if(n!=(p=="/"?0:gsub(/\//,"/",p)) || p!=d && !(p ~ /[*?\[]/ && glob(p,d))) continue
    lay(j); for(i=1;i<=Sz[j];i++){ x=first(Sl[j,i]); if(x=="allowoverridelist") Ov="?"; else if(x=="allowoverride"){ m=words(tolower(Sl[j,i]),w); Ov=" "; for(x=2;x<=m;x++) Ov=Ov w[x] " " } } }
  ov=Ov; if(Fo && index(d "/",DR "/")==1) ov=" all "; if(ov==" none ") return; x=ht(d); if(!x) return; if(ov=="?"){ Lost=1; return } Oa[x]=ov; lay(x) }
# lets: разрешает ли AllowOverride директиву c в .htaccess.
function lets(c,ov){ return ov ~ / all / || c=="may" || (c ~ /^(directory|fallback)/ ? ov ~ / indexes / : c ~ /^(options|checkspelling)/ ? ov ~ / options/ : c ~ /^require/ ? ov ~ / authconfig / : c ~ /^(deny|allow)/ ? ov ~ / limit / : ov ~ / fileinfo /) }
function ext(x){ sub(/^[.]/,"",x); return tolower(x) }
# eff: что в итоге действует на запрос. Каждый следующий кусок перекрывает прежние.
function eff(  i,j,id,s,c,w,k,x,z,on,dxs,ls){ H=""; Ft=""; split("",Ah); split("",At); split("",Act); Dx=" index.html"; dxs=0; Ds="on"; Dc=0; Fb=""; Fbs=0; Sym=1; Multi=0; Ed=""; Spell=0; Lock=0; ls=0; nr=0; Re=0; Rw=0; Rb=""; Slashless=0; Pe=1; Inh=0; seen=0; Tail=1
  for(i=1;i<=nl;i++){ id=Ly[i]; for(j=1;j<=Sz[id];j++){ s=Sl[id,j]; c=first(s); if((id in Oa) && !lets(c,Oa[id])){ if(Oa[id] ~ / nonfatal=/) continue; Lost=1; return } k=words(s,w); x=w[2]; z=tolower(x)
    if(c=="may"){ Lost=1; return }
    if(c=="sethandler") H=z=="none"?"":x; else if(c=="forcetype") Ft=z=="none"?"":x
    else if(c=="addhandler"){ for(z=3;z<=k;z++) Ah[ext(w[z])]=x } else if(c=="addtype"){ for(z=3;z<=k;z++) At[ext(w[z])]=x } else if(c=="removehandler"){ for(z=2;z<=k;z++) delete Ah[ext(w[z])] } else if(c=="removetype"){ for(z=2;z<=k;z++) delete At[ext(w[z])] }
    else if(c=="action") Act[x]
    else if(c=="directoryindex"){ if(dxs!=id){ Dx=""; dxs=id } if(z=="disabled" && k==2) Dx=""; else for(z=2;z<=k;z++) Dx=Dx " " w[z] }
    else if(c=="directoryindexredirect"){ if(z!="off") Lost=1 } else if(c=="directoryslash") Ds=z; else if(c=="directorycheckhandler") Dc=(z=="on"); else if(c=="fallbackresource"){ Fb=z=="disabled"?"":x; Fbs=id }
    else if(c=="options"){ for(z=2;z<=k;z++){ x=tolower(w[z]); if(z==2 && x !~ /^[+-]/) Sym=Multi=0; on=(x !~ /^-/); sub(/^[+-]/,"",x); if(x=="all" || x ~ /^(followsymlinks|symlinksifownermatch)$/) Sym=on; else if(x=="multiviews") Multi=on } }
    else if(c=="errordocument"){ if(x==CODE) Ed=w[3] } else if(c=="checkspelling") Spell=(z=="on"); else if(c=="passengerenabled") Pe=(z!="off"); else if(c=="acceptpathinfo") Tail=(z!="off")
    else if(c=="require"){ if(ls!=id){ ls=id; Lock=0 } if(z!="all" || tolower(w[3])!="granted") Lock=1 } else if(c=="deny"){ ls=id; Lock=1 } else if(c=="allow"){ ls=id; Lock=(tolower(w[3])!="all") }
    else if(Sk[id]=="srv"){ if(c=="rewriteengine") Re=(z=="on"); continue } # действует и на .htaccess
    else if(c ~ /^redirect/){ Rd[++nr]=s; Ri[nr]=id }
    else if(c ~ /^(rewrite|rules)/){ if(Sk[id] !~ /^(dir|ht)$/ || Sk[id]=="dir" && (Sr[id] || Sp[id] ~ /[*?\[]/)){ Lost=1; return } if(Rw!=id){ if(Rn[Rw]) seen=1; if(Inh) Lost=1; Rw=id; Rb=""; Rdir=Sp[id]; if(Rdir ~ /[^\/]\/$/) sub(/\/$/,"",Rdir) }
      if(c=="rewriteengine") Re=(z=="on" || Fe && Sk[id]=="ht" && Rn[id]>0); else if(c=="rewritebase") Rb=x; else if(c=="rules"){ if(Fe && Sk[id]=="ht") Re=1 } else if(c=="rewriteoptions"){ if(tolower(s) ~ /inherit/){ Inh=1; if(seen) Lost=1 } if(tolower(s) ~ /mergebase/) Lost=1; if(tolower(s) ~ /allownoslash/) Slashless=1 } }
    else if(c ~ /^(alias|scriptalias|perl|jk)/) Lost=1 } } }
# ev: подстановки в правилах. Есть то, чего tim не знает, - unk.
function ev(s,  o,c,j){ o=""; while(s!=""){ c=substr(s,1,1)
    if(c=="\\"){ o=o substr(s,2,1); s=substr(s,3) } else if(c ~ /[$%]/ && substr(s,2,1) ~ /[0-9]/){ if(c=="%" && Cbad) unk=1; o=o (c=="$"?Gr[substr(s,2,1)+0]:Gc[substr(s,2,1)+0]); s=substr(s,3) }
    else if(c ~ /[$%]/ && substr(s,2,1)=="{"){ j=index(s,"}"); if(c=="$" || !j){ unk=1; return "" } o=o val(substr(s,3,j-3)); s=substr(s,j+1) } else { o=o c; s=substr(s,2) } } return o }
function val(v,  x){ x=toupper(v)
  if(x=="REQUEST_URI") return U; if(x=="REQUEST_FILENAME" || x=="SCRIPT_FILENAME") return F; if(x=="PATH_INFO") return PI; if(x=="QUERY_STRING") return A; if(x=="REQUEST_METHOD") return "GET"; if(x=="HTTP_HOST" || x=="SERVER_NAME") return SITE
  if(x=="DOCUMENT_ROOT") return DR; if(x=="CONTEXT_PREFIX") return Cp; if(x=="CONTEXT_DOCUMENT_ROOT") return Cr!=""?Cr:DR; if(x=="IS_SUBREQ") return inner?"true":"false"
  if(Tls!=""){ if(x=="HTTPS") return Tls; if(x=="REQUEST_SCHEME") return "https"; if(x=="SERVER_PORT") return 443 }
  if(x ~ /^(HTTP_COOKIE|HTTP_ACCEPT|REMOTE_USER|REMOTE_IDENT|AUTH_TYPE|HTTP:(AUTHORIZATION|COOKIE|ACCEPT|RANGE|UPGRADE|X-REQUESTED-WITH|X-PURPOSE|X-MOZ|IF-.*|ACCEPT-LANGUAGE|PROFILE|X-WAP-PROFILE))$/) return ""
  if(x=="HTTP_REFERER") return "https://" SITE "/"; if(x=="THE_REQUEST") return "GET " ENVIRON["RAW"] " HTTP/1.1"
  if(x=="ENV:REDIRECT_STATUS") return hop?"200":""; if(x ~ /^ENV:/){ v=substr(v,5); if(v in Ev){ if(Ev[v]=="\002") unk=1; else return Ev[v] } else if(v ~ /^(REDIRECT_|UNIQUE_ID|PATH|LANG|APACHE)/ || index(Names,v)) unk=1; return "" }
  unk=1; return "" }
function either(a,b){ return a==1 || b==1 ? 1 : a=="?" || b=="?" ? "?" : 0 }
function cond(id,i,c,  t,p,no,r,x){ unk=0; p=C2[id,i,c]; if(tolower(C1[id,i,c])=="expr") return "?"; t=ev(C1[id,i,c]); if(unk) return "?"; no=sub(/^!/,"",p)
  if(p ~ /^-[a-zA-Z]+$/){ if(p !~ /^-[dfslhL]$/) return "?"; if(t=="") r=0; else if(t !~ /^\// || t ~ /\/\.\.?(\/|$)/) return "?"; else { x=is(t); if(x=="?") return x; r=(p=="-d"?x=="d":p=="-f"?x ~ /[fz]/:p=="-s"?x=="f":(Seen in Is) && Is[Seen] ~ /l$/) } }
  else if(p ~ /^=/){ p=substr(p,2); if(p=="\"\"") p=""; r=(flag(Co[id,i,c],"nc")?tolower(p)==tolower(t):p==t "") } else if(p ~ /^[<>-]/) return "?"
  else { if(C1[id,i,c] ~ /THE_REQUEST/ && p ~ /HTTP|[0-9]/) return "?"; r=rx(p,t,flag(Co[id,i,c],"nc")); if(r=="?") return r; if(r && !no){ split("",Gc); for(x in Gm) Gc[x]=Gm[x]; Cbad=0 } }
  return no?!r:r }
# conds: все условия правила. Если после последнего стоит [OR], Apache считает их выполненными.
function conds(id,i,  c,n,r,any,u){ split("",Gc); Cbad=0; n=Cn[id,i]+0; any=0; u=0; for(c=1;c<=n;c++){ r=cond(id,i,c); if(r=="?") Cbad=1
    if(flag(Co[id,i,c],"or")){ if(c==n) break; if(r==1){ while(c<n && flag(Co[id,i,c],"or")) c++; any=0 } else any=either(any,r); continue } r=either(any,r); any=0; if(r==0) return 0; if(r=="?") u=1 } return u?"?":1 }
function status(f,  x){ if(flag(f,"f")) return 403; if(flag(f,"g")) return 410; if(flag(f,"r")) return 302; x=given(f,"r"); return x==""?0:x=="permanent"?301:x ~ /^[0-9]+$/?x+0:302 }
function envs(f,sure,  p,x,k){ p=f; while((x=given(p,"e"))!=""){ p=substr(p,index(p,",e=")+2); k=index(x,":"); if(!k){ if(x !~ /^!/) Ev[x]=""; continue } unk=0; if(sure!="") sure=ev(substr(x,k+1)) "\001"; Ev[substr(x,1,k-1)]=(sure=="" || unk)?"\002":substr(sure,1,length(sure)-1) } }
# rewrite: правила куска id; dir пусто - это правила самого сервера. Ответ: "" - не сработали, return, ext, proxy, pass, local, next или "?".
# Пробел в параметрах после подстановки новые версии Apache встречают кодом 403, а прежние нет.
# Полный адрес своего же сайта Apache то отдает посетителю, то сводит к пути: зависит от порта в ServerName.
# О правиле с неизвестным условием иногда все же ясно: сработай оно, ответ был бы другим.
function rewrite(id,dir,  of,chg,i,n,f,p,no,s,r,st,t,x,raw){ if(dir=="") F=U; of=F; chg=0; n=Rn[id]
  for(i=1;i<=n;i++){ f=Rf[id,i]; p=Rp[id,i]; if(inner && flag(f,"ns")) continue; no=sub(/^!/,"",p); s=F PI; if(dir!="" && index(s,dir "/")==1) s=substr(s,length(dir)+2)
    r=rx(p,s,flag(f,"nc")); split("",Gr); if(r==1) for(x in Gm) Gr[x]=Gm[x]; if(no && r!="?"){ r=!r; split("",Gr) } if(r!=0){ x=conds(id,i); r=r=="?" && x!=0?"?":x } st=status(f); raw=Rs[id,i]
    if(r=="?"){ if(st>=400){ if(st==CODE) Cds=Cds " " st } else if(!(st || !flag(f,"p") && raw ~ /^https?:/ && !index(raw,"://" SITE "/") || raw=="-" && f ~ /^,((e=[^,]*|nc|ns|ne|co=[^,]*),)*$/)) return "?"; envs(f,""); r=0 }
    if(!r){ while(i<n && flag(Rf[id,i],"c")) i++; continue } if(f ~ /,(h|t|n)[=,]/) return "?"; envs(f,1)
    if(st>=400){ Rule=Rt[id,i]; From=Sw[id]; end("return",st,""); return "return" } if(st) return "ext"
    if(raw!="-"){ unk=0; t=ev(raw); if(unk) return "?"; x=index(t,"?"); if(x){ p=substr(t,x+1); t=substr(t,1,x-1); A=flag(f,"qsa") && A!=""?p "&" A:p; if(A ~ /[ \001-\037]/ && (CODE==403 || Fo+Fm+Fe)) return "?" } else if(flag(f,"qsd")) A=""
      if(flag(f,"p")){ target(t,""); St="p"; return "proxy" } if(match(t,/^[a-z][a-z0-9+.-]*:\/\//)){ x=tolower(substr(t,RLENGTH+1)); return index(x,SITE)==1 && substr(x,length(SITE)+1,1) ~ /^[\/:]?$/ ? "?" : "ext" } if(t=="" && dir=="") return "?"
      if(dir!="" && t !~ /^\//) t=dir "/" t; if(t ~ /\/\.\.?(\/|$)/) return "?"; F=t; chg=1; if(flag(f,"dpi")) PI=""; st=raw }
    if(flag(f,"end")){ NoRw=1; break } if(flag(f,"pt") && dir==""){ if(chg && F !~ /^\//) return "?"; if(chg) U=F; return chg?"pass":"" } if(flag(f,"l") || flag(f,"pt")) break; i+=given(f,"s") }
  if(!chg) return ""
  if(dir==""){ if(F !~ /^\//) return "?"; x=F; if(match(substr(F,2),/\//)) x=substr(F,1,RSTART); x=is(x); if(x=="?") return x; if(x=="n") F=DR F; else if(st ~ /^[$%]/) return "?"; return "local" }
  if(F==of) return ""; x=F; F=of; t=Rb; sub(/\/$/,"",t)
  if(Rb!=""){ if(index(x,dir "/")==1) x=t substr(x,length(dir)+1) } else if(index(x,DR "/")==1) x=substr(x,length(DR)+1); else if(Cr!="" && index(x,Cr "/")==1) x=Cp substr(x,length(Cr)+1)
  if(x !~ /^\//) return "?"; end("next",x,""); Fr=Sw[id]; return "next" }
# late: Redirect из .htaccess и разделов Apache выполняет последним, даже когда страницу уже решено отдать приложению.
function late(  i,j,k,r){ for(i=nr;i>0;i=j-1){ for(j=i;j>1 && Ri[j-1]==Ri[i];j--); for(k=j;k<=i;k++){ r=redirect(Rd[k],Sk[Ri[k]]=="loc",Sw[Ri[k]]); if(r=="?") return dunno(); if(r=="ext") return end(r,"",""); if(r!="") return end("return",r,"") } } return "" }
# away: запрос уходит приложению прямо из настройки сервера. Папок он не проходит, а разделы Location на него действуют.
function away(  h,a,s){ h=Hw; a=Ha; s=Hs; start(); Dx=""; if(Lost || Pxr) return dunno(); if(Lock || Pxl) Locked=1; if(late()!="") return Hw; St="p"; return end(h,a,s) }
# spared: переменная no-proxy отменяет ProxyPass.
function spared(){ return tolower(Names) ~ /no-proxy/ || ("no-proxy" in Ev) }
# request: один проход по адресу U. sub_=1 - Apache сам пробует главную страницу папки. Итог: file, php, proxy, return, dir, next, ext, "?".
function request(sub_,  r,i,j,k,w,go_,ga,q,sU,sF,sP,fb,al,af,ed,px,ln){ inner=sub_; nc=0; PI=""; Cp=""; Cr=""; Al=""; Af=""; cgi=0; St=""; px=""; ln=0; F=""; Rw=0
  for(i=0;i<=1;i++) for(j=1;j<=sn;j++) if(Sk[j]=="loc" && Su[j]==Srv[i]){ r=Sr[j]?rx(Sp[j],U,0):Sp[j] ~ /[*?\[]/?glob(Sp[j],U):under(U,Sp[j])>0; if(r=="?") return dunno(); if(!r) continue; Lc[++nc]=j; for(k=1;k<=Sz[j];k++) if(first(Sl[j,k]) ~ /^proxypass(match)?$/){ words(Sl[j,k],w); px=w[2]; ln=Sr[j]?0:length(Sp[j]) } }
  r=""; if(!NoRw && Son && Sid){ r=rewrite(Sid,""); if(r=="?") return dunno(); if(r=="return"){ start(); return Hw } if(r=="ext") return end(r,"",""); if(r=="proxy") return away() }
  if(r!="local"){ if(px!="" && px!="!"){ if(spared()) return dunno(); target(px,ln?substr(U,ln+1):""); return away() } r=px=="!"?"":ordered("^proxypass(match)?$","p"); if(r=="done") return spared()?dunno():away(); if(r=="?") return dunno()
    r=ordered("^redirect","r"); if(r=="?") return dunno(); if(r=="ext") return end(r,"",""); if(r!=""){ start(); return end("return",r,"") }
    r=ordered("^(script|wsgiscript|virtualscript)?alias(match)?$","a"); if(r=="?" || r=="" && (Virt || DR=="")) return dunno(); if(r=="") F=DR U }
  walk(); if(!Lost) eff(); if(Lost) return dunno(); if(Lock) Locked=1; go_=""; fb=Fb; sU=U; sF=F; sP=PI; ga=A; al=Al; af=Af; ed=Ed
  if(!NoRw && Re && Rn[Rw] && has("rewrite_module") && !(St=="d" && F !~ /\/$/ && !Slashless)){ if(!Sym) return dunno(); r=rewrite(Rw,Rdir); if(r=="?") return dunno(); if(r=="ext") return end(r,"",""); if(r=="return") return Hw; if(r=="proxy"){ i=Hw; j=Ha; k=Hs; return late()!=""?Hw:end(i,j,k) } if(r=="next"){ go_=Ha; ga=A } }
  if(late()!="") return Hw
  if(St=="d"){ if(U !~ /\/$/) return Ds=="off"?dunno():end("ext","",""); if(go_!=""){ A=ga; return end("next",go_,"") }
    if(!sub_ && !(Dc && H!="")){ k=split(Dx (fb!=""?" " fb:""),q," "); for(i=1;i<=k;i++){ U=q[i] ~ /^\//?q[i]:sU q[i]; A=""; request(1); if(Lost || Hw=="ext" || Hw=="return" && Ha!=404) return dunno(); if(St ~ /[fzp]/){ if(Hw!="next") A=ga; return Hw } } }
    return end("dir","","") }
  r=Handler(); if(St=="n" && H=="" && (r=="" || r ~ /^type:/) && go_=="" && fb!="" && !sub_){ if(fb !~ /^\//) return dunno(); k=Sw[Fbs]; U=fb; A=""; request(1); if(Lost || Hw ~ /^(ext|return|dir)$/) return dunno(); if(St ~ /[fzp]/){ Fr=k; A=ga; return Hw } U=sU; F=sF; PI=sP; St="n"; Al=al; Af=af; Ed=ed; return end("file",F PI,"") }
  if(go_!=""){ A=ga; return end("next",go_,"") } return serve() }
# Handler: чем Apache займет файл по его расширениям, если SetHandler об этом не сказал. Тип с именем PHP - тоже обработчик.
function Handler(  q,k,i,h,t,x){ if(cgi) return "cgi-script"; h=""; t=""; k=split(base(F),q,"."); for(i=2;i<=k;i++){ x=tolower(q[i]); if(x in Ah) h=Ah[x]; t=(x in At)?At[x]:"" } if(Ft!="") t=Ft; return h=="" && t ~ /php|httpd-cgi/ ? "type:" t : h }
function serve(  h,x){ h=H!=""?H:Handler(); x=h; sub(/^type:/,"",x)
  if(St=="n"){ if(Multi && has("negotiation_module") && H==""){ if(!(F in Kin)) need("kin",F); else if(Kin[F]) return dunno() } if(Spell && has("speling_module") || Pe && has("passenger_module")) return dunno() }
  if(x in Act) return dunno(); if(h ~ /^proxy:/) return target(substr(h,7),F PI); if(PI!="" && !Tail && h ~ /php|cgi/) return dunno(); if(h ~ /php/) return Php?end("php",F,"s"):h ~ /^type:/?end("file",F PI,""):dunno(); if(h ~ /cgi/) return end("php",F,"s")
  return h=="" || h=="default-handler" ? end("file",F PI,"") : dunno() }
function solve(  t,x){ To=""; U=ENVIRON["URI"]; gsub(/\/\/+/,"/",U); A=index(ENVIRON["RAW"],"?")?substr(ENVIRON["RAW"],index(ENVIRON["RAW"],"?")+1):""; NoRw=0; hop=0; Lost=0; Locked=0; Cds=""; Rule=""; From=""; Fr=""; split("",Ev); split("",Oa)
  for(t=1;t<=11;t++){ request(0); if(Lost || Hw!="next") break; U=Ha; hop=1; split("",Eo); for(x in Ev) Eo["REDIRECT_" x]=Ev[x]; split("",Ev); for(x in Eo) Ev[x]=Eo[x] }
  if(WHO && !Lost) return
  if(Lost || Hw=="return" && Ha!=CODE || Hw ~ /^(ext|dir|next)$/ || Hw=="file" && CODE!=404 || Locked && CODE==403 && BLIND && Hw!="return") end("?","","") }
# shown: директива для показа. Слова, которых нет в самом адресе, закрываем: в правилах бывают и чужие страницы, и пароли.
function shown(s,  c,w,q,k,i,n,o){ c=s; sub(/[ \t].*/,"",c); s=substr(s,length(c)+1); if(tolower(c)!="rewriterule") return c hush(s)
  args(s,w); o=c; for(i=1;i<=2;i++) o=o " " (w[i] ~ /[ \t]/ ? "\"" hush(w[i]) "\"" : hush(w[i])); if(w[3]=="") return o; gsub(/^\[|\]$/,"",w[3]); k=split(w[3],q,",")
  for(i=1;i<=k;i++){ n=q[i]; gsub(/^[ \t]+|[ \t]+$/,"",n); if(tolower(n) !~ /^(r|redirect)=[a-z0-9]+$/){ if(match(n,/=/)) n=substr(n,1,RSTART); sub(/=$/,"",n); if(!(tolower(n) in Known)) n="***"; else if(q[i] ~ /=/) n=n "=***" } o=o (i>1?",":" [") n } return o "]" }
function hush(s,  o,r,c,u){ u=tolower(ENVIRON["URI"]); o=""; while(s!=""){ r=""; while(s!="" && !index(Punct,c=substr(s,1,1))){ r=r c; s=substr(s,2) }
    if(r!=""){ o=o (index(u,tolower(r)) || length(r)<5 && r ~ /^([a-z]+|[0-9]+|.)$/ ? r : "***"); continue }
    if(c=="\\") r=substr(s,1,2); else if(c=="[" && match(substr(s,3),/\]/)) r=substr(s,1,RSTART+2); else r=c; o=o r; s=substr(s,length(r)+1) } return o }
# whose: кто собирает страницу: адрес приложения, "-" - сам Apache, "one" - не понять, но собирать ее может только приложение, иначе "?".
function whose(  x,i,j,p){ if(Hw=="php" && Hs=="s" || Hw=="file" && St ~ /[fz]/) return "-"
  if((Hw=="proxy" || Hw=="php") && To!=""){ x=To; if(x ~ /^unix:/) sub(/[|].*/,"",x); else { p=tolower(x); sub(/:.*/,"",p); sub(/^[a-zA-Z0-9]+:\/\//,"",x); sub(/^[^\/]*@/,"",x); sub(/\/.*/,"",x); if(p=="balancer") x="balancer:" x; else if(x !~ /:[0-9]+$/) x=x ":" (p ~ /^(https|wss|h2)$/?443:p=="fcgi"?8000:p=="ajp"?8009:p=="scgi"?4000:80) }
    return x ~ /[$%{ ]/ ? "?" : x }
  if(Php) return "?"; for(i=1;i<=cf;i++) if(other(substr(Cf[i],3))) return "?"; for(i in Hn) for(j=1;j<=Hn[i];j++) if(other(Hl[i,j]) || tolower(Hl[i,j]) ~ /^(sethandler|rewriterule.*[[,]p(roxy)?[],])/) return "?"; return "one" }
function other(s){ s=tolower(s); return s ~ /^((virtual|wsgi)?script|wsgi|jk|perl|passenger|action|(set|add)handler[ \t]*[^ \t])/ && s !~ /^(set|add)handler[ \t]+["\047]?(proxy:|none|default-handler)/ }
# front: что поправить в .htaccess или вокруг него, чтобы адрес дошел до index.php. Пробуем по одному, потом вместе.
function front(  Q,i,vague,x,k){ vague=0; split("100 010 001 110 101 011 111",Q," "); for(i=1;i<=7;i++){ x=Q[i]; Fo=substr(x,1,1)+0; Fm=substr(x,2,1)+0; Fe=substr(x,3,1)+0; if(Fm && ("rewrite_module" in Mod)) continue; solve(); if(needs) return ""; if(Hw!="file") vague=1; if(Hw=="php" && is(Ha) !~ /[fz]/){ if(needs) return ""; continue } if(Hw ~ /^(php|proxy)$/ && Fr!="") return "front|" (Fo?" override":"") (Fm?" module":"") (Fe?" engine":"") "|" Fr }
  if(is(DR "/index.php") !~ /[fz]/) return ""; x=DR "/" Afn; k=is(x); return k=="n"?"front|none|" x:k ~ /[fz]/ && !vague?"front|rules|" x:"" }
BEGIN{ i=split("last l redirect r forbidden f gone g nocase nc ornext or qsappend qsa qsdiscard qsd passthrough pt proxy p chain c skip s next n handler h type t env e nosubreq ns discardpath dpi noescape ne cookie co",w," "); for(;i>0;i-=2){ Short[w[i-1]]=w[i]; Known[w[i-1]]; Known[w[i]] } i=split("l r end b bnp bctls ub ubne",w," "); for(;i>0;i--) Known[w[i]]; Punct=" \t!\"#$%&\047()*+,./:;<=>?@[\\]^`{|}~" }
/^\001/{ k=index($0," "); c=k?substr($0,2,k-2):""; v=substr($0,k+1); src=""; k=index(v," "); if(c=="is") Is[substr(v,k+1)]=substr(v,1,k-1); else if(c=="kin") Kin[substr(v,k+1)]=substr(v,1,1)+0; else if(c=="file"){ src=v; Hn[v]=0 } next }
src!=""{ Hl[src,++Hn[src]]=$0; next }
/^mod /{ Mod[substr($0,5)]; next }
/^(root|tls|loud|vhost) /{ k=index($0," "); Set[substr($0,1,k-1)]=substr($0,k+1); next }
/^cfg /{ Cf[++cf]=substr($0,5) }
END{ DR=Set["root"]; sub(/\/$/,"",DR); Tls=Set["tls"]; Afn=".htaccess"; Son=0; for(i in Mod) if(i ~ /^(mod_)?php/) Php=1
  for(k=0;k<=1;k++){ Srv[k]=Cu=piece("srv","",0,0); dp=0; skip=0; for(i=1;i<=cf;i++) if(substr(Cf[i],1,1)==k "") feed(substr(Cf[i],3)) }
  for(k=0;k<=1;k++){ id=Srv[k]; for(j=1;j<=Sz[id];j++){ words(Sl[id,j],w); c=tolower(w[1]); x=tolower(w[2]); if(c=="may" || c=="rewriteoptions" && tolower(Sl[id,j]) ~ /inherit/) Never=1; else if(c ~ /^(virtual|jk)/ || c ~ /^perl.*handler/) Virt=1; else if(c=="accessfilename") Afn=w[2]; else if(c=="rewriteengine") Son=(x=="on"); else if(c=="mergeslashes" && x=="off" && ENVIRON["URI"] ~ /\/\//) Never=1 } }
  Sid=Srv[Set["vhost"]+0]; if(!Rn[Sid]) Sid=0; if(ENVIRON["URI"] ~ /^\/~/ && has("userdir_module") || tolower(ENVIRON["RAW"]) ~ /^[^?]*%2f/) Never=1
  if(Never) end("?","",""); else solve(); if(needs) exit; if(WHO){ print "goes " whose(); exit } how=Hw; arg=Ha; s=Hs; ep=Ed; cds=Cds; rule=Rule; from=From; al=Al; af=Af; dx=Dx; sub(/^ /,"",dx); sub(/^ /,"",cds); fr=""
  if(how=="?"){ ep=""; for(i=1;i<=sn;i++) for(j=1;j<=Sz[i];j++){ words(Sl[i,j],w); if(tolower(w[1])=="errordocument" && w[2]==CODE) ep="-" } dx="" }
  if(ep ~ /^\//){ sub(/[?#].*/,"",ep); if(how=="file" && ep ~ /^\/index[.]php(\/|$)/) how="kept" } else if(ep!="") ep=tolower(ep)=="default"?"":"-"
  if(how=="file" && St=="n" && al=="" && index(arg,DR "/")==1){ fr=front(); if(needs) exit }
  print "loc|" how "|" (how ~ /^(file|php|kept|return)$/?arg:"") "|" DR "|" al "|" dx "|" (how ~ /^(file|kept)$/ && Set["loud"]==""?"e":"") s (Over?"o":"") "|" cds "|" ep "|" af
  if(rule!="" && how=="return") print "rule|" from "|" shown(rule); if(fr!="") print fr }'; }

# began <процесс>: когда он запущен.
began() { { read -r l < "/proc/$1/stat"; } 2>/dev/null && echo "$l" | awk -v B="$BOOT" '{ sub(/^.*\) /,""); print int(B+$20/100) }'; }
# apache_way: пройти путь страницы до конца, спрашивая диск о том, чего не хватает. Ключи - как у apache_page.
apache_way() {
  Q=$(decode "${PAGE%%\?*}"); O2=; case $Q in */../*|*/..|*/./*|*'|'*) return 1;; esac
  C=$(up set); n=0
  while :; do n=$((n+1)); O2=$(printf '%s\n' "$C" | apache_page "$1" "$2"); x=$(printf '%s\n' "$O2" | grep '^need ')
    [ -n "$x" ] || break
    [ $n -lt 25 ] && [ "$(left)" -gt 8 ] || { O2=; break; }
    C="$C
$(printf '%s\n' "$x" | apache_disk)"
  done
}
# apache_goes: GOES - куда Apache отдает эту страницу: адреса приложения, "-" - собирает ее сам, "?" - не понять.
apache_goes() {
  apache_way "" 1; GOES=$(printf '%s\n' "$O2" | sed -n 's/^goes //p'); GOES=${GOES:-?}
  members() { printf '%s\n' "$N" | awk -v B="$1" '$1=="up" && $2==B{ for(i=3;i<=NF;i++) print $i; n=1 } END{ if(!n) print B }'; }
  case $GOES in balancer:*) GOES=$(members "${GOES#balancer:}");;
  one) GOES=$(printf '%s\n' "$N" | awk '$1 ~ /_pass$/{ x=$2; sub(/^http:\/\//,"",x); if(!s[x]++) print x }'); case $GOES in ''|*"
"*) GOES='?';; *) GOES=$(members "$GOES");; esac;; esac
}
# apache_gone: готовый ответ для lost: чем кончается адрес и с какого времени Apache живет с нынешней настройкой.
apache_gone() {
  blind=; for x in $(printf '%s\n' "$N" | sed -n 's/^error_log \([^ ]*\).*/\1/p'); do [ "$(state "$x")" = ok ] || blind=1; done
  apache_way "$blind" "" || return 0
  [ "$HOW" = files ] || O2=
  # Правила сайта часто лежат рядом под именем, которого Apache не читает: htaccess.txt, .htaccess.bak.
  case $O2 in *'front|none|'*) x=$($S ls -A "$(printf '%s\n' "$O2" | sed -n 's/^front|none|\(.*\)\/[^/]*$/\1/p')" 2>/dev/null | grep -i '^[._]*htaccess.' | head -1); [ -z "$x" ] || O2="$O2
spare|$x";; esac
  # Новее всех из файлов, от которых зависит этот сайт: его могли поправить, а Apache не перечитал. Модули и сайты включают
  # ссылкой, у нее свое время. Если новое только время записи о файле, могли сменить и одни права: тогда в конце "?".
  L=$(up read); NL='
'; set -f; IFS=$NL; set -- $L; unset IFS
  f=$([ $# = 0 ] || $TO $S sh -c 'export LC_ALL=C; stat -c "%F|%Z|%Z|%n" "$@" | grep "^symbolic link|"; stat -L -c "f|%Y|%Z|%n" "$@"' sh "$@" 2>/dev/null | cut -d'|' -f2-); set +f
  N="$N
$O2"
  # Загрузку настройки Apache отмечает в основном журнале. Рабочие процессы старше нее не бывают, а моложе бывают.
  L=$(up life); a=; [ -z "$PID" ] || a=$(began "$PID"); t=; case $L in /*) [ "$(state "$L")" != ok ] || t=$(rd "$L" 8388608 | grep -a 'configured -- resuming normal operations' | tail -1 | awk -v OFF="${NOFF:-$OFF}" "$CIV$AHEAD"'head($0){ print t }');; esac
  if [ -n "$t" ] && [ "$t" -ge "$((${a:-0} - 2))" ]; then b=$t; elif [ -n "$a" ]; then b=$a
    x=$($TO systemctl show -p StateChangeTimestamp "$UNIT" 2>/dev/null); x=$(date -d "${x#*=}" +%s 2>/dev/null); [ "${x:-0}" -le "$b" ] || b=$x; t=
  else return 0; fi
  top() { printf '%s\n' "$f" | sort -t'|' -k"$1,$1nr" | head -1; }
  L=$(top 1); x=${L%%|*}; sure=; [ -n "$x" ] || return 0
  [ "$x" -gt $((b + 2)) ] || { L=$(top 2); x=${L#*|}; x=${x%%|*}; sure='?'; }
  # Когда Apache перечитал настройку в последний раз, без журнала не видно: знаем только, когда он запущен.
  [ -n "$t" ] || [ "$x" -le $((b + 2)) ] || b='?'
  N="$N
file ${L#*|*|}
born $b $x$sure"
}
