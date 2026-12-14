'use strict';
const q = id => document.getElementById(id);
let token = location.hash.slice(1);
if (/^[0-9a-f]{48}$/.test(token)) { sessionStorage.setItem('usb-token',token);history.replaceState(null,'',location.pathname); }
else token = sessionStorage.getItem('usb-token') || '';
let selected=-1, data=null, busy=false, testing='', autoTimer=0, plan=null, doingModal=false, initialCards=true, driveSignature='', drivePolling=false;
const actions = ['quit','theme','quick-port','home-port','home-flash','home-storage','home-drivers','reload','rescan','baseline','test','flash','log','driver-open','alias','preferences','devices','drivers','power','voltage'];
const set = (id, value) => { q(id).textContent=value; };
function notice(value){
 set('note',value);
 const result=document.querySelector('dialog.settings-dialog[open] .settings-result');
 if(result)result.textContent=value;
}
const anyDialog=()=>!!document.querySelector('dialog[open]');
function switchDialog(id){
 const current=document.querySelector('dialog[open]');
 if(current?.id===id)return;
 if(current)current.close();
 const target=q(id);if(!target?.showModal)return;
 const result=target.querySelector('.settings-result');
 if(result)result.textContent='';
 target.showModal();
}
for(const btn of document.querySelectorAll('[data-dialog]')){
 btn.setAttribute('aria-haspopup','dialog');
 btn.onclick=()=>switchDialog(btn.dataset.dialog);
}
for(const btn of document.querySelectorAll('[data-dialog-close]'))btn.onclick=()=>btn.closest('dialog')?.close();
q('open-settings').onclick=()=>switchDialog('settings-menu');
const current=()=>data?.Rows?.[selected];
async function api(name, body) {
 const o={headers:{'X-USB-Token':token}};
 if(body!==undefined){o.method='POST';o.headers['Content-Type']='application/json';o.body=JSON.stringify(body);}
 const r=await fetch('/api/'+name,o);
 if(!r.ok) throw new Error(await r.text());
 return r;
}
function buttons(){
 for (const id of actions) q(id).disabled=busy;
 q('baseline').disabled=busy||!current()?.Number;
 set('baseline',current()?.Code===0?'Начало на тест':'Тествай избрания порт');
 q('test').disabled=busy||!testing||current()?.Ref!==testing;
 q('driver-open').hidden=!current()?.DriverAvailable;
 q('driver-open').disabled=busy||!current()?.DriverAvailable;
 q('baseline').hidden=!!testing&&current()?.Ref===testing;
 q('test').hidden=!testing||current()?.Ref!==testing;
 q('flash').disabled=busy||!q('drives').value;
 q('drives').disabled=busy||!Array.from(q('drives').options).some(o=>o.dataset.ref);
 q('flash-chart').disabled=busy;
 for (const id of ['alias','alias-name','voltage','voltage-input'])q(id).disabled=busy||!current()?.Ref;
}
function add(parent,kind,text,cls){
 const e=document.createElement(kind);if(text)e.textContent=text;if(cls)e.className=cls;parent.appendChild(e);return e;
}
function chart(node,points,unit){
 const root=q(node);root.replaceChildren();
 const nums=points.map(Number).filter(x=>Number.isFinite(x)&&x>=0);
 if(!nums.length){add(root,'p',node==='voltageChart'?'Няма измерване.':'Още няма измерена скорост.');return;}
 const ns='http://www.w3.org/2000/svg';
 const svg=document.createElementNS(ns,'svg');svg.setAttribute('viewBox','0 0 300 105');svg.setAttribute('aria-hidden','true');root.append(svg);
 const element=(name,attrs)=>{const x=document.createElementNS(ns,name);for(const [k,v] of Object.entries(attrs))x.setAttribute(k,v);svg.append(x);};
 const max=Math.max(...nums)*1.12||1;
 const coords=nums.map((x,i)=>[nums.length===1?150:16+268*i/(nums.length-1),90-75*x/max]);
 element('path',{class:'axis',d:'M16 90H284 M16 52H284 M16 15H284'});
 element('polyline',{class:'data',points:coords.map(x=>x.join(',')).join(' ')});
 for(const [x,y] of coords)element('circle',{cx:x,cy:y,r:3});
 const f=x=>x.toLocaleString('bg-BG',{maximumFractionDigits:2});
 add(root,'p',nums.length+' проби · мин. '+f(Math.min(...nums))+' · макс. '+f(Math.max(...nums))+' '+unit,'reading');
}
function choose(i){
 selected=i;
 const x=current();
 if(!x){
  set('details','Избери порт, за да видиш съвет.');
  set('tech','Избери порт за технически данни.');
  q('alias-name').value='';
  q('port-selection').hidden=true;
  chart('voltageChart',[],'V');
 }else{
  q('port-selection').hidden=false;
  set('selection-title',x.Alias||x.Port);
  set('details',(x.Source?x.Source+'. ':'')+x.Advice+(x.Test?' Последен тест: '+x.Test+'.':''));
  const detail=[x.Alias||x.Port,x.Source||'Произходът не е потвърден',x.TypeC?'USB-C':'',x.Code>=0?'Код на USB връзката: '+x.Code:'Кодът не е наличен',x.Class?'Клас: '+x.Class:'',x.IDs?'VID:PID '+x.IDs:'',x.Speed?'Линк: '+x.Speed:''].filter(Boolean);
  set('tech',detail.join(' · '));
  q('alias-name').value=x.Alias||'';
  chart('voltageChart',data.Voltage?.[x.Ref]||[],'V');
 }
 for(const card of q('rows').querySelectorAll('button.port-row'))card.setAttribute('aria-pressed',String(Number(card.dataset.index)===i));
 buttons();
}
function rows(){
 const grid=q('rows'), focus=document.activeElement?.dataset?.ref, scroll=grid.scrollTop;
 grid.replaceChildren();
 const list=data?.Rows||[];
 let count=0;
 const scene={good:['✓','Разпознат'],bad:['!','С проблем'],idle:['○','Свободен'],warn:['…','В изчакване']};
 for(let i=0;i<list.length;i++){
  const x=list[i], filter=q('filter').value;
  if(filter!=='all'&&x.Tone!==filter)continue;
  count++;
  const [symbol,state]=scene[x.Tone]||scene.warn;
  const card=add(grid,'button',null,'port-row');
  card.type='button';card.dataset.index=i;card.dataset.ref=x.Ref;
  card.setAttribute('aria-pressed',String(selected===i));
  add(card,'span',x.Alias||x.Port+' · '+x.Hub.split(' · ')[0],'row-port');
  add(card,'span',x.Device||(x.Tone==='idle'?'Нищо не е включено':x.State),'row-device');
  add(card,'span',[x.TypeC?'USB-C':'',x.Source].filter(Boolean).join(' · ')||'Не е потвърден','row-source');
  const status=add(card,'span',null,'row-state');
  const badge=add(status,'span',null,'badge '+x.Tone);
  add(badge,'span',symbol).setAttribute('aria-hidden','true');
  badge.append(state);
  badge.title=x.State;
  if(x.Test)add(status,'small',x.Test);
  card.addEventListener('click',()=>{
   choose(i);
   const detail=q('port-selection');detail.classList.remove('show');void detail.offsetWidth;detail.classList.add('show');
  });
 }
 if(!count)add(grid,'p',list.length?'Няма портове в този филтър.':'Windows не върна USB портове.','row-empty');
 if(initialCards&&count){initialCards=false;grid.classList.add('arrive');setTimeout(()=>grid.classList.remove('arrive'),500);}
 grid.scrollTop=scroll;
 if(focus){for(const c of grid.querySelectorAll('button.port-row'))if(c.dataset.ref===focus){c.focus({preventScroll:true});break;}}
}
function flashHint(){
 const selector=q('drives'), choice=selector.selectedOptions[0];
 const available=Array.from(selector.options).some(o=>o.dataset.ref);
 const ready=!!choice?.dataset.ref;
 q('flash-hint').classList.toggle('flash-ready',ready);
 set('flash-hint',ready?'Готово за тест: '+choice.textContent:available?'Избери флашка от менюто.':'Включи флашка. Ще се появи тук автоматично.');
}
function renderDrives(model){
 const list=Array.isArray(model.DriveInfo)?model.DriveInfo:[];
 const signature=JSON.stringify(list);
 if(signature===driveSignature)return;
 driveSignature=signature;
 const selector=q('drives'),previous=selector.selectedOptions[0]?.dataset.ref;
 selector.replaceChildren();
 const empty=add(selector,'option',list.length?'Избери флашка':'Няма разпознати USB флашки');
 empty.value='';
 for(const entry of list){
  const option=add(selector,'option',entry.Name+' ('+entry.Letter+')'+(entry.Ref?'':' · няма данни за четене'));
  option.value=entry.Letter;
  option.dataset.ref=entry.Ref||'';
  option.disabled=!entry.Ref;
 }
 const current=Array.from(selector.options).find(x=>previous&&x.dataset.ref===previous);
 if(current)selector.value=current.value;
 else if(!previous&&list.length===1&&list[0].Ref)selector.value=list[0].Letter;
 else selector.value='';
 flashHint();buttons();
}
async function refreshDrives(){
 if(document.hidden||busy||drivePolling||anyDialog())return;
 drivePolling=true;
 try{const response=await (await api('drives')).json();if(!busy&&!anyDialog())renderDrives(response);}
 catch{}finally{drivePolling=false;}
}
function render(model,preserveNote){
 const ref=current()?.Ref;
 data=model;
 const theme=['auto','light','dark'].includes(model.Theme)?model.Theme:'auto';
 applyTheme(theme);q('theme').value=theme;
 selected=ref?(model.Rows||[]).findIndex(x=>x.Ref===ref):-1;
 set('good',model.Connected);set('bad',model.Failed);set('empty',model.Empty);
 q('demo').hidden=!model.Demo;
 set('warnings',(model.Warnings||[]).join(' '));
 if(!preserveNote||model.Note)notice(model.Note||'Избери празен порт, за да го тестваш, или отвори таб „Флашки“ за тест на четенето.');
 renderDrives(model);
 q('interval').value=String(model.Auto||0);
 choose(selected); rows();
 chart('speedChart',(model.Flash?.Points||[]).map(x=>x.MiBps),'MiB/s');
 clearTimeout(autoTimer);
 if(model.Auto)autoTimer=setTimeout(live,model.Auto*1000);
}
function live(){
 if(document.hidden||busy||testing||anyDialog()||document.activeElement?.matches('input:not([type=radio]),select')){
  if(data?.Auto)autoTimer=setTimeout(live,data.Auto*1000);
  return;
 }
 run('live',undefined,true);
}
async function run(action, body, quiet){
 if(busy)return null;
 busy=true;buttons();if(!quiet)notice('Проверявам…');
 try{
  const result=await (await api(action,body)).json();
  if(action==='baseline')testing=result.Note?.startsWith('Началното състояние')?body.Ref:'';
  if(action==='test'&&result.Note?.startsWith('Успешен тест')){testing='';q('filter').value='all';}
  render(result,quiet);
  return result;
 }catch(e){if(!quiet)notice(e.message||'Диагностиката не отговори.');return null;}
 finally{busy=false;buttons();if(quiet&&data?.Auto){clearTimeout(autoTimer);autoTimer=setTimeout(live,data.Auto*1000);}}
}

