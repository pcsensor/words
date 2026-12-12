'use strict'
const loginForm=document.querySelector('#loginForm')
const loginError=document.querySelector('#loginError')
const setupNotice=document.querySelector('#setupNotice')
const loginButton=document.querySelector('#loginButton')
function safeNext(){
  const next=new URLSearchParams(location.search).get('next')
  return next&&next.startsWith('/')&&!next.startsWith('//')&&next!=='/login'?next:'/'
}
function showLoginError(msg){
  loginError.textContent=msg
  loginError.hidden=false
}
async function checkAuthStatus(){
  try{
    const r=await fetch('/api/auth/status',{cache:'no-store'})
    if(!r.ok)return
    const data=await r.json()
    if(data.authenticated){location.href=safeNext();return}
    if(!data.configured){
      setupNotice.hidden=false
      loginButton.disabled=true
      loginButton.textContent='服务未配置登录'
    }
  }catch{}
}
checkAuthStatus()
loginForm.addEventListener('submit',async e=>{
  e.preventDefault()
  loginError.hidden=true
  loginButton.disabled=true
  try{
    const r=await fetch('/api/login',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({username:document.querySelector('#username').value,password:document.querySelector('#password').value,next:safeNext()})})
    const data=await r.json().catch(()=>({}))
    if(!r.ok)throw Error(data.error||'登录失败，请稍后重试')
    location.href=data.next&&data.next.startsWith('/')&&!data.next.startsWith('//')?data.next:'/'
  }catch(err){
    showLoginError(err.message||'登录失败，请检查网络后重试')
    loginButton.disabled=false
  }
})
