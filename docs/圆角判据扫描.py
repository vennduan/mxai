"""圆角判据扫描（批 9 定稿口径，可直接复核）。

用法:  python docs/圆角判据扫描.py <run-name>
前提:  本地起一个带 release,fullstack 构建的二进制监听 127.0.0.1:18080，
       并在 $MXAI_SCAN_ROOT（默认 <系统临时目录>/mxai-run）放
       user_token.txt / user4_token.txt（登录 token）与 dujiao-api-*.exe。
       仓库路径默认取脚本上一级目录（MXAI_REPO 可覆盖），二进制名用
       PROBE_BIN 覆盖。换人换机器不用改代码。
输出:  shots/bPage9/<run-name>.json，含 commit / dirty / bin / bin_md5 / injected / units。

两条判据（同一份 DOM 快照上同时算旧口径与新口径，便于逐格对差异）:

  A 行内混排：两个水平相邻、圆角不同的控件是否同行。
    旧口径 = 中心 y 相等（abs(cy1-cy2) <= 0.45*min(h)），漏判不同高度的同行控件。
    新口径 = CT 交叉区间：(A.top <= B.cy <= A.bot) 或 (B.top <= A.cy <= B.bot)。
    批 9 数据上 CT 与「垂直重叠 >= 0.5*min(h) 且 top 差 <= max(h)」两法等价，
    本脚本按 CT 实现；换数据集后若两者分歧，以 CT 为准并记录分歧。

  C 组内一致性：同一族（identity）的控件圆角是否唯一。
    新口径 = 按 region 作用域分组、border-transparent 成员计入、无可见表面者退出 C
             并单列 other-surface 待分类。identityOld 是冻结的历史快照函数，
             改动 identity 不会影响旧值，旧→新差异表才有意义。

口径纪律（踩过的坑，勿重犯）:
  * 组必须报实例数——空组和一致组在报告里长得一样。
  * 判档位只能读 computed style，不能读 class 名：classic 的 status-alert 是
    <Alert> 原语，class 写 rounded-lg，被 style.css:455 的全局降级压到 6px。
  * 原生元素删掉 rounded-* 会回落到 components 层的 .mx-action（6px），不回落到原语。
  * identity 里用到的属性必须在记录对象上采过（predicate 读 e.role 而记录无该字段
    会导致族恒空、C=0 假绿）。
  * 需要交互才出现的族（status-alert）单独建 unit，否则族空、C=0 无意义。
"""
# 原脚本说明（保留）：判据在 OLD / NEW 两套口径下于同一份 DOM 快照上同时计算，
# 差异表因此不会被两次抓取的抖动污染。region 取值顺序 role -> 标签名 ->
# 全宽祖先 -> overlay -> none。仅读运行时，不写应用文件。
import hashlib, json, os, subprocess, sys, tempfile, time
from playwright.sync_api import sync_playwright

ROOT = os.environ.get('MXAI_SCAN_ROOT') or os.path.join(tempfile.gettempdir(), 'mxai-run')
OUT = os.path.join(ROOT, 'shots', 'bPage9')
os.makedirs(OUT, exist_ok=True)
BASE = 'http://127.0.0.1:18080'
RUN = sys.argv[1] if len(sys.argv) > 1 else 'final1'
TAU = 24
MIN_ELS = 15
REPO = os.environ.get('MXAI_REPO') or os.path.abspath(os.path.join(os.path.dirname(__file__), '..'))
BIN_NAME = os.environ.get('PROBE_BIN')
if BIN_NAME:
    BIN = os.path.join(ROOT, BIN_NAME)
else:
    # 默认取 SCAN_ROOT 下最新的二进制，避免把某一次构建的文件名写死。
    _exes = sorted((os.path.join(ROOT, f) for f in os.listdir(ROOT) if f.endswith('.exe')),
                   key=os.path.getmtime)
    BIN = _exes[-1] if _exes else os.path.join(ROOT, 'dujiao-api.exe')

def _git(*a):
    try:
        return subprocess.run(['git','-C',REPO,*a],capture_output=True,text=True,timeout=20).stdout.strip()
    except Exception:
        return ''
TOK  = open(f'{ROOT}/user_token.txt').read().strip()
TOK4 = open(f'{ROOT}/user4_token.txt').read().strip()