const dialog=q('test-dialog');
function modal(action){
 if(busy||dialog.open||(action==='flash'&&!q('drives').selectedOptions[0]?.dataset.ref))return;
 const x=current();
 plan={action:action==='all-ports'||action==='selected-port'?'port-scope':action,Topic:action==='all-ports'?'all':action==='selected-port'?'selected':'',Index:selected,Ref:x?.Ref,Drive:q('drives').value,DriveRef:q('drives').selectedOptions[0]?.dataset.ref};
 q('progress-wrap').hidden=true;
 q('modal-chart').hidden=true;
 q('profile-wrap').hidden=action!=='flash';
 q('modal-start').hidden=false;
 q('modal-close').disabled=false;
 q('modal-start').disabled=false;
 set('modal-start',action==='flash'?'Започни теста':'Продължи');
 if(action==='flash')q('profile').value='quick';
 set('modal-title',action==='all-ports'?'Тест на всички портове':action==='selected-port'?'Тест на избраната връзка':action==='flash'?'Тест: '+q('drives').selectedOptions[0].textContent:action==='baseline'?'Подготви тест на '+(x.Alias||x.Port):'Проверка на USB връзката');
 set('modal-desc',action==='all-ports'?'Програмата ще прочете статуса на всеки порт от Windows. Свободните букси ще останат нетествани.':action==='selected-port'?'Проверявам дали Windows разпознава устройството, което е включено в избрания порт. Няма промяна на настройки.':action==='flash'?'Ще се прочетат части от съществуващи файлове. Не се записва нищо. Подробният режим чете по-голяма проба.':action==='baseline'?'Остави избрания порт празен. Подготовката запомня началното му състояние, без промени в Windows.':'Windows ще провери дали избраният порт е разпознал устройството. Това не измерва волтаж.');
 dialog.showModal();
}
q('modal-close').onclick=()=>{if(!doingModal)dialog.close();};
dialog.addEventListener('cancel',e=>{if(doingModal)e.preventDefault();});
q('modal-start').onclick=async()=>{
 if(!plan||doingModal)return;
 doingModal=true;
 q('modal-start').disabled=true;q('modal-close').disabled=true;q('profile-wrap').hidden=true;
 q('progress-wrap').hidden=false;q('progress').removeAttribute('value');
 set('progress-text',plan.action==='flash'?'Подготвям четене…':'Чета статуса от Windows…');
 const refresh=async()=>{
  try{
   const p=await (await api('progress')).json();
   if(!doingModal||!p.Stage)return;
   if(p.Target>0&&p.Bytes>0)q('progress').value=Math.min(98,100*p.Bytes/p.Target);
   set('progress-text',p.Stage+(p.Bytes?' · '+(p.Bytes/1048576).toFixed(2)+' MiB от максимум '+(p.Target/1048576)+' MiB · '+p.Files+' файла':''));
  }catch{}
 };
 const timer=plan.action==='flash'?setInterval(refresh,450):0;
 const model=await run(plan.action,{...plan,Deep:q('profile').value==='deep'});
 if(timer)clearInterval(timer);
 doingModal=false;q('modal-close').disabled=false;q('modal-start').hidden=true;q('modal-close').focus();
 const resultText=model?.Note||'Проверката не завърши.';
 set('progress-text',resultText);
 if(plan.action==='flash'){
  q('flash-result').hidden=false;
  set('flash-result-note',resultText);
  q('flash-chart').hidden=!model?.Flash?.Points?.length;
 }
 q('progress-wrap').hidden=false;
 if(model){q('progress').value=100;q('modal-chart').hidden=!(plan.action==='flash'&&model.Flash?.Points?.length);}
 else q('progress').hidden=true;
};
dialog.addEventListener('close',()=>{if(!dialog.open){q('progress').hidden=false;plan=null;}});
const jump=(id)=>{
 const x=q(id);
 const reduce=matchMedia('(prefers-reduced-motion: reduce)').matches;
 x.scrollIntoView({block:'start',behavior:reduce?'auto':'smooth'});
 x.focus({preventScroll:true});
};
q('modal-chart').onclick=()=>switchDialog('measurements');
q('quick-port').onclick=()=>switchDialog('scope-dialog');
q('scope-all').onclick=()=>{q('scope-dialog').close();modal('all-ports');};
q('scope-selected').onclick=()=>{
 q('scope-dialog').close();
 if(current()?.Code===0){modal('baseline');return;}
 if(current()?.Ref){modal('selected-port');return;}
 q('filter').value='all';choose(-1);rows();jump('ports-title');
 notice('Избери порт или свързано устройство, после натисни „Тествай избрания порт“.');
};
q('reload').onclick=()=>run('status');
q('filter').onchange=()=>{if(current()&&q('filter').value!=='all'&&current().Tone!==q('filter').value)choose(-1);rows();};
q('baseline').onclick=()=>modal(current()?.Code===0?'baseline':'selected-port');
q('test').onclick=()=>modal('test');
q('rescan').onclick=()=>{if(confirm('Windows ще потърси хардуерни промени след администраторско потвърждение. Продължаваш ли?'))run('rescan',{});};
q('flash').onclick=()=>modal('flash');
q('alias').onclick=()=>run('alias',{Ref:current()?.Ref,Alias:q('alias-name').value});
q('preferences').onclick=()=>run('preferences',{Interval:Number(q('interval').value)});
q('devices').onclick=()=>run('windows',{Topic:'devices'});
q('drivers').onclick=()=>run('windows',{Topic:'drivers'});
q('power').onclick=()=>run('windows',{Topic:'power'});
q('voltage').onclick=()=>{
 const v=q('voltage-input').value.trim().replace(',','.');
 if(!/^\d{1,2}(\.\d{1,3})?$/.test(v)||Number(v)>60){notice('Въведи реално измерена стойност от 0 до 60 V.');return;}
 run('voltage',{Ref:current()?.Ref,Volts:Number(v)});q('voltage-input').value='';
};
q('drives').onchange=()=>{flashHint();buttons();};
q('flash-chart').onclick=()=>switchDialog('measurements');
q('log').onclick=async()=>{
 try{const b=await (await api('log')).blob();const u=URL.createObjectURL(b);const link=document.createElement('a');link.href=u;link.download='usb-diagnostics.jsonl';link.click();setTimeout(()=>URL.revokeObjectURL(u),15000);}
 catch(e){notice(e.message);}
};
const driverDialog=q('driver-dialog');
let driverSelection=null;
function driverDisplay(p){
 q('driver-current').hidden=!p;
 q('driver-packages').hidden=!p;
 const k=q('driver-list');k.replaceChildren();
 if(!p)return;
 set('driver-device',p.Device+' · '+p.Port);
 set('driver-status',p.Status);
 set('driver-message',p.Message||'');
 set('driver-version',p.Installed?.Version||'Няма данни');
 set('driver-provider',p.Installed?.Provider||'Няма данни');
 set('driver-date',p.Installed?.Date||'Няма данни');
 for(const d of p.Candidates||[]){
  const el=add(k,'div');
  add(el,'strong',d.Version+(d.Version===p.Installed?.Version&&d.Provider===p.Installed?.Provider?' · същата версия':''));
  add(el,'small',[d.Provider,d.Date,d.Description].filter(Boolean).join(' · '));
 }
 if(!p.Candidates?.length)add(k,'p','Windows не върна съвместими локални пакети.');
}
function driverBusy(v){
 q('driver-progress').hidden=!v;
 q('driver-close').disabled=v;
 q('driver-online').disabled=v;
 q('driver-update').disabled=v||!driverSelection?.panel?.CanUpdate;
}
driverDialog.addEventListener('cancel',e=>{if(busy)e.preventDefault();});
q('driver-close').onclick=()=>driverDialog.close();
q('driver-open').onclick=async()=>{
 if(!current()?.DriverAvailable||busy||driverDialog.open)return;
 driverSelection={ref:current().Ref,panel:null};
 set('driver-device',current().Device);
 set('driver-status','Чета версията от Windows…');
 set('driver-message','');
 driverDisplay(null);
 driverDialog.showModal();
 driverBusy(true);
 const response=await run('driver',{Ref:driverSelection.ref});
 driverSelection.panel=response?.Driver;
 if(driverSelection.panel)driverDisplay(driverSelection.panel);
 else set('driver-status',response?.Note||'Версията не можа да се прочете.');
 driverBusy(false);
};
q('driver-online').onclick=async()=>{
 driverBusy(true);
 const response=await run('windows',{Topic:'drivers'});
 set('driver-message',response?.Note||'Windows Update не се отвори.');
 driverBusy(false);
};
q('driver-update').onclick=async()=>{
 if(busy||!driverSelection?.panel)return;
 const p=driverSelection.panel;
 if(!confirm('Windows ще поиска администраторско потвърждение и ще отвори помощника за '+p.Device+'. Устройството може временно да спре. Продължаваш ли?'))return;
 set('driver-status','Изчаквам помощника на Windows…');
 set('driver-message','Завърши или откажи в прозореца на Windows. Компютърът няма да се рестартира автоматично.');
 driverBusy(true);
 const response=await run('driver-update',{Ref:driverSelection.ref,DeviceRef:p.DeviceRef});
 driverSelection.panel=response?.Driver;
 if(driverSelection.panel)driverDisplay(driverSelection.panel);
 else set('driver-status',response?.Note||'Windows не потвърди обновяване.');
 driverBusy(false);
 q('driver-close').focus();
};
function applyTheme(v){
 if(v==='dark'||v==='light')document.documentElement.dataset.theme=v;
 else delete document.documentElement.dataset.theme;
}
q('theme').onchange=async()=>{
 const v=q('theme').value,old=data?.Theme||'auto';
 applyTheme(v);
 if(!await run('theme',{Theme:v})){applyTheme(old);q('theme').value=old;}
};
const wait=ms=>new Promise(r=>setTimeout(r,ms));
q('quit').onclick=async()=>{
 if(busy)return;
 busy=true;buttons();set('note','Спирам програмата…');
 try{
  await api('quit',{});
  clearTimeout(autoTimer);clearInterval(heartbeat);clearInterval(driveTimer);
  for(let i=0;i<20;i++){
   await wait(180);
   try{await fetch('/api/heartbeat',{headers:{'X-USB-Token':token},cache:'no-store'});}
   catch{
    q('main').hidden=true;q('closed').hidden=false;q('closed-title').focus();
    window.close();
    return;
   }
  }
  set('note','Командата е приета. Ако разделът остане отворен, можеш да го затвориш.');
 }catch(e){set('note',e.message||'Не успях да изпратя командата за изход.');busy=false;buttons();}
};
run('status');
const heartbeat=setInterval(()=>api('heartbeat').catch(()=>{}),25000);
const driveTimer=setInterval(refreshDrives,3000);
window.addEventListener('focus',refreshDrives);

