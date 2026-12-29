const VIEWS={
 front:{yaw:0,pitch:.07,dist:6.4,y:1.22},
 ring:{yaw:0,pitch:1.12,dist:4.8,y:1.95},
 iso:{yaw:-.56,pitch:.36,dist:7.1,y:1.18},
 back:{yaw:2.35,pitch:.3,dist:7.2,y:1.18},
 led:{yaw:0,pitch:0,dist:3.2,y:1.2}
}
export const VIEW_NAMES={front:'Фронт',ring:'Кольцо',iso:'Изо',back:'Сзади',led:'Крупно LED'}
const HALF=.705,RADIUS=.17,SEAM=2.2,DECK=2.185,TOP=2.31,DISC=.47,WELL=.53,FOOT=.07

const VS=`#version 300 es
layout(location=0) in vec3 aP;layout(location=1) in vec3 aN;layout(location=2) in vec2 aU;
uniform mat4 uVP;out vec3 vP;out vec3 vN;out vec2 vU;
void main(){vP=aP;vN=aN;vU=aU;gl_Position=uVP*vec4(aP,1.);}`

const FS=`#version 300 es
precision highp float;precision highp sampler2D;
in vec3 vP;in vec3 vN;in vec2 vU;out vec4 o;
uniform int uMat;uniform vec3 uEye;uniform vec3 uSpill;uniform sampler2D uLed;uniform sampler2D uRing;uniform sampler2D uIcon;
const float PI=3.14159265;
const vec3 BG=vec3(.0745,.0784,.0902);
float hash(vec2 p){return fract(sin(dot(p,vec2(127.1,311.7)))*43758.5453);}
vec3 lin(vec3 c){return pow(c,vec3(2.2));}
vec3 white(vec3 c){float y=max(c.r,max(c.g,c.b));return y*1.25*vec3(.93,.96,1.);}
float vn(vec2 p){vec2 i=floor(p),f=fract(p);f=f*f*(3.-2.*f);
 return mix(mix(hash(i),hash(i+vec2(1,0)),f.x),mix(hash(i+vec2(0,1)),hash(i+1.),f.x),f.y);}
vec3 light(vec3 albedo,vec3 n,float rough,float spec){
 vec3 v=normalize(uEye-vP);
 vec3 l1=normalize(vec3(-.55,.72,.62)),l2=normalize(vec3(.85,.18,.35)),l3=normalize(vec3(.55,.34,-.76));
 float amb=mix(.16,.52,n.y*.5+.5);
 vec3 d=albedo*(vec3(1.,.97,.93)*max(dot(n,l1),0.)*1.55+vec3(.86,.9,.97)*max(dot(n,l2),0.)*.42+vec3(amb));
 float e=mix(90.,8.,rough);
 d+=spec*(pow(max(dot(n,normalize(l1+v)),0.),e)+.6*pow(max(dot(n,normalize(l3+v)),0.),e));
 float rim=pow(1.-max(dot(n,v),0.),3.);
 d+=vec3(.82,.87,.95)*rim*(.05+.2*max(dot(n,l3),0.))*(1.-.5*max(n.y,0.));
 return d;
}
float ringAngle(vec2 p){return fract(atan(p.x,p.y)/(2.*PI));}
vec3 ringColor(float t){
 float s=t*24.;float i=floor(s);float f=fract(s);
 vec3 a=texelFetch(uRing,ivec2(int(mod(i,24.)),0),0).rgb;
 vec3 b=texelFetch(uRing,ivec2(int(mod(i+(f>.5?1.:-1.),24.)),0),0).rgb;
 return mix(a,b,abs(f-.5))*1.2;
}
vec3 fabric(vec3 n){
 float P=.0145;mat2 M=mat2(.966,.259,-.259,.966);
 vec2 s=vec2(1.,1.732),g=M*vU/P;
 vec2 a=mod(g,s)-s*.5,q=mod(g-s*.5,s)-s*.5;
 vec2 f=dot(a,a)<dot(q,q)?a:q,cell=g-f;
 float fw=sqrt(fwidth(vU.x)*fwidth(vU.y))/P;float k=clamp((.40-fw)*2.8,0.,1.);
 float hole=1.-smoothstep(.22,.42,length(f));
 vec2 hn=f*M;
 vec3 T=normalize(cross(vec3(0,1,0),n)),B=vec3(0,1,0);
 vec3 nn=normalize(n+(T*hn.x+B*hn.y)*.6*k);
 float tone=mix(1.,(1.12-.38*hole)*(.93+.14*hash(floor(cell*vec2(2.,1.155)+.5))),k);
 vec3 c=light(lin(vec3(.23,.24,.258))*tone*(.95+.1*vn(vU*45.)),nn,.9,.008);
 float transmit=mix(.85,.78+.3*hole,k);
 if(n.z>.96){
  float pitch=.037;vec2 p=vec2(vP.x+12.5*pitch,1.2+8.*pitch-vP.y)/pitch;
  if(p.x>-2.&&p.x<27.&&p.y>-2.&&p.y<18.){
   vec2 id=floor(p);vec2 d=fract(p)-.5;
   float r1=length(d);float core=1.-smoothstep(.18,.56,r1);
   bool inside=id.x>=0.&&id.x<25.&&id.y>=0.&&id.y<16.;
   if(inside){
    vec3 led=white(texelFetch(uLed,ivec2(id),0).rgb);
    c+=vec3(.0025)*core;
    c+=led*(core*1.2+.14*exp(-r1*r1*5.))*transmit;
   }
   vec3 halo=vec3(0.);
   for(int y=-2;y<=2;y++)for(int x=-2;x<=2;x++){
    vec2 j=id+vec2(x,y);
    if(j.x<0.||j.x>=25.||j.y<0.||j.y>=16.)continue;
    vec2 r=p-(j+.5);
    halo+=white(texelFetch(uLed,ivec2(j),0).rgb)*exp(-dot(r,r)*.7);
   }
   c+=halo*.09*(.7+.3*min(transmit,1.));
  }
 }
 if(n.z<-.96&&abs(vP.x)<.245&&vP.y>1.32){
  float r=sin(vP.x/.034*PI);
  c=light(lin(vec3(.2,.21,.23)),normalize(n+vec3(cos(vP.x/.034*PI)*.55,0,0)),.6,.03)*(.8+.2*r);
 }
 if(n.z<-.96){
  vec2 p=vP.xy;
  float hdmi=max(abs(p.x-.2)-.09,abs(p.y-.46)-.032);
  float lan=max(abs(p.x+.05)-.07,abs(p.y-.45)-.065);
  float aux=length(p-vec2(-.24,.45))-.036;
  float pw=length(p-vec2(-.02,.22))-.052;
  float port=min(min(hdmi,lan),min(aux,pw));
  float plate=max(abs(p.x)-.36,abs(p.y-.36)-.26);
  if(plate<0.)c=light(lin(vec3(.19,.2,.22)),n,.6,.02);
  if(port<0.)c=vec3(.0015);
 }
 return c;
}
void main(){
 vec3 n=normalize(vN);vec3 c=vec3(0.);
 if(uMat==0){c=fabric(n);}
 else if(uMat==1){c=light(lin(vec3(.09,.095,.105)),n,.7,.02);}
 else if(uMat==2){
  float grain=.97+.06*hash(floor(vP.xz*520.));
  c=light(lin(vec3(.16,.167,.18))*grain,n,.55,.035);
  float r=length(vP.xz);
  c*=1.-.45*exp(-max(r-WELL,0.)*70.);
  if(vP.y>DECK-.005)c+=ringColor(ringAngle(vP.xz))*exp(-max(r-WELL,0.)*14.)*.3;
 }
 else if(uMat==3){
  c=light(lin(vec3(.12,.125,.135)),n,.4,.1);
  c+=ringColor(ringAngle(vP.xz))*exp(-(vP.y-DECK)*30.)*.8;
 }
 else if(uMat==4){
  float r=length(vP.xz);vec2 bp=vec2(abs(vP.x)-.225,vP.z);float b=length(bp);
  vec2 dir=vec2(bp.x*sign(vP.x),bp.y)/max(b,1e-4);
  vec3 nn=normalize(n+vec3(dir.x,0.,dir.y)*.8*step(.06,b)*step(b,.075));
  c=light(lin(vec3(.17,.176,.19)),nn,.5,.07);
  c*=1.+.12*(1.-step(.075,b));
  float a=atan(vP.x,vP.z)/(2.*PI)*90.+(r-.42)*16.;
  float k=clamp(1.5-fwidth(r)*150.,0.,1.);
  float slot=smoothstep(.2,.7,cos(a*2.*PI));
  c*=1.-.65*mix(.2,slot,k)*step(.40,r)*step(r,.44);
  c*=1.-.85*(1.-smoothstep(.007,.010,r));
  c*=1.-.7*texture(uIcon,vec2(vP.x,vP.z)/.94+.5).r;
 }
 else if(uMat==5){
  c=vec3(.004)+ringColor(ringAngle(vP.xz))*2.2;
 }
 else{
  vec2 p=vP.xz;float r=length(p);
  vec2 q=abs(p)-vec2(HALF-.18-(RADIUS-.06));
  float d=length(max(q,0.))+min(max(q.x,q.y),0.)-(RADIUS-.06);
  vec2 w=abs(p)-vec2(HALF-RADIUS);
  float d2=length(max(w,0.))+min(max(w.x,w.y),0.)-RADIUS;
  float contact=exp(-max(d,0.)*14.)*.82;
  float wide=exp(-max(d2,0.)*5.)*.45;
  float cast_=exp(-max(length(p-vec2(.42,-.42))-.78,0.)*2.3)*.42;
  vec3 floorC=mix(lin(BG),lin(vec3(.165,.172,.19)),exp(-r*r/3.6));
  c=floorC*(1.-contact)*(1.-wide)*(1.-cast_);
  float front=exp(-max(p.y-.72,0.)*2.6)*step(.71,p.y)*exp(-p.x*p.x*2.2);
  c+=uSpill*front*.16;
  c=mix(lin(BG),c,1.-smoothstep(2.6,4.6,r));
  o=vec4(pow(c,vec3(1./2.2))+(hash(gl_FragCoord.xy)-.5)/255.,1.);return;
 }
 c=c/(1.+max(c-.8,0.)*.45);
 o=vec4(pow(c,vec3(1./2.2))+(hash(gl_FragCoord.xy)-.5)/255.,1.);
}`.replace(/\bDECK\b/g,DECK.toFixed(3)).replace(/\bWELL\b/g,WELL.toFixed(3)).replace(/\bHALF\b/g,HALF.toFixed(3)).replace(/\bRADIUS\b/g,RADIUS.toFixed(3))

