// PaperROAD — PDF ↔ PPT 변환 화면 (v1.2, 확정 시안 'v1.2 새 기능')
//   PDF → PPT : pdf.js 로 쪽을 선명한 그림으로 그려 엔진에 보내면, 엔진이 '슬라이드 크기 = 쪽 크기'인 pptx 를 만들어요.
//   PPT → PDF : 엔진이 이 맥의 PowerPoint(먼저) · Keynote 에게 맡겨요 (Windows: PowerPoint · LibreOffice). 슬라이드 크기 그대로 PDF 한 쪽이 돼요.
// made by. Nevertheless_D
'use strict';

const OF = { tab: 'toppt', id: null, dims: null, quality: 'sharp', pages: '', notes: true, ppts: [], app: null, apps: null, job: null, jobKey: '' };

// 화질: 보통 = 가벼운 JPG, 선명 = PNG(추천), 아주 선명 = 인쇄용 PNG
const QUALITY = {
  normal: { dpi: 150, type: 'jpeg', label: '보통 (가볍게)' },
  sharp: { dpi: 220, type: 'png', label: '선명 (추천)' },
  print: { dpi: 300, type: 'png', label: '아주 선명 (인쇄용)' },
};

const APP_DESC = {
  powerpoint: 'PPT를 만든 프로그램이라 글꼴 · 줄 바꿈이 원본과 가장 똑같아요.',
  keynote: 'PowerPoint가 안 될 때 써요. 맑은 고딕처럼 맥에 없는 글꼴은 비슷한 글꼴로 바뀔 수 있어요.',
  libreoffice: '무료 프로그램이에요. 글꼴이나 모양이 조금 달라질 수 있어요.',
};

const KEYNOTE_URL = 'https://apps.apple.com/kr/app/keynote/id409183694?mt=12';
const LIBREOFFICE_URL = 'https://ko.libreoffice.org/download/download/';
// 프로그램이 없을 때 안내 (맥: PowerPoint · Keynote / Windows: PowerPoint · LibreOffice)
const NOAPP_TEXT = L.win
  ? 'PaperROAD는 이 PC의 PowerPoint나 LibreOffice에게 바꾸는 일을 맡겨요. 둘 다 없어서 지금은 바꿀 수 없어요. LibreOffice는 무료예요.'
  : 'PaperROAD는 이 맥의 PowerPoint나 Keynote에게 바꾸는 일을 맡겨요. 둘 다 없어서 지금은 바꿀 수 없어요. Keynote는 무료예요.';
const GET_URL = L.win ? LIBREOFFICE_URL : KEYNOTE_URL;
const GET_LABEL = L.win ? 'LibreOffice 무료로 받기' : 'App Store에서 Keynote 받기';

// ---------------------------------------------------------------- 크기 이름 (A4 세로 (21.0 × 29.7 cm) · 16:9 …)

function sizeName(wPt, hPt) {
  const cm = (v) => (v / 72 * 2.54).toFixed(1);
  const L = Math.max(wPt, hPt), Sm = Math.min(wPt, hPt);
  const near = (a, b) => Math.abs(a - b) < 3;
  const orient = wPt > hPt + 1 ? '가로' : hPt > wPt + 1 ? '세로' : '';
  let n = '';
  if (near(Sm, 595.28) && near(L, 841.89)) n = 'A4';
  else if (near(Sm, 612) && near(L, 792)) n = '레터';
  else if (near(Sm, 841.89) && near(L, 1190.55)) n = 'A3';
  else if (near(Sm, 419.53) && near(L, 595.28)) n = 'A5';
  else if (near(Sm, 515.91) && near(L, 728.5)) n = 'B5';
  else {
    const r = L / Sm;
    if (Math.abs(r - 16 / 9) < 0.01) n = '16:9';
    else if (Math.abs(r - 4 / 3) < 0.01) n = '4:3';
    else if (Math.abs(r - 16 / 10) < 0.01) n = '16:10';
    if (n) return `${n} (${cm(wPt)} × ${cm(hPt)} cm)`;
  }
  return `${n ? `${n}${orient ? ' ' + orient : ''} ` : ''}(${cm(wPt)} × ${cm(hPt)} cm)`;
}

