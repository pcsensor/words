'use strict'
const loginForm=document.querySelector('#loginForm')
const loginError=document.querySelector('#loginError')
const setupNotice=document.querySelector('#setupNotice')
const loginButton=document.querySelector('#loginButton')
const loginButtonLabel=loginButton.querySelector('.loginButtonLabel')
const passwordInput=document.querySelector('#password')
const togglePassword=document.querySelector('#togglePassword')
const loginArt=document.querySelector('#loginArt')
const loginMascot=document.querySelector('#loginMascot')
if(loginArt&&typeof coast==='function')coast(loginArt)
if(loginMascot&&typeof sprite==='function')loginMascot.innerHTML=sprite('cat')
togglePassword.addEventListener('click',()=>{
  const show=passwordInput.type==='password'
  passwordInput.type=show?'text':'password'
  togglePassword.setAttribute('aria-pressed',String(show))
  togglePassword.setAttribute('aria-label',show?'隐藏密码':'显示密码')
  passwordInput.focus({preventScroll:true})
})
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
      loginButtonLabel.textContent='服务未配置登录'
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