function outline(half,radius,steps=12){
 const pts=[],c=half-radius
 const corners=[[c,c,0],[c,-c,1],[-c,-c,2],[-c,c,3]]
 for(const [cx,cz,q] of corners){
  for(let i=0;i<=steps;i++){
   const a=(q+i/steps)*Math.PI/2
   pts.push([cx+Math.sin(a)*radius,cz+Math.cos(a)*radius,Math.sin(a),Math.cos(a)])
  }
 }
 pts.push([pts[0][0],pts[0][1],pts[0][2],pts[0][3]])
 let u=0
 pts.forEach((p,i)=>{if(i)u+=Math.hypot(p[0]-pts[i-1][0],p[1]-pts[i-1][1]);p.push(u)})
 return pts
}
function circle(r,n=96){
 const pts=[]
 for(let i=0;i<=n;i++){const a=i/n*Math.PI*2;pts.push([Math.sin(a)*r,Math.cos(a)*r,Math.sin(a),Math.cos(a),a*r])}
 return pts
}
function band(data,a,ya,b,yb,up=0){
 const k=Math.sqrt(1-up*up)
 for(let i=0;i<a.length-1;i++){
  const q=[[a[i],ya],[a[i+1],ya],[b[i+1],yb],[b[i],yb]]
  for(const j of [0,1,2,0,2,3]){const [p,y]=q[j];data.push(p[0],y,p[1],p[2]*k,up,p[3]*k,p[4],y)}
 }
}
function cap(data,ring,y){
 for(let i=0;i<ring.length-1;i++){
  for(const p of [[0,0],ring[i],ring[i+1]])data.push(p[0],y,p[1],0,1,0,p[0],p[1])
 }
}
function meshes(){
 const body=[],base=[],plate=[],knob=[],knobTop=[],ring=[],floor=[]
 const wall=outline(HALF,RADIUS)
 band(body,wall,FOOT,wall,SEAM-.03)
 const inner=outline(HALF-.18,RADIUS-.06)
 band(base,inner,0,inner,FOOT)
 band(base,inner,FOOT,wall,FOOT,1)
 for(let i=0;i<inner.length-1;i++)for(const p of [[0,0],inner[i+1],inner[i]])base.push(p[0],0,p[1],0,-1,0,p[0],p[1])
 const edge=outline(HALF-.012,RADIUS-.006),lip=outline(HALF-.045,RADIUS-.035)
 band(body,wall,SEAM-.03,edge,SEAM-.008,.55)
 band(body,edge,SEAM-.008,lip,SEAM,.92)
 band(plate,lip,SEAM,lip,DECK)
 cap(plate,lip,DECK)
 band(ring,circle(WELL),DECK+.001,circle(DISC),DECK+.001,1)
 band(knob,circle(DISC),DECK,circle(DISC),TOP-.006)
 band(knob,circle(DISC),TOP-.006,circle(DISC-.006),TOP,.6)
 cap(knobTop,circle(DISC-.006),TOP)
 const g=[[-5,-5],[5,-5],[5,5],[-5,-5],[5,5],[-5,5]]
 for(const [x,z] of g)floor.push(x,-.001,z,0,1,0,x,z)
 return [[floor,6],[body,0],[base,1],[plate,2],[knob,3],[knobTop,4],[ring,5]]
}

