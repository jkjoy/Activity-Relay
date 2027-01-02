(function () {
  const adminBase = window.location.pathname.replace(/\/+$/, '');
  const apiBase = adminBase + '/api';

  const state = {
    data: null,
    activeTab: 'joined',
    query: '',
    selectedUnreachable: new Set(),
    modalCallback: null,
  };

  const ICONS = {
    users: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2"/><circle cx="9" cy="7" r="4"/><path d="M22 21v-2a4 4 0 0 0-3-3.87"/><path d="M16 3.13a4 4 0 0 1 0 7.75"/></svg>',
    posts: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"/></svg>',
    peers: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="10"/><line x1="2" y1="12" x2="22" y2="12"/><path d="M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z"/></svg>',
    inbox: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="22 12 16 12 14 15 10 15 8 12 2 12"/><path d="M5.45 5.11 2 12v6a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-6l-3.45-6.89A2 2 0 0 0 16.76 4H7.24a2 2 0 0 0-1.79 1.11z"/></svg>',
    actor: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m17 2 4 4-4 4"/><path d="M3 11v-1a4 4 0 0 1 4-4h14"/><path d="m7 22-4-4 4-4"/><path d="M21 13v1a4 4 0 0 1-4 4H3"/></svg>',
    both: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polygon points="12 2 2 7 12 12 22 7 12 2"/><polyline points="2 17 12 22 22 17"/><polyline points="2 12 12 17 22 12"/></svg>',
    server: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="2" y="3" width="20" height="7" rx="2"/><rect x="2" y="14" width="20" height="7" rx="2"/><line x1="6" y1="6.5" x2="6.01" y2="6.5"/><line x1="6" y1="17.5" x2="6.01" y2="17.5"/></svg>',
    mastodon: '<svg viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M21.33 8.56c0-4.57-2.99-5.9-2.99-5.9-1.51-.69-4.1-.98-6.79-1h-.07c-2.69.02-5.28.31-6.79 1 0 0-2.99 1.33-2.99 5.9 0 1.04-.02 2.29.01 3.61.11 4.46.81 8.85 4.91 9.93 1.89.5 3.51.6 4.82.53 2.37-.13 3.7-.85 3.7-.85l-.08-1.72s-1.69.53-3.59.47c-1.88-.06-3.87-.2-4.17-2.51-.03-.21-.04-.43-.04-.66 0 0 1.85.45 4.19.56 1.43.07 2.77-.08 4.14-.25 2.61-.31 4.89-1.92 5.18-3.39.45-2.32.41-5.67.41-5.67zm-3.54 5.84h-2.16V9.11c0-1.11-.47-1.68-1.4-1.68-1.03 0-1.55.67-1.55 1.99v2.89h-2.14V9.42c0-1.32-.52-1.99-1.55-1.99-.93 0-1.4.57-1.4 1.68v5.29H5.53V8.95c0-1.11.28-2 .85-2.66.59-.66 1.36-.99 2.32-.99 1.11 0 1.95.43 2.51 1.28l.54.91.54-.91c.56-.85 1.4-1.28 2.51-1.28.96 0 1.73.33 2.32.99.57.66.85 1.55.85 2.66v5.45z"/></svg>',
    misskey: '<svg viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M5.4 4.2a2.6 2.6 0 0 0-3.2 2.5v10.6a2.6 2.6 0 0 0 5.2 0v-4.8l2.7 2.9a2.5 2.5 0 0 0 3.8 0l2.7-2.9v4.8a2.6 2.6 0 0 0 5.2 0V6.7a2.6 2.6 0 0 0-4.5-1.8L12 10.6 6.7 4.9a2.6 2.6 0 0 0-1.3-.7z"/></svg>',
    pleroma: '<svg viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M5 3h4v18H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2zm10 0h4a2 2 0 0 1 2 2v6h-6V3zm0 12h6v4a2 2 0 0 1-2 2h-4v-6z"/></svg>',
    sun: '<svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="4"/><path d="M12 2v2"/><path d="M12 20v2"/><path d="m4.93 4.93 1.41 1.41"/><path d="m17.66 17.66 1.41 1.41"/><path d="M2 12h2"/><path d="M20 12h2"/><path d="m6.34 17.66-1.41 1.41"/><path d="m19.07 4.93-1.41 1.41"/></svg>',
    moon: '<svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z"/></svg>',
  };

  function updateThemeIcon(theme) {
    const btn = document.getElementById('adminThemeToggle');
    if (btn) btn.innerHTML = theme === 'dark' ? ICONS.sun : ICONS.moon;
  }

  function initTheme() {
    const saved = localStorage.getItem('relay_theme');
    const prefersDark = window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches;
    const theme = saved || (prefersDark ? 'dark' : 'light');
    document.documentElement.setAttribute('data-theme', theme);
    updateThemeIcon(theme);
  }

  function toggleTheme() {
    const current = document.documentElement.getAttribute('data-theme') || 'light';
    const next = current === 'dark' ? 'light' : 'dark';
    document.documentElement.setAttribute('data-theme', next);
    localStorage.setItem('relay_theme', next);
    updateThemeIcon(next);
  }

  function escapeHTML(str) {
    return String(str ?? '')
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;')
      .replace(/'/g, '&#39;');
  }

  function domainHref(domain) {
    const clean = String(domain || '').trim();
    if (!/^[a-zA-Z0-9._:-]+$/.test(clean)) return '#';
    return 'https://' + clean;
  }

  function formatTime(ts) {
    if (!ts) return '暂无记录';
    return new Date(ts * 1000).toLocaleString('zh-CN', {
      year: 'numeric',
      month: '2-digit',
      day: '2-digit',
      hour: '2-digit',
      minute: '2-digit',
    });
  }

  function renderProtocolBadge(p) {
    if (p === 'follower') {
      return `<span class="badge badge-muted badge-icon-only" title="实例类型：LitePub / Actor 互关订阅" aria-label="LitePub Actor 订阅">${ICONS.actor}</span>`;
    }
    if (p === 'both') {
      return `<span class="badge badge-muted badge-icon-only" title="实例类型：双协议订阅 (Inbox + Actor)" aria-label="双协议订阅">${ICONS.both}</span>`;
    }
    return `<span class="badge badge-muted badge-icon-only" title="实例类型：Mastodon / Misskey (Inbox 订阅)" aria-label="Mastodon Inbox 订阅">${ICONS.inbox}</span>`;
  }

  function renderFavicon(item) {
    const clean = String(item.domain || '').trim();
    const labelSource = (item.nodeName && item.nodeName.trim()) || clean || '?';
    const initial = Array.from(labelSource)[0] || '?';
    let src = '';
    if (item.hasFavicon && clean) {
      src = `/api/public/favicon?domain=${encodeURIComponent(clean)}&v=${encodeURIComponent(String(item.lastCheckedAt || 1))}`;
    } else if (item.iconUrl && /^https?:\/\//i.test(item.iconUrl)) {
      src = item.iconUrl;
    } else if (/^[a-zA-Z0-9._:-]+$/.test(clean)) {
      src = `https://${clean}/favicon.ico`;
    }
    const imgHTML = src
      ? `<img src="${escapeHTML(src)}" alt="" loading="lazy" referrerpolicy="no-referrer" onload="this.classList.add('loaded')" onerror="this.remove()">`
      : '';
    return `<span class="site-favicon" aria-hidden="true"><span class="site-favicon-fallback">${escapeHTML(initial)}</span>${imgHTML}</span>`;
  }

  function softwareIcon(software) {
    const s = String(software || '').toLowerCase();
    if (s.includes('mastodon') || s.includes('glitch') || s.includes('hometown')) return ICONS.mastodon;
    if (s.includes('misskey') || s.includes('sharkey') || s.includes('firefish') || s.includes('calckey') || s.includes('iceshrimp')) return ICONS.misskey;
    if (s.includes('pleroma') || s.includes('akkoma')) return ICONS.pleroma;
    return ICONS.server;
  }

  function formatSoftware(software, version) {
    const map = {
      mastodon: 'Mastodon',
      misskey: 'Misskey',
      pleroma: 'Pleroma',
      akkoma: 'Akkoma',
      gotosocial: 'GoToSocial',
      sharkey: 'Sharkey',
      firefish: 'Firefish',
      calckey: 'Calckey',
      iceshrimp: 'Iceshrimp',
      pixelfed: 'Pixelfed',
      lemmy: 'Lemmy',
      peertube: 'PeerTube',
      friendica: 'Friendica',
      wordpress: 'WordPress',
    };
    const rawName = String(software || '').trim();
    const niceName = map[rawName.toLowerCase()] || rawName;
    const ver = String(version || '').trim();
    if (niceName && ver) return niceName + ' ' + ver;
    return niceName || ver;
  }

  function formatCount(val) {
    if (val === null || val === undefined || Number.isNaN(Number(val))) return '-';
    return Number(val).toLocaleString('zh-CN');
  }

  function renderMetricsHTML(item) {
    const hasAny = item.userCount !== undefined && item.userCount !== null ||
      item.postCount !== undefined && item.postCount !== null ||
      item.peerCount !== undefined && item.peerCount !== null;
    const versionHTML = renderVersionChip(item);
    if (!hasAny && !versionHTML) return '';
    const statsChips = hasAny
      ? `<span class="metric-chip" title="实例用户数" aria-label="实例用户数">${ICONS.users}<strong>${escapeHTML(formatCount(item.userCount))}</strong></span>
        <span class="metric-chip" title="实例消息数" aria-label="实例消息数">${ICONS.posts}<strong>${escapeHTML(formatCount(item.postCount))}</strong></span>
        <span class="metric-chip" title="实例互联数" aria-label="实例互联数">${ICONS.peers}<strong>${escapeHTML(formatCount(item.peerCount))}</strong></span>`
      : '';
    return `
      <div class="instance-stats tabular">
        ${statsChips}
        ${versionHTML}
      </div>`;
  }

  function renderInstanceTitle(item) {
    const hasName = item.nodeName && item.nodeName.trim() && item.nodeName.trim().toLowerCase() !== item.domain.toLowerCase();
    const href = domainHref(item.domain);
    const favicon = renderFavicon(item);
    const protocol = renderProtocolBadge(item.protocol);
    if (hasName) {
      return `${favicon}<span class="node-name-title">${escapeHTML(item.nodeName.trim())}</span><a class="domain-link mono" href="${href}" target="_blank" rel="noopener noreferrer">${escapeHTML(item.domain)}</a>${protocol}`;
    }
    return `${favicon}<a class="domain-link is-primary mono" href="${href}" target="_blank" rel="noopener noreferrer">${escapeHTML(item.domain)}</a>${protocol}`;
  }

  function renderVersionChip(item) {
    const fullLabel = formatSoftware(item.software, item.softwareVersion);
    if (!fullLabel) return '';
    const ver = String(item.softwareVersion || '').trim();
    const display = ver || fullLabel;
    return `<span class="metric-chip metric-chip-blue mono" title="实例程序与版本：${escapeHTML(fullLabel)}" aria-label="${escapeHTML(fullLabel)}">${softwareIcon(item.software)}<span>${escapeHTML(display)}</span></span>`;
  }

  function showToast(msg, type = 'default') {
    const container = document.getElementById('toastContainer');
    const el = document.createElement('div');
    el.className = 'toast' + (type === 'success' ? ' toast-success' : type === 'error' ? ' toast-error' : '');
    el.textContent = msg;
    container.appendChild(el);
    setTimeout(() => el.remove(), 3200);
  }

  async function apiRequest(path, options = {}) {
    const url = path.startsWith('/api/admin')
      ? apiBase + path.slice('/api/admin'.length)
      : path;
    const res = await fetch(url, {
      credentials: 'same-origin',
      headers: { 'Content-Type': 'application/json', ...(options.headers || {}) },
      ...options,
    });
    const body = await res.json().catch(() => ({}));
    if (res.status === 401 || res.status === 429) {
      showAuthView(true, state.data && state.data.relay, body.banned ? body.error : '');
      throw new Error(body.error || '请重新登录');
    }
    if (!res.ok) {
      throw new Error(body.error || ('请求失败 (HTTP ' + res.status + ')'));
    }
    return body;
  }

  function showAuthView(enabled, relayInfo, banMessage = '') {
    document.getElementById('dashboardScreen').classList.add('hidden');
    document.getElementById('authScreen').classList.remove('hidden');
    if (relayInfo && relayInfo.domain) {
      document.getElementById('authRelayDomain').textContent = relayInfo.domain;
    }
    document.getElementById('authDisabledBox').classList.toggle('hidden', enabled);
    document.getElementById('loginForm').classList.toggle('hidden', !enabled);
    const errEl = document.getElementById('loginError');
    const submitBtn = document.getElementById('loginSubmitBtn');
    const pwdInput = document.getElementById('passwordInput');
    if (banMessage) {
      errEl.textContent = banMessage;
      errEl.classList.remove('hidden');
      submitBtn.disabled = true;
      pwdInput.disabled = true;
    } else {
      submitBtn.disabled = false;
      pwdInput.disabled = false;
      if (enabled) {
        setTimeout(() => pwdInput.focus(), 50);
      }
    }
  }

  function showDashboardView() {
    document.getElementById('authScreen').classList.add('hidden');
    document.getElementById('dashboardScreen').classList.remove('hidden');
  }

  function openModal({ title, desc, extraHTML = '', confirmText = '确认', confirmClass = 'btn-danger-solid', onConfirm }) {
    document.getElementById('modalTitle').textContent = title;
    document.getElementById('modalDesc').textContent = desc;
    document.getElementById('modalExtra').innerHTML = extraHTML;
    const confirmBtn = document.getElementById('modalConfirmBtn');
    confirmBtn.textContent = confirmText;
    confirmBtn.className = 'btn ' + confirmClass;
    state.modalCallback = onConfirm;
    document.getElementById('modalBackdrop').classList.add('open');
  }

  function closeModal() {
    document.getElementById('modalBackdrop').classList.remove('open');
    state.modalCallback = null;
  }

  function setTab(tab) {
    state.activeTab = tab;
    document.querySelectorAll('.tab-btn').forEach((btn) => {
      btn.classList.toggle('active', btn.dataset.tab === tab);
    });
    document.getElementById('adminSearchWrap').classList.toggle('hidden', tab === 'settings');
    renderTab();
  }

  function renderOverview() {
    const d = state.data;
    if (!d) return;
    const relay = d.relay || {};
    document.title = (relay.serviceName || 'Activity-Relay') + ' · 管理面板';
    document.getElementById('adminRelayName').textContent = relay.serviceName || 'Activity-Relay';
    document.getElementById('adminRelayDomain').textContent = relay.domain || '';
    if (relay.icon && /^https?:\/\//i.test(relay.icon)) {
      const wrap = document.getElementById('adminRelayIcon');
      wrap.innerHTML = '';
      const img = document.createElement('img');
      img.src = relay.icon;
      img.alt = relay.serviceName || 'Relay Icon';
      wrap.appendChild(img);
    }

    const s = d.stats || {};
    document.getElementById('admTabJoined').textContent = String(s.joined || 0);
    document.getElementById('admTabUnreachable').textContent = String(s.unreachable || 0);
    document.getElementById('admTabBlocked').textContent = String(s.blocked || 0);
    document.getElementById('admTabPending').textContent = String(s.pending || 0);

    document.getElementById('adminFooterVersion').textContent =
      'Activity-Relay ' + (relay.version || '');
    document.getElementById('adminFooterUpdated').textContent =
      '最近同步：' + formatTime(d.generatedAt);

    // Prune stale selections
    const currentUnreachableSet = new Set((d.unreachable || []).map((i) => i.domain));
    for (const dom of Array.from(state.selectedUnreachable)) {
      if (!currentUnreachableSet.has(dom)) state.selectedUnreachable.delete(dom);
    }
  }

  function renderTab() {
    const subToolbar = document.getElementById('subToolbarContainer');
    const content = document.getElementById('adminContent');
    if (!state.data) return;
    const q = state.query.trim().toLowerCase();

    if (state.activeTab === 'joined') {
      subToolbar.innerHTML = '';
      const items = (state.data.joined || []).filter((item) =>
        !q ||
        item.domain.toLowerCase().includes(q) ||
        (item.inboxUrl || '').toLowerCase().includes(q) ||
        (item.software || '').toLowerCase().includes(q) ||
        (item.softwareVersion || '').toLowerCase().includes(q) ||
        (item.nodeName || '').toLowerCase().includes(q)
      );
      if (items.length === 0) {
        content.innerHTML = `
          <div class="empty-state">
            <h3>${q ? '未找到匹配的已加入联邦' : '暂无正常在线的联邦实例'}</h3>
            <p>${q ? '请尝试更换筛选条件。' : '当其他联邦实例订阅本中继后会显示在这里。'}</p>
          </div>`;
        return;
      }
      content.innerHTML = items.map((item) => {
        const statusBadge = item.status === 'online'
          ? '<span class="badge badge-green"><span class="dot dot-green"></span>在线</span>'
          : '<span class="badge badge-muted"><span class="dot dot-muted"></span>待检测</span>';
        const limitedBadge = item.limited ? '<span class="badge badge-indigo">限制转发</span>' : '';
        return `
          <div class="instance-row">
            <div class="instance-main">
              <div class="instance-info">
                <div class="instance-title-line">
                  ${renderInstanceTitle(item)}
                  ${statusBadge}
                  ${limitedBadge}
                </div>
                ${renderMetricsHTML(item)}
                <div class="instance-meta tabular">
                  ${item.inboxUrl ? `<span class="mono">${escapeHTML(item.inboxUrl)}</span>` : ''}
                  ${item.joinedAt ? `<span>加入时间：${escapeHTML(formatTime(item.joinedAt))}</span>` : ''}
                  <span>最近正常：${escapeHTML(formatTime(item.lastSuccessAt || item.lastCheckedAt))}</span>
                </div>
              </div>
            </div>
            <div class="instance-actions">
              <button class="btn btn-sm" type="button" data-action="check" data-domain="${escapeHTML(item.domain)}">检测</button>
              <button class="btn btn-sm" type="button" data-action="limit" data-domain="${escapeHTML(item.domain)}" data-limited="${item.limited ? '1' : '0'}">${item.limited ? '取消限制' : '限制'}</button>
              <button class="btn btn-sm btn-amber" type="button" data-action="delete" data-domain="${escapeHTML(item.domain)}" data-default-reject="1">删除</button>
              <button class="btn btn-sm btn-danger" type="button" data-action="block" data-domain="${escapeHTML(item.domain)}">拉黑</button>
            </div>
          </div>`;
      }).join('');
      return;
    }

    if (state.activeTab === 'unreachable') {
      const allUnreachable = state.data.unreachable || [];
      const items = allUnreachable.filter((item) =>
        !q ||
        item.domain.toLowerCase().includes(q) ||
        (item.lastError || '').toLowerCase().includes(q)
      );
      const allChecked = items.length > 0 && items.every((i) => state.selectedUnreachable.has(i.domain));
      const selectedCount = state.selectedUnreachable.size;

      subToolbar.innerHTML = `
        <div class="sub-toolbar">
          <div class="sub-toolbar-left">
            <label class="check-label">
              <input type="checkbox" class="instance-checkbox" id="selectAllUnreachable" ${allChecked ? 'checked' : ''} ${items.length === 0 ? 'disabled' : ''}>
              <span>全选当前列表 (<span class="tabular">${items.length}</span>)</span>
            </label>
            ${selectedCount > 0 ? `<button class="btn btn-sm btn-amber" type="button" id="deleteSelectedBtn">删除选中 (${selectedCount})</button>` : ''}
          </div>
          <div class="sub-toolbar-right">
            <button class="btn btn-sm btn-danger-solid" type="button" id="pruneAllUnreachableBtn" ${allUnreachable.length === 0 ? 'disabled' : ''}>
              一键清理全部失联 (${allUnreachable.length})
            </button>
          </div>
        </div>`;

      const selectAllEl = document.getElementById('selectAllUnreachable');
      if (selectAllEl) {
        selectAllEl.addEventListener('change', (e) => {
          items.forEach((i) => {
            if (e.target.checked) state.selectedUnreachable.add(i.domain);
            else state.selectedUnreachable.delete(i.domain);
          });
          renderTab();
        });
      }

      const deleteSelectedBtn = document.getElementById('deleteSelectedBtn');
      if (deleteSelectedBtn) {
        deleteSelectedBtn.addEventListener('click', () => {
          const domains = Array.from(state.selectedUnreachable);
          openModal({
            title: '批量删除失联联邦',
            desc: `确定要删除选中的 ${domains.length} 个失联联邦实例吗？删除后中继将不再向它们投递动态。`,
            confirmText: '确认删除',
            onConfirm: async () => {
              await apiRequest('/api/admin/domains/delete', {
                method: 'POST',
                body: JSON.stringify({ domains, sendReject: false }),
              });
              state.selectedUnreachable.clear();
              showToast(`已删除 ${domains.length} 个失联联邦`, 'success');
              await loadDashboard();
            },
          });
        });
      }

      const pruneBtn = document.getElementById('pruneAllUnreachableBtn');
      if (pruneBtn) {
        pruneBtn.addEventListener('click', () => {
          openModal({
            title: '一键清理全部已失联联邦',
            desc: `将永久移除当前所有 ${allUnreachable.length} 个失联联邦订阅记录及其健康缓存，避免 Worker 持续重试失效节点。`,
            confirmText: '一键清理',
            onConfirm: async () => {
              const res = await apiRequest('/api/admin/domains/prune-unreachable', {
                method: 'POST',
                body: JSON.stringify({ sendReject: false }),
              });
              state.selectedUnreachable.clear();
              showToast(`已清理 ${res.count || 0} 个失效联邦`, 'success');
              await loadDashboard();
            },
          });
        });
      }

      if (items.length === 0) {
        content.innerHTML = `
          <div class="empty-state">
            <h3>${q ? '未找到匹配的失联联邦' : '没有已失联或失效的联邦'}</h3>
            <p>${q ? '尝试更换关键词。' : '点击顶部「检测连通性」可主动扫描所有已加入联邦的在线状态。'}</p>
          </div>`;
        return;
      }

      content.innerHTML = items.map((item) => {
        const checked = state.selectedUnreachable.has(item.domain) ? 'checked' : '';
        return `
          <div class="instance-row">
            <div class="instance-main">
              <input type="checkbox" class="instance-checkbox" data-select-unreachable="${escapeHTML(item.domain)}" ${checked}>
              <div class="instance-info">
                <div class="instance-title-line">
                  ${renderInstanceTitle(item)}
                  <span class="badge badge-amber"><span class="dot dot-amber"></span>连续失败 ${escapeHTML(item.failCount || 1)} 次</span>
                </div>
                ${renderMetricsHTML(item)}
                <div class="instance-meta tabular">
                  ${item.joinedAt ? `<span>加入时间：${escapeHTML(formatTime(item.joinedAt))}</span>` : ''}
                  <span>首次异常：${escapeHTML(formatTime(item.firstFailedAt))}</span>
                  <span>最近失败：${escapeHTML(formatTime(item.lastFailedAt || item.lastCheckedAt))}</span>
                </div>
                ${item.lastError ? `<div class="error-line mono">${escapeHTML(item.lastError)}</div>` : ''}
              </div>
            </div>
            <div class="instance-actions">
              <button class="btn btn-sm" type="button" data-action="check" data-domain="${escapeHTML(item.domain)}">重测</button>
              <button class="btn btn-sm btn-amber" type="button" data-action="delete" data-domain="${escapeHTML(item.domain)}" data-default-reject="0">删除</button>
              <button class="btn btn-sm btn-danger" type="button" data-action="block" data-domain="${escapeHTML(item.domain)}">拉黑</button>
            </div>
          </div>`;
      }).join('');
      return;
    }

    if (state.activeTab === 'blocked') {
      subToolbar.innerHTML = `
        <div class="sub-toolbar">
          <form class="inline-form" id="addBlockForm">
            <input class="input mono" id="newBlockDomain" type="text" placeholder="输入要拉黑的联邦域名，如 spam.example.com" required>
            <input class="input" id="newBlockReason" type="text" placeholder="拉黑原因（可选，前台黑名单可见）">
            <button class="btn btn-danger-solid" type="submit">禁止并拉黑</button>
          </form>
        </div>`;

      document.getElementById('addBlockForm').addEventListener('submit', async (e) => {
        e.preventDefault();
        const domain = document.getElementById('newBlockDomain').value.trim();
        const reason = document.getElementById('newBlockReason').value.trim();
        if (!domain) return;
        try {
          await apiRequest('/api/admin/domains/block', {
            method: 'POST',
            body: JSON.stringify({ domain, reason, sendReject: true }),
          });
          showToast(`已拉黑 ${domain} 并自动移除其订阅`, 'success');
          await loadDashboard();
        } catch (err) {
          showToast(err.message, 'error');
        }
      });

      const items = (state.data.blocked || []).filter((item) =>
        !q ||
        item.domain.toLowerCase().includes(q) ||
        (item.reason || '').toLowerCase().includes(q)
      );

      if (items.length === 0) {
        content.innerHTML = `
          <div class="empty-state">
            <h3>${q ? '未找到匹配的拉黑域名' : '暂无已拉黑的联邦'}</h3>
            <p>${q ? '尝试更换搜索关键词。' : '在上方输入域名即可禁止不良联邦加入或转发内容。'}</p>
          </div>`;
        return;
      }

      content.innerHTML = items.map((item) => `
        <div class="instance-row">
          <div class="instance-main">
            <div class="instance-info">
              <div class="instance-title-line">
                <span class="domain-link mono">${escapeHTML(item.domain)}</span>
                <span class="badge badge-red"><span class="dot dot-red"></span>已禁止</span>
              </div>
              <div class="instance-meta tabular">
                <span>拉黑时间：${escapeHTML(formatTime(item.blockedAt))}</span>
              </div>
              <div class="reason-line">原因：${escapeHTML(item.reason || '未填写原因')}</div>
            </div>
          </div>
          <div class="instance-actions">
            <button class="btn btn-sm btn-green" type="button" data-action="unblock" data-domain="${escapeHTML(item.domain)}">解除拉黑</button>
          </div>
        </div>
      `).join('');
      return;
    }

    if (state.activeTab === 'pending') {
      const cfg = state.data.config || {};
      const allPending = state.data.pending || [];
      subToolbar.innerHTML = `
        <div class="sub-toolbar">
          <div class="sub-toolbar-left">
            <span class="badge ${cfg.manuallyAccept ? 'badge-amber' : 'badge-green'}">
              <span class="dot ${cfg.manuallyAccept ? 'dot-amber' : 'dot-green'}"></span>
              ${cfg.manuallyAccept ? '当前模式：需手动审核加入' : '当前模式：默认无需审核，自动加入'}
            </span>
            <button class="btn btn-sm" type="button" id="toggleJoinPolicyBtn">
              ${cfg.manuallyAccept ? '切换为无需审核（自动加入）' : '开启手动审核模式'}
            </button>
          </div>
          <div class="sub-toolbar-right">
            ${allPending.length > 0 ? `<button class="btn btn-sm btn-green" type="button" id="acceptAllPendingBtn">全部同意 (${allPending.length})</button>` : ''}
          </div>
        </div>`;

      document.getElementById('toggleJoinPolicyBtn').addEventListener('click', async () => {
        const nextManual = !cfg.manuallyAccept;
        try {
          await apiRequest('/api/admin/config', {
            method: 'POST',
            body: JSON.stringify({ manuallyAccept: nextManual }),
          });
          showToast(nextManual ? '已开启手动审核：新联邦需批准后加入' : '已切换为无需审核：新联邦将自动加入', 'success');
          await loadDashboard();
        } catch (err) {
          showToast(err.message, 'error');
        }
      });

      const acceptAllBtn = document.getElementById('acceptAllPendingBtn');
      if (acceptAllBtn) {
        acceptAllBtn.addEventListener('click', async () => {
          acceptAllBtn.disabled = true;
          try {
            const res = await apiRequest('/api/admin/pending/accept-all', {
              method: 'POST',
              body: JSON.stringify({}),
            });
            showToast(`已同意 ${res.count || 0} 个联邦加入中继`, 'success');
            await loadDashboard();
          } catch (err) {
            showToast(err.message, 'error');
            acceptAllBtn.disabled = false;
          }
        });
      }

      const items = allPending.filter((item) =>
        !q || item.domain.toLowerCase().includes(q)
      );
      if (items.length === 0) {
        content.innerHTML = `
          <div class="empty-state">
            <h3>暂无待审核的加入请求</h3>
            <p>${cfg.manuallyAccept ? '当前处于手动审核模式，有新联邦申请加入时会显示在这里。' : '当前为默认无需审核模式，新联邦订阅后会自动通过加入。'}</p>
          </div>`;
        return;
      }
      content.innerHTML = items.map((item) => `
        <div class="instance-row">
          <div class="instance-main">
            <div class="instance-info">
              <div class="instance-title-line">
                <a class="domain-link mono" href="${domainHref(item.domain)}" target="_blank" rel="noopener noreferrer">${escapeHTML(item.domain)}</a>
                <span class="badge badge-indigo">待审核</span>
              </div>
              <div class="instance-meta mono">
                ${item.actorId ? `<span>Actor: ${escapeHTML(item.actorId)}</span>` : ''}
              </div>
            </div>
          </div>
          <div class="instance-actions">
            <button class="btn btn-sm btn-green" type="button" data-action="pending-accept" data-domain="${escapeHTML(item.domain)}">同意加入</button>
            <button class="btn btn-sm btn-amber" type="button" data-action="pending-reject" data-domain="${escapeHTML(item.domain)}">拒绝</button>
            <button class="btn btn-sm btn-danger" type="button" data-action="pending-reject-block" data-domain="${escapeHTML(item.domain)}">拒绝并拉黑</button>
          </div>
        </div>
      `).join('');
      return;
    }

    // settings tab
    subToolbar.innerHTML = '';
    const cfg = state.data.config || {};
    const relay = state.data.relay || {};
    content.innerHTML = `
      <div class="settings-wrap">
        <div class="setting-item">
          <div>
            <div class="setting-title">中继站代号与订阅地址</div>
            <div class="setting-desc mono">
              代号：<strong>${escapeHTML(relay.handle || '-')}</strong>
              &nbsp;·&nbsp;
              Inbox：<strong>${escapeHTML(relay.inboxUrl || '-')}</strong>
              &nbsp;·&nbsp;
              Actor：<strong>${escapeHTML(relay.actorUrl || '-')}</strong>
            </div>
          </div>
        </div>

        <div class="setting-item">
          <div>
            <div class="setting-title">仅允许 Person 类型账号转发 (person-only)</div>
            <div class="setting-desc">开启后将屏蔽 Service / Application 机器人账号的动态转发。</div>
          </div>
          <label class="switch">
            <input type="checkbox" id="cfgPersonOnly" ${cfg.personOnly ? 'checked' : ''}>
            <span class="slider"></span>
          </label>
        </div>

        <div class="setting-item">
          <div>
            <div class="setting-title">
              手动审核联邦加入请求 (manually-accept)
              <span class="badge ${cfg.manuallyAccept ? 'badge-amber' : 'badge-green'}" style="margin-left:6px">
                ${cfg.manuallyAccept ? '需审核' : '默认：无需审核自动加入'}
              </span>
            </div>
            <div class="setting-desc">默认关闭：任何未被拉黑的联邦订阅后立即自动加入；开启后新订阅需在「待审核」中手动批准。</div>
          </div>
          <label class="switch">
            <input type="checkbox" id="cfgManuallyAccept" ${cfg.manuallyAccept ? 'checked' : ''}>
            <span class="slider"></span>
          </label>
        </div>

        <div class="setting-item">
          <div>
            <div class="setting-title">定时连通性检测周期</div>
            <div class="setting-desc tabular">
              自动扫描所有已加入联邦并更新在线/失联状态，修改后立即生效（服务启动 5 秒后也会自动检测一次）。当前连续投递失败失联阈值：<strong class="mono">${escapeHTML(cfg.unreachableThreshold || 3)}</strong> 次。
            </div>
          </div>
          <select class="input" id="cfgHealthInterval" style="width:auto;min-width:170px;background:var(--surface)">
            <option value="0" ${cfg.healthCheckInterval === '0' || cfg.healthCheckInterval === 'disabled' ? 'selected' : ''}>关闭定时检测</option>
            <option value="1m" ${cfg.healthCheckInterval === '1m' ? 'selected' : ''}>每 1 分钟</option>
            <option value="5m" ${cfg.healthCheckInterval === '5m' ? 'selected' : ''}>每 5 分钟</option>
            <option value="10m" ${cfg.healthCheckInterval === '10m' ? 'selected' : ''}>每 10 分钟（默认）</option>
            <option value="15m" ${cfg.healthCheckInterval === '15m' ? 'selected' : ''}>每 15 分钟</option>
            <option value="30m" ${cfg.healthCheckInterval === '30m' ? 'selected' : ''}>每 30 分钟</option>
            <option value="1h" ${cfg.healthCheckInterval === '1h' ? 'selected' : ''}>每 1 小时</option>
            ${cfg.healthCheckInterval && !['0', 'disabled', '1m', '5m', '10m', '15m', '30m', '1h'].includes(cfg.healthCheckInterval)
              ? `<option value="${escapeHTML(cfg.healthCheckInterval)}" selected>自定义 (${escapeHTML(cfg.healthCheckInterval)})</option>`
              : ''}
          </select>
        </div>
      </div>`;

    const saveConfig = async () => {
      try {
        await apiRequest('/api/admin/config', {
          method: 'POST',
          body: JSON.stringify({
            personOnly: document.getElementById('cfgPersonOnly').checked,
            manuallyAccept: document.getElementById('cfgManuallyAccept').checked,
            healthCheckInterval: document.getElementById('cfgHealthInterval').value,
          }),
        });
        showToast('中继设置已保存并立即生效', 'success');
        await loadDashboard();
      } catch (err) {
        showToast(err.message, 'error');
      }
    };
    document.getElementById('cfgPersonOnly').addEventListener('change', saveConfig);
    document.getElementById('cfgManuallyAccept').addEventListener('change', saveConfig);
    document.getElementById('cfgHealthInterval').addEventListener('change', saveConfig);
  }

  async function handleRowAction(btn) {
    const action = btn.dataset.action;
    const domain = btn.dataset.domain;
    if (!action || !domain) return;

    if (action === 'check') {
      btn.disabled = true;
      const orig = btn.textContent;
      btn.textContent = '检测中...';
      try {
        const res = await apiRequest('/api/admin/health/check', {
          method: 'POST',
          body: JSON.stringify({ domain }),
        });
        const ok = res.health && res.health.status === 'online';
        showToast(ok ? `${domain} 连通正常` : `${domain} 仍不可达`, ok ? 'success' : 'error');
        await loadDashboard();
      } catch (err) {
        showToast(err.message, 'error');
      } finally {
        btn.disabled = false;
        btn.textContent = orig;
      }
      return;
    }

    if (action === 'limit') {
      const nextLimited = btn.dataset.limited !== '1';
      try {
        await apiRequest('/api/admin/domains/limit', {
          method: 'POST',
          body: JSON.stringify({ domain, limited: nextLimited }),
        });
        showToast(nextLimited ? `已限制 ${domain} 转发` : `已取消 ${domain} 转发限制`, 'success');
        await loadDashboard();
      } catch (err) {
        showToast(err.message, 'error');
      }
      return;
    }

    if (action === 'delete') {
      const defaultReject = btn.dataset.defaultReject === '1';
      openModal({
        title: `删除联邦 ${domain}`,
        desc: '删除后该实例将从本中继的订阅/跟随列表中移除。',
        extraHTML: `
          <label class="check-label">
            <input type="checkbox" id="modalSendReject" ${defaultReject ? 'checked' : ''}>
            <span>向对方发送取消订阅 (Reject) 通知（已彻底失效的站点可取消勾选）</span>
          </label>`,
        confirmText: '确认删除',
        onConfirm: async () => {
          const sendReject = document.getElementById('modalSendReject').checked;
          await apiRequest('/api/admin/domains/delete', {
            method: 'POST',
            body: JSON.stringify({ domain, sendReject }),
          });
          showToast(`已删除 ${domain}`, 'success');
          await loadDashboard();
        },
      });
      return;
    }

    if (action === 'block') {
      openModal({
        title: `拉黑并禁止 ${domain}`,
        desc: '拉黑后将自动取消其订阅、拒绝其后续关注请求并阻止该域名的所有动态转发。',
        extraHTML: `
          <input class="input" id="modalBlockReason" type="text" placeholder="拉黑原因（可选，如：垃圾广告 / 违规站点）">
          <label class="check-label">
            <input type="checkbox" id="modalBlockReject" checked>
            <span>同时发送 Reject 取消订阅通知</span>
          </label>`,
        confirmText: '确认拉黑',
        onConfirm: async () => {
          const reason = document.getElementById('modalBlockReason').value.trim();
          const sendReject = document.getElementById('modalBlockReject').checked;
          await apiRequest('/api/admin/domains/block', {
            method: 'POST',
            body: JSON.stringify({ domain, reason, sendReject }),
          });
          showToast(`已拉黑 ${domain}`, 'success');
          await loadDashboard();
        },
      });
      return;
    }

    if (action === 'unblock') {
      try {
        await apiRequest('/api/admin/domains/unblock', {
          method: 'POST',
          body: JSON.stringify({ domain }),
        });
        showToast(`已解除对 ${domain} 的拉黑`, 'success');
        await loadDashboard();
      } catch (err) {
        showToast(err.message, 'error');
      }
      return;
    }

    if (action === 'pending-accept') {
      try {
        await apiRequest('/api/admin/pending/accept', {
          method: 'POST',
          body: JSON.stringify({ domain }),
        });
        showToast(`已同意 ${domain} 加入中继`, 'success');
        await loadDashboard();
      } catch (err) {
        showToast(err.message, 'error');
      }
      return;
    }

    if (action === 'pending-reject') {
      try {
        await apiRequest('/api/admin/pending/reject', {
          method: 'POST',
          body: JSON.stringify({ domain, block: false }),
        });
        showToast(`已拒绝 ${domain} 的加入请求`, 'success');
        await loadDashboard();
      } catch (err) {
        showToast(err.message, 'error');
      }
      return;
    }

    if (action === 'pending-reject-block') {
      openModal({
        title: `拒绝并拉黑 ${domain}`,
        desc: '拒绝此次加入请求并将该域名永久加入黑名单。',
        extraHTML: `<input class="input" id="modalPendingBlockReason" type="text" placeholder="拉黑原因（可选）">`,
        confirmText: '拒绝并拉黑',
        onConfirm: async () => {
          const reason = document.getElementById('modalPendingBlockReason').value.trim();
          await apiRequest('/api/admin/pending/reject', {
            method: 'POST',
            body: JSON.stringify({ domain, block: true, reason }),
          });
          showToast(`已拒绝并拉黑 ${domain}`, 'success');
          await loadDashboard();
        },
      });
    }
  }

  async function loadDashboard() {
    state.data = await apiRequest('/api/admin/dashboard');
    renderOverview();
    renderTab();
  }

  async function bootstrap() {
    initTheme();
    try {
      const res = await fetch(apiBase + '/auth/status', { credentials: 'same-origin' });
      const status = await res.json();
      if (!status.enabled) {
        showAuthView(false, status.relay);
        return;
      }
      if (status.banned) {
        const secs = status.retryAfter || 60;
        const msg = status.globalBan
          ? `检测到高频异常登录尝试，管理入口已临时锁定，请 ${secs} 秒后再试`
          : `失败次数过多，该 IP 已被临时封禁，请 ${secs} 秒后再试`;
        showAuthView(true, status.relay, msg);
        return;
      }
      if (!status.authenticated) {
        showAuthView(true, status.relay);
        return;
      }
      showDashboardView();
      await loadDashboard();
    } catch (err) {
      showToast('初始化失败：' + err.message, 'error');
    }
  }

  // Event bindings
  document.getElementById('adminThemeToggle').addEventListener('click', toggleTheme);
  document.getElementById('adminRefreshBtn').addEventListener('click', async () => {
    try {
      await loadDashboard();
      showToast('数据已刷新', 'success');
    } catch (err) {
      showToast(err.message, 'error');
    }
  });

  document.getElementById('checkAllBtn').addEventListener('click', async () => {
    const btn = document.getElementById('checkAllBtn');
    btn.disabled = true;
    const origHTML = btn.innerHTML;
    btn.innerHTML = `<svg class="spin" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M21 12a9 9 0 1 1-6.219-8.56"></path></svg><span>正在检测...</span>`;
    try {
      const res = await apiRequest('/api/admin/health/check', {
        method: 'POST',
        body: JSON.stringify({}),
      });
      const s = res.summary || {};
      showToast(`检测完成：共 ${s.total || 0} 个，在线 ${s.online || 0} 个，失联 ${s.unreachable || 0} 个`, 'success');
      await loadDashboard();
    } catch (err) {
      showToast(err.message, 'error');
    } finally {
      btn.disabled = false;
      btn.innerHTML = origHTML;
    }
  });

  document.getElementById('logoutBtn').addEventListener('click', async () => {
    await fetch(apiBase + '/logout', { method: 'POST', credentials: 'same-origin' });
    showAuthView(true, state.data && state.data.relay);
    document.getElementById('passwordInput').value = '';
    showToast('已退出登录');
  });

  document.getElementById('loginForm').addEventListener('submit', async (e) => {
    e.preventDefault();
    const errEl = document.getElementById('loginError');
    const submitBtn = document.getElementById('loginSubmitBtn');
    errEl.classList.add('hidden');
    submitBtn.disabled = true;
    try {
      const res = await fetch(apiBase + '/login', {
        method: 'POST',
        credentials: 'same-origin',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ password: document.getElementById('passwordInput').value }),
      });
      const body = await res.json().catch(() => ({}));
      if (!res.ok) {
        errEl.textContent = body.error || '登录失败';
        errEl.classList.remove('hidden');
        if (res.status === 429) {
          document.getElementById('passwordInput').disabled = true;
          return;
        }
        submitBtn.disabled = false;
        return;
      }
      document.getElementById('passwordInput').value = '';
      showDashboardView();
      await loadDashboard();
      showToast('欢迎回来', 'success');
    } catch (err) {
      errEl.textContent = err.message;
      errEl.classList.remove('hidden');
      submitBtn.disabled = false;
    } finally {
      if (!document.getElementById('passwordInput').disabled) {
        submitBtn.disabled = false;
      }
    }
  });

  document.querySelectorAll('.tab-btn').forEach((btn) => {
    btn.addEventListener('click', () => setTab(btn.dataset.tab));
  });

  document.getElementById('adminSearchInput').addEventListener('input', (e) => {
    state.query = e.target.value;
    renderTab();
  });

  document.getElementById('adminContent').addEventListener('click', (e) => {
    const btn = e.target.closest('button[data-action]');
    if (btn) handleRowAction(btn);
  });

  document.getElementById('adminContent').addEventListener('change', (e) => {
    const cb = e.target.closest('input[data-select-unreachable]');
    if (cb) {
      const dom = cb.dataset.selectUnreachable;
      if (cb.checked) state.selectedUnreachable.add(dom);
      else state.selectedUnreachable.delete(dom);
      renderTab();
    }
  });

  document.getElementById('modalCancelBtn').addEventListener('click', closeModal);
  document.getElementById('modalBackdrop').addEventListener('click', (e) => {
    if (e.target.id === 'modalBackdrop') closeModal();
  });
  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape') closeModal();
  });
  document.getElementById('modalConfirmBtn').addEventListener('click', async () => {
    if (!state.modalCallback) return;
    const confirmBtn = document.getElementById('modalConfirmBtn');
    confirmBtn.disabled = true;
    try {
      await state.modalCallback();
      closeModal();
    } catch (err) {
      showToast(err.message, 'error');
    } finally {
      confirmBtn.disabled = false;
    }
  });

  bootstrap();
})();
