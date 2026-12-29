export const FLOOR=-53.75
export const STATION=[[1,-53.75],[10,-52.87],[20,-43.17],[30,-34.88],[40,-29.03],[50,-23.19],[60,-17.34],[70,-12.6],[80,-8.27],[90,-3.94],[100,0]]
const clamp=(v,a,b)=>v<a?a:v>b?b:v
export function stationDB(index){
 if(index<=0)return -Infinity
 for(let i=1;i<STATION.length;i++){const [a,x]=STATION[i-1],[b,y]=STATION[i];if(index<=b)return x+(y-x)*(index-a)/(b-a)}
 return 0
}
export const register=i=>i<=0?0:Math.floor(207.5+stationDB(i)*2)
export const evenDB=p=>p<=0?-Infinity:p<1?FLOOR+20*Math.log10(p):FLOOR*(100-Math.min(p,100))/99
export const gainOf=p=>p<=0?0:10**(evenDB(p)/20)
export function indexOf(percent,scale){
 const p=clamp(Math.round(percent),0,100)
 if(scale!=='even'||!p)return p
 const want=evenDB(p);let best=1,gap=Infinity
 for(let i=1;i<=100;i++){const d=Math.abs(stationDB(i)-want);if(d<gap-1e-9){best=i;gap=d}}
 return best
}
export const dbOf=(p,scale)=>scale==='even'?evenDB(p):stationDB(p)
export const stationGain=i=>i<=0?0:10**(stationDB(i)/20)