function iconImage(){
 const c=document.createElement('canvas');c.width=c.height=512
 const x=c.getContext('2d')
 x.fillStyle='#000';x.fillRect(0,0,512,512)
 x.strokeStyle='#fff';x.fillStyle='#fff';x.lineWidth=7;x.lineCap='round';x.lineJoin='round'
 x.beginPath();x.arc(134,256,27,0,7);x.stroke()
 x.beginPath();x.arc(134,256,9,0,7);x.fill()
 x.beginPath();x.roundRect(366,224,24,42,12);x.stroke()
 x.beginPath();x.arc(378,254,24,.1*Math.PI,.9*Math.PI);x.stroke()
 x.beginPath();x.moveTo(378,278);x.lineTo(378,292);x.moveTo(350,226);x.lineTo(408,286);x.stroke()
 return c
}

function program(gl){
 const make=(type,src)=>{const sh=gl.createShader(type);gl.shaderSource(sh,src);gl.compileShader(sh);if(!gl.getShaderParameter(sh,gl.COMPILE_STATUS))throw Error(gl.getShaderInfoLog(sh));return sh}
 const p=gl.createProgram();gl.attachShader(p,make(gl.VERTEX_SHADER,VS));gl.attachShader(p,make(gl.FRAGMENT_SHADER,FS));gl.linkProgram(p)
 if(!gl.getProgramParameter(p,gl.LINK_STATUS))throw Error(gl.getProgramInfoLog(p))
 return p
}
function camera(view,aspect,out){
 const fov=28*Math.PI/180,near=.1,far=40
 const fit=Math.max(1,(view.fitW||1)/Math.max(.2,aspect))
 const d=view.dist*fit
 const cp=Math.cos(view.pitch),sp=Math.sin(view.pitch),cy=Math.cos(view.yaw),sy=Math.sin(view.yaw)
 const eye=[d*cp*sy,view.y+d*sp,d*cp*cy]
 const z=[cp*sy,sp,cp*cy],x=[cy,0,-sy],y=[-sp*sy,cp,-sp*cy]
 const dot=(a,b)=>a[0]*b[0]+a[1]*b[1]+a[2]*b[2]
 const v=[x[0],y[0],z[0],0,x[1],y[1],z[1],0,x[2],y[2],z[2],0,-dot(x,eye),-dot(y,eye),-dot(z,eye),1]
 const f=1/Math.tan(fov/2),p=[f/aspect,0,0,0,0,f,0,0,0,0,(far+near)/(near-far),-1,0,0,2*far*near/(near-far),0]
 for(let c=0;c<4;c++)for(let r=0;r<4;r++){let s=0;for(let k=0;k<4;k++)s+=p[k*4+r]*v[c*4+k];out[c*4+r]=s}
 return eye
}