ANON=['/','/products','/categories/demo-card','/products/netflix-1m','/cart','/blog',
      '/blog/site-notice','/notice','/about','/terms','/privacy','/guest/orders',
      '/auth/login','/auth/register','/auth/forgot']
AUTHED=['/me','/me/profile','/me/security','/me/orders','/me/wallet','/me/gift-cards',
        '/me/api','/me/affiliate','/orders/ORD202612070001',
        '/recharge-orders/RC202612070001','/checkout']
RESELLER=['/reseller','/reseller/apply','/reseller/domains','/reseller/site',
          '/reseller/products','/reseller/orders','/reseller/finance',
          '/reseller/ledger','/reseller/withdraws']

SCAN = r"""([tau]) => {
  const vis = e => e.offsetParent !== null;
  const norm = r => { const f = parseFloat(r); return (isFinite(f) && f > 1000) ? 'FULL' : r; };
  // div is included ONLY so the product-notice family (a bordered info block)
  // can be measured; every other group keys off interactive tags, and divs are
  // excluded again below unless they carry a notice signature.
  const SEL = 'button, input, textarea, [role=combobox], a, div, span';
  const KNOWN = ['rgb','rgba','hsl','hsla','hwb','lab','lch','oklab','oklch','color'];
  const parseA = c => {
    if (!c) return null;
    if (c === 'transparent') return 0;
    const m = c.match(/^([a-z]+)\(([^)]*)\)$/i);
    if (!m) return null;
    const fn = m[1].toLowerCase(), body = m[2];
    if (KNOWN.indexOf(fn) < 0) return null;
    let a = 1;
    if (body.indexOf('/') >= 0) {
      const t = body.split('/').pop().trim();
      a = t.endsWith('%') ? parseFloat(t)/100 : parseFloat(t);
    } else if (fn === 'rgba' || fn === 'hsla') {
      const p = body.split(',').map(x=>parseFloat(x.trim())); a = p.length>3?p[3]:1;
    }
    return isFinite(a) ? a : null;
  };
  const ROLES = ['banner','navigation','main','complementary','contentinfo'];
  const TAGS  = ['header','nav','main','aside','footer'];
  const vw = window.innerWidth;

  const regionOf = e => {
    let p = e.parentElement, overlaySeen = null;
    while (p) {
      const role = (p.getAttribute && p.getAttribute('role')) || '';
      if (ROLES.indexOf(role) >= 0) return 'role:' + role;
      const t = p.tagName.toLowerCase();
      if (TAGS.indexOf(t) >= 0) return 'tag:' + t;
      const pos = getComputedStyle(p).position;
      if (pos === 'fixed' || pos === 'absolute') overlaySeen = overlaySeen || p;
      if (p.parentElement === document.body || !p.parentElement) {
        if (overlaySeen) return 'overlay';
        // nearest ancestor spanning ~full width, else 'none'
        let q = e.parentElement;
        while (q && q !== document.body) {
          const r = q.getBoundingClientRect();
          if (r.width >= vw * 0.95 && q.parentElement === document.body)
            return 'width:' + q.tagName.toLowerCase();
          q = q.parentElement;
        }
        return 'none';
      }
      p = p.parentElement;
    }
    return overlaySeen ? 'overlay' : 'none';
  };

  // Only the two div families are allowed in; every other div/span is dropped
  // so unrelated boxes never enter the element set.
  const noticeSig = e => {
    const tag = e.tagName.toLowerCase();
    const t = (e.className||'').toString().split(/\s+/);
    if (tag === 'div') {
      const border = t.some(x=>/^border-(success|warning|info|danger)/.test(x));
      const blockLike = t.includes('mb-8')||t.includes('mb-[18px]')||t.includes('my-3.5')||t.includes('mt-4');
      // classic's status-alert is the <Alert> primitive: role="alert" with a
      // cva `rounded-lg border` and a border-warning/40 override, but NO
      // margin utility — so a margin-based filter drops the element entirely
      // and the family reads as vault-only.
      const alertPrim = e.getAttribute('role')==='alert'
        && t.some(x=>/^border-(warning|destructive)/.test(x));
      return (border && blockLike) || alertPrim;
    }
    if (tag === 'span') {
      return t.includes('inline-flex') && t.includes('font-mono')
          && t.some(x=>/^border-(info|success)/.test(x));
    }
    return false;
  };
  const els = [...document.querySelectorAll(SEL)].filter(vis)
    .filter(e => !['checkbox','radio','hidden','file'].includes(e.type))
    .filter(e => !['div','span'].includes(e.tagName.toLowerCase()) || noticeSig(e))
    .map(e => {
      const cs = getComputedStyle(e), r = e.getBoundingClientRect();
      const bgA = parseA(cs.backgroundColor), bA = parseA(cs.borderTopColor);
      const bw = parseFloat(cs.borderTopWidth) || 0;
      const c = (e.className||'').toString();
      const borderVisible = bw>=1 && bA!==null && bA>0.02;
      const bgVisible = bgA!==null && bgA>0.02;
      return {tag:e.tagName.toLowerCase(), radius:norm(cs.borderTopLeftRadius), chip:c,
        top:Math.round(r.top), bot:Math.round(r.bottom), cy:(r.top+r.bottom)/2,
        h:Math.round(r.height), w:Math.round(r.width),
        x0:Math.round(r.left), x1:Math.round(r.right),
        borderVisible, bgVisible,
        borderTransparent: bw>=1 && bA!==null && bA<=0.02,
        mxAction:/(^|\s)mx-action(-ghost)?(\s|$)/.test(c),
        btnPrim:c.includes('transition-all duration-200')&&c.includes('disabled:pointer-events-none'),
        isTab:c.includes('h-auto border px-3 py-2'),          // reseller site config tab
        isOrdersTab: c.includes('flex-1 py-3 text-center font-mono')||c.includes('flex-1 border-l border-border py-3 text-center font-mono'),
        // Two different sidebar families: reseller console nav (bordered,
        // 0px) and the /me panel nav (rounded-sm, 6px). Merging them under one
        // isNav predicate made side-nav report a fake cross-template conflict.
        isResellerNav:c.includes('border px-3 py-2.5'),
        // /me sidebar nav has two variants: classic (flex ... py-2.5 pl-4 pr-3)
        // and vault (block ... px-3.5 py-[11px]). Matching only the classic one
        // left 8 vault entries ungrouped.
        isMeNav:(c.includes('rounded-sm py-2.5 pl-4 pr-3')||c.includes('rounded-sm px-3.5 py-[11px]')),
        // card-panel by GEOMETRY + exclusion, not by class name (reviewer ruling):
        // owns a visible border AND a visible background AND is >= 200x80.
        isCardPanelGeom:(()=>{
          const cs=getComputedStyle(e);
          const bw=parseFloat(cs.borderTopWidth)||0;
          const bA=parseA(cs.borderTopColor), gA=parseA(cs.backgroundColor);
          const borderOk=bw>=1 && bA!==null && bA>0.02;
          const bgOk=gA!==null && gA>0.02;
          // About contact cards are 381x50 / 354x58 — a 80px height floor
          // missed them entirely. 44px is the smallest real card in this UI
          // (the chip row is 43-46 tall, so require >=200 wide AND >=44 tall).
          return borderOk && bgOk && r.width>=200 && r.height>=44;
        })(),
        // NOTE: avoid  inside these nested template strings — it silently
        // degrades through Python->JS escaping and the predicate matches
        // nothing. Use token splitting instead.
        isProductChip:(()=>{const t=c.split(/\s+/);
          return e.tagName.toLowerCase()==='button' && t.includes('flex-col')
            && t.includes('items-start') && t.some(x=>x.startsWith('rounded-'));})(),
        // Three distinct families, NOT one geometry bucket (reviewer ruling):
        //  A discount-block : large explanatory block, mb-8 / mb-[18px]
        //  B status-alert   : single-line warning row, my-3.5 (classic uses
        //                     <Alert> primitive instead, so B exists on vault only)
        //  C tier chip      : small inline-flex chip inside A -> product-chip
        isDiscountBlock:(()=>{const t=(e.className||'').toString().split(/\s+/);
          return e.tagName.toLowerCase()==='div'
            && t.some(x=>/^border-(success|warning|info)/.test(x))
            && (t.includes('mb-8')||t.includes('mb-[18px]')||t.includes('mt-4'));})(),
        // vault renders a raw <div class="my-3.5 ...">; classic renders the
        // <Alert> primitive (role="alert" + cva's rounded-lg + border-warning
        // / destructive). Same family, two implementations — the marker and the
        // identity both have to accept either, otherwise classic reads
        // MARKER-ABSENT and the family looks "vault-only".
        isStatusAlertVault:(()=>{const t=(e.className||'').toString().split(/\s+/);
          return e.tagName.toLowerCase()==='div'
            && t.some(x=>/^border-(danger|warning)/.test(x))
            && t.includes('my-3.5') && t.includes('font-mono');})(),
        isStatusAlertAlert:(()=>{const t=(e.className||'').toString().split(/\s+/);
          // `e` here is the DOM element, NOT the record built below, so read
          // the attribute directly (e.role is undefined and silently matched
          // nothing — the family stayed empty and C read 0).
          return e.tagName.toLowerCase()==='div' && e.getAttribute('role')==='alert'
            && t.includes('rounded-lg') && t.some(x=>/^border-(warning|destructive)/.test(x))
            && !t.includes('pointer-events-auto')   // exclude the toast
            && e.getBoundingClientRect().height<120;})(),
        isTierChip:(()=>{const t=(e.className||'').toString().split(/\s+/);
          return e.tagName.toLowerCase()==='span'
            && t.includes('inline-flex') && t.includes('font-mono')
            && t.some(x=>/^border-(info|success)/.test(x));})(),
        isCardPanel:c.includes('mx-panel'),
        // classic top nav uses .theme-nav-item (6px via style.css);
        // vault top nav uses inline border px-3.5 py-2 (0px).
        isTopNavLink:(e.tagName.toLowerCase()==='a' && c.includes('border') && c.includes('px-3.5 py-2')
                        && !c.includes('theme-wordmark'))
                    || c.includes('theme-nav-item'),
        isContactPill:/mx-label-dim|space-x-3 text-sm text-muted-foreground/.test(c)&&e.tagName.toLowerCase()==='a'&&c.includes('hover:text-primary'),
        isWordmark:c.includes('theme-wordmark'),
        isHeaderLink:c.includes('rounded-sm border')&&c.includes('text-[13px]')||c.includes('rounded-sm')&&c.includes('px-3.5')&&e.tagName.toLowerCase()==='a'&&c.includes('text-[13px]'),
        // aside-cat: the category filter buttons inside the sidebar. Both
        // templates render them as <button> with border + font-mono inside an
        // <aside>, so the region is what makes them one family.
        isAsideCat:false,
        isUploadPreview:c.includes('border-dashed'),
        isInlineCell:c.includes('h-11 w-[42px]')||c.includes('h-11 w-[50px]'),
        // 分页按钮：vault 商品/分类列表在超过一页时出现，class 是
        // "grid h-10 min-w-10 place-items-center"。它们是导航控件，不是卡片；
        // 不单独成族会被 card-panel 的几何判据或 other-surface 吞掉。
        isPager:/(^|\s)min-w-10(\s|$)/.test(c) && c.includes('place-items-center'),
        // 订单操作按钮：订单详情里的复制卡密 / 下载卡密 / 展开收起。
        // 统一的视觉签名是 "items-center gap-1" + font-mono + 小字号 + 圆角边框，
        // 两模板（classic 原生 button / vault 的 Button 原语）都命中。
        isOrderAction:/(^|\s)items-center(\s|$)/.test(c) && /(^|\s)gap-1(\s|$)/.test(c)
          && c.includes('font-mono') && c.includes('uppercase') && /rounded-/.test(c)
          && /text-\[11px\]|text-\[12px\]/.test(c),
        // 开关：role=switch。轨道宽度固定（w-11/w-9），缩放在轨道上会把滑块挤出
        // 边框，所以它是「不该加按压反馈」的一类，但仍是有表面的控件，需要成族。
        isSwitch:e.role==='switch',
        // 面板动作按钮（API 面板「生成 API Secret」等）：带按压档类 + 字体签名 +
        // 圆角边框，但不一定含 gap-1。与 order-action 同族语义（面板里的动作）。
        isPanelAction:/(^|\s)(btn-press|mx-press)(\s|$)/.test(c) && c.includes('font-mono')
          && c.includes('uppercase') && /rounded-/.test(c) && /border-/.test(c),
        isIcon:/h-10 w-10|h-9 w-9|size-8/.test(c),
        combobox:e.getAttribute('role')==='combobox',
        // generic role, needed by the status-alert predicate: classic renders
        // that family as the <Alert> primitive (role=alert), not a raw div.
        role:e.getAttribute('role'),
        region:regionOf(e),
        text:(e.textContent||'').trim().replace(/\s+/g,' ').slice(0,18),
        chipFull:c.slice(0,300)};
    });

  // ---------------- A: two banding methods ----------------
  const rowCentre = (P,Q) => Math.round(P.cy*2) === Math.round(Q.cy*2);
  const rowCT     = (P,Q) => (P.top<=Q.cy && P.bot>=Q.cy) || (Q.top<=P.cy && Q.bot>=P.cy);
  const adjacent = (P,Q) => {
    const L=P.x0<=Q.x0?P:Q, R=P.x0<=Q.x0?Q:P;
    if (R.x0 > L.x1 + tau) return null;
    const inside=(A,B)=>A.x0>=B.x0&&A.x1<=B.x1;
    if (inside(L,R)||inside(R,L)) return null;
    return {L,R,gap:Math.round(R.x0-L.x1)};
  };
  const differs=(L,R)=> L.radius!==R.radius && L.radius!=='FULL' && R.radius!=='FULL';
  const band=(fit)=>{
    const hits=[];
    for(let i=0;i<els.length;i++) for(let j=i+1;j<els.length;j++){
      const P=els[i],Q=els[j];
      if(!fit(P,Q)) continue;
      const adj=adjacent(P,Q); if(!adj) continue;
      const {L,R,gap}=adj;
      if(!differs(L,R)) continue;
      hits.push({gap, sameRegion:L.region===R.region,
        a:{tag:L.tag,r:L.radius,txt:L.text,top:L.top,h:L.h,w:L.w,region:L.region,cls:L.chip.slice(0,38)},
        b:{tag:R.tag,r:R.radius,txt:R.text,top:R.top,h:R.h,w:R.w,region:R.region,cls:R.chip.slice(0,38)}});
    }
    return hits;
  };
  const aOld = band(rowCentre);
  const aNew = band(rowCT);

  // ---------------- C: identity groups, old vs new ----------------
  // <Button as-child> renders an <a> carrying the SAME primitive classes, so
  // restricting button-prim to tag==='button' silently drops every as-child
  // button out of the group — C then reports 0 because the group is empty,
  // not because it is consistent.
  // The OLD criterion must stay a FROZEN historical snapshot: if it shares
  // identity() with the new one, every group I add silently "fixes" an old hit
  // and the old->new diff becomes meaningless.
  const identityOld = e => {
    const g=[];
    if(e.mxAction) g.push('mx-action');
    else if(e.tag==='button'&&e.btnPrim) g.push('button-prim');
    if(e.isTab) g.push('config-tab');
    if(e.isResellerNav) g.push('reseller-nav');
    if(e.isMeNav) g.push('me-nav');
    if(e.tag==='input') g.push('input');
    if(e.tag==='textarea') g.push('textarea');
    if(e.combobox) g.push('combobox');
    return g;
  };

  const identity = e => {
    const g=[];
    const inAside = e.region==='tag:aside';
    // Category filter buttons in both templates carry a standalone `border`
    // class; the /me/* sidebar entries do not (they signal state with bg).
    // Without this the same element lands in aside-cat AND side-nav, so both
    // groups get polluted and neither C=0 means anything.
    const hasBorderClass = /(^|\s)border(\s|$)/.test(e.chipFull||e.chip);
    const asideCat = inAside && e.tag==='button' && hasBorderClass;
    if(e.mxAction) g.push('mx-action');
    else if(e.btnPrim) g.push('button-prim');
    if(e.isTab) g.push('config-tab');
    if(e.isOrdersTab) g.push('clipped-tab');        // reviewer: separate family from config-tab
    if(e.isResellerNav) g.push('reseller-nav');
    if(e.isMeNav) g.push('me-nav');
    if(e.isContactPill) g.push('contact-pill');
    if(e.isWordmark) g.push('wordmark');
    if(e.isHeaderLink) g.push('header-link');
    if(asideCat) g.push('aside-cat');           // the batch-7 legacy defect lives here
    if(e.isUploadPreview) g.push('upload-preview');
    if(e.isInlineCell) g.push('inline-cell');
    if(e.isPager) g.push('pager');
    if(e.isOrderAction) g.push('order-action');
    if(e.isSwitch) g.push('switch');
    if(e.isPanelAction) g.push('order-action');
    // card-panel's geometry rule is a catch-all; it must not swallow a more
    // specific family (notice blocks, chips, upload previews, nav).
    // Exclusions verified by data: without these the geometry rule also
    // swallowed footer contact pills (276x46), inputs (248x44) and any
    // full-width control. Card means "panel", not "anything rectangular".
    const moreSpecific = e.isDiscountBlock||e.isStatusAlertVault||e.isStatusAlertAlert||e.isProductChip||e.isTierChip||e.isUploadPreview||e.isIcon
        ||e.isContactPill||e.isWordmark
        ||['input','textarea'].includes(e.tag)
        ||e.combobox||e.mxAction||e.btnPrim
        ||e.isTab||e.isOrdersTab||e.isResellerNav||e.isMeNav||e.isTopNavLink
        ||e.isInlineCell||e.isHeaderLink||e.isPager||e.isOrderAction||e.isPanelAction||e.isSwitch||asideCat;
    if((e.isCardPanel||e.isCardPanelGeom) && !moreSpecific) g.push('card-panel');
    if(e.isProductChip) g.push('product-chip');
    if(e.isDiscountBlock) g.push('discount-block');
    if(e.isStatusAlertVault||e.isStatusAlertAlert) g.push('status-alert');
    if(e.isTierChip) g.push('product-chip');
    // Single-family rule: classic top nav links are <Button as-child> and
    // already belong to button-prim; only native top links (vault) form nav-item.
    if(e.isTopNavLink && !e.btnPrim && !e.mxAction) g.push('nav-item');
    // An element may belong to at most one family. The quantity stepper's
    // <input> is inline-cell, not a form input — letting it into both made the
    // input group report a 0px outlier that was really a different control.
    if(g.length===0) {
      if(e.tag==='input') g.push('input');
      if(e.tag==='textarea') g.push('textarea');
      if(e.combobox) g.push('combobox');
    }
    return g;
  };
  const qualifies = (e, mode) => {
    // OLD excluded border-transparent members; NEW includes them.
    if (e.radius==='FULL') return false;
    if (mode==='old') return e.borderVisible || e.bgVisible;
    return e.borderVisible || e.bgVisible || e.borderTransparent;
  };
  const cRun = (mode) => {
    const byG = {};
    for (const e of els) {
      const gs = (mode==='old' ? identityOld : identity)(e);
      const isOther = (gs.length===0) && qualifies(e, mode);
      if (mode==='new' && isOther) continue;          // other-surface exits C
      const list = isOther ? ['other-surface'] : gs;
      for (const g of list) {
        if (!qualifies(e, mode)) continue;
        const k = mode==='new' ? `${g}@${e.region}` : g;
        (byG[k]=byG[k]||[]).push(e);
      }
    }
    const hits=[], groups={};
    for (const k in byG) {
      const vals={};
      for (const e of byG[k]) (vals[e.radius]=vals[e.radius]||[]).push(e);
      groups[k]=Object.keys(vals).map(r=>({r,n:vals[r].length}));
      const keys=Object.keys(vals);
      if (keys.length>1) hits.push({group:k, radii:keys, counts:keys.map(r=>vals[r].length),
        region: k.includes('@') ? k.split('@')[1] : 'ALL',
        sample: keys.map(r=>vals[r].slice(0,3).map(x=>({tag:x.tag,txt:x.text,cls:x.chip.slice(0,44)})))});
    }
    return {hits, groups};
  };
  const cOld = cRun('old');
  const cNew = cRun('new');

  // ---------------- other-surface triage (NEW) ----------------
  const triage = () => {
    const out=[];
    for (const e of els) {
      if (identity(e).length) continue;
      if (!(e.borderVisible||e.bgVisible||e.borderTransparent)) continue;
      let suggest, why;
      if (!e.borderVisible && !e.bgVisible && e.borderTransparent) {
        suggest='IRRELEVANT'; why='hover 靶区：宽 1px 但颜色透明，无可见表面';
      } else if (e.isIcon) {
        suggest='IRRELEVANT'; why='图标按钮/装饰，属图形档';
      } else if (/mx-panel/.test(e.chip)) {
        suggest='EXISTING:card-panel'; why='卡片面板，已有 mx-panel 语义';
      } else {
        suggest='NEW-GROUP-NEEDED'; why='有可见表面、不属于任何已知身份组';
      }
      out.push({suggest, why, tag:e.tag, r:e.radius, region:e.region,
        txt:e.text, cls:e.chip.slice(0,46), rect:[e.x0,e.top,e.w,e.h],
        borderVisible:e.borderVisible, bgVisible:e.bgVisible,
        borderTransparent:e.borderTransparent});
    }
    return out;
  };

  return {els:els.length,
          aOld:aOld.length, aOldHits:aOld,
          aNew:aNew.length, aNewHits:aNew,
          cOldHits:cOld.hits, cNewHits:cNew.hits, cNewGroups:cNew.groups,
          otherSurface:triage(),
          regions:[...new Set(els.map(e=>e.region))].sort(),
          mounted:(document.querySelector('#app')||{}).childElementCount||0,
          pathname:location.pathname};
}"""

