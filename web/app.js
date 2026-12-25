'use strict';
const $ = (id) => document.getElementById(id);
const paths = {
  moon: 'M21 13a9.1 9.1 0 0 1-10-10 9 9 0 1 0 10 10Z',
  sun: 'M12 2v2m0 16v2M2 12h2m16 0h2M5 5l1.5 1.5m11 11L19 19M5 19l1.5-1.5m11-11L19 5M17 12a5 5 0 1 1-10 0 5 5 0 1 1 10 0',
  help: 'M22 12a10 10 0 1 1-20 0 10 10 0 1 1 20 0M9 9a3 3 0 1 1 5 2.2Q12 12 12 14m0 3h.01',
  plus: 'M12 4v16M4 12h16',
  close: 'M6 6l12 12M6 18L18 6',
  send: 'M3 10L21 3l-7 18-3-8-8-3ZM11 13l10-10',
  bell: 'M5.5 10a6.5 6.5 0 0 1 13 0q0 4 2 6v1.5h-17V16q2-2 2-6M10 21q2 2 4 0M12 2v1',
  alert: 'M22 12a10 10 0 1 1-20 0 10 10 0 1 1 20 0M12 7v6m0 4h.01',
  checkCircle: 'M22 12a10 10 0 1 1-20 0 10 10 0 1 1 20 0M8 12l3 3 5-6',
  chevron: 'M9 6l6 6-6 6',
  copy: 'M10 8h9q2 0 2 2v9q0 2-2 2h-9q-2 0-2-2v-9q0-2 2-2ZM15 5q0-2-2-2H5Q3 3 3 5v8q0 2 2 2',
  info: 'M22 12a10 10 0 1 1-20 0 10 10 0 1 1 20 0M12 11v6m0-10h.01',
  edit: 'M14 5l5 5M3 21l5-1L21 7q1-1 0-2l-2-2q-1-1-2 0L4 16Z',
  check: 'M5 12l4 4L19 6',
  stack: 'M12 3l10 5-10 5L2 8ZM2 12l10 5 10-5M2 16l10 5 10-5',
};
function icon(name) {
  return (
    '<svg viewBox="0 0 24 24" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="' +
    paths[name] +
    '"/></svg>'
  );
}
function logo(id) {
  return `<span class="channel-icon" data-provider="${esc(id)}" aria-hidden="true"></span>`;
}
const esc = (value) =>
  String(value ?? '').replace(
    /[&<>"']/g,
    (ch) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[ch],
  );
document
  .querySelectorAll('[data-icon]')
  .forEach((el) => el.insertAdjacentHTML('afterbegin', icon(el.dataset.icon)));
const modal = $('modal');
let data,
  onsubmit,
  timer,
  busy = false,
  stopped = false;
const session = location.hash.slice(1) || sessionStorage.getItem('session') || '';
sessionStorage.setItem('session', session);
history.replaceState(null, '', '/');
function theme(dark) {
  document.documentElement.classList.toggle('dark', dark);
  $('theme').innerHTML = icon(dark ? 'sun' : 'moon');
}
theme(matchMedia('(prefers-color-scheme: dark)').matches);
$('theme').onclick = () => theme(!document.documentElement.classList.contains('dark'));
function toast(msg) {
  clearTimeout(timer);
  $('toast').textContent = msg;
  $('toast').hidden = false;
  timer = setTimeout(() => ($('toast').hidden = true), 3400);
}
async function api(action, params = {}) {
  const res = await fetch('/api', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'X-Session': session },
    body: JSON.stringify({ action, revision: data?.config.revision, ...params }),
    keepalive: action === 'leave',
  });
  if (res.status === 403) throw Error('会话已失效，请重新打开 MaaNotify。');
  const out = await res.json();
  if (!res.ok) throw Error(out.error || '操作失败');
  return out;
}
function offline() {
  stopped = true;
  $('local').textContent = '已断开';
  toast('管理服务已关闭，请重新打开 MaaNotify。');
}
const rules = {
  always: '每次执行通知任务时，向所有已启用的渠道发送报告。',
  failure: '仅当前序任务有失败时发送，取消和跳过不计入失败。',
  success: '仅当前序任务全部成功时发送，取消或跳过也会阻止发送。',
};
function grid() {
  return (
    '<div class="grid">' +
    data.providers
      .map(
        (p) =>
          '<button type="button" class="choice" data-type="' +
          p.id +
          '">' +
          logo(p.id) +
          esc(p.name) +
          '</button>',
      )
      .join('') +
    '</div>'
  );
}
function choices(root) {
  root
    .querySelectorAll('[data-type]')
    .forEach((btn) => (btn.onclick = () => edit({ type: btn.dataset.type, values: {}, enabled: true })));
}
let checkingAlerts = false;
async function checkAlerts(action) {
  if (checkingAlerts) return;
  checkingAlerts = true;
  $('alerts').disabled = $('alertTest').disabled = true;
  const enable = !data.config.localAlerts;
  try {
    if (action === 'localAlerts') {
      if (enable) toast('正在开启本机提醒，如有系统提示请允许通知。');
      await update(action, { localAlerts: enable });
      toast(enable ? '本机提醒已开启' : '本机提醒已关闭');
    } else {
      await api(action);
    }
    $('alertStatus').textContent = action === 'localTest' ? '已提交，请查看通知中心' : '通知服务可用';
  } catch (e) {
    $('alertStatus').textContent = e.message;
    if (action !== 'localStatus') toast(e.message);
  } finally {
    checkingAlerts = false;
    $('alerts').disabled = $('alertTest').disabled = false;
  }
}
$('alerts').onclick = () => checkAlerts('localAlerts');
$('alertTest').onclick = () => checkAlerts('localTest');
function render() {
  $('alerts').disabled = checkingAlerts;
  $('alerts').setAttribute('aria-checked', data.config.localAlerts);
  $('alertTools').hidden = !data.config.localAlerts;
  if (data.config.localAlerts) checkAlerts('localStatus');
  const { channels, rule } = data.config;
  const enabled = channels.filter((c) => c.enabled).length;
  $('count').textContent = channels.length || '';
  $('intro').hidden = !!channels.length;
  $('status').innerHTML =
    icon('stack') +
    (channels.length ? '已启用 ' + enabled + ' / ' + channels.length + ' 个渠道' : '支持 9 种通知渠道');
  $('test').disabled = !enabled || busy;
  $('path').value = $('path').title = data.exe;
  document
    .querySelectorAll('[data-rule]')
    .forEach((btn) => btn.setAttribute('aria-pressed', btn.dataset.rule === rule));
  $('explain').textContent = rules[rule];
  const list = $('collection');
  if (!channels.length) {
    list.innerHTML = grid();
    choices(list);
    return;
  }
  list.innerHTML = '';
  for (const c of channels) {
    const p = data.providers.find((p) => p.id === c.type);
    const el = document.createElement('div');
    el.className = 'chan' + (c.enabled ? '' : ' off');
    el.innerHTML =
      logo(c.type) +
      '<div class="desc"><b>' +
      esc(c.name) +
      '</b><small>' +
      esc(p.name) +
      '</small></div><button class="link single">测试</button><button class="icon edit" title="编辑渠道" aria-label="编辑 ' +
      esc(c.name) +
      '">' +
      icon('edit') +
      '</button><button class="toggle" role="switch" aria-label="启用 ' +
      esc(c.name) +
      '" aria-checked="' +
      c.enabled +
      '"></button>';
    el.querySelector('.edit').onclick = () => edit(c);
    el.querySelector('.single').onclick = () => test(c);
    el.querySelector('.toggle').onclick = () =>
      update('toggle', { channel: { id: c.id, enabled: !c.enabled } }).catch((e) => toast(e.message));
    list.append(el);
  }
}
function recent(r) {
  if (!r) {
    $('recentText').textContent = '暂无发送记录';
    return;
  }
  const stamp = new Date(r.at).toLocaleString('zh-CN', {
    month: 'numeric',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  });
  $('recentText').innerHTML = esc(r.label) + ' · ' + stamp + ' · ' + outcome(r);
}
async function load() {
  data = await api('state');
  render();
  recent(data.latest);
}
async function update(action, params) {
  await api(action, params);
  await load();
}
function show(title, content, submit, fn) {
  $('heading').innerHTML = title;
  $('content').innerHTML = content;
  $('submit').hidden = !submit;
  $('submit').textContent = submit || '';
  $('cancel').textContent = submit ? '取消' : '关闭';
  $('remove').hidden = true;
  $('error').textContent = '';
  modal.classList.remove('large');
  onsubmit = fn;
  if (!modal.open) modal.showModal();
  modal.scrollTop = 0;
}
$('form').onsubmit = async (e) => {
  e.preventDefault();
  if (!onsubmit || $('submit').disabled) return;
  $('error').textContent = '';
  $('submit').disabled = true;
  try {
    await onsubmit();
    modal.close();
  } catch (e) {
    $('error').textContent = e.message;
  } finally {
    $('submit').disabled = false;
  }
};
$('close').onclick = $('cancel').onclick = () => modal.close();
modal.addEventListener('close', () => {
  $('content').replaceChildren();
  onsubmit = null;
});
$('add').onclick = () => {
  show('选择通知渠道', grid());
  modal.classList.add('large');
  choices($('content'));
};
function field(f, c) {
  const stored =
    c.stored?.includes(f.key) &&
    (!c.values.preset || c.values.preset === ($('f-preset')?.value || c.values.preset));
  const key = 'f-' + f.key;
  const attrs =
    ' id="' +
    key +
    '" name="' +
    esc(f.key) +
    '" ' +
    (f.optional || stored ? '' : 'required') +
    ' autocomplete="off" ';
  const value = esc(c.values[f.key] ?? f.default ?? '');
  let html =
    '<label for="' +
    key +
    '">' +
    esc(f.label) +
    (f.optional ? '<span class="note">选填</span>' : '') +
    '</label>';
  if (['preset', 'tls'].includes(f.kind)) {
    const options =
      f.kind === 'preset'
        ? data.presets
        : [
            { id: 'implicit', name: '隐式 TLS' },
            { id: 'starttls', name: 'STARTTLS' },
          ];
    html +=
      '<select ' +
      attrs +
      '>' +
      options
        .map(
          (o) =>
            '<option value="' +
            o.id +
            '" ' +
            (value === o.id ? 'selected' : '') +
            '>' +
            esc(o.name) +
            '</option>',
        )
        .join('') +
      '</select>';
  } else if (f.kind === 'textarea' || f.key === 'headers') {
    html +=
      '<textarea ' +
      attrs +
      ' spellcheck="false" placeholder="' +
      (stored ? '留空保留已保存的请求头' : '') +
      '">' +
      value +
      '</textarea>';
    if (f.key === 'body')
      html +=
        '<p>可在字符串中使用 {title}、{content}、{time} 和 {icon}。{icon} 优先使用来源项目图标。获取失败或在此页面测试时，会使用 MaaNotify 的黎风图标。</p>';
  } else
    html +=
      '<input ' +
      attrs +
      ' type="' +
      f.kind +
      '" value="' +
      value +
      '" placeholder="' +
      (stored ? '已安全保存，留空保持不变' : f.kind === 'url' ? 'https://' : '') +
      '">';
  if (stored && f.optional)
    html +=
      '<label class="clear"><input type="checkbox" id="clear-' +
      f.key +
      '">清除已保存的' +
      esc(f.label) +
      '</label>';
  return html;
}
function edit(c) {
  const p = data.providers.find((p) => p.id === c.type);
  const n = data.config.channels.filter((t) => t.type === c.type).length;
  const name = c.name || p.name + (n ? ' ' + (n + 1) : '');
  const html =
    '<label for="channelName">渠道名称</label><input id="channelName" required maxlength="64" autocomplete="off" value="' +
    esc(name) +
    '">' +
    p.fields.map((f) => field(f, c)).join('') +
    '<div id="extra"></div><p>密钥保存在系统凭据库中。' +
    (p.id === 'webhook' ? '请求体存于本地配置，请勿在其中填写密钥。' : '') +
    '</p>';
  show(logo(p.id) + (c.id ? '编辑' : '添加') + ' ' + esc(p.name), html, '保存渠道', async () => {
    const values = {};
    for (const el of $('content').querySelectorAll('[name]')) {
      if ($('clear-' + el.name)?.checked) values[el.name] = '';
      else if (el.value || !c.stored?.includes(el.name)) values[el.name] = el.value;
    }
    await update('save', {
      channel: { id: c.id, type: c.type, name: $('channelName').value, enabled: c.enabled, values },
    });
    toast('渠道已保存');
  });
  if (p.id === 'webhook') {
    const sel = $('f-preset');
    sel.onchange = () => {
      $('extra').innerHTML = data.presets
        .find((t) => t.id === sel.value)
        .fields.map((f) => field(f, c.values.preset === sel.value ? c : { values: {} }))
        .join('');
    };
    sel.onchange();
  }
  if (c.id) {
    $('remove').hidden = false;
    $('remove').onclick = () => {
      show(
        '删除渠道',
        '<p>确定删除「' + esc(c.name) + '」及其保存的凭据吗？</p>',
        '确认删除',
        async () => {
          await update('delete', { channel: { id: c.id } });
          toast('已删除渠道');
        },
      );
    };
  }
}
document.querySelectorAll('[data-rule]').forEach(
  (btn) =>
    (btn.onclick = async () => {
      if (data.config.rule === btn.dataset.rule) return;
      try {
        await update('rule', { rule: btn.dataset.rule });
        toast('发送条件已保存');
      } catch (e) {
        toast(e.message);
      }
    }),
);
function outcome(r) {
  if (r.skipped || !r.items?.length) return '已跳过';
  if (r.items.length === 1 && !r.items[0].provider && r.items[0].error && (r.kind || r.label === '未发送'))
    return '<span class="bad">未投递</span>';
  const n = r.items.filter((i) => !i.error).length;
  const total = r.items.length;
  return n === total
    ? '<span class="good">' + total + ' 个渠道成功</span>'
    : '<span class="bad">' + (total - n) + '/' + total + ' 个渠道失败</span>';
}