const level=(a,i)=>Math.max(a[i],a[i+1],a[i+2])
function webgl(canvas){
 const gl=canvas.getContext('webgl2',{antialias:true,alpha:false,powerPreference:'low-power'})
 if(!gl)return null
 const prog=program(gl);gl.useProgram(prog)
 const parts=meshes().map(([data,mat])=>{
  const vao=gl.createVertexArray();gl.bindVertexArray(vao)
  const b=gl.createBuffer();gl.bindBuffer(gl.ARRAY_BUFFER,b);gl.bufferData(gl.ARRAY_BUFFER,new Float32Array(data),gl.STATIC_DRAW)
  for(const [i,size,off] of [[0,3,0],[1,3,12],[2,2,24]]){gl.enableVertexAttribArray(i);gl.vertexAttribPointer(i,size,gl.FLOAT,false,32,off)}
  return {vao,mat,count:data.length/8}
 })
 const loc=n=>gl.getUniformLocation(prog,n)
 const u={vp:loc('uVP'),eye:loc('uEye'),mat:loc('uMat'),spill:loc('uSpill')}
 gl.pixelStorei(gl.UNPACK_ALIGNMENT,1)
 const texture=(unit,name,filter)=>{
  const t=gl.createTexture();gl.activeTexture(gl.TEXTURE0+unit);gl.bindTexture(gl.TEXTURE_2D,t)
  for(const [k,v] of [[gl.TEXTURE_MIN_FILTER,filter],[gl.TEXTURE_MAG_FILTER,filter===gl.NEAREST?gl.NEAREST:gl.LINEAR],[gl.TEXTURE_WRAP_S,gl.CLAMP_TO_EDGE],[gl.TEXTURE_WRAP_T,gl.CLAMP_TO_EDGE]])gl.texParameteri(gl.TEXTURE_2D,k,v)
  gl.uniform1i(loc(name),unit);return t
 }
 const data=(t,unit,w,hh,px)=>{gl.activeTexture(gl.TEXTURE0+unit);gl.bindTexture(gl.TEXTURE_2D,t);gl.texImage2D(gl.TEXTURE_2D,0,gl.RGB32F,w,hh,0,gl.RGB,gl.FLOAT,px)}
 const led=texture(0,'uLed',gl.NEAREST),ring=texture(1,'uRing',gl.NEAREST),icon=texture(2,'uIcon',gl.LINEAR_MIPMAP_LINEAR)
 data(led,0,25,16,new Float32Array(1200));data(ring,1,24,1,new Float32Array(72))
 gl.activeTexture(gl.TEXTURE2);gl.bindTexture(gl.TEXTURE_2D,icon)
 gl.texImage2D(gl.TEXTURE_2D,0,gl.RGBA,gl.RGBA,gl.UNSIGNED_BYTE,iconImage());gl.generateMipmap(gl.TEXTURE_2D)
 gl.enable(gl.DEPTH_TEST);gl.clearColor(.0745,.0784,.0902,1)
 const vp=new Float32Array(16)
 let spill=[0,0,0]
 return {
  kind:'webgl',
  screen(px){
   data(led,0,25,16,px)
   let sum=0
   for(let i=0;i<px.length;i+=3)sum+=level(px,i)**2.2
   spill=[.93,.96,1].map(x=>Math.min(1,sum*x/70))
  },
  ring(px){data(ring,1,24,1,px)},
  draw(view){
   gl.viewport(0,0,canvas.width,canvas.height);gl.clear(gl.COLOR_BUFFER_BIT|gl.DEPTH_BUFFER_BIT)
   const eye=camera(view,canvas.width/canvas.height,vp)
   gl.uniformMatrix4fv(u.vp,false,vp);gl.uniform3fv(u.eye,eye);gl.uniform3fv(u.spill,spill)
   for(const p of parts){if(p.mat===6&&eye[1]<.02)continue;gl.uniform1i(u.mat,p.mat);gl.bindVertexArray(p.vao);gl.drawArrays(gl.TRIANGLES,0,p.count)}
  },
  free(){gl.getExtension('WEBGL_lose_context')?.loseContext()}
 }
}