// 엔진(pptx.go slideSize)과 같은 규칙: 한 변 1~56인치 안으로, 비율은 그대로
function slideSizePt(w, h) {
  const MIN = 72, MAX = 4032;
  let s = 1;
  if (Math.max(w, h) > MAX) s = MAX / Math.max(w, h);
  if (Math.min(w, h) * s < MIN) s = Math.min(MIN / Math.min(w, h), MAX / Math.max(w, h));
  return [Math.max(w * s, MIN), Math.max(h * s, MIN)];
}

// ---------------------------------------------------------------- 파일 넣기

function setOfficeItems(items) {
  const pdfs = items.filter((i) => i.kind === 'pdf');
  const ppts = items.filter((i) => i.kind === 'ppt');
  const imgs = items.length - pdfs.length - ppts.length;
  if (imgs) toast(`사진 ${imgs}장은 넣지 않았어요`, { sub: "사진은 '이미지 → PDF'에서 PDF로 만들 수 있어요" });
  if (pdfs.length) {
    if (pdfs.length > 1) toast(`${pdfs[0].name} 하나만 넣었어요`, { sub: 'PDF → PPT는 한 번에 PDF 하나씩 할 수 있어요' });
    OF.id = pdfs[0].id;
    OF.pages = '';
    OF.dims = null;
    loadDims(OF.id);
  }
  if (ppts.length) {
    if (OF.job && OF.job.state !== 'running') OF.job = null; // 새 파일을 넣으면 지난 결과 표시는 치워요
    for (const it of ppts) if (!OF.ppts.includes(it.id)) OF.ppts.push(it.id);
  }
  if (ppts.length && !pdfs.length) OF.tab = 'topdf';
  else if (pdfs.length && !ppts.length) OF.tab = 'toppt';
}

async function loadDims(id) {
  try {
    const doc = await pdfDoc(id);
    const n = Math.min(doc.numPages, 400);
    const dims = [];
    for (let p = 1; p <= n; p++) {
      const page = await doc.getPage(p);
      const vp = page.getViewport({ scale: 1, rotation: (page.rotate || 0) % 360 });
      dims.push([vp.width, vp.height]);
      if (OF.id !== id) return;
    }
    OF.dims = dims;
  } catch (e) {
    logClient('office dims: ' + (e && e.message));
    if (OF.id === id) OF.dims = [];
  }
  if (S.screen === 'office' && OF.id === id) render();
}

async function loadApps(fresh = true) {
  try {
    const r = await api('/api/topdf/apps' + (fresh ? '?fresh=1' : ''));
    OF.apps = r.apps || [];
  } catch (e) { OF.apps = OF.apps || []; }
  const ok = OF.apps.filter((a) => a.ok);
  if (!OF.app || !ok.some((a) => a.id === OF.app)) OF.app = ok.length ? ok[0].id : null;
  if (S.screen === 'office') render();
}

// ---------------------------------------------------------------- 화면

function officeTabs() {
  return `<div class="seg" role="tablist" aria-label="바꾸는 방향">
    <button type="button" role="tab" aria-selected="${OF.tab === 'toppt'}" data-act="of-tab" data-tab="toppt">PDF → PPT</button>
    <button type="button" role="tab" aria-selected="${OF.tab === 'topdf'}" data-act="of-tab" data-tab="topdf">PPT → PDF</button>
  </div>`;
}

function renderOffice() {
  const t = TASKS.office;
  const flow = OF.tab === 'toppt' ? `${fmt.pdf}→${fmt.ppt}` : `${fmt.ppt}→${fmt.pdf}`;
  const head = toolbar(t.title, flow, officeTabs());
  return OF.tab === 'toppt' ? head + renderToPpt() : head + renderToPdf();
}

function frameBox(w, h, max = [120, 150]) {
  const s = Math.min(max[0] / w, max[1] / h);
  return [Math.max(8, Math.round(w * s)), Math.max(8, Math.round(h * s))];
}

