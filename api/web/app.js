(function () {
  const state = {
    data: null,
    activeTab: 'joined',
    query: '',
  };

  function initTheme() {
    const saved = localStorage.getItem('relay_theme');
    const prefersDark = window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches;
    const theme = saved || (prefersDark ? 'dark' : 'light');
    document.documentElement.setAttribute('data-theme', theme);
  }

  function toggleTheme() {
    const current = document.documentElement.getAttribute('data-theme') || 'light';
    const next = current === 'dark' ? 'light' : 'dark';
    document.documentElement.setAttribute('data-theme', next);
    localStorage.setItem('relay_theme', next);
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

  function protocolLabel(p) {
    if (p === 'subscriber') return 'Mastodon / Inbox';
    if (p === 'follower') return 'LitePub / Actor';
    if (p === 'both') return '双协议订阅';
    return 'ActivityPub';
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
    if (!hasAny) return '';
    return `
      <div class="instance-stats tabular">
        <span class="metric-chip">用户 <strong>${escapeHTML(formatCount(item.userCount))}</strong></span>
        <span class="metric-chip">消息 <strong>${escapeHTML(formatCount(item.postCount))}</strong></span>
        <span class="metric-chip">互联 <strong>${escapeHTML(formatCount(item.peerCount))}</strong></span>
      </div>`;
  }

  function renderVersionBadge(item) {
    const label = formatSoftware(item.software, item.softwareVersion);
    if (!label) return '';
    return `<span class="badge badge-blue mono">${escapeHTML(label)}</span>`;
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
    ['statCardJoined', 'statCardUnreachable', 'statCardBlocked'].forEach((id) => {
      const el = document.getElementById(id);
      if (el) el.classList.remove('is-active');
    });
    const map = {
      joined: 'statCardJoined',
      unreachable: 'statCardUnreachable',
      blocked: 'statCardBlocked',
    };
    const activeStat = document.getElementById(map[tab]);
    if (activeStat) activeStat.classList.add('is-active');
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
    document.getElementById('statTotal').textContent = String(stats.totalJoined || 0);
    document.getElementById('statJoined').textContent = String(stats.joined || 0);
    document.getElementById('statUnreachable').textContent = String(stats.unreachable || 0);
    document.getElementById('statBlocked').textContent = String(stats.blocked || 0);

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
        const nodeNameHTML = item.nodeName && item.nodeName.toLowerCase() !== item.domain.toLowerCase()
          ? `<span class="node-name">${escapeHTML(item.nodeName)}</span>`
          : '';
        const checkedInfo = item.lastSuccessAt
          ? '最近正常通信：' + escapeHTML(formatTime(item.lastSuccessAt))
          : (item.lastCheckedAt ? '最近检测：' + escapeHTML(formatTime(item.lastCheckedAt)) : '等待首次通信或检测');

        return `
          <div class="instance-row">
            <div class="instance-main">
              <div class="instance-info">
                <div class="instance-title-line">
                  <a class="domain-link mono" href="${domainHref(item.domain)}" target="_blank" rel="noopener noreferrer">${escapeHTML(item.domain)}</a>
                  ${nodeNameHTML}
                  ${statusBadge}
                  ${renderVersionBadge(item)}
                  <span class="badge badge-muted">${escapeHTML(protocolLabel(item.protocol))}</span>
                  ${limitedBadge}
                </div>
                ${renderMetricsHTML(item)}
                <div class="instance-meta tabular">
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
                <a class="domain-link mono" href="${domainHref(item.domain)}" target="_blank" rel="noopener noreferrer">${escapeHTML(item.domain)}</a>
                <span class="badge badge-amber"><span class="dot dot-amber"></span>已失联 · 失败 ${escapeHTML(item.failCount || 1)} 次</span>
                ${renderVersionBadge(item)}
                <span class="badge badge-muted">${escapeHTML(protocolLabel(item.protocol))}</span>
              </div>
              ${renderMetricsHTML(item)}
              <div class="instance-meta tabular">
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

  document.querySelectorAll('[data-tab-jump]').forEach((card) => {
    card.addEventListener('click', () => setTab(card.dataset.tabJump));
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
