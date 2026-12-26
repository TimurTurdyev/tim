# Чем занят сервер, пока tim открывает страницу еще раз: снимки соединений и процессов каждые доли секунды. Только чтение.
# $1 - с каких адресов приходит tim, $2 - сколько секунд смотреть, $3 - какой ответ считать быстрым: после него ждем еще один
# запрос, $4 - где /proc, $5 - куда веб-сервер передает запросы этого сайта, "-" - никуда.
export LC_ALL=C PATH="$PATH:/usr/sbin:/sbin"
exec awk -v ME="$1" -v WAIT="$2" -v LEAST="${3:-0}" -v PROC="${4:-/proc}" -v APPS="$5" -v ARCH="$(uname -m)" '
function slurp(f,  l){ l=""; if((getline l < f)<0) l=""; close(f); return l }
function now(  a){ split(slurp(PROC "/uptime"),a," "); return a[1]+0 }
function host(a){ sub(/:[^:]*$/,"",a); return bare(a) }
function bare(a){ gsub(/\[|\]/,"",a); sub(/%.*/,"",a); sub(/^::ffff:/,"",a); return a }
function port(a){ sub(/.*:/,"",a); return a }
function ms(l,k){ return match(l,k ":[0-9]+") ? substr(l,RSTART+length(k)+1,RLENGTH-length(k)-1)+0 : 0 }
function hex(s,  i,n){ s=tolower(s); sub(/^0x/,"",s); n=0; for(i=1;i<=length(s);i++) n=n*16+index("0123456789abcdef",substr(s,i,1))-1; return n }
# who: первый процесс из списка ss, чье имя подходит под re: P - номер, FD - файл, NM - имя.
function who(u,re,  k,i,q){ P=0; FD=0; NM=""; k=split(u,q,/\),\(/)
  for(i=1;i<=k;i++){ sub(/^[^"]*"/,"",q[i]); NM=q[i]; sub(/".*/,"",NM); if(NM ~ re && match(q[i],/pid=[0-9]+/)){ P=substr(q[i],RSTART+4,RLENGTH-4); if(match(q[i],/fd=[0-9]+/)) FD=substr(q[i],RSTART+3,RLENGTH-3); return 1 } }
  NM=""; return 0 }
# worker: кто на том конце. Дочерняя программа наследует соединение PHP и стоит в списке первой.
function worker(u){ return who(u,"^php-fpm") || who(u,"") }
function look(  l,f,u,at,cmd){ split("",Pa); split("",Pe); split("",Us); split("",Sq); split("",Tl); split("",Tr); split("",Tu); split("",Ts); split("",Snd); split("",Rcv); split("",Ix); split("",Lq); split("",Lb); split("",Ln); split("",Ur); split("",Uu); split("",Sc); nt=0; nu=0; at=0
  cmd="ss -xtuapniH 2>/dev/null"
  while((cmd | getline l)>0){
    if(l ~ /^[ \t]/){ if(at){ Snd[at]=ms(l,"lastsnd"); Rcv[at]=ms(l,"lastrcv") } continue }
    split(l,f," "); at=0; u=match(l,/users:\(\(/) ? substr(l,RSTART+8) : ""
    if(f[1]=="u_str"){ if(f[2]=="LISTEN"){ hear(f[5],f[3],f[4],u); continue } Pa[f[6]]=f[5]; Pe[f[6]]=f[8]; Us[f[6]]=u; Sq[f[6]]=f[4] }
    else if(f[1]=="udp"){ nu++; Ur[nu]=f[6]; Uu[nu]=u }
    else if(f[1]=="tcp"){ if(f[2]=="LISTEN"){ hear(f[5],f[3],f[4],u); if(who(u,WEB)) Wp[port(f[5])]; continue } if(f[2]=="TIME-WAIT") continue
      at=++nt; Ts[nt]=f[2]; Tl[nt]=f[5]; Tr[nt]=f[6]; Tu[nt]=u; Ix[bare(f[5]) " " bare(f[6])]=nt; if(match(l,/lastsnd:/)){ Snd[nt]=ms(l,"lastsnd"); Rcv[nt]=ms(l,"lastrcv") } } }
  close(cmd) }
function hear(a,q,b,u,  k,x,i){ Lq[a]=q; Lb[a]=b; k=split(u,x,/"php-fpm/); if(k>2) Ln[a]=k-2 }
# heard: какой из слушающих сокетов принял соединение на адрес a.
function heard(a,  p){ if(a in Lq) return a; if(a !~ /:[0-9]+$/) return ""; p=":" port(a); return (("*" p) in Lq) ? "*" p : (("0.0.0.0" p) in Lq) ? "0.0.0.0" p : (("[::]" p) in Lq) ? "[::]" p : "" }
function call(p){ if(!(p in Sc)) Sc[p]=slurp(PROC "/" p "/syscall"); split(Sc[p],Y," "); return Y[1]=="running" ? "running" : (Y[1] in Nr) ? Nr[Y[1]] : Y[1] }
# put: конец соединения со стороны веб-сервера. Он не меняется, пока запрос ждет в очереди и пока его обрабатывают.
function put(k,web,kind,at,  p,n){ p=P; n=NM; K[k]=web; if(!(k in Was)){ Fs[k]=t; Fp[k]=tp } Kk[k]=kind; Kp[k]=p; Kn[k]=n; Ka[k]=at; if(kind=="work") Bz[heard(at)]++ }
function left(a){ Left[P]=a; Bz[a]++ }
# idle: процесс PHP ждет следующего запроса на том же соединении с веб-сервером.
function idle(p,fd,  c){ c=call(p); return (c=="read" || c=="recv") && hex(Y[2])==fd }
# relay: передаточное звено, за ним - приложение в контейнере.
function relay(n){ return n ~ /^(docker-proxy|rootlessport|rootlesskit|slirp4netns|pasta|passt|conmon)/ }
function ends(  i,j,web,c,a){ split("",Was); for(a in K) Was[a]; split("",K); split("",Ks); split("",Bz); split("",Hd); split("",Left)
  # Веб-сервер не дождался и ушел, а процесс все еще работает над брошенным запросом.
  for(i in Us) if(Pe[i]==0 && (Pa[i] in Lq) && worker(Us[i])) left(Pa[i])
  for(i=1;i<=nt;i++) if(Ts[i]=="CLOSE-WAIT" && heard(Tl[i])!="" && worker(Tu[i])) left(heard(Tl[i]))
  for(i in Us) if(Pa[i]=="*" && who(Us[i],WEB)){ web=P; j=Pe[i]; P=0; NM=""
    if(j==0){ if(Sq[i]>0) put("u" i,web,"queue",""); continue }
    if(!(j in Us) || Pa[j]=="*") continue
    if(!worker(Us[j])){ put("u" i,web,"queue",Pa[j]); continue }
    if(svc(NM,Pa[j],0)!="net") continue # к базе и Redis веб-сервер ходит сам, страницу собирает не она
    if(NM ~ /^php-fpm/){ if(idle(P,FD)){ Hd[Pa[j]]++; continue } if(call(P)=="accept") continue }
    put("u" i,web,"work",Pa[j]) }
  for(i=1;i<=nt;i++) if((Ts[i]=="ESTAB" || Ts[i]=="SYN-SENT") && who(Tu[i],WEB) && !(port(Tl[i]) in Wp)){ web=P; P=0; NM=""; a="t" Tl[i]
    if(Ts[i]=="SYN-SENT"){ put(a,web,"dial",Tr[i]); continue }
    j=Ix[bare(Tr[i]) " " bare(Tl[i])]; Ks[a]=Snd[i]
    # Последним говорил тот конец: запроса на этом соединении сейчас нет.
    if(Snd[i]>Rcv[i]){ if(j && who(Tu[j],"^php-fpm") && idle(P,FD)) Hd[heard(Tr[i])]++; continue }
    if(svc("","",port(Tr[i]))!="net") continue
    if(!j){ put(a,web,"far",Tr[i]); continue }
    if(!worker(Tu[j])){ put(a,web,"queue",Tr[i]); continue }
    if(relay(NM)){ P=0; NM=""; put(a,web,"far",Tr[i]); continue }
    if(svc(NM,"",0)!="net") continue
    put(a,web,"work",Tr[i]) } }
# svc: что за служба на том конце - по программе, если она здесь, иначе по порту.
function svc(prog,path,p){ if(prog ~ /^php-fpm/) return "net"
  if(prog ~ /^(mysqld|mariadbd|proxysql)/ || path ~ /mysql|maria/ || p==3306) return "mysql"
  if(prog ~ /^(postgres|pgbouncer)/ || path ~ /PGSQL/ || p==5432 || p==6432) return "pgsql"
  if(prog ~ /^(redis|valkey|keydb|dragonfly)/ || path ~ /redis|valkey/ || p==6379) return "redis"
  if(prog ~ /^memcached/ || path ~ /memcache/ || p==11211) return "memcached"
  if(prog ~ /^searchd/ || p==9306 || p==9308 || p==9312) return "search"
  if(prog ~ /^mongod/ || p==27017) return "mongo"
  if(p==9200) return "elastic"; if(p==53) return "dns"; if(p==25 || p==465 || p==587) return "mail"
  return "net" }
# sock: куда ведет файл процесса, если это соединение; "pair" - к себе же, "web" - обратно к веб-серверу.
function sock(p,fd,  m,i,j,n,a){ m="pid=" p ",fd=" fd ")"
  for(i in Us) if(index(Us[i],m)){ if(Pa[i]!="*") return "web"; j=Pe[i]; if(!(j in Us)) return "net|" (j in Pa ? Pa[j] : "") "||0"; if(index(Us[j],"pid=" p ",")) return "pair"
    who(Us[j],""); return svc(NM,Pa[j],0) "|" (Pa[j]=="*" ? "" : Pa[j]) "|" NM "|0" }
  for(i=1;i<=nt;i++) if(index(Tu[i],m)){ if(heard(Tl[i])!="") return "web"; a=Tr[i]; if(Ts[i]=="SYN-SENT") return "dial|" bare(a) "||0"
    j=Ix[bare(a) " " bare(Tl[i])]; NM=""; P=0; if(j) who(Tu[j],""); if((host(a) in Mine) && (port(a) in Wp)){ if(P==web) Loop[p]; return "self|" bare(a) "|" NM "|" Snd[i] }
    return svc(NM,"",port(a)) "|" bare(a) "|" NM "|" Snd[i] }
  for(i=1;i<=nu;i++) if(index(Uu[i],m)) return port(Ur[i])==53 ? "dns|" bare(Ur[i]) "||0" : "net|" bare(Ur[i]) "||0"
  return "" }
function child(p,  c,n){ n=slurp(PROC "/" p "/task/" p "/children"); sub(/ .*/,"",n); if(n=="") return ""; c=slurp(PROC "/" n "/comm"); return (c=="sh" || c=="bash" || c=="dash") && slurp(PROC "/" n "/task/" n "/children")!="" ? child(n) : c }
# holds: чего процесс p ждет прямо сейчас: вид|куда|программа|мс с вопроса.
function holds(p,st,  c,n,i,x,y,fds,cmd,q,l,f){ c=call(p)
  if(c=="restart") c=slurp(PROC "/" p "/wchan") ~ /poll/ ? "poll" : "sleep"
  if(st=="D") return "disk|||0"; if(st=="R" || c=="running") return "cpu|||0"
  if(c=="accept") return "idle|||0"
  if(c=="sleep"){ for(i=1;i<=nt;i++) if(index(Tu[i],"pid=" p ",") && port(Tr[i])==6379 && Snd[i]<100) return "redis-lock|" bare(Tr[i]) "||0"
    for(i in Us) if(Pa[i]=="*" && index(Us[i],"pid=" p ",") && (Pe[i] in Us) && who(Us[Pe[i]],"^(redis|valkey|keydb|dragonfly)")) return "sleep|" Pa[Pe[i]] "|" NM "|0"
    return "sleep|||0" }
  if(c=="wait") return "child||" child(p) "|0"
  n=0
  if(c=="poll" || c=="select"){ x=hex(Y[3]); if(c=="poll" && x>=1 && x<=8){ cmd="dd if=" PROC "/" p "/mem bs=4 skip=$((" (Y[2] ~ /^0x[0-9a-f]+$/ ? Y[2] : 0) " / 4)) count=" x*2 " 2>/dev/null | od -An -v -tu4"
      while((cmd | getline l)>0){ q=split(l,f," "); for(i=1;i<=q;i++) y[++cnt]=f[i] } close(cmd); for(i=1;i<=cnt;i+=2) fds[++n]=y[i]; cnt=0 } }
  else if(c ~ /^(read|recv|write|connect|flock|fcntl|fsync)$/){ n=1; fds[1]=hex(Y[2]) }
  for(i=1;i<=n;i++){ x=sock(p,fds[i]); if(x=="pair" || x=="") continue; if(x=="web") return (c=="write" ? "client" : "body") "|||0"; return x }
  for(i=1;i<=nu;i++) if(index(Uu[i],"pid=" p ",") && port(Ur[i])==53) return "dns|" bare(Ur[i]) "||0"
  if(n && c!="poll"){ cmd="readlink " PROC "/" p "/fd/" (fds[1]+0) " 2>/dev/null"; x=""; cmd | getline x; close(cmd)
    if(tolower(x) ~ /sess[^\/]*$|\/sessions?\//) return "session|||0"; if(x ~ /^pipe:/) return "child||" child(p) "|0"
    if(x ~ /^\//){ gsub(/\|/," ",x); sub(/\/[^\/]*$/,"",x); return c=="flock" || c=="fcntl" ? "lock|" x "||0" : "disk|||0" } }
  return "other|||0" }
function row(k,t,  p,s,F,G,l,v,f){ p=Kp[k]; if(Kk[k]!="work"){ R[k]=R[k] "w|" T "|" t "|" Kk[k] "|0|||||" Ka[k] "|||||\n"; return }
  s=slurp(PROC "/" p "/stat"); sub(/^.*\) /,"",s); split(s,F," "); v=0
  # У node считает один главный поток, остальные заняты своим.
  if(Kn[k] ~ /^(node|MainThread|deno|bun)/){ l=slurp(PROC "/" p "/task/" p "/stat"); if(sub(/^.*\) /,"",l)){ split(l,G," "); F[12]=G[12]; F[13]=G[13] } }
  f=PROC "/" p "/status"; while((getline l < f)>0) if(l ~ /^voluntary/) { sub(/^[^0-9]*/,"",l); v=l } close(f)
  R[k]=R[k] "w|" T "|" t "|work|" p "|" Kn[k] "|" F[1] "|" F[18] "|" holds(p,F[1]) "|" F[12]+F[13] "|" F[10] "|" v "\n"; if(p in Loop) Outer[k] }
# queued: в какой очереди стоит запрос. У сокета в файле ss этого не говорит: берем тот, что в настройке сайта, а гадать не берем.
function queued(k,  a,n,m,x,y){ if(Ka[k]!="") return heard(Ka[k])
  for(a in App) if(a in Lq){ n++; x=a; if(Lq[a]>0){ m++; y=a } } if(n) return n==1 ? x : m==1 ? y : ""
  for(a in Lq) if(a ~ /^\// && Lq[a]>0){ m++; y=a } return m==1 ? y : "" }
# ours: соединение веб-сервера с приложением открыто, пока шел наш запрос: от первых до последних байтов с адреса tim. Последние
# байты - это подтверждение HTTP/2, оно приходит позже самого запроса на всю дорогу туда и обратно.
function ours(k,  x){ if(K[k]!=web || Fs[k]<=t1 || Fs[k]<lo-0.1 || Fp[k]>hi+0.1) return 0; if(!(k in Ks) || Kk[k]=="dial") return 1; x=t-Ks[k]/1000; return x>=lo-0.1 && x<=hi+0.1 }
function gauge(a,  l,f,x,q){ l=slurp(PROC "/stat"); split(l,f," "); a["all"]=0; for(x=2;x<=9;x++) a["all"]+=f[x]; a["idle"]=f[5]+f[6]
  f[1]=PROC "/vmstat"; while((getline l < f[1])>0){ split(l,q," "); if(q[1]=="pswpin") a["swap"]=q[2] } close(f[1])
  for(x in Psi){ l=slurp(PROC "/pressure/" x); a[x]=match(l,/total=[0-9]+/) ? substr(l,RSTART+6,RLENGTH-6) : -1 } }
BEGIN{ WEB="^(nginx|apache2|httpd|caddy|angie|openresty)$"; Psi["io"]; Psi["memory"]; Psi["cpu"]
  n=split(ME,L," "); for(i=1;i<=n;i++) Me[bare(L[i])]
  n=split(APPS,L," "); for(i=1;i<=n;i++) App[L[i]]
  # Номера вызовов у процессоров разные.
  if(ARCH=="x86_64") n=split("43 accept 288 accept 7 poll 271 poll 23 select 270 select 232 epoll 281 epoll 441 epoll 45 recv 47 recv 0 read 19 read 17 read 42 connect 73 flock 72 fcntl 35 sleep 230 sleep 202 futex 61 wait 247 wait 1 write 44 write 20 write 46 write 74 fsync 75 fsync 219 restart",L," ")
  else if(ARCH ~ /^(aarch64|arm64)$/) n=split("202 accept 242 accept 73 poll 72 select 22 epoll 441 epoll 207 recv 212 recv 63 read 65 read 67 read 203 connect 32 flock 25 fcntl 115 sleep 101 sleep 98 futex 260 wait 95 wait 64 write 206 write 66 write 211 write 82 fsync 83 fsync 128 restart",L," ")
  else { print "watch|arch"; exit }
  for(i=1;i<n;i+=2) Nr[L[i]]=L[i+1]
  T0=now(); if(!T0){ print "watch|arch"; exit }
  GAP=WAIT/45; if(GAP<0.2) GAP=0.2; end=""
  for(T=1;end=="";T++){ tp=t; t=now(); look(); ends(); cur=0; if(T==1) t1=t
    for(i=1;i<=nt;i++) if((port(Tl[i]) in Wp) && Ts[i]=="ESTAB"){ Mine[host(Tl[i])]; if((host(Tr[i]) in Me) && who(Tu[i],WEB)){ if(T==1) Old[Tr[i]]; else if(!(Tr[i] in Old)){ if(!(Tr[i] in New)){ New[Tr[i]]; fresh++; born=t } cur=i; web=P; prog=NM } } }
    if(T==1){ gauge(G0); print "@@ready"; fflush() }
    if(fresh>1) end="crowd"
    else if(!cur && !fresh){ if(quick && t-quick>2.5) end="short" }
    else if(!cur && t-born<LEAST){ quick=t; fresh=0; on=0; self=0; lo=0; for(k in New) Old[k]; split("",New); split("",C); split("",Gone); split("",Left1); split("",Loop); split("",Outer); split("",R); split("",Pl); split("",B); had=0 }
    else if(!cur){ if(!on) end="short"; else { end="ours"; for(k in K) Gone[k]; m=0; for(k in C) if(!(k in Gone)) m++; if(!m) for(k in Left1) if(Left1[k]==T-1) delete Gone[k] } }
    else { hi=t-Rcv[cur]/1000; if(!lo || hi<lo) lo=hi; if(Rcv[cur]>=100) on=1
      for(k in C) if(K[k]!=web && !(k in Gone)){ Gone[k]; Left1[k]=T }
      # Веб-сервер ответил нам, и тут же кончился один из запросов к приложению. Само соединение живет дольше: на дорогу до tim.
      x=t-Snd[cur]/1000; if(on && x>hi+0.02 && x>tp-0.05){ m=0; for(k in Left1) if(Left1[k]>=T-1) m++; if(m){ end="ours"; for(k in C) if(Left1[k]>=T-1) delete Gone[k]; else Gone[k] } }
      alone=prog ~ /^(apache2|httpd)$/ && APPS=="-"; if(!alone && end=="") for(k in K) if(!(k in C) && ours(k)){ C[k]; on=1 }
      if(on && prog ~ /^(apache2|httpd)$/){ n=0; for(k in C) n++; if(!n){ C["self"]; self=web } } }
    if(self && cur){ K["self"]=web; Kk["self"]="work"; Kp["self"]=self; Kn["self"]=prog; Ka["self"]="" }
    n=0; for(k in C) if(!(k in Gone)) n++; if(n) had=1; if(n>12) flood=1
    if(end=="" && on && n<=12) for(k in C) if(!(k in Gone)){ row(k,t); a=Kk[k]=="queue" ? queued(k) : heard(Ka[k]); if(a!="") Pl[k]=Pl[k] "q|" T "|" a "|" Lq[a] "|" Lb[a] "|" Bz[a]+0 "|" Ln[a]+0 "|" Hd[a]+0 "\n"
      # Наш запрос стоит в очереди: смотрим, чем заняты те, кто его задерживает.
      if(Kk[k]=="queue" && a!="" && T%4==0){ m=0; for(j in K) if(Kk[j]=="work" && heard(Ka[j])==a) Left[Kp[j]]=a
        for(j in Left) if(Left[j]==a && m++<12){ s=slurp(PROC "/" j "/stat"); sub(/^.*\) /,"",s); s=holds(j,substr(s,1,1)); split(s,z,"|"); B[z[1] "|" z[3]]++ } } }
    if(end=="" && (t-T0>WAIT || t<T0 || T>WAIT*12+50)) end=on ? "ours" : "unseen"
    # На сервере с тысячами соединений снимок долгий: отдыхаем вдвое дольше, чем смотрели.
    if(end==""){ rest=on ? GAP : 0.1; x=2*(now()-t); if(x>rest) rest=x; system("sleep " sprintf("%.2f",rest)) } }
  t=now(); gauge(G1); n=0; for(k in C) if(!(k in Gone)){ n++; me=k }
  # Сайт открыл сам себя: подходят и наш запрос, и тот, что он породил. Наш тот, чей процесс ждет этот же веб-сервер.
  if(n==2){ m=0; for(k in C) if(!(k in Gone) && (k in Outer)){ m++; a=k } if(m==1){ n=1; me=a } }
  # Пережить наш запрос мог и чужой: свой пропадает сразу после ответа, а пока ответа нет, свой - любой из оставшихся.
  if(end=="ours" && (n!=1 || flood)) end=n || flood ? "many" : had ? "lost" : "none"
  print "watch|" end "|" T-1 "|" (on ? t-born : 0) "|" n+0
  if(end=="ours"){ printf "%s%s",R[me],Pl[me]; for(k in B) print "b|" k "|" B[k]; if(Kn[me] ~ /^php-fpm/){ p=Kp[me]; s=slurp(PROC "/" p "/cmdline"); sub(/^[^:]*: pool /,"",s); gsub(/[^A-Za-z0-9_.-].*/,"",s); f=PROC "/" p "/status"; while((getline l < f)>0) if(l ~ /^PPid:/){ sub(/^[^0-9]*/,"",l); m=l } close(f)
      f=PROC "/" m "/status"; root=0; while((getline l < f)>0) if(l ~ /^Uid:[ \t]*0[ \t]/) root=1; close(f); l=slurp(PROC "/" m "/cmdline"); if(root && match(l,/\(\/[A-Za-z0-9_.\/-]+\)/)) print "fpm|" p "|" s "|" substr(l,RSTART+1,RLENGTH-2) } }
  d=G1["all"]-G0["all"]; print "sys|" t-T0 "|" (d>0 ? int(100*(1-(G1["idle"]-G0["idle"])/d)) : -1) "|" (G0["io"]<0 ? -1 : G1["io"]-G0["io"]) "|" (G0["memory"]<0 ? -1 : G1["memory"]-G0["memory"]) "|" (G0["cpu"]<0 ? -1 : G1["cpu"]-G0["cpu"]) "|" G1["swap"]-G0["swap"]
}'
