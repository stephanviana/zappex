package flowexec

const applySettingsJS = `async (mode, modelLabel, aspect, modelID) => {
 const sleep=ms=>new Promise(resolve=>setTimeout(resolve,ms));
 const visible=e=>e&&e.getBoundingClientRect().width>0&&e.getBoundingClientRect().height>0;
 const label=e=>{if(e.getAttribute('aria-label'))return e.getAttribute('aria-label').trim();const copy=e.cloneNode(true);copy.querySelectorAll('mat-icon,[aria-hidden="true"],svg').forEach(node=>node.remove());return(copy.textContent||'').trim().replace(/\s+/g,' ')};
 const find=(selector,name)=>[...document.querySelectorAll(selector)].filter(visible).filter(e=>label(e)===name);
 const unique=(selector,name)=>{const matches=find(selector,name);if(matches.length!==1)throw Error('Opção ausente ou ambígua: '+name);return matches[0]};
 const selected=e=>e.getAttribute('aria-checked')==='true'||e.getAttribute('aria-selected')==='true'||e.getAttribute('aria-pressed')==='true';
 const radio=async name=>{
  const choice=unique('[role="radio"]',name);if(!selected(choice))choice.click();
  for(let i=0;i<100;i++){if(selected(choice))return;await sleep(50)}throw Error('Configuração não confirmada: '+name);
 };
 let trigger;
 try {
  trigger=unique('button','Settings trigger');trigger.click();
  for(let i=0;i<100&&!find('[role="radio"]',mode==='image'?'Image':'Video').length;i++)await sleep(100);
  await radio(mode==='image'?'Image':'Video');
  if(mode==='video')await radio('Frames');
  const model=unique('button','Select model family');model.click();await sleep(200);
  const choices=[...document.querySelectorAll('[role="menuitem"]')].filter(visible).filter(e=>{
   const text=(e.textContent||'').trim().replace(/^[^A-Za-z]+/,'').replace(/\s+/g,' ');
   return text===modelLabel||text.startsWith(modelLabel+' Leaving ');
  });
  if(choices.length!==1)throw Error('Modelo registrado indisponível ou ambíguo');choices[0].click();await sleep(150);
  if(!model.textContent.includes(modelLabel))throw Error('Modelo selecionado não confirmado');
  if(find('[role="radio"]',aspect).length)await radio(aspect);
  else {
   const selectedAspect=find('button','Aspect ratio: '+aspect);
   if(selectedAspect.length!==1){
    const menus=[...document.querySelectorAll('button')].filter(visible).filter(e=>label(e).startsWith('Aspect ratio:'));
    if(menus.length!==1)throw Error('Proporção indisponível');menus[0].click();await sleep(150);
    const choices=[...document.querySelectorAll('[role="menuitemradio"]')].filter(visible).filter(e=>label(e)===aspect||label(e).startsWith(aspect+' '));
    if(choices.length!==1)throw Error('Proporção ambígua');choices[0].click();await sleep(100);
    if(find('button','Aspect ratio: '+aspect).length!==1)throw Error('Proporção não confirmada');
   }
  }
  if(mode==='video'&&(modelID.startsWith('abra_')||modelID.startsWith('macaron_'))){
   const duration=modelID.match(/_(\d+)s/);if(!duration)throw Error('Duração do take inválida');
   await radio(duration[1]+'s');await radio(modelID.endsWith('_360p')?'360p':'720p');
  }
  await radio('x1');
  const quotes=[...document.querySelectorAll('a')].filter(visible).filter(e=>/^\d[\d,]*\s+credits?$/i.test(label(e)));
  if(quotes.length!==1)throw Error('Cotação ausente ou ambígua');
  const creditText=label(quotes[0]);trigger.click();
  for(let i=0;i<50;i++){if(!find('[role="radio"]','Image').length&&!find('[role="radio"]','Video').length)return {ok:true,creditText};await sleep(100)}
  throw Error('Fechamento das configurações não confirmado');
 }catch(error){if(trigger&&find('[role="radio"]','Image').length)trigger.click();return {ok:false,code:'flow_setting_unconfirmed',message:error.message}}
}`