function renderToPpt() {
  const it = OF.id && S.files[OF.id];
  if (!it) {
    return `<div class="scroll"><div class="center" style="max-width: 760px">${emptyDrop('pdf', 'PPT로 바꿀 PDF를 넣어 주세요', '여기에 PDF를 끌어다 놓거나, 아래 버튼으로 골라요. 한 쪽이 슬라이드 한 장이 돼요.')}</div></div>
      ${footer('원본은 그대로 두고 새 파일로 저장해요')}`;
  }
  const d0 = OF.dims && OF.dims[0];
  const sizeTxt = d0 ? ` · ${sizeName(d0[0], d0[1])}` : '';
  const filebar = `<div class="filebar">
    <span class="doc">${thumbImg(it.id, 1, 0)}</span>
    <span class="nm"><b>${esc(it.name)}</b><span>${it.pages}쪽${esc(sizeTxt)} · ${fmtSize(it.size)}</span></span>
    <button type="button" class="btn sm" data-act="pick">다른 파일</button>
    <button type="button" class="btn sm" data-act="unload" title="목록에서 빼기 (원본 파일은 그대로예요)">${ICON.x}빼기</button>
  </div>`;
  let preview = '';
  if (d0) {
    const [sw, sh] = slideSizePt(d0[0], d0[1]);
    const [pw, ph] = frameBox(d0[0], d0[1]);
    const [fw, fh] = frameBox(sw, sh);
    const mixed = OF.dims.some((d) => Math.abs(d[0] / d[1] - d0[0] / d0[1]) > 0.01 || Math.abs(d[0] - d0[0]) > 2);
    const cm = (v) => (v / 72 * 2.54).toFixed(1);
    preview = `<section class="of-preview">
      <div class="of-pair" aria-hidden="true">
        <figure><span class="of-frame"><span class="pg" style="width: ${pw}px; height: ${ph}px">${thumbImg(it.id, 1, 0)}<span class="tag pdf">PDF</span></span></span><figcaption>PDF 1쪽</figcaption></figure>
        <span class="of-arrow"><svg width="40" height="20" viewBox="0 0 40 20"><path d="M2 10h32" stroke="currentColor" stroke-width="2.5" stroke-linecap="round"></path><path d="M28 4l7 6-7 6" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round"></path></svg></span>
        <figure><span class="of-frame"><span class="pg slide" style="width: ${fw}px; height: ${fh}px">${thumbImg(it.id, 1, 0)}<span class="tag ppt">PPT</span></span></span><figcaption>슬라이드 1장</figcaption></figure>
      </div>
      <div class="of-copy">
        <h2>한 쪽이 슬라이드 한 장 — 모양 그대로</h2>
        <p>슬라이드 크기를 PDF 쪽 크기와 똑같이 맞춰서, 늘어나거나 잘리지 않아요. 각 쪽은 슬라이드에 선명한 그림으로 들어가요.</p>
        <span class="okchip">${ICON.check.replace('stroke="#FFFFFF"', 'stroke="currentColor"').replace('width="14" height="14"', 'width="12" height="12"')}슬라이드 ${cm(sw)} × ${cm(sh)} cm · 원본과 같은 비율</span>
        ${mixed ? `<span class="okchip warn">쪽마다 크기가 달라요 · 첫 쪽 크기로 맞추고, 다른 쪽은 비율 그대로 가운데에 놓아요</span>` : ''}
        <p class="small">글자는 그림이라 바로 고칠 수는 없어요. 그 위에 글 상자를 더하는 건 돼요.${mixed ? '' : ' 쪽마다 크기가 다르면 첫 쪽 크기로 맞추고, 다른 쪽은 비율 그대로 가운데에 놓아요.'}</p>
      </div>
    </section>`;
  } else if (OF.dims === null) {
    preview = `<section class="of-preview"><span class="spinner" style="width: 18px; height: 18px"></span><span style="color: var(--muted); font-size: 14px">쪽 크기를 읽는 중…</span></section>`;
  }
  let n = it.pages, pageErr = '';
  try { n = parsePageList(OF.pages, it.pages).length; } catch (e) { pageErr = e.message; }
  const body = `${filebar}
    ${preview}
    <section class="card-box">
      <div class="row3" style="grid-template-columns: repeat(auto-fit, minmax(220px, 1fr))">
        <label class="field">화질<select class="select" data-field="of-quality">${Object.entries(QUALITY).sort((a, b) => (a[0] === 'sharp' ? -1 : b[0] === 'sharp' ? 1 : 0)).map(([k, q]) => `<option value="${k}"${OF.quality === k ? ' selected' : ''}>${q.label}</option>`).join('')}</select></label>
        <label class="field">페이지<input class="input" type="text" placeholder="비워 두면 전체" value="${esc(OF.pages)}" data-field="of-pages" spellcheck="false" autocomplete="off"></label>
      </div>
      <label class="checkrow"><input type="checkbox" data-field="of-notes"${OF.notes ? ' checked' : ''}><span class="t"><b>쪽 안의 글자를 발표자 노트에 넣기</b><span>글자를 복사해서 쓰고 싶을 때 편해요. 슬라이드 모양에는 영향이 없어요.</span></span></label>
      <div class="of-cta">
        <span class="sum" id="ofSum">${pageErr ? `<span style="color: var(--danger)">${esc(pageErr)}</span>` : `PDF ${n}쪽 → 슬라이드 ${n}장 · 파일 이름: ${esc(it.base)}.pptx`}</span>
        <button type="button" class="btn primary big" data-act="of-toppt" ${pageErr ? 'disabled' : ''}>PPT로 저장</button>
      </div>
    </section>`;
  return `<div class="scroll" data-drop="here"><div class="center">${body}</div></div>
    ${footer('원본은 그대로 두고 새 파일로 저장해요')}`;
}