function historyRow(r) {
  const time = new Date(r.at).toLocaleString('zh-CN', { hour12: false });
  const rule = { always: '始终发送', failure: '仅失败时', success: '仅成功时' }[r.rule];
  const info = [
    r.kind === 'test' ? '管理页测试' : r.kind === 'mxu' ? 'MXU 调用' : '',
    r.port ? (r.autoPort ? '自动发现 ' : '指定端口 ') + r.port : r.autoPort ? '自动查找端口' : '',
    rule,
    r.kind && '总耗时 ' + r.durationMs + ' ms',
  ].filter(Boolean);
  const channels = (r.items || []).map((item) => {
    const provider = data.providers.find((p) => p.id === item.provider);
    const meta = provider ? esc(provider.name) + ' · ' + item.durationMs + ' ms' : '';
    return `<div class="entry">${provider ? logo(provider.id) : ''}
      <div><b>${esc(item.name)}</b><small>${meta}</small></div>
      <span class="${item.error ? 'bad' : 'good'}">${esc(item.error || (item.iconIncluded ? '已接收 · 含图标链接' : '已接收'))}</span></div>`;
  }).join('');
  const preview = r.title
    ? `<div class="preview"><strong>${esc(r.title)}</strong><div>${esc(r.body)}</div></div>` : '';
  const label = r.skipped ? r.label.replace(' · 不符合发送条件，已跳过', '') : r.label;
  const summary = r.kind === 'mxu' && r.title ? r.title.replace('[' + label + '] ', '') : '';
  return `<details class="record"><summary>
    <div><strong>${esc(label)}${r.instance ? ' · ' + esc(r.instance) : ''}</strong>
      ${summary ? '<div class="queue-summary">' + esc(summary) + '</div>' : ''}
      <small>${esc(time)}</small></div>
    <span>${outcome(r)}</span>${icon('chevron')}</summary>
    <div class="record-body">${esc(info.join(' · '))}
    ${r.skipped ? '<p>本次队列不符合发送条件，未投递。以下为消息预览。</p>' : ''}
    ${preview}${channels}</div></details>`;
}

