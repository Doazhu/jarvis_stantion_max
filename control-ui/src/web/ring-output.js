import {drawRing,spin} from '/scene.js'

export function ringPattern(r,brightness,ctx){
 const turns=r.pattern==='rainbow_soft'?2:1
 const period=turns/spin(r.speed)
 const count=['solid','off'].includes(r.pattern)?1:Math.round(period*50)
 const pixels=new Float32Array(72),lines=['loop']
 for(let i=0;i<count;i++){
  drawRing(pixels,r,i*turns/count,ctx)
  const row=[]
  for(let j=0;j<72;j+=3){
   let hex=''
   for(let k=j;k<j+3;k++)hex+=Math.round(255*(pixels[k]*(brightness/100)**1.5)**(1/2.2)).toString(16).padStart(2,'0')
   row.push(hex)
  }
  lines.push(row.join(' ')+' 20')
 }
 return lines.join('\n')+'\n'
}