function pptInfo(it) {
  if (it.pages && it.slideW && it.slideH) return `슬라이드 ${it.pages}장 · ${sizeName(it.slideW / 12700, it.slideH / 12700)}`;
  if (it.pages) return `슬라이드 ${it.pages}장`;
  if (it.ext === 'ppt' || it.ext === 'pps') return '옛 PPT 형식 · 슬라이드 수는 바꾼 뒤에 알 수 있어요';
  return fmtSize(it.size);
}

function renderToPdf() {
  const ids = OF.ppts.filter((id) => S.files[id]);
  OF.ppts = ids;
  if (!ids.length) {
    return `<div class="scroll"><div class="center" style="max-width: 760px">${emptyDrop('ppt', 'PDF로 바꿀 PPT를 넣어 주세요', '여기에 PPT 파일(pptx · ppt)을 끌어다 놓거나, 아래 버튼으로 골라요. 여러 개를 한꺼번에 넣어도 돼요.')}</div></div>
      ${footer('원본은 그대로 두고 새 파일로 저장해요')}`;
  }
  const job = OF.job;
  const running = job && job.state === 'running';
  const resById = {};
  if (job && job.results) for (const r of job.results) resById[r.id] = r;
  const rows = ids.map((id) => {
    const it = S.files[id];
    const r = resById[id];
    let right = `<button type="button" class="x" data-act="of-remove" data-id="${esc(id)}" aria-label="${esc(it.name)} 목록에서 빼기" title="목록에서 빼기 (원본 파일은 그대로예요)"${running ? ' disabled' : ''}>${ICON.x}</button>`;
    let info = `<span>${esc(pptInfo(it))}</span>`;
    if (r && r.status === 'working') right = `<span class="st"><span class="mini"><i></i></span>바꾸는 중…</span>`;
    else if (r && r.status === 'wait' && running) right = `<span class="st">기다리는 중</span>`;
    else if (r && r.status === 'done') {
      right = `<span class="st done"><svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M5 12l5 5 9-10"></path></svg>다 됐어요<button type="button" class="btn sm" data-act="reveal" data-path="${esc(r.path)}">${L.finder}</button></span>`;
      info = `<span>${esc(r.out)} · ${r.pages}쪽 · ${esc(r.app)}로 바꿈</span>`;
    } else if (r && r.status === 'error') {
      right = `<span class="st error">못 바꿨어요</span>${right}`;
      info = `<span class="err">${esc(r.error)}${r.hint ? ` — ${esc(r.hint)}` : ''}</span>`;
    }
    return `<div class="pptrow">${ICON.pptdoc}<span class="nm"><b title="${esc(it.name)}">${esc(it.name)}</b>${info}</span>${right}</div>`;
  }).join('');

  const apps = OF.apps;
  let appsBox;
  if (apps === null) {
    appsBox = `<section class="card-box" style="gap: 14px"><span style="display: flex; align-items: center; gap: 10px; color: var(--muted); font-size: 14px"><span class="spinner" style="width: 16px; height: 16px"></span>이 ${L.pc}에 있는 프로그램을 찾는 중…</span></section>`;
  } else if (!apps.some((a) => a.ok)) {
    appsBox = `<section class="card-box" style="gap: 12px">
      <h2 style="margin: 0; font-size: 15px; font-weight: 600">PPT를 PDF로 바꿀 프로그램이 필요해요</h2>
      <p class="notebox">${NOAPP_TEXT}</p>
      <div class="right" style="gap: 10px"><button type="button" class="btn" data-act="of-apps">다시 찾기</button><a class="btn primary" href="${GET_URL}" target="_blank" rel="noopener">${GET_LABEL}</a></div>
    </section>`;
  } else {
    const cur = apps.find((a) => a.id === OF.app) || apps.find((a) => a.ok);
    appsBox = `<section class="card-box" style="gap: 14px">
      <div style="display: flex; flex-direction: column; gap: 4px"><h2 style="margin: 0; font-size: 15px; font-weight: 600">어떤 프로그램으로 바꿀까요?</h2><span style="font-size: 13px; color: var(--muted)">이 ${L.pc}에 있는 프로그램이 슬라이드를 그대로 PDF로 옮겨 줘요. 인터넷에 올리지 않아요.</span></div>
      <div class="apps" role="radiogroup" aria-label="바꾸는 프로그램">${apps.map((a) => `<button type="button" class="option" role="radio" aria-checked="${a.id === (cur && cur.id)}" data-act="of-app" data-app="${a.id}"${a.ok && !running ? '' : ' disabled'}>
          <span class="radio" aria-hidden="true"></span>
          <span class="ot"><b>${esc(a.name)}${a.id === 'powerpoint' ? '<span class="rec">추천</span>' : ''}</b><span>${esc(APP_DESC[a.id] || '')}</span><span class="have${a.ok ? '' : ' no'}">${a.ok ? `● 이 ${L.pc}에 있어요` : `이 ${L.pc}에 없어요`}</span></span>
        </button>`).join('')}</div>
      <p class="notebox">${cur.id === 'libreoffice'
        ? 'LibreOffice가 화면 없이 뒤에서 바꿔요.'
        : L.win ? 'PowerPoint가 화면 없이 뒤에서 바꿔요. 바꾸는 동안에는 PowerPoint를 쓰지 말아 주세요.'
        : `처음 한 번은 맥이 <b>‘PaperROAD이(가) ${esc(cur.name)}을(를) 제어하려고 합니다’</b>라고 물어봐요 → <b>허용</b>을 눌러 주세요.${cur.id === 'powerpoint' ? ' PowerPoint가 파일 접근을 물어보면 <b>접근 허용</b>을 눌러요.' : ''}`} 고른 프로그램으로 안 되면 이 ${L.pc}의 다른 프로그램으로 한 번 더 해 봐요.</p>
    </section>`;
  }

  let cta;
  if (running) {
    const curApp = job.app || (apps && (apps.find((a) => a.id === OF.app) || {}).name) || '프로그램';
    cta = `<div class="workbox">
      <span class="spinner" style="width: 18px; height: 18px" aria-hidden="true"></span>
      <span class="t"><b>${job.total}개 중 ${Math.min(job.index + 1, job.total)}번째 파일을 바꾸는 중…</b><span>${esc(curApp)}가 뒤에서 잠깐 열렸다가 닫혀요. 그동안 ${esc(curApp)} 창은 건드리지 말아 주세요.</span></span>
      <button type="button" class="btn" data-act="of-cancel">멈추기</button>
    </div>`;
  } else {
    const names = ids.map((id) => S.files[id].base + '.pdf');
    const shown = names.slice(0, 3).join(', ') + (names.length > 3 ? ` 외 ${names.length - 3}개` : '');
    const can = apps && apps.some((a) => a.ok);
    cta = `<div class="of-cta" style="border-top: none; padding-top: 0">
      <span class="sum">슬라이드 크기 그대로 PDF 한 쪽이 돼요 · ${esc(shown)}</span>
      <button type="button" class="btn primary big" data-act="of-topdf" ${can ? '' : 'disabled'}>${ids.length > 1 ? `PDF ${ids.length}개로 저장` : 'PDF로 저장'}</button>
    </div>`;
  }
  const body = `<div style="display: flex; flex-wrap: wrap; align-items: center; gap: 10px">
      <h2 style="margin: 0; flex: 1; font-size: 15px; font-weight: 600">넣은 파일 ${ids.length}개</h2>
      ${!running && ids.length > 1 ? '<button type="button" class="btn ghost sm" data-act="clear-all" title="넣은 PPT를 모두 목록에서 빼요 (원본 파일은 그대로예요)">모두 빼기</button>' : ''}
      <button type="button" class="btn sm" data-act="pick"${running ? ' disabled' : ''}>${ICON.plus}파일 추가</button>
    </div>
    <div class="pptlist">${rows}</div>
    ${appsBox}
    ${cta}`;
  return `<div class="scroll" data-drop="here"><div class="center">${body}</div></div>
    ${footer('원본은 그대로 두고 새 파일로 저장해요')}`;
}

