const keys=['idle','listening','thinking','speaking','timer','notify','fallback','guest','night','mute','music']
const art=[
 ['cats','Котики','Янтарная лапка','#FFAA57','#FFE6B8','Мурчание|Ушки вверх|Клубок мыслей|Мяу|Время обеда|Звоночек|Лапки врозь|Любопытный гость|Кошачий сон|Тише мыши|Котофанк'],
 ['sora','Аниме','Сора и звёзды','#F595DE','#9FB5FF','Сора моргает|Ловлю сигнал|Звёздный поиск|Рассказываю|Песочные часы|Новое письмо|Смущение|Привет!|Лунный сон|Секрет|Сцена'],
 ['drake','Драконы','Искры и пламя','#4BE6AC','#FF903E','Изумрудный страж|Шорох крыльев|Руна|Огненное дыхание|Пески вулкана|Сокровище|Дымок|Дружелюбный дракон|Логово|Угасание|Ритм крыльев'],
 ['arcade','Игры','Пиксельная аркада','#68CBFF','#DA8DFF','Старт ракеты|Радар|Загрузка|Лазер|Обратный отсчёт|Бонус|Потеря сигнала|Новая жизнь|Дрейф|Пауза|Бит']
]
const draw=(kind,s,i)=>{
 const a=Array.from({length:16},()=>Array(25).fill('.'))
 const put=(x,y,v='#')=>{if(a[y]&&x>=0&&x<25)a[y][x]=v}
 function stamp(x,y,p){
  p.split('/').forEach((line,j)=>[...line].forEach((v,k)=>{if(v!=='.')put(x+k,y+j,v)}))
 }
 const wave=[0,1,2,2,1,0][i],sleep=s==='night',talk=s==='speaking',listen=s==='listening',dance=s==='music',shy=s==='fallback'
 const dy=dance?1-wave:sleep?1:0,b=dy+1
 const shut=sleep||i===5&&!listen&&!talk
 if(kind===3){
  const x=8,y=3+dy
  stamp(x,y,'....#..../...###.../...#9#.../..##8##../..#...#../.##.#.##./.#8...8#./##8###8##/#..###..#')
  stamp(x+3,y+9,['6#6/.5.','8#8/6#6/.4.','###/7#7/.9./.4.'][wave])
  if(talk)stamp(x+4,2-i%3,'#/8/5')
  for(let j=0;j<5;j++)put(8+2*j,(j*7+i*2)%12+2,'5')
 }else if(kind===2){
  for(const x of [0,1]){
   const pt=(u,v,z)=>put(x?23-u:u,v+b,z)
   for(let j=0;j<5;j++){pt(1+j,3+wave+j);pt(1+j,3+wave+2*j,'7');pt(1,3+wave+j)}
   for(let j=0;j<4;j++){pt(6+j,j);pt(6,j,'8')}
   for(let j=0;j<3;j++){pt(7-j,3+j);pt(5+j,8+j)}
   for(let j=0;j<4;j++)pt(5,5+j)
  }
  stamp(8,b+3,'########/..6##6..')
  stamp(7,b+8,'.########./#..#..#..#/#........#/.########.')
  for(const x of [7,14])stamp(x,b+5,shut?'.../###':x===7?'#../.##/.8.':'..#/##./.8.')
  if(talk)stamp(10,b+11,['.88./.55.','####/8#8#/..6.','####/####/8#8#/.76.'][wave])
 }else{
  const cat=kind===0
  if(cat){
   stamp(3,b,'#...............#/##.............##/#6#...8.8.8...#6#/#..###########..#/#...............#')
   stamp(2,b+5,'#.................#/#.................#/#.................#/#.................#/.#...............#./..##...........##../....###########....')
   for(const x of [0,19])stamp(x,b+7,'666/.../777')
  }else{
   stamp(2,b,'......#######....../....##7676767##..../...#77777777777#.../..#7788777877777#../.##77#77#777##77##./.#77#..#..##..#77#./.#7#...........#7#./.#7#...........#7#./.#7#...........#7#./.#7#...........#7#./.#77#.........#77#./.#7#.##.....##.#7#./.#7....#####....7#./..#....#..#.....#..')
   stamp(3,b+2,'#.#/.#./#.#')
   for(const x of [6,15])stamp(x,b+9,'66')
  }
  for(const x of [7,13]){
   const eye=shy?'#.#/.#./#.#':shut?'.../###/...':s==='guest'?'.#./#.#/...':cat?'.#./.#./...':'###/#.8/8#8'
   stamp(x,b+6,eye)
  }
  stamp(9,b+9,talk&&kind!==2&&wave?wave===2?'.###./.#.#./.###.':'.###./..#..':cat?'#.#.#/.#.#.':'.###.')
 }
 const [left,right]=[[0,21],[3,19],[1,22],[8,16]][kind]
 const [top,bottom]=[[b,b+11],[b,b+13],[b,b+(talk?14:11)],[3+dy,15]][kind]
 const src=a.map(row=>row.slice())
 for(let y=0;y<16;y++)for(let x=0;x<25;x++){
  const sy=Math.min(15,Math.round(top+y*(bottom-top)/15))
  a[y][x]=src[sy][Math.round(left+x*(right-left)/24)]
 }
 const pulse=wave===2?'#':'7'
 if(listen)for(const edge of [0,24])for(let j=-2-wave;j<=2+wave;j++){
  put(edge,7+j,'#')
  if(wave>0&&Math.abs(j)<wave+1)put(edge===0?2:22,7+j,'7')
 }
 if(s==='thinking'&&kind===3)for(let j=0;j<3;j++)stamp(j*3,0,(i>>1)===j?'##/##':'44/44')
 if(s==='thinking'&&kind!==3){
  for(let y=0;y<3;y++)for(let x=7;x<=17;x++)put(x,y,'.')
  for(let j=0;j<3;j++)stamp(8+j*3,0,(i>>1)===j?'##/##':'44/44')
 }
 if(s==='timer'){
  for(let y=0;y<9;y++)for(let x=0;x<25;x++)a[y][x]=a[Math.round(y*15/8)][x]
  if(kind===2){
   stamp(6,3,'#...........#/.##.......##./..7.......7..')
   if(i===5)for(const x of [6,16])stamp(x,4,'###')
  }
  for(let y=9;y<16;y++)a[y].fill('.')
  for(let j=0;j<25;j++)put(j,15,j<25-4*i?'#':'3')
 }
 if(s==='notify')stamp(19,0,i%2?'..#../.###./#####/..#..':'..#../.#.#./#####/..#..')
 if(s==='guest')stamp(20,0,wave===2?'.#.#./#####/.###./..#..':'.#.#./.#.#./..#..')
 if(s==='mute')stamp(20,1,'#...#/.#.#./..#../.#.#./#...#')
 if(sleep)stamp(21,3-wave,'###/..#/.#./###')
 if(shy)stamp(21,1+wave,'.#./###/.8.')
 if(dance)stamp(20,2-wave,'.###/.#.#/.#.#/##.#/...#')
 if(talk&&kind===2)stamp(10,14,['.7#7./..5..','7###7/.6#6.','#####/7###7'][wave])
 if(talk)for(const x of [1,3,21,23])for(let j=0;j<=((i+x)%4);j++)put(x,14-j,'#')
 if(s==='idle'||s==='mute')for(const [x,y] of [[1,1],[22,13]]){put(x,y);put(x,y+1,pulse);if(wave===2){put(x-1,y);put(x+1,y);put(x,y-1)}}
 return a.map(row=>row.join(''))
}
export const themes=art.map(([id,title,palette,from,to,titles],k)=>{
 const scenes=keys.map((id,j)=>{
  const ring={pattern:['breathe','dual_orbit','comet','gradient_spin','countdown_ring','pulse_alert','pulse_alert','dual_orbit','breathe','solid','gradient_spin'][j],from:j===6?'#FF705D':j===9?'#BB4B54':from,to,speed:[24,56,62,73,46,58,36,44,12,1,82][j],brightness:[32,65,60,75,65,75,55,50,12,20,68][j],night_max:12,tail:40+10*k,reverse:k%2===1}
  return {id,title:titles.split('|')[j],group:'own',brightness:j===8?45:93,speed:50,ring,layers:[{type:'frames',ms:[480,150,220,135,360,270,320,280,640,420,180][j],items:Array.from({length:6},(_,i)=>draw(k,id,i))}]}
 })
 return {format:'jarvis-pack',version:1,id:'jc-'+id,title,scenes,faces:[],rings:[{id:'glow',title:palette,ring:scenes[0].ring}]}
})