function flat(canvas){
 const x=canvas.getContext('2d')
 if(!x)return null
 let screen=new Float32Array(1200),ring=new Float32Array(72),name='iso'
 const tone=v=>Math.round(255*Math.min(1,v)**.6),rgb=(a,i)=>`rgb(${tone(a[i])},${tone(a[i+1])},${tone(a[i+2])})`
 const box=(l,t,w,hh,r,fill)=>{x.beginPath();x.roundRect(l,t,w,hh,r);x.fillStyle=fill;x.fill()}
 function matrix(cx,cy,pitch){
  for(let j=0;j<16;j++)for(let i=0;i<25;i++){
   const y=level(screen,(j*25+i)*3),lit=y>.012,tone=`rgba(237,245,255,${Math.min(1,y**.7).toFixed(3)})`
   x.shadowBlur=lit?pitch*1.4:0;x.shadowColor=lit?tone:'transparent'
   box(cx+(i-12.5)*pitch+pitch*.12,cy+(j-8)*pitch+pitch*.12,pitch*.76,pitch*.76,pitch*.38,lit?tone:'rgba(0,0,0,.22)')
  }
  x.shadowBlur=0
 }
 function arcs(cx,cy,rx,ry,width){
  for(let i=0;i<24;i++){
   const o=i*3,a=Math.PI/2-i/24*Math.PI*2,b=a-Math.PI*2/24*.86
   x.beginPath();x.ellipse(cx,cy,rx,ry,0,a,b,true)
   x.lineWidth=width;x.strokeStyle=ring[o]+ring[o+1]+ring[o+2]>.045?rgb(ring,o):'#2d3138';x.stroke()
  }
 }
 return {
  kind:'2d',
  screen(px){screen=px},
  ring(px){ring=px},
  view(n){name=n},
  draw(){
   const w=canvas.width,hh=canvas.height
   x.fillStyle='#131417';x.fillRect(0,0,w,hh)
   if(name==='led'){
    const p=Math.min(w/29,hh/20);box(w/2-p*14,hh/2-p*10,p*28,p*20,p,'#35383e');matrix(w/2,hh/2,p);return
   }
   if(name==='ring'){
    const u=Math.min(w,hh)/1.7,cx=w/2,cy=hh/2
    box(cx-u*.7,cy-u*.7,u*1.4,u*1.4,u*.17,'#3b3f45')
    arcs(cx,cy,u*.49,u*.49,u*.05)
    x.beginPath();x.arc(cx,cy,u*.43,0,7);x.fillStyle='#4a4e55';x.fill()
    return
   }
   const u=Math.min(w/1.9,hh/3.2),cx=w/2,top=hh/2-u*1.05,lid=name==='front'?.12:.36
   x.fillStyle='rgba(0,0,0,.45)';x.beginPath();x.ellipse(cx,top+u*2.33,u*.86,u*.1,0,0,7);x.fill()
   box(cx-u*.705,top,u*1.41,u*2.31,u*.12,'#33363c')
   x.fillStyle='rgba(255,255,255,.05)'
   for(let y=top+6;y<top+u*2.28;y+=5)for(let i=cx-u*.66+((y/5|0)%2)*2.5;i<cx+u*.66;i+=5)x.fillRect(i,y,1.5,1.5)
   box(cx-u*.705,top-u*lid*.55,u*1.41,u*lid,u*.1,'#474b52')
   arcs(cx,top-u*lid*.22,u*.5,u*lid*.36,u*.035)
   x.beginPath();x.ellipse(cx,top-u*lid*.34,u*.43,u*lid*.3,0,0,7);x.fillStyle='#555a62';x.fill()
   matrix(cx,top+u*(2.31-1.2),u*.037)
  },
  free(){}
 }
}