// ---------------------------------------------------------------- PDF → PPT 저장

// 한 쪽을 슬라이드용 그림으로 (쪽 크기 pt 도 함께) — 글자는 노트용으로
async function renderSlidePage(id, p, q, wantText) {
  const doc = await pdfDoc(id);
  const page = await doc.getPage(p);
  const rot = (page.rotate || 0) % 360;
  const vp1 = page.getViewport({ scale: 1, rotation: rot });
  let scale = q.dpi / 72;
  const MAXSIDE = 8000, MAXAREA = 40e6;
  if (Math.max(vp1.width, vp1.height) * scale > MAXSIDE) scale = MAXSIDE / Math.max(vp1.width, vp1.height);
  if (vp1.width * vp1.height * scale * scale > MAXAREA) scale = Math.sqrt(MAXAREA / (vp1.width * vp1.height));
  const vp = page.getViewport({ scale, rotation: rot });
  const canvas = document.createElement('canvas');
  canvas.width = Math.max(1, Math.round(vp.width));
  canvas.height = Math.max(1, Math.round(vp.height));
  const ctx = canvas.getContext('2d');
  ctx.fillStyle = '#FFFFFF';
  ctx.fillRect(0, 0, canvas.width, canvas.height);
  await page.render({ canvasContext: ctx, viewport: vp, intent: 'print' }).promise;
  const blob = await new Promise((res) => canvas.toBlob(res, q.type === 'png' ? 'image/png' : 'image/jpeg', 0.92));
  canvas.width = canvas.height = 0;
  let text = '';
  if (wantText) {
    try {
      const tc = await page.getTextContent();
      let line = '';
      const lines = [];
      for (const item of tc.items) {
        if (typeof item.str !== 'string') continue;
        line += item.str;
        if (item.hasEOL) { lines.push(line); line = ''; }
      }
      if (line) lines.push(line);
      text = lines.map((l) => l.replace(/\s+$/, '')).join('\n').replace(/\n{3,}/g, '\n\n').trim();
    } catch (e) { /* 글자가 없는 쪽 */ }
  }
  page.cleanup();
  if (!blob) throw new Error('쪽을 그림으로 그리지 못했어요');
  return { blob, w: vp1.width, h: vp1.height, text };
}

