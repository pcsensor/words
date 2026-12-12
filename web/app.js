'use strict'
const $=q=>document.querySelector(q)
const main=$('main'), modal=$('dialog')
const nav={home:'学习首页',library:'单词库',books:'分级词本',stars:'生词本',stats:'学习统计'}
const ratings=['不认识','模糊','认识','完全掌握']
const marks=['X','CircleHelp','Check','Award']
let selectedBook=0
const ratedWords=n=>ids.filter(i=>n===-1?card(i).last&&card(i).rating==null:card(i).rating===n)
const bookName=n=>n===-1?'重新自评':ratings[n]+'词本'
const modes={
  spell:['拼写练习','看中文，写单词','pen'],
  listen:['听音辨义','听发音，选释义','audio'],
  choice:['英选汉','看单词，选释义','cards'],
  errors:['错词巩固','重练错过的单词','target']
}
const icon=(name,size=20)=>`<svg aria-hidden="true" width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">${icons[name]}</svg>`
const btn=(action,label,cls='',title='')=>`<button type="button" class="${cls}" data-act="${action}" ${title?'title="'+title+'" aria-label="'+title+'"':''}>${label}</button>`
const small=(action,name,title,cls='')=>btn(action,icon(name),'icon '+cls,title)
const esc=t=>String(t).replaceAll('&','&amp;').replaceAll('<','&lt;').replaceAll('>','&gt;').replaceAll('"','&quot;')
const shuffle=a=>{a=[...a];for(let i=a.length-1;i>0;i--){let j=Math.floor(Math.random()*(i+1));[a[i],a[j]]=[a[j],a[i]]}return a}
let pickOrigin='home',words,ids,state,busy=false,timer,session,route='home',query='',filter='all',page=0,authConfigured=false
let rangePurpose='practice'
const rangeDrafts={practice:{start:null,end:null},sequence:{start:null,end:null}}
const rangeDraft=()=>rangeDrafts[rangePurpose]
const card=i=>state.cards[i]||{}
const day=d=>state.days[d]||{new:0,review:0,quiz:0,correct:0}
const studiedThisWeek=()=>Array.from({length:weekDay()+1},(_,i)=>day(offset(-i)).new).reduce((sum,n)=>sum+n,0)
const isDue=c=>state.planEnabled&&!!c.due&&c.due<=state.today
const count=d=>d.new+d.review+d.quiz
const offset=n=>new Date(Date.parse(state.today)+n*86400000).toISOString().slice(0,10)
const weekDay=()=> (new Date(state.today).getUTCDay()+6)%7
const activeDays=()=>Object.values(state.days).filter(d=>count(d)).length
function streak(){
  let n=0,start=count(day(state.today))?0:1
  while(count(day(offset(-start-n))))n++
  return n
}
function notify(msg){
  clearTimeout(timer)
  $('#notice').textContent=msg
  $('#notice').classList.add('show')
  timer=setTimeout(()=>$('#notice').classList.remove('show'),2800)
}
async function request(url,options){
  const r=await fetch(url,options)
  if(r.status===401){location.href='/login?next='+encodeURIComponent(location.pathname+location.hash);throw Error('请先登录')}
  if(!r.ok&&r.status!==409)throw Error(r.status===400?'进度有变化，请刷新后重试':'无法读取或保存进度，请检查服务后重试')
  return [await r.json(),r.status]
}
async function save(type,id=0,value=0,planEnabled,book,extra){
  if(busy)return false
  busy=true
  try{
    const [s,status]=await request('/api/progress',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({type,id,value,planEnabled,book,...(extra||{}),revision:state.revision})})
    state=s
    if(status===409){
      modal.close();navigate('home');notify('其他窗口更新了进度，已重新同步')
      return false
    }
    return true
  }catch(e){modal.close();notify(e.message);return false}
  finally{busy=false}
}
function header(){
  $('header').innerHTML=`<div class="bar wrap">
    <a href="#home" class="brand"><img src="/logo.svg" alt="">词屿</a>
    <nav>${Object.entries(nav).map(([k,v])=>`<a href="#${k}" ${(route===k||(route==='pick'||route==='rangePick')&&k==='library')?'aria-current="page"':''}>${v}</a>`).join('')}</nav>
    <div class="tools">${small('search','Search','搜索单词')}${small('settings','Settings','发音设置')}${authConfigured?small('logout','LogOut','退出登录'):''}<i></i>${btn('profile',sprite('cat'),'avatar','个人学习记录')}</div>
  </div>`
}
function week(){
  const start=-weekDay()
  return `<section class="panel week"><div class="row"><h2>本周打卡</h2><span class="fire">${icon('Flame',17)}连续学习 ${streak()} 天</span></div>
    <div class="weekline">${[...'一二三四五六日'].map((w,i)=>{
      const dt=offset(start+i),on=count(day(dt)),today=dt===state.today
      return `<div class="${today?'today':''}" title="${dt} ${on?'已打卡':'未打卡'}"><span>周${w}</span><b class="${on?'checked':''}">${on?icon('Check',18):Number(dt.slice(-2))}</b></div>`
    }).join('')}</div>
    <div class="checkline"><span>${icon('CalendarDays',16)}累计打卡 <strong>${activeDays()}</strong> 天</span>${route==='stats'?'本周已学 '+studiedThisWeek()+' 个新词':btn('stats','查看统计'+icon('ChevronRight',16),'link')}</div>
  </section>`
}
function practiceLabel(){
  const list=state.practice
  if(state.practiceRange)return '手动范围 · 第 '+(state.practiceRange.start+1)+'–'+(state.practiceRange.end+1)+' 词'
  if(!list.length)return state.planEnabled?'每日计划 · 0 词':'顺序学习 · 暂无词条'
  if(state.planEnabled)return '每日计划 · '+list.length+' 词'
  return '顺序学习 · 第 '+(list[0]+1)+(list.length>1?'–'+(list.at(-1)+1):'')+' 词'
}
const perRound=()=>state.practicePerRound||10
function nextBatch(mode,pool){
  // 优先抽本轮词池中未练过的词，整池练完后才回绕重抽；词池变化时旧记录自动按新池过滤。
  const n=perRound(),key='practiceSeen:'+mode
  let seen=[]
  try{seen=JSON.parse(localStorage.getItem(key)||'[]')}catch{seen=[]}
  const seenSet=new Set(seen.filter(i=>pool.includes(i)))
  const unseen=pool.filter(i=>!seenSet.has(i))
  let chosen,nextSeen
  if(unseen.length>=n){
    chosen=shuffle(unseen).slice(0,n)
    nextSeen=new Set([...seenSet,...chosen])
  }else{
    const fill=shuffle([...seenSet]).slice(0,n-unseen.length)
    chosen=shuffle([...unseen,...fill])
    nextSeen=pool.length<=n?new Set(chosen):new Set(fill)
  }
  try{localStorage.setItem(key,JSON.stringify([...nextSeen]))}catch{}
  return chosen
}
const mistakes=()=>state.practice.filter(i=>card(i).wrong)
function planSettingsPanel(){
  const enabled=state.planEnabled,range=state.sequenceRange
  return `<div id="planSettingsPanel" class="inlineSettings" hidden>
    <label class="row planSwitch">启用每日计划<input id="enabled" type="checkbox" role="switch" ${enabled?'checked':''}></label>
    <div id="quota" ${enabled?'':'hidden'}><label for="goal">每日新词量</label><div class="row inputrow"><input id="goal" type="number" min="1" max="200" value="${state.goal}"><span>词 / 天</span></div>
    <div class="quick">${[10,20,30,50,100].map(n=>btn('amount:'+n,n+' 词','chip')).join('')}</div></div>
    <p id="planInfo" class="inlineHint">${enabled?'先复习到期词，再按每日额度接触新词。关闭后首页切换为顺序学习。':'按词表顺序自由学习，不限词数。重新开启后可继续原计划。'}</p>
    <div class="row inlineRangeRow"><span>顺序打乱范围：${range?'第 '+(range.start+1)+'–'+(range.end+1)+' 词':'未选择（默认按顺序学习）'}</span><span class="scopeActions">${range?btn('sequenceShuffle','开始打乱学习','link')+btn('rangePick:sequence','更换范围','link')+btn('clearSequenceRange','清除打乱范围','link'):btn('rangePick:sequence','选择范围打乱学习','link')}</span></div>
  </div>`
}
function practiceSettingsPanel(){
  return `<div id="practiceSettingsPanel" class="panel practiceSettings" hidden>
    <label for="perRound">每轮练习词数</label><div class="row inputrow"><input id="perRound" type="number" min="1" max="100" value="${perRound()}"><span>词 / 轮</span></div>
    <div class="quick">${[5,10,20,30,50].map(n=>btn('perRound:'+n,n+' 词','chip')).join('')}</div>
    <p class="inlineHint">拼写、听音辨义、英选汉和错词巩固每轮的题数。</p>
    <label for="practiceWindow">顺序词池段大小</label><div class="row inputrow"><input id="practiceWindow" type="number" min="10" max="200" value="${state.practiceWindow||30}"><span>词</span></div>
    <div class="quick">${[20,30,50,100,200].map(n=>btn('practiceWindow:'+n,n+' 词','chip')).join('')}</div>
    <p id="practiceInfo" class="inlineHint">未手动选择专项练习范围时，顺序模式默认练习池保留的最近已学词数。</p>
  </div>`
}
function showPracticeInfo(){
  const p=$('#perRound'),w=$('#practiceWindow'),info=$('#practiceInfo')
  if(!p||!w||!info)return
  info.textContent=Number(w.value)<Number(p.value)?'提示：段大小小于每轮题数时，每轮将练习段内全部词。':'未手动选择专项练习范围时，顺序模式默认练习池保留的最近已学词数。'
}
function attachHomeSettings(){
  const enabled=$('#enabled'),goal=$('#goal')
  if(enabled&&goal){
    enabled.onchange=async()=>{
      const y=window.scrollY
      $('#quota').hidden=!enabled.checked
      const goalVal=enabled.checked?Number(goal.value):state.goal
      if(await save('goal',0,goalVal,enabled.checked)){
        render()
        const panel=$('#planSettingsPanel');if(panel)panel.hidden=false
        window.scrollTo(0,y);notify('学习计划已保存')
      }else render()
    }
    goal.onchange=async()=>{
      if(!state.planEnabled)return
      const y=window.scrollY
      if(await save('goal',0,Number(goal.value),true)){
        render()
        const panel=$('#planSettingsPanel');if(panel)panel.hidden=false
        window.scrollTo(0,y);notify('每日新词量已保存')
      }else render()
    }
  }
  const perRoundEl=$('#perRound'),windowEl=$('#practiceWindow')
  if(perRoundEl&&windowEl){
    const savePractice=async()=>{
      if(await save('goal',0,state.goal,state.planEnabled,undefined,{perRound:Number(perRoundEl.value),window:Number(windowEl.value)})){
        const scope=$('#practiceScope');if(scope)scope.textContent=practiceLabel()
        showPracticeInfo();notify('练习设置已保存')
      }else render()
    }
    perRoundEl.onchange=savePractice
    windowEl.onchange=savePractice
    perRoundEl.oninput=showPracticeInfo
    windowEl.oninput=showPracticeInfo
    showPracticeInfo()
  }
}
function sequenceHero(){
  const i=state.cursor, end=i===words.length
  return `<div class="plan sequential">
    <div class="planTitle"><h1>顺序学习</h1>${btn('planSettings',icon('Settings',14)+'学习设置','adjust')}</div>
    <div class="bookmark">
      <span>${end?'已到词表末尾':'第 '+(i+1)+' 词 / '+words.length}</span>
      <b>${end?'本轮已结束':esc(words[i].term)}</b>${end?'':ipa(i)}
    </div>
    <div class="heroActions">${btn(end?'jump:0':'sequence',(end?'从头学习':i?'继续学习':'开始学习')+icon('ArrowRight',19),'primary start')}
    ${btn('choose','选择起点'+icon('ChevronRight',16),'secondary')}</div>
    ${planSettingsPanel()}
  </div>`
}
function home(){
  const d=day(state.today),n=state.fresh.length,r=state.review.length,progress=state.studied/10
  const cta=r+n?d.new+d.review?'继续学习':'开始学习':'查看学习成果'
  main.innerHTML=`<section class="hero">
    <canvas width="400" height="140" aria-hidden="true"></canvas>
    ${state.planEnabled?`<div class="plan">
      <div class="planTitle"><h1>今日计划</h1>${btn('planSettings',icon('PencilLine',14)+'调整计划','adjust')}</div>
      <div class="numbers">${[[n,'待学新词'],[r,'待复习'],[d.new,'今日已学']].map(([v,k])=>`<div><b>${v}</b><span>${k}</span></div>`).join('')}</div>
      <div class="heroActions">${btn(n+r?'learn':'stats',cta+icon(n+r?'ArrowRight':'CircleCheck',19),'primary start')}
      ${btn('choose','顺序学习'+icon('ChevronRight',16),'secondary')}</div>
      ${planSettingsPanel()}
    </div>`:sequenceHero()}
  </section>
  <div class="duo">
    <section class="panel book">
      <div class="row"><h2>我的词书</h2>${btn('library','查看词表'+icon('ChevronRight',16),'link')}</div>
      <div class="bookbody">
        <div class="cover" aria-hidden="true"><canvas width="80" height="112"></canvas><b>考研英语</b><strong>1000</strong></div>
        <div class="bookinfo"><h3>考研英语核心 1000 词</h3><p>王无术极乐宝典 · 单词篇</p>
        <div class="row"><span>已学 <b>${state.studied}</b> / 1000 词</span><strong>${progress}%</strong></div>
        <div class="track"><div style="width:${progress}%"></div></div></div>
      </div>
    </section>${week()}
  </div>
  <section class="booksHome"><div class="row"><h2>分级词本</h2>${btn('books','查看词本'+icon('ChevronRight',16),'link')}</div>${shelf(false)}</section>
  <section class="practice"><div class="row"><h2>专项练习</h2><span class="scope" id="practiceScope">${practiceLabel()}</span><span class="scopeActions">${btn('practiceSettings','练习设置','link')}${btn('rangePick:practice',state.practiceRange?'更换范围':'选择范围','link')}${state.practiceRange?btn('clearRange','恢复跟随','link'):''}</span></div>
    ${practiceSettingsPanel()}
    <div class="modes">${Object.entries(modes).map(([k,[title,desc,pic]])=>btn('mode:'+k,`<span class="tile ${pic}">${sprite(pic)}</span><span><b>${title}</b><small>${desc}</small></span>${icon('ChevronRight',17)}`,'mode')).join('')}</div>
  </section>`
  coast($('.hero canvas'));coast($('.cover canvas'),true);attachHomeSettings()
}
function popup(title,content){
  modal.innerHTML=`<div class="row"><h2>${title}</h2>${small('close','X','关闭')}</div>${content}`
  modal.showModal()
}
function settings(){
  // 右上角设置只保留发音偏好；计划参数在首页计划区、练习参数在首页专项练习区直接设置。
  popup('发音设置',`<form id="settings">
    <label for="accent">英语发音</label>
    <select id="accent"><option value="en-US">美式英语</option><option value="en-GB">英式英语</option></select>
    <label class="toggle"><input type="checkbox" id="auto">学习时自动朗读</label>
    <button class="primary wide">保存设置</button></form>`)
  $('#accent').value=localStorage.accent||'en-US'
  $('#auto').checked=localStorage.auto==='yes'
  $('#settings').onsubmit=async e=>{
    e.preventDefault()
    localStorage.accent=$('#accent').value;localStorage.auto=$('#auto').checked?'yes':'no'
    modal.close()
    stopAudio()
    if(!session)render()
    else document.querySelectorAll('.ipa').forEach(el=>el.outerHTML=ipa(Number(el.dataset.word)))
    notify('发音设置已保存')
  }
}
function choose(){
  const current=state.cursor,atEnd=current>=words.length
  popup('顺序学习',`<form id="choose">
    <p>${atEnd?'已到词表末尾，可重新选择起点。':'当前起点 · 第 '+(current+1)+' 词　'+esc(words[current].term)}</p>
    <div class="row chooseRow"><label for="position">选择起点</label>${btn('pick',icon('BookOpen',16)+'去词库选择'+icon('ChevronRight',14),'link')}</div>
    <div class="row chooseRow"><span>${state.sequenceRange?'打乱范围：第 '+(state.sequenceRange.start+1)+'–'+(state.sequenceRange.end+1)+' 词（与专项练习分开）':'或选一段词打乱学习（与专项练习分开选）'}</span><span class="scopeActions">${state.sequenceRange?btn('sequenceShuffle','打乱学习本范围','link'):''}${btn('rangePick:sequence',(state.sequenceRange?'更换范围':'去词库选择范围')+icon('ChevronRight',14),'link')}</span></div>
    <input id="position" type="search" autocomplete="off" placeholder="输入序号、英文或中文释义" maxlength="70">
    <div class="matches"></div>
    <button class="primary wide" id="jump"></button>
  </form>`)
  const input=$('#position'), submit=$('#jump')
  let target
  function preview(){
    const q=input.value.trim().toLowerCase()
    let list
    if(!q)list=[atEnd?0:current]
    else if(/^\d+$/.test(q))list=Number(q)>=1&&Number(q)<=words.length?[Number(q)-1]:[]
    else list=ids.filter(i=>words[i].term.toLowerCase().includes(q)||words[i].meaning.includes(q))
      .sort((a,b)=>Number(words[b].term.toLowerCase()===q)-Number(words[a].term.toLowerCase()===q)).slice(0,6)
    target=list[0]
    $('.matches').innerHTML=list.length?list.map(i=>btn('jump:'+i,`<span>${i+1}</span><b>${esc(words[i].term)}</b>${icon('ChevronRight',16)}`,'match')).join(''):'<p>没有匹配的词，请输入 1 至 '+words.length+' 的序号或更换关键词。</p>'
    submit.disabled=!list.length
    submit.textContent=list.length?(q?'从第 '+(target+1)+' 词开始':atEnd?'从头学习':'从第 '+(target+1)+' 词继续'):'选择起点'
  }
  input.oninput=preview
  preview()
  $('#choose').onsubmit=e=>{e.preventDefault();if(!input.value.trim()&&!atEnd)begin('sequence');else if(target!==undefined)act('jump:'+target)}
}
function star(i){
  const marked=card(i).star
  return small('star:'+i,'Star',marked?'移出生词本':'加入生词本',marked?'marked':'')
}
function sound(i){return small('say:'+i,'Volume2','朗读单词','sound')}
const accentKey=()=>localStorage.accent==='en-GB'?'uk':'us'
function ipa(i){
  const key=accentKey()
  return `<span class="ipa" data-word="${i}"><small>${key==='uk'?'英':'美'}</small> /${esc(words[i].ipa[key])}/</span>`
}
const player=new Audio()
let playVersion=0, utterance
function stopAudio(){
  playVersion++
  player.pause()
  if(utterance){window.speechSynthesis.cancel();utterance=null}
  document.querySelectorAll('.playing').forEach(el=>el.classList.remove('playing'))
}
function audioHint(msg){
  if(!modal.open){notify(msg);return}
  let status=modal.querySelector('.audioStatus')
  if(!status){status=document.createElement('p');status.className='audioStatus';status.role='status';modal.append(status)}
  status.textContent=msg
}
async function speak(i){
  stopAudio()
  const version=playVersion,accent=accentKey()
  const buttons=document.querySelectorAll('[data-act="say:'+i+'"]')
  const finish=()=>{if(version===playVersion)buttons.forEach(b=>b.classList.remove('playing'))}
  const fail=()=>{if(version===playVersion){finish();audioHint('发音未能播放，请点击喇叭重试')}}
  buttons.forEach(b=>b.classList.add('playing'))
  player.onended=finish
  player.src='/audio/'+accent+'/'+(i+1)+'.mp3'
  try{
    await player.play()
  }catch(err){
    if(version!==playVersion)return
    if(err.name==='NotAllowedError'){finish();audioHint('请点一下喇叭开始播放');return}
    if(!window.speechSynthesis||!window.SpeechSynthesisUtterance){fail();return}
    const synth=window.speechSynthesis,lang=accent==='uk'?'en-GB':'en-US'
    const voice=synth.getVoices().find(v=>v.lang.replace('_','-').toLowerCase()===lang.toLowerCase())
    utterance=new SpeechSynthesisUtterance(words[i].term)
    utterance.lang=lang
    if(voice)utterance.voice=voice
    utterance.rate=.9
    utterance.onerror=fail
    utterance.onend=finish
    synth.resume()
    synth.speak(utterance)
  }
}
function detail(i){
  const w=words[i],c=card(i)
  popup('单词详情',`<div class="detail"><div class="word">${esc(w.term)} ${sound(i)}${star(i)}</div>${ipa(i)}
  <div class="meaning"><em>${w.pos}</em> ${esc(w.meaning)}</div><p>原 PDF 第 ${w.page} 页 · 词表序号 ${i+1}</p>
  <p>${c.mastered?'已学 · 完全掌握':c.last?'已学'+(ratings[c.rating]?' · '+ratings[c.rating]:'')+(state.planEnabled?' · 下次复习 '+c.due:''):'尚未学习'}${c.wrong?' · 待巩固':''}</p>
  ${route==='books'?btn('bookFrom:'+i,'从此词开始学习本册'+icon('ArrowRight',17),'primary wide'):btn('jump:'+i,'从此词开始顺序学习'+icon('ArrowRight',17),'primary wide')}</div>`)
}
function shelf(full){
  return `<div class="shelf${full?' expanded':''}">${ratings.map((label,n)=>{
    const count=ratedWords(n).length
    return `<a href="#books/${n}" ${full&&n===selectedBook?'aria-current="page"':''}>
      <span class="spine g${n}">${icon(marks[n],19)}</span>
      <span><b>${label}</b><small>${count} 词</small></span>${icon('ChevronRight',16)}
    </a>`
  }).join('')}</div>`
}
function books(){
  const n=selectedBook, all=ratedWords(n), pending=ratedWords(-1).length
  const index=all.findIndex(i=>i>=state.bookNext[n])
  const resume=state.bookNext[n]>0&&index>=0
  const actions=all.length?`<div class="bookActions">
    ${resume&&index>0?btn('restartBook','从头学习','link'):''}
    ${btn('learnBook',(resume?'继续学习':'学习本册')+icon('ArrowRight',16),'primary')}</div>`:''
  main.innerHTML=`<div class="pagehead"><h1>分级词本</h1><p>按最近一次自评自动归类，每本可单独学习。</p></div>
    ${shelf(true)}
    ${pending?`<div class="pending row"><span>旧记录中有 ${pending} 个词待确认熟悉度</span>${btn('reclassify','重新自评'+icon('ChevronRight',15),'link')}</div>`:''}
    <section class="panel bookList">
      <div class="row"><h2>${bookName(n)}</h2>${actions}</div>
      ${all.length?`<label class="search">${icon('Search',18)}<input type="search" id="q" aria-label="在本册中搜索" placeholder="在本册中搜索序号、英文或中文释义" value="${esc(query)}"></label><div id="results"></div>`:
        `<div class="empty">${icon('BookOpen',36)}<p>在学习卡片中选择「${ratings[n]}」后，单词会自动加入这里。</p>${btn('home','去学习','primary')}</div>`}
    </section>`
  if(all.length){
    $('#q').oninput=e=>{query=e.target.value;page=0;results()}
    results()
  }
}
function startBook(n, from){
  const all=ratedWords(n)
  const next=from??state.bookNext[n]??0
  const start=Math.max(0,all.findIndex(i=>i>=next))
  const queue=all.slice(start)
  if(!queue.length){render();return}
  session={mode:'book',book:n,queue,index:0,title:bookName(n),miss:[],right:0,moved:0}
  navigate('study')
}
function rangeBanner(){
  if(route!=='rangePick')return ''
  const draft=rangeDraft(),{start,end}=draft
  const both=start!=null&&end!=null
  const lo=both?Math.min(start,end):null,hi=both?Math.max(start,end):null
  const scopeName=rangePurpose==='sequence'?'顺序学习打乱范围':'专项练习范围'
  const title=!both?(start==null?'第一步：点击起始词':'第二步：点击结束词\n已选起始：第 '+(start+1)+' 词 '+esc(words[start].term)):'范围：第 '+(lo+1)+'–'+(hi+1)+' 词，共 '+(hi-lo+1)+' 词'
  const desc=rangePurpose==='sequence'?'单独保存，不影响专项练习范围。确认后保存并按打乱顺序学习这个范围，不改变原来的默认顺序学习位置。':'单独保存，不影响顺序学习打乱范围。保存后，四个专项练习模块都按这个范围打乱出题。'
  return `<section class="panel rangeBanner"><div class="row"><div><b>${scopeName}<br>${title.replaceAll('\n','<br>')}</b><p class="caption" style="text-align:left;margin-top:6px">${desc}</p></div><div class="rangeActions">${both?btn('rangeReset','重新选择','link')+btn('rangeConfirm',rangePurpose==='sequence'?'保存并开始打乱学习':'保存专项练习范围','primary'):btn('rangeCancel','取消选择','link')}</div></div></section>`
}
function library(){
  if(!state.planEnabled&&filter==='due')filter='all'
  let stars=route==='stars', picking=route==='pick', ranging=route==='rangePick'
  main.innerHTML=`<div class="row pagehead"><h1>${ranging?(rangePurpose==='sequence'?'选择顺序学习范围':'选择专项练习范围'):picking?'从词库选择起点':stars?'生词本':'单词库'}</h1>${ranging?btn('rangeCancel','取消选择','link'):picking?btn('cancelPick','取消选择','link'):stars?btn('mode:stars','生词自测'+icon('ArrowRight',17),'primary'):''}</div>
  ${rangeBanner()}
  <section class="panel listpanel"><div class="filters">
    <label class="search">${icon('Search',18)}<input type="search" id="q" aria-label="搜索序号、单词或释义" placeholder="序号、英文或中文释义" value="${esc(query)}"></label>
    <select id="filter" aria-label="学习状态">${Object.entries({all:'全部状态',fresh:'未学习',seen:'已学',learning:'已学未掌握',mastered:'完全掌握',...(state.planEnabled?{due:'待复习'}:{}),wrong:'待巩固'}).map(([k,v])=>`<option value="${k}" ${k===filter?'selected':''}>${v}</option>`).join('')}</select>
  </div><div id="results"></div></section>`
  $('#q').oninput=e=>{query=e.target.value;page=0;results()}
  $('#filter').onchange=e=>{filter=e.target.value;page=0;results()}
  results()
}
function results(){
  const q=query.trim().toLowerCase()
  const found=ids.filter(i=>{
    const w=words[i],c=card(i)
    if(route==='books'&&c.rating!==selectedBook)return false
    return (route!=='stars'||c.star)&&({all:true,fresh:!c.last,seen:!!c.last,learning:c.last&&!c.mastered,mastered:c.mastered,due:isDue(c),wrong:c.wrong})[filter]&&
      (/^#?\d+$/.test(q)?i+1===Number(q.replace('#','')):w.term.toLowerCase().includes(q)||w.meaning.includes(q))
  })
  const pages=Math.max(1,Math.ceil(found.length/20))
  page=Math.min(page,pages-1)
  $('#results').innerHTML=`<div class="row resultcount">共 ${found.length} 个词条<span>第 ${page+1} / ${pages} 页</span></div>`+
  (found.length?found.slice(page*20,page*20+20).map(i=>{
    const w=words[i],c=card(i)
    const picking=route==='pick', ranging=route==='rangePick'
    const status=route==='books'?ratings[selectedBook]:c.last?'已学':'未学习'
    const note=route==='books'?'':c.wrong?'待巩固':isDue(c)?'待复习':c.mastered?'完全掌握':''
    const text=`<span class="headword"><b>${esc(w.term)}</b>${ipa(i)}</span><span><em>${w.pos}</em> ${esc(w.meaning)}</span><small>${status}${note?'<br>'+note:''}</small>`
    const draft=rangeDraft()
    const rangeLabel=draft.end!=null?'选为结束词':draft.start!=null?'选为结束词':'选为起始词'
    const marked=ranging&&(i===draft.start||i===draft.end)
    return `<div class="entry${(picking&&i===state.cursor)||marked?' current':''}"><span class="ordinal">${i+1}</span>${btn((picking?'jump:':ranging?'rangeWord:':'detail:')+i,text,'entrybody')}${sound(i)}${picking?btn('jump:'+i,'从这里开始','chooseWord'):ranging?btn('rangeWord:'+i,rangeLabel,'chooseWord'):star(i)}</div>`
  }).join('')+`<div class="pager">${page?btn('page:-1',icon('ChevronLeft',16)+'上一页','chip'):''}${page+1} / ${pages}${page+1<pages?btn('page:1','下一页'+icon('ChevronRight',16),'chip'):''}</div>`:
  `<div class="empty">${icon('BookMarked',40)}<p>${route==='stars'&&!query&&filter==='all'?'在单词旁点亮星标，就能在这里集中练习。':'没有找到符合条件的单词。'}</p>${btn(route==='stars'?'library':'clear',route==='stars'?'去单词库':'清除筛选','primary')}</div>`)
}
function stats(){
  let quiz=0,right=0,review=0
  Object.values(state.days).forEach(d=>{quiz+=d.quiz;right+=d.correct;review+=d.review})
  const days=Array.from({length:7},(_,i)=>offset(i-6)),top=Math.max(1,...days.map(dt=>count(day(dt))))
  main.innerHTML=`<div class="row pagehead"><h1>学习统计</h1>${btn('home','返回首页','link')}</div>
  <section class="panel totals">${[[state.studied,'累计已学'],[review,'累计复习'],[quiz,'练习题数'],[quiz?Math.round(right/quiz*100)+'%':'—','练习正确率']].map(([v,k])=>`<div><strong>${v}</strong>${k}</div>`).join('')}</section>
  <div class="duo"><section class="panel"><h2>近 7 天学习量</h2>
    <div class="chart">${days.map(dt=>{let d=day(dt);return `<div title="新词 ${d.new}，复习 ${d.review}，练习 ${d.quiz}"><b>${count(d)}</b><div style="height:${count(d)/top*110+3}px"></div>${dt.slice(5).replace('-','/')}</div>`}).join('')}</div>
    <p class="caption">首次自评、复习和专项练习的总次数</p></section>
    <div>${week()}<div class="panel extra row"><span>${state.planEnabled?'每日计划':'顺序学习'} · 待巩固 ${mistakes().length} 词</span> ${btn('mode:errors','错词巩固'+icon('ChevronRight',16),'link')}</div></div>
  </div>`
}
function sequenceSession(){
  return {mode:'sequence',queue:ids.slice(state.cursor),index:0,title:'顺序学习',miss:[],right:0}
}
function startRangeShuffle(lo,hi){
  session={mode:'range',queue:shuffle(ids.slice(lo,hi+1)),index:0,title:'打乱范围学习',miss:[],right:0,moved:0,rangeStart:lo,rangeEnd:hi}
  navigate('study')
}
function begin(mode){
  let queue
  if(mode==='sequence'){
    session=sequenceSession()
    navigate('sequence')
    return
  }
  if(mode==='learn')queue=[...state.review,...state.fresh]
  else{
    const pool=mode==='errors'?mistakes():mode==='stars'?ids.filter(i=>card(i).star):state.practice
    if(!pool.length&&['errors','stars'].includes(mode)){
      popup(mode==='stars'?'生词自测':'错词巩固',`<p>${mode==='stars'?'先在单词库里给想练习的词加星。':'当前练习范围内没有错词。选“不认识”或专项练习答错的词会出现在这里。'}</p>${btn(mode==='stars'?'library':'mode:choice',mode==='stars'?'去单词库':'开始英选汉','primary wide')}`)
      return
    }
    if(!pool.length){
      popup('暂无练习词条',`<p>当前练习范围内没有可练习的词。你可以在单词库选择练习范围，或先进行顺序学习和今日计划学习。</p>${btn('rangePick:practice','去词库选择范围','primary wide')}`)
      return
    }
    queue=nextBatch(mode,pool)
  }
  if(!queue.length){navigate('home');return}
  session={mode,queue,scope:mode==='stars'?ids:state.practice,index:0,title:mode==='learn'?'今日学习':mode==='stars'?'生词自测':modes[mode][0],miss:[],right:0}
  location.hash='study'
  if(route==='study')render()
}
function nextCard(){
  stopAudio()
  let s=session
  s.index++;s.recall=false;s.reveal=false;s.answer=null;s.options=null;s.played=false
  study()
}
function study(){
  const s=session,i=s.queue[s.index],ordered=s.mode==='sequence',inBook=s.mode==='book',inRange=s.mode==='range',learn=inBook||inRange||ordered||s.mode==='learn',w=words[i],done=i===undefined
  const listen=s.mode==='listen',spell=s.mode==='spell',answered=s.answer!=null
  let body=''
  if(done&&(inBook||inRange)){
    body=`<div class="complete">${icon('CircleCheck',58)}<h1>本轮已完成</h1>
      <p>${inRange?`本轮打乱学习 ${s.index} 词，完全掌握 ${s.right} 词`:`本轮复习 ${s.index} 词，${s.book===-1?'已全部归入对应词本':s.moved+' 词已移至其他词本'}`}</p>
      <div class="actions">${btn('home','返回首页','chip')}${inRange?btn('rangeAgain','再练同一范围','chip')+btn('rangePick:sequence','再换范围打乱学习','primary'):btn('exit','返回词本','primary')}</div></div>`
  }else if(done){
    const quizMode=!learn
    const actions=btn('home','返回首页','chip')+(ordered?btn('choose','选择起点','primary'):quizMode?btn('mode:'+s.mode,'再来一轮','primary')+(s.miss.length?btn('mode:errors','错词巩固','chip'):''):s.miss.length?btn('mode:errors','错词巩固','primary'):btn('stats','查看统计','primary'))
    body=`<div class="complete">${icon('CircleCheck',58)}<h1>${ordered?'已到词表末尾':learn?'今日计划已完成':'练习完成'}</h1>
      <p>共 ${s.index} 词，${learn?'完全掌握':'答对'} ${s.right} 词${s.miss.length?'，待巩固 '+s.miss.length+' 词':''}</p>
      <div class="actions">${actions}</div></div>`
  }else{
    const meaning=`<div class="meaning"><em>${w.pos}</em> ${esc(w.meaning)}</div>`
    const term=`<div class="word">${esc(w.term)}${sound(i)}</div>${ipa(i)}`
    const top=`<div class="row"><span class="tag">${inBook?'词表第 '+(i+1)+' 词':learn?(card(i).mastered?'完全掌握':card(i).last?'复习':'新词'):s.title}</span>${star(i)}</div>`
    if(learn){
      body=top+`<div class="prompt">${term}${s.reveal?meaning+`<p>原 PDF 第 ${w.page} 页</p>`:'<p>先回想一下它的意思</p>'}</div>`+
        (s.reveal?`<div class="grades">${ratings.map((v,j)=>btn('grade:'+j,icon(marks[j],19)+v,'grade g'+j)).join('')}</div>`:
        btn('reveal',icon('Eye',19)+'查看释义','primary reveal'))
    }else{
      body=top+`<div class="quizprompt">${spell?meaning:listen&&!answered?btn('say:'+i,icon('Volume2',30)+'播放发音','listen'):term}</div>`
      if(spell){
        body+=answered?`<div class="spelled">你的答案　${esc(s.answer.input||'未填写')}${term}</div>`:
        `<form id="spell"><input id="answer" placeholder="输入英文单词或短语" aria-label="英文拼写" required maxlength="80" spellcheck="false" autocomplete="off" autocapitalize="off"><button class="primary">提交</button></form>${btn('skip','想不起来，查看答案','link skip')}`
      }else{
        if(!s.options){
          const seen=new Set([w.meaning])
          const others=shuffle(s.scope).filter(k=>{
            const other=words[k]
            if(seen.has(other.meaning))return false
            if(listen&&(other.ipa.us===w.ipa.us||other.ipa.uk===w.ipa.uk))return false
            seen.add(other.meaning)
            return true
          }).slice(0,3)
          s.options=shuffle([i,...others])
        }
        if(s.options.length===1){
          body+=s.recall?meaning+(answered?'':`<div class="actions recall">${btn('option:-1','没想起','grade g0')}${btn('option:'+i,'想起来了','grade g2')}</div>`):btn('recall','查看释义','primary reveal')
        }else body+=`<div class="options">${s.options.map((k,j)=>btn('option:'+k,'<b>'+('ABCD'[j])+'</b>'+esc(words[k].meaning),'option '+(answered?(k===i?'correct':k===s.answer.input?'incorrect':''):''))).join('')}</div>`
      }
      if(answered)body+=`<div class="row feedback"><b class="${s.answer.ok?'good':'bad'}">${s.answer.ok?'回答正确':'已加入错词巩固'}</b>${btn('next',(s.index===s.queue.length-1?'查看结果':'下一词')+icon('ArrowRight',18),'primary')}</div>`
    }
  }
  const total=ordered?words.length:s.queue.length
  const pos=ordered?state.cursor:s.index
  main.innerHTML=`<section class="session"><div class="row">${btn('exit',icon('ChevronLeft',18)+'退出','link')}<h2>${s.title}</h2><span>${Math.min(pos+1,total)} / ${total}</span></div>
  <div class="track"><div style="width:${100*(pos+(answered?1:0))/total}%"></div></div>
  <div class="panel flash">${body}</div>
  ${!learn&&s.mode!=='stars'?`<p class="scope caption">${practiceLabel()}</p>`:''}
  ${inBook&&!done?'<p class="bookNote">重新自评后，单词将自动归入对应词本。</p>':''}
  ${ordered&&!done?`<div class="row sequenceNav">${btn('choose',icon('BookOpen',16)+'选择起点','link')}<span>首次自评即计入已学</span></div>`:''}
  <p class="hint">${done?'进度已保存':learn?(s.reveal?'按 1 至 4 选择熟悉度':'空格键查看释义　 ·　 R 朗读'):answered?'回车键继续':spell?'回车键提交答案':s.options.length===1?'本组只有一个释义，请回忆后自评':'按 1 至 '+s.options.length+' 选择答案'}</p></section>`
  if($('#answer'))$('#answer').focus()
  if(!done&&!s.played&&(listen||(learn&&localStorage.auto==='yes'))){s.played=true;speak(i)}
}
async function answer(input){
  const s=session,i=s.queue[s.index]
  if(busy||s.answer||i===undefined)return
  const ok=s.mode==='spell'?input.trim().toLowerCase().replace(/\s+/g,' ')===words[i].term.toLowerCase():input===i
  if(await save('quiz',i,Number(ok))&&s===session){
    s.answer={input,ok}
    if(ok)s.right++;else s.miss.push(i)
    study()
  }
}
function navigate(path){
  modal.close()
  if(location.hash==='#'+path)render()
  else location.hash=path
}
function render(){
  if(!state)return
  stopAudio()
  let path=location.hash.slice(1)
  if(path==='sequence'&&session?.mode!=='sequence'){
    if(state.cursor<words.length)session=sequenceSession()
    else{history.replaceState(null,'','#home');path='home'}
  }
  if(path==='study'&&(!session||session.mode==='sequence')){history.replaceState(null,'','#home');path='home'}
  const bookPath=path.match(/^books(?:\/([0-3]))?$/)
  if(bookPath){
    const first=ratings.findIndex((_,n)=>ratedWords(n).length>0)
    const target=bookPath[1]===undefined?Math.max(0,first):Number(bookPath[1])
    if(target!==selectedBook){query='';filter='all';page=0}
    selectedBook=target
    path='books'
  }
  if(route!==path){query='';filter='all';page=path==='pick'?Math.floor(Math.min(state.cursor,words.length-1)/20):0}
  if(path==='sequence')path='study'
  route=Object.hasOwn(nav,path)||path==='study'||path==='pick'||path==='rangePick'?path:'home'
  if(route!=='study')session=null
  modal.close();header()
  document.title='词屿 · '+(nav[route]||(route==='pick'?'从词库选择起点':route==='rangePick'?'选择学习范围':session.title))
  ;({home,books,library,pick:library,rangePick:library,stars:library,stats,study})[route]()
  window.scrollTo(0,0)
}
async function act(action,button){
  if(action==='reload'){location.reload();return}
  if(busy||!state)return
  const [type,arg]=action.split(':'),i=Number(arg),s=session
  if(Object.hasOwn(nav,type)){navigate(type);return}
  switch(type){
    case 'profile':navigate('stats');break
    case 'search':
      navigate('library')
      if(route!=='library')window.addEventListener('hashchange',()=>$('#q')?.focus(),{once:true})
      else $('#q').focus()
      break
    case 'close':modal.close();break
    case 'logout':await fetch('/api/logout',{method:'POST'}).catch(()=>{});location.href='/login';break
    case 'settings':settings();break
    case 'amount':{const el=$('#goal');if(el){el.value=i;el.dispatchEvent(new Event('change'))}break}
    case 'perRound':{const el=$('#perRound');if(el){el.value=i;el.dispatchEvent(new Event('change'))}break}
    case 'practiceWindow':{const el=$('#practiceWindow');if(el){el.value=i;el.dispatchEvent(new Event('change'))}break}
    case 'planSettings':{const panel=$('#planSettingsPanel');if(panel)panel.hidden=!panel.hidden;break}
    case 'practiceSettings':{const panel=$('#practiceSettingsPanel');if(panel)panel.hidden=!panel.hidden;break}
    case 'rangePick':
      modal.close()
      rangePurpose=arg||'practice'
      navigate('rangePick')
      break
    case 'rangeWord':{
      if(route!=='rangePick')break
      const draft=rangeDraft()
      if(draft.start==null)draft.start=i
      else draft.end=i
      render()
      break
    }
    case 'rangeReset':{const draft=rangeDraft();draft.start=null;draft.end=null;render();break}
    case 'rangeCancel':{const draft=rangeDraft();draft.start=null;draft.end=null;navigate('home');break}
    case 'rangeConfirm':{
      const draft=rangeDraft()
      if(draft.start==null||draft.end==null)break
      const lo=Math.min(draft.start,draft.end),hi=Math.max(draft.start,draft.end)
      draft.start=null;draft.end=null
      if(rangePurpose==='sequence'){
        if(await save('sequenceRange',lo,hi))startRangeShuffle(lo,hi)
      }else if(await save('practiceRange',lo,hi))navigate('home')
      break
    }
    case 'sequenceShuffle':
      if(state.sequenceRange)startRangeShuffle(state.sequenceRange.start,state.sequenceRange.end)
      break
    case 'rangeAgain':
      if(s&&s.rangeStart!=null)startRangeShuffle(s.rangeStart,s.rangeEnd)
      break
    case 'clearRange':
      if(await save('clearPracticeRange',0))render()
      break
    case 'clearSequenceRange':
      if(await save('clearSequenceRange',0))render()
      break
    case 'choose':choose();break
    case 'pick':pickOrigin=location.hash==='#sequence'?'sequence':'home';navigate('pick');break
    case 'cancelPick':navigate(pickOrigin);break
    case 'sequence':begin('sequence');break
    case 'jump':
      if(await save('seek',i))begin('sequence')
      break
    case 'learnBook':startBook(selectedBook);break
    case 'restartBook':startBook(selectedBook,0);break
    case 'bookFrom':startBook(selectedBook,i);break
    case 'reclassify':startBook(-1);break
    case 'learn':begin('learn');break
    case 'mode':modal.close();begin(arg);break
    case 'page':page+=i;results();window.scrollTo(0,0);break
    case 'clear':query='';filter='all';page=0;render();break
    case 'detail':detail(i);break
    case 'say':speak(i);break
    case 'star':
      if(await save('star',i)){
        if(button.isConnected)button.outerHTML=star(i)
        if(route==='library'||route==='stars'||route==='books')results()
        if(!modal.open)notify(card(i).star?'已加入生词本':'已移出生词本')
      }
      break
    case 'exit':
      if(s.mode==='book')navigate(s.book===-1?'books':'books/'+s.book)
      else navigate(s.mode==='stars'?'stars':'home')
      break
    case 'reveal':s.reveal=true;study();break
    case 'grade':{
      const actionType=s.mode==='book'?'book':s.mode==='sequence'?'sequence':s.mode==='range'?'range':'grade'
      if(s.reveal&&await save(actionType,s.queue[s.index],i,undefined,s.book)&&session===s){
        if(s.mode==='book'&&i!==s.book)s.moved++
        if(i===3)s.right++
        if(i===0)s.miss.push(s.queue[s.index])
        nextCard()
      }
      break
    }
    case 'recall':s.recall=true;study();break
    case 'option':await answer(i);break
    case 'skip':await answer('');break
    case 'next':if(s.answer)nextCard();break
  }
}
document.addEventListener('click',e=>{
  const b=e.target.closest('[data-act]')
  if(b)act(b.dataset.act,b)
})
document.addEventListener('submit',e=>{
  if(e.target.id==='spell'){e.preventDefault();answer($('#answer').value)}
})
document.addEventListener('keydown',e=>{
  if(modal.open||!session||e.repeat||e.ctrlKey||e.metaKey||e.altKey||e.target.matches('input,select'))return
  const k=e.key,s=session,i=s.queue[s.index],learn=s.mode==='learn'||s.mode==='sequence'||s.mode==='book'||s.mode==='range'
  if(i===undefined)return
  if(k==='Escape')act('exit')
  if(k.toLowerCase()==='r'&&learn)speak(i)
  if(k===' '&&learn&&!s.reveal){e.preventDefault();act('reveal')}
  if(s.reveal&&/^[1234]$/.test(k))act('grade:'+(Number(k)-1))
  if(!busy&&s.options?.length>1&&!s.answer&&/^[1234]$/.test(k)&&Number(k)<=s.options.length)act('option:'+s.options[Number(k)-1])
  if(k==='Enter'&&s.answer){e.preventDefault();act('next')}
})
window.addEventListener('hashchange',render)
async function init(){
  try{
    const [[book],[data],[auth]]=await Promise.all([request('/api/words'),request('/api/progress'),request('/api/auth/status')])
    state=data;authConfigured=!!auth.configured;words=book;ids=words.map((_,i)=>i);render()
  }catch(e){main.innerHTML='<p class="empty">无法加载词书，请检查网络后重试。</p>'+btn('reload','重新加载','primary');console.error(e)}
}
async function refresh(){
  if(!state||busy||modal.open||document.hidden||session)return
  try{
    let [fresh]=await request('/api/progress')
    if(!busy&&!session&&!modal.open&&(fresh.revision>state.revision||fresh.today!==state.today&&fresh.revision===state.revision)){state=fresh;render()}
  }catch{notify('同步失败，请检查网络')}
}
document.addEventListener('visibilitychange',refresh)
setInterval(refresh,60000)
init()
