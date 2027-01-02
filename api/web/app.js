(function () {
  const state = {
    data: null,
    activeTab: 'joined',
    query: '',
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
    const btn = document.getElementById('themeToggle');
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
    const d = new Date(ts * 1000);
    return d.toLocaleString('zh-CN', {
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
    setTimeout(() => {
      el.remove();
    }, 2800);
  }

  function setTab(tab) {
    state.activeTab = tab;
    document.querySelectorAll('.tab-btn').forEach((btn) => {
      const active = btn.dataset.tab === tab;
      btn.classList.toggle('active', active);
      btn.setAttribute('aria-selected', String(active));
    });
    renderList();
  }

  function renderRelayInfo(data) {
    const relay = data.relay || {};
    document.title = (relay.serviceName || 'Activity-Relay') + ' · 联邦中继列表';
    document.getElementById('relayName').textContent = relay.serviceName || 'Activity-Relay';
    document.getElementById('relayDomain').textContent = relay.domain || '';
    document.getElementById('relaySummary').textContent =
      relay.summary || 'ActivityPub 联邦中继服务，帮助不同实例之间高效同步公开动态。';
    document.getElementById('inboxUrl').textContent = relay.inboxUrl || '-';
    document.getElementById('actorUrl').textContent = relay.actorUrl || '-';
    document.getElementById('relayHandle').textContent = relay.handle || (relay.domain ? '@relay@' + relay.domain : '-');

    const policyBadge = document.getElementById('joinPolicyBadge');
    if (policyBadge) {
      if (relay.manuallyAccept) {
        policyBadge.className = 'badge badge-amber';
        policyBadge.innerHTML = '<span class="dot dot-amber"></span>需管理员审核加入';
      } else {
        policyBadge.className = 'badge badge-green';
        policyBadge.innerHTML = '<span class="dot dot-green"></span>无需审核 · 自动加入';
      }
    }

    if (relay.icon && /^https?:\/\//i.test(relay.icon)) {
      const iconWrap = document.getElementById('relayIcon');
      iconWrap.innerHTML = '';
      const img = document.createElement('img');
      img.src = relay.icon;
      img.alt = relay.serviceName || 'Relay Icon';
      iconWrap.appendChild(img);
    }

    const stats = data.stats || {};
    document.getElementById('tabCountJoined').textContent = String(stats.joined || 0);
    document.getElementById('tabCountUnreachable').textContent = String(stats.unreachable || 0);
    document.getElementById('tabCountBlocked').textContent = String(stats.blocked || 0);

    document.getElementById('footerVersion').textContent =
      'Powered by Activity-Relay ' + (relay.version || '');
    document.getElementById('footerUpdated').textContent =
      '数据更新时间：' + formatTime(data.generatedAt);
  }

  function renderList() {
    const container = document.getElementById('listContainer');
    if (!state.data) return;

    const q = state.query.trim().toLowerCase();

    if (state.activeTab === 'joined') {
      const items = (state.data.joined || []).filter((item) =>
        !q ||
        item.domain.toLowerCase().includes(q) ||
        (item.software || '').toLowerCase().includes(q) ||
        (item.softwareVersion || '').toLowerCase().includes(q) ||
        (item.nodeName || '').toLowerCase().includes(q)
      );
      if (items.length === 0) {
        container.innerHTML = `
          <div class="empty-state">
            <h3>${q ? '未找到匹配的已加入联邦' : '暂无已加入中继的联邦实例'}</h3>
            <p>${q ? '尝试更换搜索关键词。' : '使用上方订阅地址即可将实例接入本中继。'}</p>
          </div>`;
        return;
      }
      container.innerHTML = items.map((item) => {
        const statusBadge = item.status === 'online'
          ? '<span class="badge badge-green"><span class="dot dot-green"></span>在线</span>'
          : '<span class="badge badge-muted"><span class="dot dot-muted"></span>已加入</span>';
        const limitedBadge = item.limited
          ? '<span class="badge badge-indigo">限制转发</span>'
          : '';
        const checkedInfo = item.lastSuccessAt
          ? '最近正常通信：' + escapeHTML(formatTime(item.lastSuccessAt))
          : (item.lastCheckedAt ? '最近检测：' + escapeHTML(formatTime(item.lastCheckedAt)) : '等待首次通信或检测');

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
                  ${item.joinedAt ? `<span>加入时间：${escapeHTML(formatTime(item.joinedAt))}</span>` : ''}
                  <span>${checkedInfo}</span>
                </div>
              </div>
            </div>
          </div>`;
      }).join('');
      return;
    }

    if (state.activeTab === 'unreachable') {
      const items = (state.data.unreachable || []).filter((item) =>
        !q ||
        item.domain.toLowerCase().includes(q) ||
        (item.lastError || '').toLowerCase().includes(q) ||
        (item.software || '').toLowerCase().includes(q) ||
        (item.nodeName || '').toLowerCase().includes(q)
      );
      if (items.length === 0) {
        container.innerHTML = `
          <div class="empty-state">
            <h3>${q ? '未找到匹配的失联联邦' : '当前没有失联联邦'}</h3>
            <p>${q ? '尝试更换搜索关键词。' : '所有已加入的联邦实例目前连接状态正常。'}</p>
          </div>`;
        return;
      }
      container.innerHTML = items.map((item) => `
        <div class="instance-row">
          <div class="instance-main">
            <div class="instance-info">
              <div class="instance-title-line">
                ${renderInstanceTitle(item)}
                <span class="badge badge-amber"><span class="dot dot-amber"></span>已失联 · 失败 ${escapeHTML(item.failCount || 1)} 次</span>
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
        </div>
      `).join('');
      return;
    }

    // blocked tab
    const items = (state.data.blocked || []).filter((item) =>
      !q ||
      item.domain.toLowerCase().includes(q) ||
      (item.reason || '').toLowerCase().includes(q)
    );
    if (items.length === 0) {
      container.innerHTML = `
        <div class="empty-state">
          <h3>${q ? '未找到匹配的拉黑联邦' : '当前黑名单为空'}</h3>
          <p>${q ? '尝试更换搜索关键词。' : '目前尚未禁止任何联邦实例。'}</p>
        </div>`;
      return;
    }
    container.innerHTML = items.map((item) => `
      <div class="instance-row">
        <div class="instance-main">
          <div class="instance-info">
            <div class="instance-title-line">
              <span class="domain-link mono">${escapeHTML(item.domain)}</span>
              <span class="badge badge-red"><span class="dot dot-red"></span>已拉黑</span>
            </div>
            <div class="instance-meta tabular">
              <span>拉黑时间：${escapeHTML(formatTime(item.blockedAt))}</span>
            </div>
            <div class="reason-line">原因：${escapeHTML(item.reason || '违反中继使用规则')}</div>
          </div>
        </div>
      </div>
    `).join('');
  }

  async function loadData(showFeedback = false) {
    try {
      const res = await fetch('/api/public/status', { cache: 'no-store' });
      if (!res.ok) throw new Error('HTTP ' + res.status);
      state.data = await res.json();
      renderRelayInfo(state.data);
      renderList();
      if (showFeedback) showToast('列表已刷新', 'success');
    } catch (err) {
      document.getElementById('listContainer').innerHTML = `
        <div class="empty-state">
          <h3>加载失败</h3>
          <p>${escapeHTML(err.message)}</p>
        </div>`;
      if (showFeedback) showToast('刷新失败：' + err.message, 'error');
    }
  }

  initTheme();

  document.getElementById('themeToggle').addEventListener('click', toggleTheme);
  document.getElementById('refreshBtn').addEventListener('click', () => loadData(true));
  document.getElementById('searchInput').addEventListener('input', (e) => {
    state.query = e.target.value;
    renderList();
  });

  document.querySelectorAll('.tab-btn').forEach((btn) => {
    btn.addEventListener('click', () => setTab(btn.dataset.tab));
  });

  document.querySelectorAll('[data-copy]').forEach((btn) => {
    btn.addEventListener('click', async () => {
      const target = document.getElementById(btn.dataset.copy);
      if (!target || !target.textContent || target.textContent === '-') return;
      try {
        await navigator.clipboard.writeText(target.textContent);
        showToast('已复制订阅地址', 'success');
      } catch {
        showToast('复制失败，请手动选中复制', 'error');
      }
    });
  });

  loadData(false);
})();