async function officeToPpt() {
  const it = S.files[OF.id];
  if (!it) return;
  let pages;
  try { pages = parsePageList(OF.pages, it.pages); } catch (e) { return toastErr(e); }
  const dir = await askDir(it);
  if (dir === null) return;
  const q = QUALITY[OF.quality] || QUALITY.sharp;
  const b = busy(`슬라이드 ${pages.length}장을 만드는 중…`);
  let job = null, canceled = false;
  b.cancelable(() => { canceled = true; });
  try {
    job = (await api('/api/toppt/begin', { id: it.id, count: pages.length, notes: OF.notes, dir })).job;
    for (let i = 0; i < pages.length; i++) {
      if (canceled) break;
      const p = pages[i];
      b.set(`${p}쪽을 슬라이드로 바꾸는 중… (${i + 1}/${pages.length})`, i / pages.length);
      const r = await renderSlidePage(it.id, p, q, OF.notes);
      await api(`/api/toppt/put?job=${job}&p=${p}&w=${r.w.toFixed(3)}&h=${r.h.toFixed(3)}`, r.blob);
      if (OF.notes && r.text) await api('/api/toppt/note', { job, p, text: r.text });
    }
    if (canceled) {
      await api('/api/toppt/end', { job, cancel: true });
      toast('그만했어요. 만들던 PPT는 지웠어요');
      return;
    }
    b.set('PPT 파일로 묶는 중…', 1);
    savedToast(await api('/api/toppt/end', { job }));
  } catch (e) {
    if (job) api('/api/toppt/end', { job, cancel: true }).catch(() => {});
    toastErr(e);
  } finally {
    b.done();
  }
}

