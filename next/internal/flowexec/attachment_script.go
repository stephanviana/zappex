package flowexec

const attachImageJS = `async (mediaId, imageURL, asStartFrame) => {
 const sleep=ms=>new Promise(resolve=>setTimeout(resolve,ms));
 const visible=e=>e&&e.getBoundingClientRect().width>0&&e.getBoundingClientRect().height>0;
 const label=e=>(e.getAttribute('aria-label')||e.textContent||'').trim();
 const buttons=name=>[...document.querySelectorAll('button,[role="button"]')].filter(visible).filter(e=>label(e)===name);
 const fail=message=>({ok:false,code:'flow_attach_unconfirmed',message});
 const canonical=raw=>{try{const url=new URL(raw);url.hash='';url.search='';url.pathname=url.pathname.replace(/=[a-zA-Z0-9_,=-]+$/,'');return url.origin+url.pathname}catch{return ''}};
 const triggers=buttons(asStartFrame?'Start':'Add ingredients to the prompt box');
 if(triggers.length!==1)return fail('Botão de anexo ausente ou ambíguo');
 triggers[0].click();let list;
 for(let i=0;i<100;i++){
  const lists=[...document.querySelectorAll('[role="listbox"]')].filter(visible).filter(e=>(e.getAttribute('aria-label')||'')==='Asset list');
  if(lists.length===1){list=lists[0];break}await sleep(100);
 }
 if(!list)return fail('Lista de ativos não confirmada');
 let card;
 for(let step=0;step<40;step++){
  const options=[...list.querySelectorAll('[role="option"]')].filter(visible);
  const matches=options.filter(option=>{
   const ids=[option.getAttribute('data-media-id'),...([...option.querySelectorAll('[data-media-id]')].map(e=>e.getAttribute('data-media-id')))].filter(Boolean);
   if(ids.length)return ids.every(id=>id===mediaId);
   return imageURL&&[...option.querySelectorAll('img')].some(img=>canonical(img.currentSrc||img.src)===canonical(imageURL));
  });
  if(matches.length>1)return fail('Identidade ambígua no seletor de imagens');
  if(matches.length===1){card=matches[0];break}
  const previous=list.scrollTop;list.scrollTop+=Math.max(200,list.clientHeight*.8);await sleep(200);
  if(list.scrollTop===previous)break;
 }
 if(!card)return fail('A imagem confirmada não está no seletor');
 card.click();await sleep(100);
 const add=buttons('Add to prompt');
 if(add.length>1)return fail('Confirmação de anexo ambígua');
 if(add.length===1)add[0].click();
 for(let i=0;i<100;i++){if(!list.isConnected||!visible(list))return {ok:true};await sleep(100)}
 return fail('O seletor não confirmou o anexo');
}`