const homeTab=q('tab-home'), usbTab=q('tab-usb'), flashTab=q('tab-flash'), storageTab=q('tab-storage'), driversTab=q('tab-drivers'), tabButtons=[homeTab,usbTab,flashTab,storageTab,driversTab];
function selectDeviceTab(which){
 for(const t of tabButtons){
  const active=t===which;
  t.setAttribute('aria-selected',String(active));t.tabIndex=active?0:-1;
  q(t.getAttribute('aria-controls')).hidden=!active;
 }
 if(which===flashTab)refreshDrives();
}
for(const t of tabButtons){
 t.onclick=()=>selectDeviceTab(t);
 t.onkeydown=e=>{
  if(!['ArrowLeft','ArrowRight','Home','End'].includes(e.key))return;
  e.preventDefault();
  const pos=tabButtons.indexOf(t), step=e.key==='ArrowRight'?1:-1;
  const next=e.key==='Home'?homeTab:e.key==='End'?driversTab:tabButtons[(pos+step+tabButtons.length)%tabButtons.length];
  selectDeviceTab(next);next.focus();
 };
}
q('home-port').onclick=()=>{selectDeviceTab(usbTab);q('quick-port').focus();switchDialog('scope-dialog');};
q('home-flash').onclick=()=>{selectDeviceTab(flashTab);q('flash-title').focus();};
q('home-drivers').onclick=()=>{selectDeviceTab(driversTab);q('catalog-scan').focus();};
let catalog=null, catalogPlan=null, catalogScanned=false;
const catalogReview=q('catalog-review');
function eligibleUpdate(u){return !u.Blocked&&!u.WindowsReview&&!['Инсталирана','Инсталирана с предупреждение'].includes(u.Status);}
function updateDetail(u){return [u.Provider,u.Model,u.Version?'Версия по заглавие '+u.Version:'Версията не е посочена',u.Date].filter(Boolean).join(' · ');}
function catalogButtons(){
 q('catalog-inventory').disabled=busy;
 q('catalog-scan').disabled=busy;
 q('catalog-all').disabled=busy||!catalog?.ScanRef||catalog.RebootRequired||!(catalog.Available||[]).some(u=>eligibleUpdate(u)&&!u.Exclusive);
 for(const b of q('catalog-available').querySelectorAll('button'))b.disabled=busy||b.dataset.disabled==='true';
}
function renderCatalog(){
 if(!catalog){catalogButtons();return;}
 const container=q('catalog-available'),scroll=container.scrollTop;container.replaceChildren();
 q('catalog-results').hidden=!catalogScanned;
 const available=catalog.Available||[];
 const filter=q('catalog-filter').value;
 const shown=available.filter(x=>filter==='all'||(filter==='eligible'&&!x.Blocked)||(filter==='blocked'&&x.Blocked));
 set('catalog-count',String(available.length));
 set('catalog-warn',catalog.Warning||'');
 if(!shown.length)add(container,'p',available.length?'Няма пакети в този филтър.':'Windows Update не е предложил пакети в този списък.');
 for(const item of shown){
  const row=add(container,'div',null,'catalog-row');
  const label=add(row,'div');add(label,'strong',item.Title);add(label,'small',updateDetail(item));
  const group=add(row,'div',null,'catalog-action');
  if(item.Status)add(group,'span',item.Status,'badge '+(item.Status==='Инсталирана'?'good':'warn'));
  if(item.WindowsReview){
   if(!['Инсталирана','Инсталирана с предупреждение'].includes(item.Status)){
    add(group,'span',item.Blocked,'badge idle');
    const open=add(group,'button','Отвори Windows Update','quiet');
    open.setAttribute('aria-label','Отвори Windows Update за '+item.Title);
    const runReview=(action, suffix)=>catalogRun(action,{ScanRef:catalog.ScanRef,UpdateID:item.ID},suffix+item.ID);
    open.id='review-open-'+item.ID;
    open.onclick=()=>runReview('catalog-review-open','review-check-');
    if(item.ReviewOpened){
     const check=add(group,'button','Провери резултата','quiet');
     check.id='review-check-'+item.ID;
     check.setAttribute('aria-label','Провери резултата за '+item.Title);
     check.onclick=()=>runReview('catalog-review-check','review-check-');
    }
   }
  }else if(item.Blocked)add(group,'span',item.Blocked,'badge warn');
  else{
   if(item.Exclusive)add(group,'span','Само поотделно','badge idle');
   const b=add(group,'button','Обнови','quiet');
   b.dataset.disabled=String(!catalog.ScanRef||catalog.RebootRequired||!eligibleUpdate(item));
   b.onclick=()=>reviewCatalog('one',item);
  }
 }
 const installed=catalog.Installed||[], query=q('installed-search').value.trim().toLocaleLowerCase('bg-BG');
 const matching=installed.filter(x=>[x.Device,x.Provider,x.Version].join(' ').toLocaleLowerCase('bg-BG').includes(query));
 set('installed-count',String(installed.length));
 const old=q('catalog-installed'),oldScroll=old.scrollTop;old.replaceChildren();
 if(!matching.length)add(old,'p',installed.length?'Няма съвпадения.':'Windows не е върнал списък или още не е проверено.');
 for(const item of matching){
  const row=add(old,'div',null,'catalog-row');
  const label=add(row,'div');add(label,'strong',item.Device);add(label,'small',[item.Provider,item.Date].filter(Boolean).join(' · '));
  add(row,'span',item.Version||'Няма версия','badge idle');
 }
 container.scrollTop=scroll;old.scrollTop=oldScroll;
 catalogButtons();
}
async function catalogRun(action,body,focusID){
 if(busy)return;
 busy=true;buttons();catalogButtons();
 q('catalog-progress').hidden=false;
 q('catalog-notice').hidden=false;
 q('drivers-tab').setAttribute('aria-busy','true');
 set('catalog-notice',action==='catalog-update'?'Изчаквам потвърждението и резултата от Windows Update…':action==='catalog-scan'?'Проверявам инсталираните драйвери и Windows Update…':action==='catalog-review-open'?'Отварям Windows Update…':action==='catalog-review-check'?'Проверявам историята на Windows Update…':'Чета инсталираните версии от Windows…');
 try{
  catalog=await (await api(action,body)).json();
  if(action==='catalog-scan')catalogScanned=true;
  set('catalog-notice',catalog.Note||'Готово.');
  renderCatalog();
 }catch(e){set('catalog-notice',e.message||'Windows не отговори.');}
 finally{busy=false;buttons();catalogButtons();q('catalog-progress').hidden=true;q('drivers-tab').removeAttribute('aria-busy');if(focusID&&!q('drivers-tab').hidden)(q(focusID)||q('catalog-notice')).focus();}
}
function reviewCatalog(scope,item){
 if(busy||catalog?.RebootRequired||!catalog?.ScanRef)return;
 const list=scope==='one'?[item]:(catalog.Available||[]).filter(x=>eligibleUpdate(x)&&!x.Exclusive);
 if(!list.length)return;
 catalogPlan={Topic:scope,UpdateID:item?.ID||'',ScanRef:catalog.ScanRef,Approved:true};
 set('catalog-review-note','Ще изпратиш към Windows само този избор: '+list.length+' пакет(а).');
 const el=q('catalog-review-list');el.replaceChildren();for(const x of list)add(el,'li',x.Title);
 catalogReview.showModal();q('catalog-cancel').focus();
}
q('catalog-scan').onclick=()=>catalogRun('catalog-scan',{});
q('catalog-inventory').onclick=()=>catalogRun('catalog-inventory',{});
q('catalog-all').onclick=()=>reviewCatalog('all');
q('catalog-filter').onchange=renderCatalog;q('installed-search').oninput=renderCatalog;
q('catalog-cancel').onclick=()=>catalogReview.close();
q('catalog-confirm').onclick=()=>{if(!catalogPlan)return;catalogReview.close();catalogRun('catalog-update',catalogPlan);};

