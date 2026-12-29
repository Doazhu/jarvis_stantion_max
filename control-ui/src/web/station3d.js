const VIEWS={
 front:{yaw:0,pitch:.07,dist:6.4,y:1.22},
 ring:{yaw:0,pitch:1.12,dist:4.1,y:2.22},
 iso:{yaw:-.56,pitch:.36,dist:7.1,y:1.18},
 led:{yaw:0,pitch:0,dist:2.45,y:1.2}
}
export const VIEW_NAMES={front:'Фронт',ring:'Кольцо',iso:'Изо',led:'Крупно LED'}
const HALF=.705,RADIUS=.17,TOP=2.31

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
vec3 glow(vec3 c){return pow(c,vec3(1.55))*1.35;}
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
 return glow(mix(a,b,smoothstep(.34,.5,abs(f-.5))*.5));
}
vec3 fabric(vec3 n){
 float P=.024;vec2 q=vU/P;vec2 cell=floor(q);vec2 f=fract(q)-.5;
 float fw=max(fwidth(q.x),fwidth(q.y));float k=clamp(1.5-fw*2.1,0.,1.);
 float par=mod(cell.x+cell.y,2.);
 vec2 g=par<.5?vec2(sin(f.x*PI)*.35,sin(f.y*PI)):vec2(sin(f.x*PI),sin(f.y*PI)*.35);
 vec3 T=normalize(cross(vec3(0,1,0),n));vec3 B=vec3(0,1,0);
 vec3 nn=normalize(n+(T*g.x+B*g.y)*.62*k);
 float thread=par<.5?cos(f.y*PI):cos(f.x*PI);
 float hole=smoothstep(.42,.66,length(f));
 float yarn=.9+.2*hash(cell);
 float tone=mix(.8,(.55+.6*thread)*(1.-.7*hole)*yarn,k);
 float wave=.96+.08*hash(floor(q/vec2(9.,3.)));
 vec3 c=light(lin(vec3(.255,.265,.285))*tone*wave,nn,.85,.018*k+.006);
 float transmit=mix(.86,(.72+.34*thread)*(1.-.45*hole),k*.85);
 if(n.z>.96){
  float pitch=.037;vec2 p=vec2(vP.x+12.5*pitch,1.2+8.*pitch-vP.y)/pitch;
  if(p.x>-2.&&p.x<27.&&p.y>-2.&&p.y<18.){
   vec2 id=floor(p);vec2 d=fract(p)-.5;
   float aa=max(fwidth(p.x),.02);
   float sd=length(max(abs(d)-.25,0.))-.11;
   float core=1.-smoothstep(-aa,aa,sd);
   bool inside=id.x>=0.&&id.x<25.&&id.y>=0.&&id.y<16.;
   if(inside){
    vec3 led=glow(texelFetch(uLed,ivec2(id),0).rgb);
    c*=1.-.16*(1.-core);
    c+=vec3(.0042,.0046,.0052)*core;
    c+=led*(core*1.7+.07*(1.-smoothstep(0.,.62,length(d))))*transmit;
   }
   vec3 halo=vec3(0.);
   for(int y=-2;y<=2;y++)for(int x=-2;x<=2;x++){
    vec2 j=id+vec2(x,y);
    if(j.x<0.||j.x>=25.||j.y<0.||j.y>=16.)continue;
    vec2 r=p-(j+.5);
    halo+=glow(texelFetch(uLed,ivec2(j),0).rgb)*exp(-dot(r,r)*.95);
   }
   c+=halo*.055*(.7+.3*transmit);
  }
 }
 if(n.z<-.96&&abs(vP.x)<.34&&vP.y>1.32&&vP.y<2.2){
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
  c=light(lin(vec3(.285,.295,.312))*grain,n,.55,.045);
  float r=length(vP.xz);
  if(vP.y>TOPY){
   c*=1.-.55*exp(-abs(r-.452)*60.)-.25*smoothstep(.52,.512,r)*smoothstep(.496,.506,r);
   c+=ringColor(ringAngle(vP.xz))*exp(-abs(r-.484)*17.)*.34;
  }
 }
 else if(uMat==3){
  float a=atan(vP.x,vP.z)*96.;float k=clamp(1.3-fwidth(a)*.45,0.,1.);
  vec3 T=normalize(cross(vec3(0,1,0),n));
  vec3 nn=normalize(n+T*cos(a)*.7*k);
  c=light(lin(vec3(.36,.375,.395))*(1.-.3*k*step(sin(a),0.)),nn,.35,.16);
  c+=ringColor(ringAngle(vP.xz))*exp(-(vP.y-2.336)*55.)*.5;
 }
 else if(uMat==4){
  float r=length(vP.xz);
  vec2 uv=vec2(vP.x,vP.z)/.86+.5;
  float ink=texture(uIcon,uv).r,hi=texture(uIcon,uv-vec2(.004,.006)).r;
  float turned=.965+.07*hash(vec2(floor(r*300.),3.));
  c=light(lin(vec3(.32,.333,.352))*turned,n,.45,.09);
  c*=1.-.72*ink;
  c+=vec3(.05)*max(hi-ink,0.);
  c*=1.-.35*smoothstep(.006,0.,abs(r-.355));
  c+=vec3(.02)*smoothstep(.006,0.,abs(r-.364));
 }
 else if(uMat==5){
  float t=ringAngle(vP.xz);float f=fract(t*24.);
  float gap=smoothstep(0.,.07,f)*smoothstep(1.,.93,f);
  c=light(lin(vec3(.2,.21,.225)),n,.8,.015)*(.45+.55*gap);
  c+=ringColor(t)*(.45+1.9*gap);
 }
 else{
  vec2 p=vP.xz;float r=length(p);
  vec2 q=abs(p)-vec2(.705-.17);
  float d=length(max(q,0.))+min(max(q.x,q.y),0.)-.17;
  float contact=exp(-max(d,0.)*8.5)*.82;
  float cast_=exp(-max(length(p-vec2(.42,-.42))-.78,0.)*2.3)*.42;
  vec3 floorC=mix(lin(BG),lin(vec3(.165,.172,.19)),exp(-r*r/3.6));
  c=floorC*(1.-contact)*(1.-cast_);
  float front=exp(-max(p.y-.72,0.)*2.6)*step(.71,p.y)*exp(-p.x*p.x*2.2);
  c+=uSpill*front*.16;
  c=mix(lin(BG),c,1.-smoothstep(2.6,4.6,r));
  o=vec4(pow(c,vec3(1./2.2))+(hash(gl_FragCoord.xy)-.5)/255.,1.);return;
 }
 c=c/(1.+max(c-.8,0.)*.45);
 o=vec4(pow(c,vec3(1./2.2))+(hash(gl_FragCoord.xy)-.5)/255.,1.);
}`.replace('TOPY',(TOP+.02).toFixed(3))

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
 band(body,wall,.055,wall,TOP-.07)
 const inner=outline(HALF-.022,RADIUS-.012)
 band(base,inner,0,inner,.055)
 band(base,inner,.055,wall,.055,1)
 const edge=outline(HALF-.012,RADIUS-.006),lid=outline(HALF-.03,RADIUS-.012)
 band(plate,wall,TOP-.07,wall,TOP)
 band(plate,wall,TOP,edge,TOP+.018,.55)
 band(plate,edge,TOP+.018,lid,TOP+.026,.92)
 cap(plate,lid,TOP+.026)
 const y=TOP+.026
 band(knob,circle(.442),y,circle(.442),y+.1)
 band(knob,circle(.442),y+.1,circle(.424),y+.118,.6)
 cap(knobTop,circle(.424),y+.118)
 band(ring,circle(.505),y+.002,circle(.492),y+.012,.8)
 band(ring,circle(.492),y+.012,circle(.462),y+.012,1)
 band(ring,circle(.462),y+.012,circle(.452),y+.002,.8)
 const g=[[-5,-5],[5,-5],[5,5],[-5,-5],[5,5],[-5,5]]
 for(const [x,z] of g)floor.push(x,-.001,z,0,1,0,x,z)
 return [[floor,6],[body,0],[base,1],[plate,2],[knob,3],[knobTop,4],[ring,5]]
}

function iconImage(){
 const c=document.createElement('canvas');c.width=c.height=512
 const x=c.getContext('2d')
 x.fillStyle='#000';x.fillRect(0,0,512,512)
 x.strokeStyle='#fff';x.fillStyle='#fff';x.lineWidth=7;x.lineCap='round';x.lineJoin='round'
 x.beginPath();x.arc(166,256,27,0,7);x.stroke()
 x.beginPath();x.arc(166,256,9,0,7);x.fill()
 x.beginPath();x.roundRect(334,224,24,42,12);x.stroke()
 x.beginPath();x.arc(346,254,24,.1*Math.PI,.9*Math.PI);x.stroke()
 x.beginPath();x.moveTo(346,278);x.lineTo(346,292);x.moveTo(318,226);x.lineTo(376,286);x.stroke()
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
 const data=(t,unit,w,hh,px)=>{gl.activeTexture(gl.TEXTURE0+unit);gl.bindTexture(gl.TEXTURE_2D,t);gl.texImage2D(gl.TEXTURE_2D,0,gl.RGB8,w,hh,0,gl.RGB,gl.UNSIGNED_BYTE,px)}
 const led=texture(0,'uLed',gl.NEAREST),ring=texture(1,'uRing',gl.NEAREST),icon=texture(2,'uIcon',gl.LINEAR_MIPMAP_LINEAR)
 data(led,0,25,16,new Uint8Array(1200));data(ring,1,24,1,new Uint8Array(72))
 gl.activeTexture(gl.TEXTURE2);gl.bindTexture(gl.TEXTURE_2D,icon)
 gl.texImage2D(gl.TEXTURE_2D,0,gl.RGBA,gl.RGBA,gl.UNSIGNED_BYTE,iconImage());gl.generateMipmap(gl.TEXTURE_2D)
 gl.enable(gl.DEPTH_TEST);gl.clearColor(.0745,.0784,.0902,1)
 const vp=new Float32Array(16)
 let spill=[0,0,0]
 return {
  kind:'webgl',
  screen(px){
   data(led,0,25,16,px)
   const sum=[0,0,0]
   for(let i=0;i<px.length;i++)sum[i%3]+=(px[i]/255)**2.2
   spill=sum.map(x=>Math.min(1,x/70))
  },
  ring(px){data(ring,1,24,1,px)},
  draw(view){
   gl.viewport(0,0,canvas.width,canvas.height);gl.clear(gl.COLOR_BUFFER_BIT|gl.DEPTH_BUFFER_BIT)
   const eye=camera(view,canvas.width/canvas.height,vp)
   gl.uniformMatrix4fv(u.vp,false,vp);gl.uniform3fv(u.eye,eye);gl.uniform3fv(u.spill,spill)
   for(const p of parts){gl.uniform1i(u.mat,p.mat);gl.bindVertexArray(p.vao);gl.drawArrays(gl.TRIANGLES,0,p.count)}
  },
  free(){gl.getExtension('WEBGL_lose_context')?.loseContext()}
 }
}

function flat(canvas){
 const x=canvas.getContext('2d')
 if(!x)return null
 let screen=new Uint8Array(1200),ring=new Uint8Array(72),name='iso'
 const rgb=(a,i)=>`rgb(${a[i]},${a[i+1]},${a[i+2]})`
 const box=(l,t,w,hh,r,fill)=>{x.beginPath();x.roundRect(l,t,w,hh,r);x.fillStyle=fill;x.fill()}
 function matrix(cx,cy,pitch){
  for(let j=0;j<16;j++)for(let i=0;i<25;i++){
   const o=(j*25+i)*3,lit=screen[o]+screen[o+1]+screen[o+2]>12
   x.shadowBlur=lit?pitch*1.4:0;x.shadowColor=lit?rgb(screen,o):'transparent'
   box(cx+(i-12.5)*pitch+pitch*.12,cy+(j-8)*pitch+pitch*.12,pitch*.76,pitch*.76,pitch*.18,lit?rgb(screen,o):'rgba(0,0,0,.22)')
  }
  x.shadowBlur=0
 }
 function arcs(cx,cy,rx,ry,width){
  for(let i=0;i<24;i++){
   const o=i*3,a=Math.PI/2-i/24*Math.PI*2,b=a-Math.PI*2/24*.86
   x.beginPath();x.ellipse(cx,cy,rx,ry,0,a,b,true)
   x.lineWidth=width;x.strokeStyle=ring[o]+ring[o+1]+ring[o+2]>12?rgb(ring,o):'#2d3138';x.stroke()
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

export function createStation(host,{view='iso',onMode}={}){
 let canvas=document.createElement('canvas'),gfx=null
 try{gfx=webgl(canvas)}catch{gfx=null}
 if(!gfx){canvas=document.createElement('canvas');gfx=flat(canvas)}
 canvas.className='station-canvas'
 canvas.tabIndex=0
 canvas.setAttribute('role','img')
 canvas.setAttribute('aria-label','Модель Станции Макс. Стрелки вращают, плюс и минус меняют масштаб, 0 возвращает вид.')
 host.append(canvas)
 if(!gfx){host.append(document.createTextNode('Графика недоступна в этом браузере.'));return {setFrame(){},setView(){},destroy(){},mode:'none'}}
 const start=VIEWS[view]||VIEWS.iso
 const now={...start},goal={...start}
 let vx=0,vy=0,raf=0,last=0,dead=false,name=view,fade=null,current=new Uint8Array(72),target=new Uint8Array(72)
 const fitWidth=()=>name==='led'?1.22:name==='ring'?.95:.78
 const still=()=>matchMedia('(prefers-reduced-motion: reduce)').matches
 const awake=()=>!document.hidden&&document.hasFocus()
 const kick=()=>{if(!raf&&!dead&&!document.hidden)raf=requestAnimationFrame(frame)}
 function frame(t){
  raf=0
  if(dead||document.hidden)return
  const dt=Math.min(.05,last?(t-last)/1000:.016);last=t
  const instant=still()||!awake()
  if(instant){vx=vy=0}
  if(vx||vy){goal.yaw+=vx;goal.pitch=clamp(goal.pitch+vy,-.04,1.38);vx*=.92;vy*=.9;if(Math.abs(vx)+Math.abs(vy)<.0004)vx=vy=0}
  const k=instant?1:1-Math.exp(-dt*11)
  let moving=!!(vx||vy)
  for(const p of ['yaw','pitch','dist','y']){const d=goal[p]-now[p];now[p]+=d*k;if(Math.abs(goal[p]-now[p])>.0015)moving=true;else now[p]=goal[p]}
  if(fade){
   const f=instant?1:1-Math.exp(-dt*14);let rest=0
   for(let i=0;i<72;i++){fade[i]+=(target[i]-fade[i])*f;current[i]=Math.round(fade[i]);rest+=Math.abs(target[i]-current[i])}
   gfx.ring(current)
   if(!rest)fade=null;else moving=true
  }
  gfx.view?.(name)
  gfx.draw({...now,fitW:fitWidth()})
  if(moving)kick();else last=0
 }
 const clamp=(v,a,b)=>Math.max(a,Math.min(b,v))
 const zoom=f=>{goal.dist=clamp(goal.dist*f,1.7,11);kick()}
 const rotate=(a,b)=>{goal.yaw+=a;goal.pitch=clamp(goal.pitch+b,-.04,1.38);kick()}
 function setView(v){
  if(!VIEWS[v])return
  name=v;vx=vy=0
  const next=VIEWS[v],turn=Math.round((now.yaw-next.yaw)/(Math.PI*2))*Math.PI*2
  Object.assign(goal,next,{yaw:next.yaw+turn});kick()
 }
 const pointers=new Map()
 let spread=0
 canvas.addEventListener('pointerdown',e=>{
  try{canvas.setPointerCapture(e.pointerId)}catch{}
  pointers.set(e.pointerId,[e.clientX,e.clientY]);vx=vy=0;spread=0
 })
 canvas.addEventListener('pointermove',e=>{
  const p=pointers.get(e.pointerId);if(!p)return
  const dx=e.clientX-p[0],dy=e.clientY-p[1]
  pointers.set(e.pointerId,[e.clientX,e.clientY])
  if(pointers.size===2){
   const [a,b]=[...pointers.values()],d=Math.hypot(a[0]-b[0],a[1]-b[1])
   if(spread)zoom(spread/d)
   spread=d;return
  }
  rotate(-dx*.008,dy*.006)
  if(!still()){vx=-dx*.0022;vy=dy*.0012}
 })
 const up=e=>{pointers.delete(e.pointerId);spread=0;kick()}
 canvas.addEventListener('pointerup',up);canvas.addEventListener('pointercancel',up)
 canvas.addEventListener('wheel',e=>{
  if(!e.ctrlKey&&document.activeElement!==canvas)return
  e.preventDefault();zoom(Math.exp(e.deltaY*(e.ctrlKey?.01:.0015)))
 },{passive:false})
 canvas.addEventListener('dblclick',()=>setView('iso'))
 canvas.addEventListener('keydown',e=>{
  const k={ArrowLeft:()=>rotate(-.16,0),ArrowRight:()=>rotate(.16,0),ArrowUp:()=>rotate(0,.1),ArrowDown:()=>rotate(0,-.1),'+':()=>zoom(.85),'=':()=>zoom(.85),'-':()=>zoom(1.18),'0':()=>setView('iso')}[e.key]
  if(k){e.preventDefault();k()}
 })
 const size=()=>{
  const dpr=Math.min(2,devicePixelRatio||1),r=host.getBoundingClientRect()
  const w=Math.max(1,Math.round(r.width*dpr)),hh=Math.max(1,Math.round(r.height*dpr))
  if(canvas.width!==w||canvas.height!==hh){canvas.width=w;canvas.height=hh}
  kick()
 }
 const resize=new ResizeObserver(size);resize.observe(host)
 const wake=()=>kick()
 const sleep=()=>{cancelAnimationFrame(raf);raf=0;last=0;vx=vy=0}
 const visibility=()=>document.hidden?sleep():wake()
 document.addEventListener('visibilitychange',visibility);addEventListener('focus',wake);addEventListener('blur',sleep)
 canvas.addEventListener('webglcontextlost',e=>{e.preventDefault();sleep();host.dataset.lost='1'})
 onMode?.(gfx.kind)
 size()
 return {
  mode:gfx.kind,
  canvas,
  setFrame(screen,ring){
   if(screen?.length===1200)gfx.screen(screen)
   if(ring?.length===72){target=ring;fade=Float32Array.from(current)}
   kick()
  },
  setView,
  zoom,
  destroy(){
   dead=true;cancelAnimationFrame(raf);resize.disconnect()
   document.removeEventListener('visibilitychange',visibility);removeEventListener('focus',wake);removeEventListener('blur',sleep)
   gfx.free();canvas.remove()
  }
 }
}
