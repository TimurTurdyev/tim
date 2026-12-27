# Чем занят сервер, пока tim открывает страницу еще раз: снимки соединений и процессов каждые доли секунды. Только чтение.
# $1 - с каких адресов приходит tim, $2 - сколько секунд смотреть, $3 - какой ответ считать быстрым: после него ждем еще один
# запрос, $4 - где /proc, $5 - куда веб-сервер передает запросы этого сайта, "-" - никуда. У Caddy там же - что о каждом адресе известно.
# $6 - как Apache делит работу: prefork, threads или пусто - не известно.
export LC_ALL=C PATH="$PATH:/usr/sbin:/sbin"
exec awk -v ME="$1" -v WAIT="$2" -v LEAST="${3:-0}" -v PROC="${4:-/proc}" -v APPS="$5" -v MPM="$6" -v ARCH="$(uname -m)" '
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
function look(  l,f,u,at,cmd){ split("",Pa); split("",Pe); split("",Us); split("",Sq); split("",Tl); split("",Tr); split("",Tu); split("",Ts); split("",Snd); split("",Rcv); split("",Ix); split("",Lq); split("",Lb); split("",Ln); split("",Ur); split("",Uu); split("",Sc); split("",Got); split("",Asked); nt=0; nu=0; at=0
  cmd="ss -xtuapniH 2>/dev/null"
  while((cmd | getline l)>0){
    if(l ~ /^[ \t]/){ if(at){ Snd[at]=ms(l,"lastsnd"); Rcv[at]=ms(l,"lastrcv"); Got[at]=ms(l,"bytes_received"); Asked[at]=ms(l,"data_segs_out") } continue }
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
# own: приложение ли это нашего сайта. short: один и тот же сокет называют и /run, и /var/run.
function own(a){ return Unk || kind(a)!="" }
function kind(a,  p){ if(short(a) in Kind) return Kind[short(a)]; p=a ~ /:[0-9]+$/ ? port(a) : ""; return (p in Named) ? Kind[Named[p]] : "" }
function short(a){ sub(/^\/var\/run\//,"/run/",a); return a ~ /^\// ? a : bare(a) }
# polled: какие файлы ждет poll, их номера - в Fds.
function polled(p,at,x,  cmd,l,f,q,i,y,cnt,n){ n=0; cnt=0; if(x<1 || x>8) return 0; cmd="dd if=" PROC "/" p "/mem bs=4 skip=$((" (at ~ /^0x[0-9a-f]+$/ ? at : 0) " / 4)) count=" x*2 " 2>/dev/null | od -An -v -tu4"
  while((cmd | getline l)>0){ q=split(l,f," "); for(i=1;i<=q;i++) y[++cnt]=f[i] } close(cmd); for(i=1;i<=cnt;i+=2) Fds[++n]=y[i]; return n }
# loops: один поток отвечает сразу многим. uWSGI и prefork у Apache ждут так только новых соединений.
function loops(p,n,  cmd,l){ if(n ~ /^(php-fpm|uwsgi|apache2$|httpd$)/) return 0; if(!(p in Lp)){ Lp[p]=0; cmd="ls -l " PROC "/" p "/fd 2>/dev/null"; while((cmd | getline l)>0) if(l ~ /\[eventpoll\]/) Lp[p]=1; close(cmd) } return Lp[p] }
# rests: что с соединением fd у процесса p: idle - поток ждет на нем следующего запроса, loop - по процессу этого не понять, work.
function rests(p,n,fd,  cmd,l,f,c,x){ if(!((T,p) in Sn)){ Sn[T,p]; x=0; cmd="cat " PROC "/" p "/task/[0-9]*/syscall 2>/dev/null"; while((cmd | getline l)>0){ x++; reads(p,l) } close(cmd); if(!x) reads(p,slurp(PROC "/" p "/syscall")) }
  return ((T,p,fd) in Rd) ? "idle" : ((T,p) in Many) || loops(p,n) ? "loop" : "work" }
function reads(p,l,  f,c,x){ split(l,f," "); c=(f[1] in Nr) ? Nr[f[1]] : ""; if(c=="read" || c=="recv") Rd[T,p,hex(f[2])]; else if(c=="epoll" || c=="select") Many[T,p]
  else if(c=="poll"){ x=hex(f[3]); if(x>1) Many[T,p]; else if(polled(p,f[2],x)) Rd[T,p,Fds[1]+0] } }
# single: чем занят процесс, говорит о нашем запросе, только если других у него в это время нет.
function single(k,p,  i,n){ if(Kn[k] ~ /^(php-fpm|apache2$|httpd$)/) return 1; if(loops(p,Kn[k])) return 0; n=0
  for(i=1;i<=nt;i++) if(index(Tu[i],"pid=" p ",") && heard(Tl[i])!="") n++; for(i in Us) if((Pa[i] in Lq) && index(Us[i],"pid=" p ",")) n++; return n<2 }
# quiet: запроса на этом соединении сейчас нет: последним говорил тот конец. Часы у ss грубые, и быстрый ответ бывает в одном
# делении с вопросом. Тогда считаем, сколько раз спросили и пришло ли что-нибудь в ответ.
function quiet(a,i,  q,n){ if(Snd[i]!=Rcv[i] || !Got[i]){ q=(Snd[i]>Rcv[i]); delete Doubt[a] }
  else if((a in Aq) && Aq[a]==Asked[i] && Gq[a]==Got[i]) q=Quiet[a]
  else { n=(a in Aq) ? !Quiet[a]+Asked[i]-Aq[a] : T==1 ? 0 : Asked[i]; if(!Asked[i]) n=2; q=(n<2 && Got[i]>Gq[a]+0); if(n>1) Doubt[a]; else delete Doubt[a] }
  Aq[a]=Asked[i]; Gq[a]=Got[i]; Quiet[a]=q; return q }
# lined: наш ли сайт может стоять в этой очереди. Чья она, по соединению не видно, видно только, у кого очередь есть.
function lined(k,  a,m,x){ if(Unk) return 1; m=0; x=0; for(a in Lq) if(a ~ /^\// && Lq[a]>0){ if(own(a)) m++; else x++ } if(x && m) Doubt[k]; return m || !x }
# sure: узнан ли наш запрос. Приложение, по которому его не проследить, называем, только если ему больше негде быть.
function sure(k,  a,b){ if(k in Doubt) return 0; if(k !~ /^p/) return 1; if(Unk) return 0; if(apps<2) return 1; a=Ka[k]; if(kind(a) ~ /[!^]/) return 0; for(b in Kind) if(Kind[b] ~ /[~!]/ && b!=short(a) && !((port(a) in Named) && Named[port(a)]==b)) return 0; return 1 }
# relay: передаточное звено, за ним - приложение в контейнере.
function relay(n){ return n ~ /^(docker-proxy|rootlessport|rootlesskit|slirp4netns|pasta|passt|conmon)/ }
function ends(  i,j,web,c,a,x){ split("",Was); for(a in K) Was[a]; split("",K); split("",Ks); split("",Bz); split("",Hd); split("",Left); split("",St)
  # Веб-сервер не дождался и ушел, а процесс все еще работает над брошенным запросом.
  for(i in Us) if(Pe[i]==0 && (Pa[i] in Lq) && worker(Us[i])) left(Pa[i])
  for(i=1;i<=nt;i++) if(Ts[i]=="CLOSE-WAIT" && heard(Tl[i])!="" && worker(Tu[i])) left(heard(Tl[i]))
  for(i in Us) if(Pa[i]=="*" && who(Us[i],WEB)){ web=P; c=NM; j=Pe[i]; P=0; NM=""
    if(j==0){ if(Sq[i]>0 && (c!="caddy" || lined("u" i))) put("u" i,web,"queue",""); continue }
    if(!(j in Us) || Pa[j]=="*" || c=="caddy" && (Pa[j] ~ /^\/run\/(systemd|dbus)\// || !own(Pa[j]))) continue
    if(!worker(Us[j])){ put("u" i,web,"queue",Pa[j]); continue }
    if(svc(NM,Pa[j],0)!="net") continue # к базе и Redis веб-сервер ходит сам, страницу собирает не она
    if(NM ~ /^php-fpm/){ if(idle(P,FD)){ Hd[Pa[j]]++; if(listed(Pa[j])) steady=1; continue } if(call(P)=="accept") continue }
    # Caddy держит соединения с приложением открытыми, а о сокете в файле ss не говорит, есть ли на нем запрос: спрашиваем процесс.
    x=(c=="caddy" && NM !~ /^php-fpm/) ? rests(P,NM,FD) : "work"; if(x!="idle") put(x=="loop" ? "p" P : "u" i,web,"work",Pa[j]) }
  for(i=1;i<=nt;i++) if((Ts[i]=="ESTAB" || Ts[i]=="SYN-SENT") && who(Tu[i],WEB) && !(port(Tl[i]) in Wp)){ web=P; c=NM; P=0; NM=""; a="t" Tl[i]; if(c=="caddy" && !own(Tr[i])) continue
    if(Ts[i]=="SYN-SENT"){ put(a,web,"dial",Tr[i]); continue }
    j=Ix[bare(Tr[i]) " " bare(Tl[i])]; Ks[a]=Snd[i]
    # Последним говорил тот конец: запроса на этом соединении сейчас нет.
    x=(c=="caddy") ? quiet(a,i) : Snd[i]>Rcv[i]; if(x && listed(Tr[i])) steady=1; if(x && j && who(Tu[j],"^php-fpm") && idle(P,FD)){ Hd[heard(Tr[i])]++; continue }
    # Внутри TLS запросов бывает сразу много. Видно только то, что с приложением говорили после нашего прихода.
    if(c=="caddy" && (kind(Tr[i]) ~ /[~!]/ || x && Unk)){ if(j && worker(Tu[j]) && !relay(NM)) x="p" P; else { P=0; NM=""; x="p" Tr[i] }
      if(!(x in St) || St[x]<t-Snd[i]/1000) St[x]=t-Snd[i]/1000; put(x,web,P?"work":"far",Tr[i]); continue }
    if(x) continue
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
function holds(p,st,  c,n,i,x,fds,cmd){ c=call(p)
  if(c=="restart") c=slurp(PROC "/" p "/wchan") ~ /poll/ ? "poll" : "sleep"
  if(st=="D") return "disk|||0"; if(st=="R" || c=="running") return "cpu|||0"
  if(c=="accept") return "idle|||0"
  if(c=="sleep"){ for(i=1;i<=nt;i++) if(index(Tu[i],"pid=" p ",") && port(Tr[i])==6379 && Snd[i]<100) return "redis-lock|" bare(Tr[i]) "||0"
    for(i in Us) if(Pa[i]=="*" && index(Us[i],"pid=" p ",") && (Pe[i] in Us) && who(Us[Pe[i]],"^(redis|valkey|keydb|dragonfly)")) return "sleep|" Pa[Pe[i]] "|" NM "|0"
    return "sleep|||0" }
  if(c=="wait") return "child||" child(p) "|0"
  n=0
  if(c=="poll" || c=="select"){ if(c=="poll"){ n=polled(p,Y[2],hex(Y[3])); for(i=1;i<=n;i++) fds[i]=Fds[i] } }
  else if(c ~ /^(read|recv|write|connect|flock|fcntl|fsync)$/){ n=1; fds[1]=hex(Y[2]) }
  for(i=1;i<=n;i++){ x=sock(p,fds[i]); if(x=="pair" || x=="") continue; if(x=="web") return (c=="write" ? "client" : "body") "|||0"; return x }
  for(i=1;i<=nu;i++) if(index(Uu[i],"pid=" p ",") && port(Ur[i])==53) return "dns|" bare(Ur[i]) "||0"
  if(n && c!="poll"){ cmd="readlink " PROC "/" p "/fd/" (fds[1]+0) " 2>/dev/null"; x=""; cmd | getline x; close(cmd)
    if(tolower(x) ~ /sess[^\/]*$|\/sessions?\//) return "session|||0"; if(x ~ /^pipe:/) return "child||" child(p) "|0"
    if(x ~ /^\//){ gsub(/\|/," ",x); sub(/\/[^\/]*$/,"",x); return c=="flock" || c=="fcntl" ? "lock|" x "||0" : "disk|||0" } }
  return "other|||0" }
function row(k,t,  p,s,F,G,l,v,f){ p=Kp[k]; if(Kk[k]!="work"){ R[k]=R[k] "w|" T "|" t "|" Kk[k] "|0|||||" Ka[k] "|||||\n"; return }
  s=slurp(PROC "/" p "/stat"); sub(/^.*\) /,"",s); split(s,F," "); v=0; s=(k !~ /^p/ && (F[18]>1 || single(k,p))) ? "" : "app|||0"
  # У node считает один главный поток, остальные заняты своим.
  if(Kn[k] ~ /^(node|MainThread|deno|bun)/){ l=slurp(PROC "/" p "/task/" p "/stat"); if(sub(/^.*\) /,"",l)){ split(l,G," "); F[12]=G[12]; F[13]=G[13] } }
  f=PROC "/" p "/status"; while((getline l < f)>0) if(l ~ /^voluntary/) { sub(/^[^0-9]*/,"",l); v=l } close(f)
  R[k]=R[k] "w|" T "|" t "|work|" p "|" Kn[k] "|" F[1] "|" (k=="self" ? 1 : F[18]) "|" (s==""?holds(p,F[1]):s) "|" F[12]+F[13] "|" F[10] "|" v "\n"; if(p in Loop) Outer[k] }
# queued: в какой очереди стоит запрос. У сокета в файле ss этого не говорит: берем тот, что в настройке сайта, а гадать не берем.
function queued(k,  a,n,m,x,y){ if(Ka[k]!="") return heard(Ka[k])
  for(a in App) if(a in Lq){ n++; x=a; if(Lq[a]>0){ m++; y=a } } if(n) return n==1 ? x : m==1 ? y : ""
  for(a in Lq) if(a ~ /^\// && Lq[a]>0){ m++; y=a } return m==1 ? y : "" }
# ours: соединение веб-сервера с приложением открыто, пока шел наш запрос: от первых до последних байтов с адреса tim. Последние
# байты - это подтверждение HTTP/2, оно приходит позже самого запроса на всю дорогу туда и обратно.
function ours(k,  x){ if(k ~ /^p/) return K[k]==web && (!(k in St) || St[k]>=lo-0.1); if(prog=="caddy" && K[k]==web && (k in Ks) && Kk[k]!="dial"){ x=t-Ks[k]/1000; return x>=lo-0.1 && x<=hi+0.1 } if(K[k]!=web) return 0; if(httpd){ if(!listed(Ka[k])) return 0; if(solo) return 1 } if(Fs[k]<=t1 || Fs[k]<lo-0.1 || Fp[k]>hi+0.1) return 0; if(!(k in Ks) || Kk[k]=="dial") return 1; x=t-Ks[k]/1000; return x>=lo-0.1 && x<=hi+0.1 }
# over: запрос на этом соединении кончился. Caddy тут же отдает соединение следующему, и видно это лишь по тому, что спросили заново.
function over(k){ return K[k]!=web || prog=="caddy" && (k in Q) && (k in Ks) && t-Ks[k]/1000>Q[k]+0.15 }
# lone: процесс Apache держит один запрос, и все, что он делает, делает для него. Второй поток бывает и у такого: его заводит mod_http2.
function lone(p,  s,F){ if(MPM!="") return MPM=="prefork"; if(!(p in One)){ s=slurp(PROC "/" p "/stat"); sub(/^.*\) /,"",s); split(s,F," "); One[p]=F[18]==1 } return One[p] }
# stayed: соединения с tim уже нет, а его запрос Apache все еще держит. Ответа не было (told), никто из подходящих не кончился
# только что, а у процесса нет других запросов того же времени. Если соединения с приложением постоянные (steady), свой мог пройти
# по давнему и остаться незамеченным.
function stayed(  k,n){ if(steady || told) return 0; for(k in Left1) if(Left1[k]>=T-1) return 0
  for(k in C) if(!(k in Gone)){ if(!(k in K)) return 0; n++ } if(n!=1) return 0; for(k in K) if(K[k]==web && !(k in C) && listed(Ka[k]) && Fp[k]<=hi+0.1) return 0; return 1 }
# itself: страницу собирает сам процесс Apache.
function itself(){ K["self"]=web; Kk["self"]="work"; Kp["self"]=self; Kn["self"]=prog; Ka["self"]="" }
# listed: туда ли ведет соединение, куда Apache передает эту страницу. С mod_php он и сам ходит к базе и к чужим адресам.
function listed(a,  h,x){ if(APPS=="-") return 0; if(APPS=="") return 1; if(a=="") return waiting(); h=heard(a); for(x in App) if(x==a || x ~ /^\// && x==h || x !~ /^\// && a !~ /^\// && (x !~ /:[0-9]+$/ || port(x)==port(a) && near(host(x),host(a)))) return 1; return 0 }
# near: один ли это адрес. Имя, которого не узнали, годится для любого.
function near(x,a){ return x==a || x ~ /^(localhost|0[.]0[.]0[.]0)$/ && a ~ /^(127[.]|::1$)/ || x!="localhost" && x !~ /^[0-9.]+$/ && x !~ /:/ }
# waiting: у соединения, которое еще никто не принял, адреса не видно. Свое ли оно, говорит очередь у сокета приложения.
function waiting(  x,n,m){ n=m=0; for(x in App) if(x ~ /^\//){ n++; if(x in Lq){ if(Lq[x]>0) return 1; m++ } } return n && !m }
function gauge(a,  l,f,x,q){ l=slurp(PROC "/stat"); split(l,f," "); a["all"]=0; for(x=2;x<=9;x++) a["all"]+=f[x]; a["idle"]=f[5]+f[6]
  f[1]=PROC "/vmstat"; while((getline l < f[1])>0){ split(l,q," "); if(q[1]=="pswpin") a["swap"]=q[2] } close(f[1])
  for(x in Psi){ l=slurp(PROC "/pressure/" x); a[x]=match(l,/total=[0-9]+/) ? substr(l,RSTART+6,RLENGTH-6) : -1 } }
BEGIN{ WEB="^(nginx|apache2|httpd|caddy|angie|openresty)$"; Psi["io"]; Psi["memory"]; Psi["cpu"]
  n=split(ME,L," "); for(i=1;i<=n;i++) Me[bare(L[i])]
  n=split(APPS,L," "); for(i=1;i<=n;i++){ x=L[i]; a=substr(x,2); if(x ~ /^#/) apps=a+0; else if(x ~ /^[=~!^]/){ if(Kind[short(a)] !~ /[~=!]/ || x ~ /^[~!]/) Kind[short(a)]=substr(x,1,1); if(a ~ /:[0-9]+$/ && host(a) !~ /^[0-9.]+$|:/) Named[port(a)]=short(a) } else App[x] }
  Unk=!apps && APPS!="-" # о приложениях сайта у Caddy ничего не известно
  # Номера вызовов у процессоров разные.
  if(ARCH=="x86_64") n=split("43 accept 288 accept 7 poll 271 poll 23 select 270 select 232 epoll 281 epoll 441 epoll 45 recv 47 recv 0 read 19 read 17 read 42 connect 73 flock 72 fcntl 35 sleep 230 sleep 202 futex 61 wait 247 wait 1 write 44 write 20 write 46 write 74 fsync 75 fsync 219 restart",L," ")
  else if(ARCH ~ /^(aarch64|arm64)$/) n=split("202 accept 242 accept 73 poll 72 select 22 epoll 441 epoll 207 recv 212 recv 63 read 65 read 67 read 203 connect 32 flock 25 fcntl 115 sleep 101 sleep 98 futex 260 wait 95 wait 64 write 206 write 66 write 211 write 82 fsync 83 fsync 128 restart",L," ")
  else { print "watch|arch"; exit }
  for(i=1;i<n;i+=2) Nr[L[i]]=L[i+1]
  T0=now(); if(!T0){ print "watch|arch"; exit }
  GAP=WAIT/45; if(GAP<0.2) GAP=0.2; end=""
  for(T=1;end=="";T++){ tp=t; t=now(); look(); ends(); cur=0; away=0; if(T==1) t1=t
    # tim не дождался и ушел, а Apache этого не замечает и страницу собирает дальше. На миг так бывает и после ответа.
    for(i=1;i<=nt;i++) if(Ts[i]=="CLOSE-WAIT" && (Tr[i] in New) && who(Tu[i],"^(apache2|httpd)$")) away=1
    # held: наше соединение есть, а веб-сервер его еще не принял.
    for(i=1;i<=nt;i++) if((port(Tl[i]) in Wp) && Ts[i]=="ESTAB"){ Mine[host(Tl[i])]; if((host(Tr[i]) in Me) && Tu[i]=="") held=1; if((host(Tr[i]) in Me) && who(Tu[i],WEB)){ if(T==1) Old[Tr[i]]; else if(!(Tr[i] in Old)){ if(!(Tr[i] in New)){ New[Tr[i]]; fresh++; born=t } cur=i; web=P; prog=NM } } }
    if(T==1){ gauge(G0); print "@@ready"; fflush() }
    if(fresh>1) end="crowd"
    else if(!cur && !fresh){ if(quick && t-quick>2.5) end="short" }
    else if(!cur && away && on){ if(stay++) end="ours" }
    else if(!cur && t-born<LEAST){ quick=t; fresh=0; on=0; self=0; lo=0; for(k in New) Old[k]; split("",New); split("",C); split("",Gone); split("",Left1); split("",Loop); split("",Outer); split("",R); split("",Pl); split("",B); split("",Q); had=0; told=0 }
    else if(!cur){ if(!on) end="short"; else { end="ours"; m=(httpd && stayed()); if(!m) for(k in K) if(k !~ /^p/ && !((k in C) && over(k))) Gone[k]; if(!m) for(k in C) if(!(k in Gone) && k !~ /^p/) m++; if(!m) for(k in Left1) if(Left1[k]==T-1) delete Gone[k]
      # Посетитель ушел, не дождавшись, а запрос к PHP Caddy не обрывает: тогда наш - тот, что остался. Дождался ли tim, здесь не видно.
      if(prog=="caddy"){ m=0; for(k in C) if(!(k in Gone)) m++; else if(K[k]==web && (Kn[k] ~ /^php-fpm/ || Kk[k]=="queue" && (queued(k) in Ln))){ kept++; me=k } if(!m && kept==1){ end="kept"; delete Gone[me] } } } }
    else { if(self) itself(); hi=t-Rcv[cur]/1000; if(!lo || hi<lo) lo=hi; if(Rcv[cur]>=100) on=1
      for(k in C) if(!(k in Gone) && over(k)){ Gone[k]; Left1[k]=T }
      # Веб-сервер ответил нам, и тут же кончился один из запросов к приложению. Само соединение живет дольше: на дорогу до tim.
      x=t-Snd[cur]/1000; if(on && x>hi+0.02) told=1; if(on && x>hi+0.02 && x>tp-0.05){ if(self) end="ours"; m=0; for(k in Left1) if(Left1[k]>=T-1) m++; if(m){ end="ours"; for(k in C) if(Left1[k]>=T-1) delete Gone[k]; else if(k !~ /^p/) Gone[k] } }
      httpd=(prog ~ /^(apache2|httpd)$/); solo=(httpd && lone(web)); if(end=="") for(k in K) if(!(k in C) && ours(k)){ C[k]; on=1; if(k in Ks) Q[k]=t-Ks[k]/1000; if(self){ self=0; delete C["self"]; delete R["self"] } }
      if(on && solo){ n=0; for(k in C) n++; if(!n){ C["self"]; self=web; itself() } } }
    n=0; for(k in C) if(!(k in Gone)) n++; if(n) had=1; if(n>12) flood=1
    if(end=="" && on && n<=12) for(k in C) if(!(k in Gone)){ row(k,t); a=Kk[k]=="queue" ? queued(k) : heard(Ka[k]); if(a!="") Pl[k]=Pl[k] "q|" T "|" a "|" Lq[a] "|" Lb[a] "|" Bz[a]+0 "|" Ln[a]+0 "|" Hd[a]+0 "\n"
      # Наш запрос стоит в очереди: смотрим, чем заняты те, кто его задерживает.
      if(Kk[k]=="queue" && a!="" && T%4==0){ m=0; for(j in K) if(Kk[j]=="work" && heard(Ka[j])==a) Left[Kp[j]]=a
        for(j in Left) if(Left[j]==a && m++<12){ s=slurp(PROC "/" j "/stat"); sub(/^.*\) /,"",s); s=holds(j,substr(s,1,1)); split(s,z,"|"); B[z[1] "|" z[3]]++ } } }
    if(end=="" && (t-T0>WAIT || t<T0 || T>WAIT*12+50)) end=on ? "ours" : held ? "none" : "unseen"
    # На сервере с тысячами соединений снимок долгий: отдыхаем вдвое дольше, чем смотрели.
    if(end==""){ rest=on ? GAP : 0.1; x=2*(now()-t); if(x>rest) rest=x; system("sleep " sprintf("%.2f",rest)) } }
  t=now(); gauge(G1); n=0; for(k in C) if(!(k in Gone)){ n++; me=k }
  # Сайт открыл сам себя: подходят и наш запрос, и тот, что он породил. Наш тот, чей процесс ждет этот же веб-сервер.
  if(n==2){ m=0; for(k in C) if(!(k in Gone) && (k in Outer)){ m++; a=k } if(m==1){ n=1; me=a } }
  # Пережить наш запрос мог и чужой: свой пропадает сразу после ответа, а пока ответа нет, свой - любой из оставшихся.
  if((end=="ours" || end=="kept") && n==1 && prog=="caddy" && !sure(me)) end="many"
  if((end=="ours" || end=="kept") && (n!=1 || flood)) end=n || flood ? "many" : had ? "lost" : "none"
  print "watch|" end "|" T-1 "|" (on ? t-born : 0) "|" n+0 "|" kept+0
  if(end=="ours" || end=="kept"){ printf "%s%s",R[me],Pl[me]; for(k in B) print "b|" k "|" B[k]; if(Kn[me] ~ /^php-fpm/){ p=Kp[me]; s=slurp(PROC "/" p "/cmdline"); sub(/^[^:]*: pool /,"",s); gsub(/[^A-Za-z0-9_.-].*/,"",s); f=PROC "/" p "/status"; while((getline l < f)>0) if(l ~ /^PPid:/){ sub(/^[^0-9]*/,"",l); m=l } close(f)
      f=PROC "/" m "/status"; root=0; while((getline l < f)>0) if(l ~ /^Uid:[ \t]*0[ \t]/) root=1; close(f); l=slurp(PROC "/" m "/cmdline"); if(root && match(l,/\(\/[A-Za-z0-9_.\/-]+\)/)) print "fpm|" p "|" s "|" substr(l,RSTART+1,RLENGTH-2) } }
  d=G1["all"]-G0["all"]; print "sys|" t-T0 "|" (d>0 ? int(100*(1-(G1["idle"]-G0["idle"])/d)) : -1) "|" (G0["io"]<0 ? -1 : G1["io"]-G0["io"]) "|" (G0["memory"]<0 ? -1 : G1["memory"]-G0["memory"]) "|" (G0["cpu"]<0 ? -1 : G1["cpu"]-G0["cpu"]) "|" G1["swap"]-G0["swap"]
}'