// ---------------------------------------------------------------- PPT → PDF 저장

function noAppModal() {
  const m = modal(`<div class="noapp" role="dialog" aria-modal="true" aria-label="PPT를 PDF로 바꿀 프로그램이 없어요">
    ${ICON.pptdoc}
    <h2>PPT를 PDF로 바꿀 프로그램이 필요해요</h2>
    <p>${NOAPP_TEXT}</p>
    <div class="right"><button type="button" class="btn ghost" data-close>닫기</button><a class="btn primary" href="${GET_URL}" target="_blank" rel="noopener" data-close>${GET_LABEL}</a></div>
    <span class="by">made by. Nevertheless_D</span>
  </div>`);
  m.el.addEventListener('click', (e) => { if (e.target.closest('[data-close]')) setTimeout(m.close, 0); });
}

async function officeToPdf() {
  const ids = OF.ppts.filter((id) => S.files[id]);
  if (!ids.length) return;
  if (!OF.apps) await loadApps(true);
  if (!OF.apps.some((a) => a.ok)) return noAppModal();
  const dir = await askDir(S.files[ids[0]]);
  if (dir === null) return;
  try {
    const r = await api('/api/topdf/start', { ids, app: OF.app, dir });
    OF.job = { job: r.job, state: 'running', index: 0, total: ids.length, app: '', results: ids.map((id) => ({ id, status: 'wait' })) };
    OF.jobKey = '';
    render();
    pollToPdf();
  } catch (e) { toastErr(e); }
}

function pollToPdf() {
  clearTimeout(pollToPdf.t);
  pollToPdf.t = setTimeout(async () => {
    if (!OF.job) return;
    try {
      const j = await api('/api/topdf/status?job=' + encodeURIComponent(OF.job.job), undefined, { noRetry: true });
      OF.job = j;
    } catch (e) {
      if (e.status === 404) { OF.job = null; render(); return; }
    }
    const key = JSON.stringify(OF.job);
    if (key !== OF.jobKey) {
      OF.jobKey = key;
      if (S.screen === 'office' && OF.tab === 'topdf') render();
    }
    if (OF.job.state === 'running') pollToPdf();
    else toPdfDone(OF.job);
  }, 600);
}