const unit=px=>px instanceof Float32Array?px:Float32Array.from(px,v=>v/255)
function follow(size,put){
 const now=new Float32Array(size),goal=new Float32Array(size)
 let busy=false
 return {
  set(px){goal.set(unit(px));busy=true},
  now(px){goal.set(px);now.set(px);busy=false;put(now)},
  step(k){
   if(!busy)return false
   let rest=0
   for(let i=0;i<size;i++){now[i]+=(goal[i]-now[i])*k;rest=Math.max(rest,Math.abs(goal[i]-now[i]))}
   if(rest<.002){now.set(goal);busy=false}
   put(now);return busy
  }
 }
}

export function createStation(host,{view='iso',onMode,free=false,label='Модель Станции Макс. Стрелки вращают, плюс и минус меняют масштаб, 0 возвращает вид.'}={}){
 let canvas=document.createElement('canvas'),gfx=null
 try{gfx=webgl(canvas)}catch(e){gfx=null;host.dataset.glError=String(e.message||e).slice(0,400)}
 if(!gfx){canvas=document.createElement('canvas');gfx=flat(canvas)}
 canvas.className='station-canvas'
 canvas.tabIndex=0
 canvas.setAttribute('role','img')
 canvas.setAttribute('aria-label',label)
 host.append(canvas)
 if(!gfx){host.append(document.createTextNode('Графика недоступна в этом браузере.'));return {setFrame(){},setView(){},zoom(){},drive(){},orbit(){},hold(){},destroy(){},mode:'none'}}
 const clamp=(v,a,b)=>Math.max(a,Math.min(b,v))
 const home=VIEWS[view]?view:'iso',now={...VIEWS[home]},goal={...now}
 const screen=follow(1200,px=>gfx.screen(px)),ring=follow(72,px=>gfx.ring(px))
 let vx=0,vy=0,raf=0,last=0,dead=false,seen=true,name=home,source=null,around=false,spin=0,rested=0
 const fitWidth=()=>name==='led'?1.22:name==='ring'?.95:.78
 const still=()=>matchMedia('(prefers-reduced-motion: reduce)').matches
 const awake=()=>!document.hidden&&(source||document.hasFocus())
 const kick=()=>{if(!raf&&!dead&&seen&&!document.hidden)raf=requestAnimationFrame(frame)}
 const tilt=v=>{goal.pitch=free?goal.pitch+v:clamp(goal.pitch+v,-.04,1.38)}
 const turned=()=>free&&Math.cos(goal.pitch)<0?-1:1
 function frame(t){
  raf=0
  if(dead||!seen||document.hidden)return
  const dt=Math.min(.05,last?(t-last)/1000:.016);last=t
  const instant=still()||!awake()
  let moving=false
  if(instant)vx=vy=spin=0
  if(!pointers.size&&(vx||vy)){
   goal.yaw+=vx*dt;tilt(vy*dt)
   const drag=Math.exp(-dt*3.4);vx*=drag;vy*=drag
   if(Math.abs(vx)+Math.abs(vy)<.012)vx=vy=0
   moving=true
  }
  if(around&&!instant){
   const want=pointers.size||t-rested<1600?0:.24
   spin+=(want-spin)*(1-Math.exp(-dt*2));goal.yaw+=spin*dt;moving=true
  }
  const k=instant?1:1-Math.exp(-dt*11)
  for(const p of ['yaw','pitch','dist','y']){const d=goal[p]-now[p];now[p]+=d*k;if(Math.abs(goal[p]-now[p])>.0008)moving=true;else now[p]=goal[p]}
  if(source){
   const x=source(dt)
   if(x){screen.now(x.screen);ring.now(x.ring);moving=moving||x.moving!==false}
  }else{
   const f=instant?1:1-Math.exp(-dt*14)
   if(screen.step(f))moving=true
   if(ring.step(f))moving=true
  }
  gfx.view?.(name)
  gfx.draw({...now,fitW:fitWidth()})
  if(moving)kick();else last=0
 }
 const zoom=f=>{goal.dist=clamp(goal.dist*f,name==='led'?2.4:name==='ring'?4.2:free?3.6:5.4,free?13:11);kick()}
 const rotate=(a,b)=>{goal.yaw+=a*turned();tilt(b);kick()}
 function setView(v){
  if(!VIEWS[v])return
  name=v;vx=vy=0;rested=performance.now()
  const next=VIEWS[v],full=Math.PI*2
  now.yaw-=Math.round((now.yaw-next.yaw)/full)*full;now.pitch-=Math.round((now.pitch-next.pitch)/full)*full
  Object.assign(goal,next);kick()
 }
 const pointers=new Map()
 let spread=0,at=0
 canvas.addEventListener('pointerdown',e=>{
  if(e.button)return
  try{canvas.setPointerCapture(e.pointerId)}catch{}
  pointers.set(e.pointerId,[e.clientX,e.clientY]);vx=vy=0;spread=0;at=e.timeStamp;kick()
 })
 canvas.addEventListener('pointermove',e=>{
  const p=pointers.get(e.pointerId);if(!p)return
  const dx=e.clientX-p[0],dy=e.clientY-p[1]
  pointers.set(e.pointerId,[e.clientX,e.clientY])
  if(pointers.size===2){
   const [a,b]=[...pointers.values()],d=Math.hypot(a[0]-b[0],a[1]-b[1])
   if(spread&&d)zoom(spread/d)
   spread=d;vx=vy=0;return
  }
  const gap=Math.max(4,e.timeStamp-at)/1000;at=e.timeStamp
  rotate(-dx*.008,dy*.006)
  if(!still()){vx=clamp(vx*.6-dx*.008*turned()/gap*.4,-7,7);vy=clamp(vy*.6+dy*.006/gap*.4,-5,5)}
 })
 const up=e=>{if(!pointers.delete(e.pointerId))return;spread=0;rested=performance.now();if(e.timeStamp-at>90||e.type==='pointercancel')vx=vy=0;kick()}
 canvas.addEventListener('pointerup',up);canvas.addEventListener('pointercancel',up)
 canvas.addEventListener('wheel',e=>{
  if(!e.ctrlKey&&document.activeElement!==canvas)return
  e.preventDefault();zoom(Math.exp(e.deltaY*(e.ctrlKey?.01:.0015)))
 },{passive:false})
 canvas.addEventListener('dblclick',()=>host.dispatchEvent(new CustomEvent('station-reset'))&&setView(free?home:'iso'))
 canvas.addEventListener('keydown',e=>{
  const k={ArrowLeft:()=>rotate(-.16,0),ArrowRight:()=>rotate(.16,0),ArrowUp:()=>rotate(0,.1),ArrowDown:()=>rotate(0,-.1),'+':()=>zoom(.85),'=':()=>zoom(.85),'-':()=>zoom(1.18),'0':()=>{host.dispatchEvent(new CustomEvent('station-reset'));setView(free?home:'iso')}}[e.key]
  if(k){e.preventDefault();rested=performance.now();k()}
 })
 const size=()=>{
  const dpr=Math.min(2,devicePixelRatio||1),r=host.getBoundingClientRect()
  const w=Math.max(1,Math.round(r.width*dpr)),hh=Math.max(1,Math.round(r.height*dpr))
  if(canvas.width!==w||canvas.height!==hh){canvas.width=w;canvas.height=hh}
  kick()
 }
 const resize=new ResizeObserver(size);resize.observe(host)
 const sleep=()=>{cancelAnimationFrame(raf);raf=0;last=0;vx=vy=0}
 const watch=new IntersectionObserver(list=>{seen=list.at(-1).isIntersecting;seen?kick():sleep()});watch.observe(host)
 const wake=()=>kick(),blur=()=>{if(!source)sleep()}
 const visibility=()=>document.hidden?sleep():wake()
 document.addEventListener('visibilitychange',visibility);addEventListener('focus',wake);addEventListener('blur',blur)
 canvas.addEventListener('webglcontextlost',e=>{e.preventDefault();sleep();host.dataset.lost='1'})
 onMode?.(gfx.kind)
 size()
 return {
  mode:gfx.kind,
  canvas,
  setFrame(led,rim){
   if(led?.length===1200)screen.set(led)
   if(rim?.length===72)ring.set(rim)
   kick()
  },
  setView,
  zoom,
  kick,
  drive(fn){source=fn;kick()},
  orbit(on){around=on;rested=0;kick()},
  hold(on){canvas.classList.toggle('held',on)},
  get running(){return raf!==0},
  destroy(){
   dead=true;cancelAnimationFrame(raf);resize.disconnect();watch.disconnect()
   document.removeEventListener('visibilitychange',visibility);removeEventListener('focus',wake);removeEventListener('blur',blur)
   gfx.free();canvas.remove()
  }
 }
}
