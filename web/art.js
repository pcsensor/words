// Small pixel landscapes drawn on an integer grid, with a stable pattern across visits.
function coast(canvas,night=false){
  const g=canvas.getContext('2d')
  let seed=278
  const rand=n=>Math.floor(((seed=seed*16807%2147483647)/2147483647)*n)
  const rect=(x,y,w,h,c)=>{g.fillStyle=c;g.fillRect(Math.round(x),Math.round(y),w,h)}
  function disk(x,y,r,c,ratio=1){
    for(let i=-r;i<=r;i++){
      let w=Math.round(Math.sqrt(r*r-i*i)*ratio)
      rect(x-w,y+i,2*w+1,1,c)
    }
  }
  function mix(a,b,t){return 'rgb('+a.map((v,i)=>Math.round(v+(b[i]-v)*t)).join(',')+')'}
  function cliff(x,y,w,h,c){
    for(let i=0;i<h;i++)rect(x-Math.floor(i*.25),y+i,w+Math.floor(i*.7),1,c)
  }
  if(night){
    for(let i=0;i<100;i++)rect(0,i,80,1,mix([37,57,108],[119,170,208],i/100))
    for(let i=0;i<95;i++)rect(rand(80),rand(82),1,1,'#ffeebb')
    disk(57,61,8,'#fff1bc')
    disk(53,58,7,'#5578ab')
    for(let i=0;i<3;i++){
      for(let x=0;x<80;x++){
        const y=81+8*i+Math.sin(x/11+i*3)*7+rand(2)
        rect(x,y,1,50,['#709dc2','#416691','#203e6b'][i])
        if(i===2&&rand(3)===0){
          let h=4+rand(12)
          for(let j=1;j<=h;j++)rect(x-Math.floor(j/5),y-h+j,2*Math.floor(j/5)+1,1,'#203e6b')
        }
      }
    }
    return
  }
  for(let y=0;y<98;y++)rect(0,y,400,1,mix([111,205,252],[214,248,251],y/98))
  const white='#fffef7'
  function cloud(x,y,w,h){
    for(let i=0;i<2;i++){
      const color=i?white:'#d9f3ff'
      const b=y-i*3
      rect(x,b-2,w,3,color)
      for(let j=0;j<6;j++){
        let r=[.2,.52,.94,.73,.38,.21][j]*h
        for(let k=0;k<r;k++) {
          let d=Math.round(Math.sqrt(r*r-k*k)*1.12)
          rect(x+Math.floor(w*(j+1)/7)-d,b-2-k,d*2+1,1,color)
        }
      }
    }
    rect(x-6,y-5,13,2,white);rect(x+w-7,y-4,18,2,white)
  }
  cloud(122,50,63,12);cloud(196,33,48,9);cloud(339,47,87,25);cloud(230,80,77,14);cloud(136,85,67,13)
  cloud(305,19,26,4);cloud(189,67,26,4)
  for(let x=0;x<400;x++){
    const h=Math.round(5+4*Math.sin(x*.09)+1.5*Math.cos(x*.19)+rand(2))
    rect(x,96-h,1,h,'#93d9eb')
    rect(x,96-Math.floor(h*.45),1,h,'#6bcadf')
  }
  for(let y=94;y<140;y++)rect(0,y,400,1,mix([68,184,225],[31,158,196],(y-94)/46))
  for(let i=0;i<460;i++){
    let x=rand(400),y=94+rand(46)
    rect(x,y,2+rand(10),1,['#87e6ee','#59cfeb','#b3f2f6','#37a5ce'][rand(4)])
  }
  for(let i=0;i<80;i++)rect(212+rand(44)-rand(39),94+rand(46),1+rand(6),1,white)
  function bird(x,y,k){
    for(let i=-3;i<=3;i++)rect(x+i*k,y-Math.min(Math.abs(i),2)*k,k,k,'#305779')
  }
  bird(248,46,1);bird(260,39,1);bird(237,40,1);bird(355,15,1);bird(365,11,1)
  function boat(x,y){
    rect(x-2,y-21,1,21,'#42728a')
    for(let i=0;i<17;i++){
      let w=Math.floor(i*.54)
      rect(x-2-w,y-19+i,w,1,white)
      if(i>4)rect(x,y-19+i,w-1,1,'#fff4d3')
    }
    rect(x-11,y,22,2,'#9d5151');rect(x-9,y+2,16,1,'#38506a')
    rect(x-13,y+3,26,1,'#c5ffff')
    rect(x-1,y-21,5,2,'#f67351')
  }
  boat(211,109)
  // Sunlit rocks and a grassy cape.
  for(let i=0;i<100;i++){
    let x=237+rand(166),y=120+rand(13)
    rect(x,y,4+rand(17),1,['#197fb1','#91f6ef','#c8faf5'][rand(3)])
  }
  for(let x=248;x<410;x+=5+rand(9)){
    let y=91+Math.max(0,Math.floor((302-x)*.48))+rand(3)
    let h=126-y+rand(5),w=9+rand(8)
    cliff(x,y,w,h,'#34546b')
    cliff(x,y,w-4,h-2,'#6a7d86')
    cliff(x,y,Math.floor(w*.5),h-5,'#b8a48b')
    rect(x-2,y+6,5,3,'#e9ca9d')
    rect(x+w-5,y+rand(13),2,8,'#47576c')
    rect(x-3,y+h,7,1,white)
  }
  for(let x=256;x<350;x+=6+rand(8)){
    const y=105+Math.max(0,Math.floor((298-x)*.42))+rand(6)
    const h=Math.max(3,125-y-rand(6))
    cliff(x,y,2+rand(4),h,'#897b78')
    cliff(x-3,y+2,3,h,'#ddbe94')
    rect(x-4,y+1,4,2,'#f8d6a6')
    rect(x+3,y+h-3,5,3,'#686574')
  }
  for(let x=251;x<400;x++){
    let y=88+Math.max(0,Math.floor((302-x)*.48))+Math.round(Math.cos(x*.18)*2)
    rect(x,y,1,10+rand(4),'#256353')
    rect(x,y-1,1,9+rand(3),'#62b846')
    rect(x,y-2,1,5+rand(3),'#b1df52')
  }
  function tree(x,y,h){
    rect(x-1,y-h,3,h,'#65493f')
    for(let i=0;i<3;i++){
      let r=Math.round(h*(.27-i*.04)),b=y-h+i*r
      disk(x,b,r,'#175951',.68)
      disk(x-1,b-2,r-1,'#278157',.64)
      disk(x-2,b-3,r-2,'#55b84a',.55)
      for(let j=0;j<r;j++)rect(x-r*.4+rand(r*.6),b-r+rand(r),2,2,'#91ce4e')
    }
  }
  for(let i=0;i<9;i++)tree(278+rand(101),89+rand(6),17+rand(14))
  const dark='#36465c',red='#df4941',light='#ff7751',shade='#ab3a41',wall='#fff5d9',cool='#b6d0d9'
  function house(x,y,w,h){
    rect(x,y,w,h,cool);rect(x,y,15,h,wall)
    rect(x+w-10,y-12,4,10,shade);rect(x+w-11,y-13,6,2,dark)
    for(let i=0;i<10;i++){
      rect(x+7-i,y-10+i,w-14+2*i,1,i%4===0?light:red)
      rect(x+7-i,y-10+i,2*i+1,1,shade)
      if(i>2)rect(x+9-i,y-10+i,2*i-3,1,wall)
    }
    rect(x+15,y,w-15,2,shade)
    rect(x+5,y+2,5,h-2,'#705450')
    for(let i=18;i<w-2;i+=6){rect(x+i,y+4,3,5,dark);rect(x+i,y+4,2,2,'#ffcb68')}
  }
  house(327,75,38,16)
  // Lighthouse.
  for(let i=0;i<54;i++){
    let w=8+Math.floor(i/9),x=315-w
    let stripe=(i>=10&&i<23)||(i>=36&&i<48)
    rect(x,34+i,w*2+1,1,stripe?red:wall)
    rect(x+1,34+i,3,1,stripe?light:white)
    rect(315+w-6,34+i,7,1,stripe?shade:cool)
    rect(315+w-1,34+i,2,1,stripe?'#91394a':'#7c99ac')
  }
  rect(311,77,7,11,dark);rect(312,78,4,10,'#87524b');rect(313,83,1,1,'#ffce5e')
  for(let y of [39,54,64]){rect(313,y,4,6,dark);rect(314,y,1,4,'#80cbea');rect(312,y+6,6,1,'#886761')}
  rect(307,21,17,12,dark);rect(309,22,13,9,'#ffc14e');rect(312,22,6,9,'#ffffbf')
  for(let x of [311,319])rect(x,21,1,10,dark)
  rect(314,7,2,10,dark);rect(313,8,4,3,shade)
  for(let i=0;i<8;i++){
    rect(314-i*1.4,13+i,3+2*Math.floor(i*1.4),1,red)
    rect(315+i*.3,13+i,1+i,1,shade)
    rect(314-i,13+i,2,1,light)
  }
  rect(303,20,25,2,dark)
  rect(301,32,29,3,dark);rect(304,35,23,1,'#50677b')
  for(let x=302;x<=329;x+=4)rect(x,27,1,6,dark)
  rect(301,27,29,1,dark)
  rect(298,88,35,3,'#9b846f')
  for(let i=0;i<13;i++){
    let x=317+i*5
    rect(x,90+i,14,3,'#fce09a')
    rect(x+rand(9),91+i,3,1,'#dcae73')
  }
  for(let [x,y,h] of [[291,94,21],[283,100,18],[371,90,31],[384,94,42],[398,91,30]])tree(x,y,h)
  function bush(x,y,r){
    disk(x,y,r,'#145f52',1.25)
    disk(x-1,y-2,r-1,'#358e47',1.25)
    disk(x-2,y-4,r-2,'#7dc341',1.25)
    for(let i=0;i<r;i++)rect(x-r+rand(r*2),y-r+rand(r),2,2,'#b8de4b')
  }
  for(let i=0;i<12;i++)bush(263+i*4,107-i*1.3,4+rand(4))
  for(let x=328;x<405;x++){
    let y=Math.floor(138-(x-328)*.46)
    rect(x,y,1,40,'#22644a')
    rect(x,y-2,1,6+rand(3),'#50ae47')
    rect(x,y-3,1,3+rand(3),'#aed94c')
  }
  for(let i=0;i<12;i++)bush(355+i*5,126-i*2,5+rand(8))
  for(let i=0;i<52;i++){
    let x=338+rand(63),y=135-(x-338)*.4+rand(15)
    let c=[white,'#ffe45c','#ff8c58'][rand(3)]
    rect(x,y,1,5,'#5ead43');rect(x-1,y,3,1,c);rect(x,y-1,1,3,c)
  }
  for(let x=341;x<=400;x+=13){
    let y=105-(x-341)*.17
    rect(x,y,3,10,'#aa7450');rect(x,y,2,9,wall)
    rect(x,y+2,13,2,wall)
  }
}
function sprite(name){
  const rows={
    cat:[
      '   kk      kk  ',
      '   kok    kok  ',
      '   kowkkkkwok  ',
      '   kowwooowwk  ',
      '  kwwwwoowwwwk ',
      '  kwwwwowwwwwk ',
      '  kwkkwwwwkkwk ',
      '  kwkkwwwwkkwk ',
      '  kppwwkkwwppk ',
      '  kwwwkwwkwwwk ',
      '   kwwwwwwwwk  ',
      '    kkkkkkkk   ',
      '   kggggggggk  ',
      '  kggggyyggggk '],
    pen:[
      '            kkk ',
      '           kpppk',
      '          kprrpk',
      '         kwwrrk ',
      '        kykbwk  ',
      '       kyyokk   ',
      '      kyyook    ',
      '     kyyook     ',
      '    kyyook      ',
      '   kyyook       ',
      '  kwyook        ',
      '  kwwok         ',
      ' kkkwk          ',
      ' kkkk           ',
      ' kk   kkkkkkkkk '],
    audio:[
      '     kkkkkk     ',
      '   kkaaaaaakk   ',
      '  kavvkkkkvvak  ',
      ' kavkk    kkvak ',
      ' kavk      kvak ',
      'kavk        kvak',
      'kavk        kvak',
      'kavkkk    kkkvak',
      'kkkaavk  kvaakkk',
      'kakawvk  kvwakak',
      'kvkawvk  kvwakvk',
      'kvkaavk  kvaakvk',
      ' kvavvk  kvvvvk ',
      '  kkvk    kvkk  ',
      '    k      k    '],
    cards:[
      '     kkkkkkkk   ',
      '    klwwwwwwk   ',
      '  kklwwwwwwwkkk ',
      ' kbkkkkkkkkkkbk ',
      ' kbbbbbbbbbbkbk ',
      ' kwbbbbbbbbbkdk ',
      ' kwbbbwbbbbbkdk ',
      ' kbbbwbwbbbbkdk ',
      ' kbbwbbbwbbbkdk ',
      ' kbbwwwwwbbbkdk ',
      ' kbbwbbbwbbbkdk ',
      ' kbbbbbbbbbbkkk ',
      ' kddddddddddk   ',
      ' kkkkkkkkkkkk   '],
    target:[
      '     kkkkk   kk ',
      '   kkrrrrrkkkyk ',
      '  krpwwwwwrkyykk',
      ' krpwwrrrwkyyyyk',
      ' krwwrwwrkykkkk ',
      'krwwrwwwkkwrwrk ',
      'krwrwwrkkwwrwwrk',
      'krwrwwkkrrwwrwrk',
      'krwrwwrrrrwwrwrk',
      'krwrwwwrrwwwrwrk',
      ' krwrwwwwwwrwrk ',
      ' krwwrrrrrrwwrk ',
      '  krwwwwwwwwrk  ',
      '   kkrrrrrrkk   ',
      '     kkkkkk     ']
  }
  let colors={k:'#283b51',o:'#ffa64e',y:'#ffe568',w:'#fffef2',p:'#ffb1a5',r:'#ff6467',g:'#23ae89',a:'#bcafff',v:'#8870ed',l:'#c0ecff',b:'#6dcaff',d:'#3896df'}
  return '<svg aria-hidden="true" viewBox="0 0 16 16" class="pixel" shape-rendering="crispEdges">'+rows[name].map((r,y)=>[...r].map((c,x)=>c===' '?'':'<rect x="'+x+'" y="'+y+'" width="1" height="1" fill="'+colors[c]+'"/>').join('')).join('')+'</svg>'
}