function toPdfDone(j) {
  const ok = j.results.filter((r) => r.ok);
  const bad = j.results.filter((r) => !r.ok);
  $('#toasts').replaceChildren();
  if (j.state === 'canceled') {
    toast(ok.length ? `멈췄어요 · ${ok.length}개는 저장했어요` : '멈췄어요', ok.length ? { action: { label: L.finder, run: () => reveal(ok[0].path) } } : {});
  } else if (!bad.length) {
    toast(ok.length === 1 ? `저장했어요 · ${ok[0].out}` : `저장했어요 · PDF ${ok.length}개`, {
      sub: `${ok[0].dir} 폴더 · ${ok[0].app}로 바꿈`, action: { label: L.finder, run: () => reveal(ok[0].path) }, ms: 9000,
    });
  } else {
    toast(`${bad[0].name}: ${bad[0].error}`, { error: true, sub: bad[0].hint || (ok.length ? `나머지 ${ok.length}개는 저장했어요` : ''), ms: 12000 });
  }
  loadRecent();
}

// ---------------------------------------------------------------- 누르기 · 입력

function officeRemove(id) {
  const before = OF.ppts.slice();
  const it = S.files[id];
  OF.ppts = OF.ppts.filter((x) => x !== id);
  if (OF.job && OF.job.state !== 'running') OF.job = null;
  render();
  removedToast(`${it ? it.name : '파일'} · 목록에서 뺐어요`, () => { if (S.screen === 'office') { OF.ppts = before; render(); } });
}

function officeClear() {
  const before = OF.ppts.slice();
  if (!before.length) return;
  OF.ppts = [];
  if (OF.job && OF.job.state !== 'running') OF.job = null;
  render();
  removedToast(`PPT ${before.length}개를 모두 목록에서 뺐어요`, () => { if (S.screen === 'office') { OF.ppts = before; render(); } });
}

function officeUnload() {
  if (!OF.id) return;
  const prev = { id: OF.id, dims: OF.dims, pages: OF.pages };
  const name = S.files[OF.id] ? S.files[OF.id].name : '파일';
  OF.id = null; OF.dims = null; OF.pages = '';
  render();
  removedToast(`${name} · 목록에서 뺐어요`, () => { if (S.screen === 'office' && !OF.id) { Object.assign(OF, prev); render(); } });
}

view.addEventListener('click', (e) => {
  if (S.screen !== 'office') return;
  const b = e.target.closest('[data-act]');
  if (!b || b.disabled) return;
  switch (b.dataset.act) {
    case 'of-tab': OF.tab = b.dataset.tab; render(); if (OF.tab === 'topdf' && !OF.apps) loadApps(true); break;
    case 'of-app': OF.app = b.dataset.app; render(); break;
    case 'of-apps': OF.apps = null; render(); loadApps(true); break;
    case 'of-remove': officeRemove(b.dataset.id); break;
    case 'of-toppt': officeToPpt(); break;
    case 'of-topdf': officeToPdf(); break;
    case 'of-cancel': if (OF.job) { b.disabled = true; api('/api/topdf/cancel', { job: OF.job.job }).catch(toastErr); } break;
  }
});

view.addEventListener('input', (e) => {
  if (S.screen !== 'office') return;
  if (e.target.dataset.field === 'of-pages') {
    OF.pages = e.target.value;
    const it = S.files[OF.id];
    const sum = $('#ofSum'), btn = view.querySelector('[data-act="of-toppt"]');
    if (!it || !sum) return;
    try {
      const n = parsePageList(OF.pages, it.pages).length;
      sum.textContent = `PDF ${n}쪽 → 슬라이드 ${n}장 · 파일 이름: ${it.base}.pptx`;
      btn && (btn.disabled = false);
    } catch (err) {
      sum.innerHTML = `<span style="color: var(--danger)">${esc(err.message)}</span>`;
      btn && (btn.disabled = true);
    }
  }
});

view.addEventListener('change', (e) => {
  if (S.screen !== 'office') return;
  const f = e.target.dataset.field;
  if (f === 'of-quality') OF.quality = e.target.value;
  else if (f === 'of-notes') OF.notes = e.target.checked;
});

Object.assign(PR, { OF, renderOffice, setOfficeItems, loadApps, officeClear, officeUnload, officeToPpt, officeToPdf, sizeName, slideSizePt });
