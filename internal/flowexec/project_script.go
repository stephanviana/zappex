package flowexec

const prepareProjectJS = `(async()=>{
 const sleep=ms=>new Promise(resolve=>setTimeout(resolve,ms));
 const visible=e=>e&&e.getBoundingClientRect().width>0&&e.getBoundingClientRect().height>0;
 const label=e=>{if(e.getAttribute('aria-label'))return e.getAttribute('aria-label').trim();const clone=e.cloneNode(true);clone.querySelectorAll('mat-icon,svg,[aria-hidden="true"]').forEach(node=>node.remove());return(clone.textContent||'').trim()};
 const find=(selector,pattern)=>[...document.querySelectorAll(selector)].filter(visible).filter(e=>pattern.test(label(e)));
 const hittable=e=>{const r=e.getBoundingClientRect();return document.elementFromPoint(r.x+r.width/2,r.y+r.height/2)?.closest('button,a,[role="button"],[role="tab"]')===e};
 const deadline=Date.now()+30000;
 while(Date.now()<deadline){
  if(location.origin!=='https://flow.google.com'||location.pathname!=='/')return {ready:false};
  const tours=find('flow-home-walkthrough-card button',/^(Skip|Pular)$/i);
  if(tours.length>1)return {ready:false};if(tours.length===1){tours[0].click();await sleep(200);continue}
  const creates=find('button,a,[role="button"]',/^(?:add\s*|\+\s*)?(?:New project|Novo projeto)$/i);
  if(creates.length>1)return {ready:false};
  if(creates.length===1){
   const button=creates[0];button.scrollIntoView({block:'center'});
   if(!button.disabled&&hittable(button)){const r=button.getBoundingClientRect();return {ready:true,x:r.x+r.width/2,y:r.y+r.height/2}}
  }else{
   const tabs=find('[role="tab"]',/^(Projects|Projetos)$/i);
   if(tabs.length>1)return {ready:false};
   if(tabs.length===1&&tabs[0].getAttribute('aria-selected')!=='true'&&hittable(tabs[0]))tabs[0].click();
  }
  await sleep(100);
 }
 return {ready:false};
})()`