async function details(focus) {
  try {
    const { rows: results, limit, unreadable } = await api('history');
    const rows = results || [];
    recent(rows[0]);
    show('发送历史', `<div class="row"><span>本机保留最近 ${limit} 条</span>
      <button type="button" class="link" id="clearHistory">清空历史</button></div>
      <input id="findRecord" type="search" aria-label="搜索发送历史" placeholder="搜索项目、实例、渠道或消息内容">
      <div id="records"></div>`);
    modal.classList.add('large');
    const list = $('records');
    list.innerHTML = rows.map(historyRow).join('');
    const records = [...list.children];
    const first = records[rows.findIndex((r) => r.at === focus?.at)] || records[0];
    if (first) first.open = true;
    const empty = document.createElement('p');
    empty.textContent = rows.length ? '没有符合条件的记录' : '暂无发送记录';
    if (unreadable) empty.textContent = '无法读取 latest.json。请先备份或修复该文件，也可以清空历史重新记录。';
    empty.hidden = !!rows.length;
    list.append(empty);
    $('findRecord').oninput = (e) => {
      const query = e.target.value.trim().toLowerCase();
      for (const row of records) row.hidden = !row.textContent.toLowerCase().includes(query);
      empty.hidden = records.some((row) => !row.hidden);
    };
    $('clearHistory').disabled = !rows.length && !unreadable;
    $('findRecord').disabled = !rows.length;
    $('clearHistory').onclick = () => show('清空发送历史',
      '<p>将永久删除本机全部发送记录。通知渠道和凭据会保留。</p>', '确认清空', async () => {
        await api('clearHistory');
        recent(null);
        toast('发送历史已清空');
      });
  } catch (e) {
    toast(e.message);
  }
}
$('details').onclick = () => details();
async function test(c) {
  if (busy) return;
  busy = true;
  $('test').disabled = true;
  toast('正在发送测试通知…');
  try {
    const r = await api('test', { channel: { id: c?.id || '' } });
    recent(r);
    if (r.items.some((i) => i.error)) {
      clearTimeout(timer);
      $('toast').hidden = true;
      details(r);
    } else toast('已成功发送到 ' + r.items.length + ' 个渠道');
  } catch (e) {
    toast(e.message);
  } finally {
    busy = false;
    render();
  }
}
$('test').onclick = () => test(null);
// Older pages omitted --port for 12701, even when it was saved in the form.
function fixedPort() {
  const old = sessionStorage.getItem('port');
  return sessionStorage.getItem('fixedPort') ?? (old && old !== '12701' ? old : '');
}
$('advanced').onclick = () => {
  const inst = sessionStorage.getItem('instance') || '';
  show(
    '调用选项',
    '<p>端口留空时自动查找本机 12701–12710。多开时建议填入各客户端实际监听的端口，实例重名时请填 ID。</p>' +
      '<label for="port">Web 服务端口 <span class="note">填写后只连接该端口</span></label>' +
      '<input id="port" inputmode="numeric" placeholder="自动查找" value="' +
      esc(fixedPort()) +
      '"><label for="instance">实例名称或 ID <span class="note">选填</span></label><input id="instance" placeholder="自动匹配" value="' +
      esc(inst) +
      '">',
    '生成参数',
    () => {
      const port = $('port').value.trim();
      if (port && (!/^\d+$/.test(port) || Number(port) < 1 || Number(port) > 65535))
        throw Error('端口应为 1–65535 的整数，留空可自动查找');
      const v = $('instance').value.trim();
      if (/["\\\r\n]/.test(v)) throw Error('请改用实例 ID');
      sessionStorage.setItem('fixedPort', port ? String(Number(port)) : '');
      sessionStorage.removeItem('port');
      sessionStorage.setItem('instance', v);
      args();
    },
  );
};
function args() {
  const inst = sessionStorage.getItem('instance'),
    port = fixedPort();
  $('args').value = $('args').title =
    'send' + (port ? ' --port ' + port : '') + (inst ? ' --instance "' + inst + '"' : '');
}
args();
document.querySelectorAll('[data-copy]').forEach(
  (btn) =>
    (btn.onclick = async () => {
      const input = $(btn.dataset.copy);
      try {
        await navigator.clipboard.writeText(input.value);
        btn.innerHTML = icon('check');
        toast('已复制' + input.getAttribute('aria-label'));
        setTimeout(() => (btn.innerHTML = icon('copy')), 1600);
      } catch {
        input.select();
        toast('已选中内容，请手动复制');
      }
    }),
);
$('help').onclick = () =>
  show(
    '使用 MaaNotify' + (data?.version ? ' · ' + esc(data.version) : ''),
    '<h3>1　添加渠道</h3><p>选择服务并填写凭据，保存后点击「测试」验证连接。相同服务可以添加多个账号或设备。</p><h3>2　连接 MXU</h3><p>在 MXU 开启本机 Web 服务。默认自动查找本机 12701–12710，多开时建议在「调用选项」指定实际端口和实例。将自定义程序放到需要汇报进度的位置，复制路径和参数，开启等待退出。</p><h3>3　自动发送</h3><p>通知汇总同一队列中已结束的前序任务。单独运行通知项会发送测试消息。手动测试忽略发送条件。提前停止的队列不会触发通知。</p><p>关闭页面后本机管理服务自动退出。重新打开 MaaNotify 即可管理渠道。</p>' +
      '<p><a href="/LICENSE" target="_blank" rel="noopener">MITNC-1.0</a> · <a href="/THIRD_PARTY_NOTICES.txt" target="_blank" rel="noopener">第三方声明</a> · <a href="/icons/NOTICE.txt" target="_blank" rel="noopener">图标来源</a></p>',
  );
window.addEventListener('pagehide', () => {
  if (!stopped) api('leave').catch(() => {});
});
window.addEventListener('pageshow', (e) => {
  if (e.persisted) load().catch(offline);
});
setInterval(async () => {
  if (stopped) return;
  try {
    recent(await api('latest'));
  } catch {
    offline();
  }
}, 12000);
load().catch((e) => {
  offline();
  toast(e.message);
  $('intro').textContent = '请重新打开 MaaNotify 加载配置。';
  $('add').disabled = true;
});
