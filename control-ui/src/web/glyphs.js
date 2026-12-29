const SMALL='0375557 1326227 2371747 3371717 4355711 5374717 6374757 7371111 8375757 9375717 A325755 B365656 C334443 D365556 E374647 F374644 G334553 H355755 I111111 J311152 K355655 L344447 M5AKEAA N49=;99 O325552 P365644 Q4699;7 R365655 S334216 T372222 U355557 V355552 W5AAEKA X355255 Y355222 Z371247 Б374656 Г374444 Д5>::OA Ж5EE>EE З361216 И499;=9 Й469;=9 Л435559 П375555 У355316 Ф5>EE>4 Ц4:::?1 Ч355711 Ш5EEEEO Щ6ZZZo1 Ъ4<4656 Ы5AAIEI Ь344656 Э361316 Ю5BEMEB Я335355 Ё357647 _200000 .100001 ,200012 :101010 !111101 ?361202 +302720 -300700 %351245 °233000 ·100100'
const TALL='04699996 14262227 2469124? 34>1611> 44999?11 54?8>11> 6468>996 74?12244 84696996 94699716'
const LARGE='05>AAAAAAAA> 154<D444444O 25>A11248@@O 35>A116111A> 45266::BBO22 55O@@@N111A> 65>A@@NAAAA> 75O112244888 85>AAA>AAAA> 95>AAAA?11A>'
const SAME='АAВBЕEКKМMНHОOРPСCТTХX'
const decode=s=>new Map(s.split(' ').map(x=>[x[0]==='_'?' ':x[0],{w:Number(x[1]),rows:[...x.slice(2)].map(c=>c.charCodeAt(0)-48)}]))
export const FONTS={'3x5':decode(SMALL),'4x6':decode(TALL),large:decode(LARGE)}
const small=FONTS['3x5']
for(let i=0;i<SAME.length;i+=2)small.set(SAME[i],small.get(SAME[i+1]))
for(const [name,h] of [['4x6',6],['large',10]]){
 const f=FONTS[name]
 f.set(':',{w:1,rows:Array.from({length:h},(_,y)=>y===(h>6?3:1)||y===(h>6?6:4)?1:0)}).set(' ',{w:2,rows:Array(h).fill(0)}).set('-',{w:3,rows:Array.from({length:h},(_,y)=>y===h/2?7:0)})
}
export const HEIGHT={'3x5':5,'4x6':6,large:10}
export const known=ch=>small.has(ch.toUpperCase())
export function glyphs(text,font='3x5'){
 const f=FONTS[font]||small,list=[]
 let w=0
 for(const ch of String(text).toUpperCase()){const g=f.get(ch)||small.get(ch)||small.get(' ');list.push([g,w]);w+=g.w+1}
 return {list,w:Math.max(0,w-1),h:HEIGHT[font]||5}
}