const units=new Intl.NumberFormat('bg-BG',{maximumFractionDigits:1});
function capacity(bytes,binary){
 if(!Number.isFinite(bytes)||bytes<=0)return 'Няма данни';
 const step=binary?1024:1000, labels=binary?['B','KiB','MiB','GiB','TiB']:['B','KB','MB','GB','TB'];
 let n=bytes,i=0;
 while(n>=step&&i<labels.length-1){n/=step;i++;}
 return units.format(n)+' '+labels[i];
}
const storageNumber=new Intl.NumberFormat('bg-BG');
const storageState={
 ok:['Без предупреждение','good'],
 warn:['Внимание','warn'],
 bad:['Проблем','bad'],
 unknown:['Няма оценка','idle']
};
function storageMetric(grid,label,value){
 const box=add(grid,'div',null,'storage-metric');
 add(box,'dt',label);add(box,'dd',value);
 return box;
}
function renderStorage(report){
 const root=q('storage-results');root.replaceChildren();
 const disks=Array.isArray(report.Disks)?report.Disks:[];
 for(const d of disks){
  const card=add(root,'article',null,'storage-disk');
  const head=add(card,'div',null,'storage-head');
  const title=add(head,'div');
  add(title,'h3',d.Name);
  add(title,'p',[`Диск ${d.Number}`,d.Kind,d.Bus&&!(d.Kind||'').includes(d.Bus)?d.Bus:'',d.Bytes>0?capacity(d.Bytes,false):'',...(d.Letters||[]),d.Source==='smartctl'?'SMART':d.Source||''].filter(Boolean).join(' · '),'hint');
  const [label,tone]=storageState[d.Level]||storageState.unknown;
  add(head,'span',label,'badge storage-badge '+tone);
  add(card,'p',d.Summary,'storage-summary');
  if([d.Wear,d.Temperature,d.Hours,d.ReadUncorrected,d.WriteUncorrected,d.Reallocated,d.Pending,d.OfflineUncorrectable,d.MediaErrors].some(v=>typeof v==='number')){
   const stats=add(card,'dl',null,'storage-stats');
   const count=v=>typeof v==='number'?storageNumber.format(v):'Няма данни';
   if(typeof d.Wear==='number'||d.Media==='SSD'){
    const wear=typeof d.Wear==='number';
    const box=storageMetric(stats,'Износване',wear?`${count(d.Wear)}% отчетени`:'Няма данни');
    if(wear){
     const bar=add(box,'meter');
     bar.max=100;bar.value=Math.min(100,d.Wear);
     bar.setAttribute('aria-label','Отчетено износване');
     add(box,'small',d.Media==='SSD'?`Остават ~${count(Math.max(0,100-d.Wear))}% до лимита.`:'Не е прогноза за оставащо време.');
    }
   }
   storageMetric(stats,'Температура',typeof d.Temperature==='number'?count(d.Temperature)+' °C':'Няма данни');
   storageMetric(stats,'Време на работа',typeof d.Hours==='number'?count(d.Hours)+' ч.':'Няма данни');
   if(d.ReadUncorrected!=null||d.WriteUncorrected!=null)storageMetric(stats,'Некоригирани грешки',`Четене: ${count(d.ReadUncorrected)} · Запис: ${count(d.WriteUncorrected)}`);
   if(d.Reallocated!=null)storageMetric(stats,'Пренасочени сектори',count(d.Reallocated));
   if(d.Pending!=null)storageMetric(stats,'Нестабилни сектори',count(d.Pending));
   if(d.OfflineUncorrectable!=null)storageMetric(stats,'Некоригируеми сектори',count(d.OfflineUncorrectable));
   if(d.MediaErrors!=null)storageMetric(stats,'Грешки на носителя',count(d.MediaErrors));
  }
 }
 const checked=new Date(report.CheckedAt);
 const time=Number.isFinite(checked.valueOf())?checked.toLocaleTimeString('bg-BG',{hour:'2-digit',minute:'2-digit'}):'';
 set('storage-status',disks.length
  ?`Проверени: ${disks.length}${time?' · '+time:''}${report.Truncated?' · Показани са до 24 носителя.':''}${report.Notice?' · '+report.Notice:''}`
  :'Windows не откри дискове за проверка. Свържи носител и опитай отново.');
}
async function loadStorage(){
 const button=q('storage-refresh');
 if(button.disabled)return;
 button.disabled=true;
 q('storage-results').replaceChildren();q('storage-results').setAttribute('aria-busy','true');
 set('storage-status','Чета Windows и SMART. При повече дискове може да отнеме около минута…');
 try{renderStorage(await (await api('storage-health')).json());}
 catch(e){set('storage-status',(e.message||'Не успях да заредя данните.').trim());}
 finally{button.disabled=false;q('storage-results').removeAttribute('aria-busy');}
}
q('home-storage').onclick=()=>{selectDeviceTab(storageTab);q('storage-title').focus();};
q('storage-flash').onclick=()=>{selectDeviceTab(flashTab);q('flash-title').focus();};
q('storage-refresh').onclick=loadStorage;

