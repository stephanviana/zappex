import { chromium } from 'playwright-core';
import { Buffer } from 'node:buffer';
import { resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const imageURL = 'https://flow-content.google/image/frame';

// Every request is intercepted. This fixture cannot reach a real Flow service.
export async function startFlowFixture(profile, project, options = {}) {
  const submissions = [];
  const videoURL = 'https://flow-content.google/video/clip';
  const image = (id) => {
    const detail = Array(14).fill(null);
    detail[13] = `https://flow-content.google/image/${id}`;
    return [
      id,
      project,
      `op-${id}`,
      null,
      null,
      [],
      [detail, null, [720, 1280]],
    ];
  };
  const arm = Array(9).fill(null);
  arm[8] = videoURL;
  const video = [
    'video-operation',
    project,
    'video-file',
    null,
    null,
    [],
    null,
    [arm],
  ];
  const family = (name, id) => [name, [[id]], true, id];
  const config = [
    null,
    null,
    null,
    null,
    [family('Veo 3.1 Lite', 'veo_3_1_i2v_lite')],
    [family('Nano Banana 3', 'BELUGA_THINKING_MED')],
  ];
  const mp4 = Buffer.from([
    0, 0, 0, 24, 102, 116, 121, 112, 105, 115, 111, 109, 0, 0, 0, 0, 105, 115,
    111, 109, 109, 112, 52, 50,
  ]);
  const envelope = (id, payload) =>
    `)]}'\n${JSON.stringify([['wrb.fr', id, JSON.stringify(payload)]])}\n`;
  const context = await chromium.launchPersistentContext(profile, {
    headless: true,
    args: ['--remote-debugging-port=0'],
    serviceWorkers: 'block',
    ...options,
  });
  await context.route('**/*', async (route) => {
    const url = new URL(route.request().url());
    if (url.origin === 'https://flow-content.google') {
      await route.fulfill({
        contentType: url.pathname.startsWith('/video/')
          ? 'video/mp4'
          : 'image/png',
        headers: {
          'access-control-allow-origin': 'https://flow.google.com',
          'access-control-allow-credentials': 'true',
        },
        body: url.pathname.startsWith('/video/')
          ? mp4
          : Buffer.from(
              'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jRZkAAAAASUVORK5CYII=',
              'base64',
            ),
      });
      return;
    }
    if (url.origin !== 'https://flow.google.com') return route.abort();
    if (url.pathname.endsWith('/batchexecute')) {
      const rpc = url.searchParams.get('rpcids');
      if (
        route.request().postData() === 'synthetic' &&
        ['ogiZ0b', 'eb1hJf'].includes(rpc)
      )
        submissions.push({ rpc, at: Date.now() });
      const payload =
        rpc === 'HTrJv'
          ? [config]
          : rpc === 'maseQ'
            ? [['reference']]
            : rpc === 'ogiZ0b'
              ? [image('frame')]
              : rpc === 'eb1hJf' || rpc === 'jwpduf'
                ? [video]
                : [
                    null,
                    [],
                    [
                      ...Array.from({ length: 70 }, (_, index) =>
                        image(`earlier-${index}`),
                      ),
                      image('reference'),
                      image('frame'),
                      video,
                    ],
                  ];
      await route.fulfill({
        contentType: 'application/json',
        body: envelope(rpc, payload),
      });
      return;
    }
    if (route.request().isNavigationRequest())
      await route.fulfill({
        contentType: 'text/html',
        body: pageHTML(project),
      });
    else await route.abort();
  });
  const page = context.pages()[0];
  await page.goto(`https://flow.google.com/project/${project}?hl=en`);
  return { context, page, submissions };
}

if (
  process.argv[1] &&
  resolve(process.argv[1]) === fileURLToPath(import.meta.url)
) {
  const [profile, project] = process.argv.slice(2);
  const { context } = await startFlowFixture(profile, project);
  console.log(JSON.stringify({ ready: true }));
  process.once(
    'SIGTERM',
    () => void context.close().finally(() => process.exit(0)),
  );
  process.once(
    'SIGINT',
    () => void context.close().finally(() => process.exit(0)),
  );
}

function pageHTML(projectID) {
  return `<!doctype html><html lang="en"><body><style>button,[role=radio],[role=menuitem],[role=option]{display:inline-block;padding:12px} [hidden]{display:none!important}</style>
<script>
window.WIZ_global_data={SNlM0e:'synthetic-token',cfb2h:'fixture',FdrFJe:'fixture'};
window.calls=[];window.mode='image';
async function rpc(id){calls.push(id);return fetch('/_/AiSandboxAngularFrontend/data/batchexecute?rpcids='+id,{method:'POST',body:'synthetic'})}
function radio(e){for(const r of document.querySelectorAll('[role=radio][data-group="'+e.dataset.group+'"]'))r.setAttribute('aria-checked','false');e.setAttribute('aria-checked','true');if(e.dataset.group==='mode')window.mode=e.textContent}
function picker(){document.getElementById('assets').hidden=false}
function settings(){const s=document.getElementById('settings');s.hidden=!s.hidden;document.getElementById('quote').textContent=mode==='image'?'0 credits':'10 credits'}
function submit(){rpc(mode==='image'?'ogiZ0b':'eb1hJf');document.querySelector('textarea').value=''}
</script>
<div class="page-container"></div><textarea aria-label="Prompt"></textarea>
<button aria-label="Settings trigger" onclick="settings()">Settings</button>
<div id="settings" hidden>
<span role="radio" data-group="mode" aria-checked="true" onclick="radio(this)">Image</span>
<span role="radio" data-group="mode" aria-checked="false" onclick="radio(this);document.getElementById('quote').textContent='10 credits'">Video</span>
<span role="radio" data-group="frames" aria-checked="true">Frames</span>
<button aria-label="Select model family" onclick="document.getElementById('models').hidden=false">Nano Banana 3 Veo 3.1 Lite</button>
<div id="models" hidden><span role="menuitem" onclick="this.parentElement.hidden=true">Nano Banana 3</span><span role="menuitem" onclick="this.parentElement.hidden=true">Veo 3.1 Lite</span></div>
<span role="radio" aria-checked="true">9:16</span><span role="radio" aria-checked="true">x1</span><a id="quote">0 credits</a></div>
<button aria-label="Add media menu" onclick="document.getElementById('upload').hidden=false">Add</button>
<button id="upload" role="menuitem" hidden onclick="document.getElementById('file').click();this.hidden=true">Upload</button>
<input id="file" type="file" hidden onchange="rpc('maseQ')">
<button onclick="picker()">Add ingredients to the prompt box</button><button onclick="picker()">Start</button>
<div id="assets" role="listbox" aria-label="Asset list" hidden><div role="option" data-media-id="reference" onclick="this.parentElement.hidden=true"><img src="https://flow-content.google/image/reference">Duplicated title</div><div role="option" data-media-id="frame" onclick="this.parentElement.hidden=true"><img src="${imageURL}">Duplicated title</div></div>
<button onclick="submit()">Start generation</button><small>${projectID}</small></body></html>`;
}