SETTLE = """async () => { for (let i=0;i<60;i++){
  if (document.getAnimations().length === 0) return true;
  await new Promise(r => setTimeout(r, 50)); } return false; }"""

out = {'run':RUN,'kind':'final-spec old-vs-new on one snapshot','tau':TAU,'min_els':MIN_ELS,
       'bin':os.path.basename(BIN), 'bin_path':BIN,
       'bin_md5':hashlib.md5(open(BIN,'rb').read()).hexdigest(),
       'commit':_git('rev-parse','HEAD'),
       'worktree_dirty':bool(_git('status','--porcelain')),
       'accounts':{'anon':'none','authed':'user_token','reseller':'user4_token'},
       'injected': {
         'purpose': 'make families that are v-if reachable',
         'products.wholesale_prices': 'product id=1 -> 2 tiers (min 3 @40.00, min 10 @35.00)',
         'promotions': 'id=1 scope=product ref=1 percent 10%, active',
         'card_secrets': 'product 1 & 2 -> available stock',
         'banners': 'home_hero 1 row (hero CTA renders)',
         'effect': 'discount-block / status-alert render at all; without it they are absent and their groups would be empty'
       },
       'units':{},'skipped':[],'totals':{}}
for tmpl in ('classic','vault'):
    out['totals'][tmpl]={'ok':0,'failed':0,'els':0,'aOld':0,'aNew':0,
                         'cOld':0,'cNew':0,'other':0,'otherNew':0,'otherIrr':0,'otherExist':0}