function overview(model){
 const lines=(id,entries)=>{
  const area=q(id);area.replaceChildren();
  if(!entries.length){add(area,'strong','Няма данни');return;}
  if(entries.length>3){
   area.classList.add('pc-items');
   area.tabIndex=0;
   area.setAttribute('role','region');
   area.setAttribute('aria-label',area.parentElement.querySelector('h3').textContent);
  }else{
   area.classList.remove('pc-items');area.removeAttribute('tabindex');
   area.removeAttribute('role');area.removeAttribute('aria-label');
  }
  for(const [text,detail] of entries){
   const row=add(area,'div',null,'pc-item');
   add(row,'strong',text||'Името не е достъпно');
   if(detail)add(row,'small',detail);
  }
 };
 lines('pc-cpu',(model.CPU||[]).map(x=>[x.Name,[x.Cores>0?x.Cores+' ядра':'',x.Threads>0?x.Threads+' логически процесора':''].filter(Boolean).join(' · ')]));
 lines('pc-gpu',(model.GPU||[]).map(x=>[x,'']));
 lines('pc-disks',(model.Disk||[]).map(x=>[x.Name||'Физически диск',[x.Media||'Неизвестен тип',x.Bus&&!['Unknown','Unspecified','0'].includes(x.Bus)?x.Bus:'',x.Bytes>0?capacity(x.Bytes,false):''].filter(Boolean).join(' · ')]));
 set('pc-ram',capacity(model.Memory,true));
 const modules=(model.MemoryModules||[]).filter(m=>m.Bytes>0);
 const amounts=[...new Set(modules.map(m=>m.Bytes))];
 const speeds=[...new Set(modules.map(m=>m.Speed).filter(x=>x>0))];
 const ramParts=[
  modules.length?(amounts.length===1?modules.length+' × '+capacity(amounts[0],true):modules.length+' RAM модула'):'',
  speeds.length===1?speeds[0].toLocaleString('bg-BG')+' MT/s':'',
 ];
 set('pc-ram-detail',ramParts.filter(Boolean).join(' · '));
 set('pc-os',model.OS||'Няма данни');
 set('pc-board',model.Board?'Дънна платка: '+model.Board:'');
 set('pc-build',model.Build?'Компилация '+model.Build:'');
 const v=model.System||{}, valid=v.Bytes>0&&v.Free>=0&&v.Free<=v.Bytes;
 set('pc-space',valid?(v.Free===0?'0 B':capacity(v.Free,true))+' свободни':'Няма данни');
 set('pc-space-detail',valid?[v.Letter,capacity(v.Bytes,true)+' общо',Math.round((1-v.Free/v.Bytes)*100)+'% заето'].filter(Boolean).join(' · '):'');
 const meter=q('pc-space-meter');
 meter.hidden=!valid;
 if(valid){meter.value=1-v.Free/v.Bytes;meter.setAttribute('aria-valuetext',Math.round(meter.value*100)+'% заето');}
 q('pc-tiles').hidden=false;
 set('pc-status',model.Notice||'');
}
async function loadOverview(){
 const b=q('pc-refresh');
 if(b.disabled)return;
 b.disabled=true;q('pc-tiles').setAttribute('aria-busy','true');
 set('pc-status','Зареждам информацията от Windows…');
 try{overview(await (await api('hardware')).json());}
 catch(e){set('pc-status',e.message||'Информацията не можа да се зареди.');}
 finally{b.disabled=false;q('pc-tiles').removeAttribute('aria-busy');}
}
q('pc-refresh').onclick=loadOverview;
loadOverview();