def add(t,d):
    t['ok']+=1; t['els']+=d['els']; t['aOld']+=d['aOld']; t['aNew']+=d['aNew']
    t['cOld']+=len(d['cOldHits']); t['cNew']+=len(d['cNewHits'])
    t['other']+=len(d['otherSurface'])
    for o in d['otherSurface']:
        if o['suggest']=='NEW-GROUP-NEEDED': t['otherNew']+=1
        elif o['suggest']=='IRRELEVANT': t['otherIrr']+=1
        else: t['otherExist']+=1

with sync_playwright() as p:
    br = p.chromium.launch(channel='chrome')
    def ctx_for(tok, tmpl):
        c = br.new_context(viewport={'width':1440,'height':900}, locale='zh-CN', device_scale_factor=1)
        pg = c.new_page()
        pg.route('**fonts.googleapis.com**', lambda r: r.abort())
        pg.route('**fonts.gstatic.com**', lambda r: r.abort())
        pg.goto(BASE+'/auth/login', wait_until='domcontentloaded', timeout=25000)
        pg.evaluate("""([t,tm])=>{ if(t) localStorage.setItem('user_token',t);
            else localStorage.removeItem('user_token');
            localStorage.setItem('dj-storefront-template',tm);
            localStorage.setItem('dj-storefront-template-last',tm);
            sessionStorage.setItem('announcement_closed','1');}""",[tok,tmpl])
        return c, pg

    def run(pg, path, label, tmpl):
        key=f'{tmpl}:{label}'
        err=None
        for attempt in range(2):
            try:
                pg.goto(BASE+path, wait_until='networkidle', timeout=25000)
                err=None; break
            except Exception as e:
                err=str(e)[:60]
                # transient network-stack failures (common on Windows when the
                # route handler races a suspended socket) — retry once
                if 'ERR_NETWORK_IO_SUSPENDED' in err or 'ERR_' in err:
                    pg.wait_for_timeout(1200); continue
                break
        if err:
            out['units'][key]={'status':'nav-error','err':err,'attempts':2}
            out['totals'][tmpl]['failed']+=1; out['skipped'].append(key)
            print(f'  {key:48s} NAV-ERROR {err}'); return
        pg.wait_for_timeout(1300); pg.evaluate(SETTLE)
        d = pg.evaluate(SCAN,[TAU])
        if d['els']<MIN_ELS or d['mounted']==0:
            out['units'][key]={'status':'failed-scan','els':d['els'],'mounted':d['mounted']}
            out['totals'][tmpl]['failed']+=1; out['skipped'].append(key)
            print(f'  {key:48s} FAILED-SCAN els={d["els"]}'); return
        d['status']='ok'; out['units'][key]=d
        add(out['totals'][tmpl], d)
        print(f"  {key:48s} els={d['els']:3d} A {d['aOld']}->{d['aNew']}  "
              f"C {len(d['cOldHits'])}->{len(d['cNewHits'])}  other={len(d['otherSurface'])}")
    def run_interaction(tmpl, tok, path, label, action, markers):
        """status-alert and similar only exist after an interaction, so they need
        their own unit; otherwise the family is empty and C=0 means nothing."""
        key=f'{tmpl}:{label}'
        c,pg=ctx_for(tok,tmpl)
        try: pg.goto(BASE+path, wait_until='networkidle', timeout=25000)
        except Exception as e:
            out['units'][key]={'status':'nav-error','err':str(e)[:60]}
            out['totals'][tmpl]['failed']+=1; c.close(); return
        pg.wait_for_timeout(1500)
        # Clear the cart first: the two templates share one account, so a
        # previous run's items make the stock already exceeded and the warning
        # never renders (marker-absent, not "no defect").
        try:
            pg.evaluate("""async () => {
              const tok = localStorage.getItem('user_token');
              const r = await fetch('/api/v1/cart', {headers:{Authorization:'Bearer '+tok}});
              const j = await r.json();
              const items = (j && j.data) || [];
              for (const it of items) {
                await fetch('/api/v1/cart/' + it.id, {method:'DELETE',
                  headers:{Authorization:'Bearer '+tok}});
              }
            }""")
            pg.wait_for_timeout(600)
        except Exception: pass
        pg.reload(wait_until='networkidle'); pg.wait_for_timeout(1200)
        for _ in range(action):
            pg.evaluate("""()=>{const v=e=>e.offsetParent!==null;
              const b=[...document.querySelectorAll('button')].filter(v)
                .find(x=>/加入购物车/.test(x.textContent||''));
              if(b) b.click();}""")
            pg.wait_for_timeout(700)
        pg.evaluate(SETTLE); pg.wait_for_timeout(200)
        sel=markers[tmpl]
        present=pg.evaluate(f"()=>document.querySelectorAll('{sel}').length")
        if not present:
            out['units'][key]={'status':'marker-absent','marker':sel}
            out['totals'][tmpl]['failed']+=1
            print(f'  {key:48s} MARKER-ABSENT'); c.close(); return
        d=pg.evaluate(SCAN,[TAU])
        d['status']='ok'; d['interaction']=label
        out['units'][key]=d
        add(out['totals'][tmpl], d)
        print(f"  {key:48s} els={d['els']:3d} A {d['aOld']}->{d['aNew']}  "
              f"C {len(d['cOldHits'])}->{len(d['cNewHits'])}")
        c.close()

    for tmpl in ('classic','vault'):
        print(f'===== {tmpl} =====')
        c,pg=ctx_for('',tmpl)
        for path in ANON: run(pg,path,f'anon:{path}',tmpl)
        c.close()
        c,pg=ctx_for(TOK,tmpl)
        for path in AUTHED: run(pg,path,f'authed:{path}',tmpl)
        c.close()
        c,pg=ctx_for(TOK4,tmpl)
        for path in RESELLER: run(pg,path,f'reseller:{path}',tmpl)
        c.close()
        # family B (status-alert) only renders after the cart exceeds stock.
        # classic implements it with the <Alert> primitive (role=alert), vault
        # with a raw div.my-3.5 — so the marker has to be per-template.
        run_interaction(tmpl, TOK, '/products/netflix-1m',
                        'interaction:/products/netflix-1m#cart-overflow',
                        4, {'classic':'div[role=alert]:not([class*=pointer-events-auto])',
                            'vault':'div[class*="my-3.5"]'})
    br.close()

json.dump(out, open(os.path.join(OUT,f'{RUN}.json'),'w',encoding='utf-8'),
          ensure_ascii=False, indent=1)
for t,v in out['totals'].items(): print(f'\nTOTALS {t}:', v)
print(f"commit={out['commit'][:10]} dirty={out['worktree_dirty']} bin={out['bin']}")
print(f'saved {RUN}.json')