q('pc-open-storage').onclick=q('home-storage').onclick;

let offeredVersion='';
const stableVersion=/^\d{1,6}\.\d{1,6}(\.\d{1,6})?$/;
const releasePage='https://github.com/drnecrotix/Device-Check-and-Update/releases';
q('release-check').onclick=async()=>{
 const check=q('release-check'), download=q('release-download');
 check.disabled=true;download.hidden=true;q('release-install').hidden=true;offeredVersion='';
 set('release-status','Проверявам за нова версия в GitHub…');
 try{
  const result=await (await api('app-release',{})).json();
  const valid=stableVersion.test(result.Latest);
  q('release-link').href=valid?releasePage+'/tag/v'+result.Latest:releasePage;
  if(result.State==='available'&&valid){
   offeredVersion=result.Latest;
   set('release-status','Налична версия: '+offeredVersion+' · Твоята: '+result.Current);
   download.hidden=false;
  }else if(result.State==='current')set('release-status','Няма по-нова версия. Твоята версия е '+result.Current+'.');
  else if(result.State==='no-asset')set('release-status','Има нова версия, но потвърден ZIP за Windows x64 още не е наличен.');
  else set('release-status','В GitHub още няма публикувана стабилна версия.');
 }catch(e){set('release-status',e.message.trim()||'Проверката не завърши.');}
 finally{check.disabled=false;}
};
q('release-download').onclick=async()=>{
 const check=q('release-check'), download=q('release-download');
 const version=offeredVersion;
 if(!stableVersion.test(version))return;
 check.disabled=download.disabled=true;
 q('release-install').hidden=true;
 set('release-status','Свалям ZIP от GitHub и проверявам SHA-256…');
 try{
  const r=await api('app-release-download?version='+encodeURIComponent(version),{});
  const url=URL.createObjectURL(await r.blob()), link=document.createElement('a');
  link.href=url;link.download='Device-Check-and-Update-'+version+'-windows-x64.zip';
  document.body.append(link);link.click();link.remove();setTimeout(()=>URL.revokeObjectURL(url),60000);
  set('release-status','Пакетът е проверен. Виж изтеглянията на браузъра.');
  q('release-install').hidden=false;
 }catch(e){set('release-status',e.message.trim()||'Свалянето не завърши.');}
 finally{check.disabled=download.disabled=false;}
};
