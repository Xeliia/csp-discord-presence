(() => {
  const tokenMeta = document.querySelector('meta[name="csp-token"]');
  const token = tokenMeta ? tokenMeta.getAttribute('content') : '';
  if (window.location.search.includes('token=')) {
    window.history.replaceState(null, '', '/');
  }

  let savedCfg = null;
  let draftCfg = null;
  let dirty = false;

  const $ = (id) => document.getElementById(id);

  function showTab(name) {
    document.querySelectorAll('.nav-item').forEach((btn) => {
      btn.classList.toggle('active', btn.dataset.tab === name);
    });
    document.querySelectorAll('.panel').forEach((panel) => {
      panel.classList.toggle('active', panel.dataset.panel === name);
    });
  }

  document.querySelectorAll('.nav-item').forEach((btn) => {
    btn.addEventListener('click', () => showTab(btn.dataset.tab));
  });
  document.querySelectorAll('[data-jump]').forEach((btn) => {
    btn.addEventListener('click', () => showTab(btn.dataset.jump));
  });

  async function api(method, path, body) {
    const opts = {
      method,
      headers: { 'X-CSP-Token': token },
    };
    if (body !== undefined) {
      opts.headers['Content-Type'] = 'application/json';
      opts.body = JSON.stringify(body);
    }
    const resp = await fetch(path, opts);
    const data = await resp.json().catch(() => ({}));
    if (!resp.ok) {
      throw new Error(data.error || `Request failed (${resp.status})`);
    }
    return data;
  }

  function formatDuration(sec) {
    if (!sec || sec < 60) return `${sec || 0}s`;
    const m = Math.floor(sec / 60);
    const h = Math.floor(m / 60);
    if (h > 0) return `${h}h ${String(m % 60).padStart(2, '0')}m`;
    return `${m}m ${String(sec % 60).padStart(2, '0')}s`;
  }

  function renderStatus(data) {
    const st = data.status || {};
    $('sidebar-version').textContent = data.version || 'Settings';
    $('about-version').textContent = data.version || 'dev';
    $('about-config-path').textContent = data.config_path || 'Default';

    $('sidebar-activity').textContent = st.activity || 'Unknown';
    $('sidebar-connection').textContent = st.connection || '';
    const dot = $('sidebar-dot');
    dot.classList.remove('ok', 'warn');
    if (st.paused || st.hidden) {
      dot.classList.add('warn');
    } else if (st.connection === 'Discord connected') {
      dot.classList.add('ok');
    }

    $('live-activity').textContent = st.activity || '—';
    $('live-connection').textContent = st.connection || '—';

    const today = data.today || {};
    if (today.available) {
      $('live-today').textContent = `${formatDuration(today.duration_sec)} (${today.projects} projects)`;
    } else {
      $('live-today').textContent = st.tracking ? 'Unavailable' : 'History off';
    }

    const hideBtn = $('btn-hide');
    hideBtn.disabled = !st.discord;
    hideBtn.textContent = st.hidden ? 'Show Discord activity' : 'Hide Discord';
    hideBtn.classList.toggle('active', !!st.hidden);

    const pauseBtn = $('btn-pause');
    pauseBtn.textContent = st.paused ? 'Resume watcher' : 'Pause watcher';
    pauseBtn.classList.toggle('active', !!st.paused);

    $('pv-cred-status').textContent = st.preview_configured ? 'Configured (saved locally)' : 'Not set up';
    $('pv-region-status').textContent = st.region_configured ? 'Calibrated' : 'Not set up (floating works auto)';
    $('pv-active-status').textContent = st.preview_enabled ? 'Uploaded & active' : 'Inactive';
  }

  function splitCSV(text) {
    return text.split(',').map((s) => s.trim()).filter(Boolean);
  }

  function populateForm(cfg) {
    $('g-tray').checked = !!cfg.general.tray;
    $('g-exit').checked = !!cfg.general.exit_when_csp_closes;
    $('g-startup').checked = !!cfg.general.start_with_windows;
    $('g-ocr').checked = !!cfg.general.title_ocr;
    $('g-log').value = cfg.general.log_level || 'info';
    $('p-names').value = (cfg.process.executable_names || []).join(', ');

    $('d-enabled').checked = !!cfg.discord.enabled;
    $('d-name').checked = !!cfg.discord.show_document_name;
    $('d-priv-name').checked = !!cfg.discord.allow_name_with_private_history;
    $('d-dims').checked = !!cfg.discord.show_canvas_dimensions;
    $('d-docked-dims').checked = !!cfg.discord.show_docked_dimensions;
    $('d-time').checked = !!cfg.discord.show_project_time;
    $('d-appid').value = cfg.discord.application_id || '';
    $('d-user').value = cfg.discord.username || '';
    $('d-logo').value = cfg.discord.csp_logo_asset_key || '';
    $('d-workspace').value = cfg.discord.csp_workspace_asset_key || '';

    $('t-enabled').checked = !!cfg.tracking.enabled;
    $('t-private').checked = !!cfg.tracking.private_history;
    $('t-bg').checked = !!cfg.tracking.count_background_time;
    $('t-idle').checked = !!cfg.tracking.count_idle_time;
    $('t-unsaved').checked = !!cfg.tracking.track_unsaved_documents;
    $('t-patterns').value = (cfg.tracking.default_name_patterns || []).join(', ');

    $('a-idle').value = cfg.activity.idle_threshold_minutes;
    $('a-poll').value = cfg.activity.monitor_interval_seconds;
    $('a-dormant').value = cfg.activity.dormant_interval_seconds;
    $('t-checkpoint').value = cfg.tracking.checkpoint_interval_seconds;

    updateDiscordMock();
  }

  function readForm() {
    const next = JSON.parse(JSON.stringify(savedCfg));
    next.general.tray = $('g-tray').checked;
    next.general.exit_when_csp_closes = $('g-exit').checked;
    next.general.start_with_windows = $('g-startup').checked;
    next.general.title_ocr = $('g-ocr').checked;
    next.general.log_level = $('g-log').value;
    next.process.executable_names = splitCSV($('p-names').value);

    next.discord.enabled = $('d-enabled').checked;
    next.discord.show_document_name = $('d-name').checked;
    next.discord.allow_name_with_private_history = $('d-priv-name').checked;
    next.discord.show_canvas_dimensions = $('d-dims').checked;
    next.discord.show_docked_dimensions = $('d-docked-dims').checked;
    next.discord.show_project_time = $('d-time').checked;
    next.discord.application_id = $('d-appid').value.trim();
    next.discord.username = $('d-user').value.trim();
    next.discord.csp_logo_asset_key = $('d-logo').value.trim();
    next.discord.csp_workspace_asset_key = $('d-workspace').value.trim();

    next.tracking.enabled = $('t-enabled').checked;
    next.tracking.private_history = $('t-private').checked;
    next.tracking.count_background_time = $('t-bg').checked;
    next.tracking.count_idle_time = $('t-idle').checked;
    next.tracking.track_unsaved_documents = $('t-unsaved').checked;
    next.tracking.default_name_patterns = splitCSV($('t-patterns').value);

    next.activity.idle_threshold_minutes = Number($('a-idle').value) || 0;
    next.activity.monitor_interval_seconds = Number($('a-poll').value) || 0;
    next.activity.dormant_interval_seconds = Number($('a-dormant').value) || 0;
    next.tracking.checkpoint_interval_seconds = Number($('t-checkpoint').value) || 0;
    return next;
  }

  function updateDiscordMock() {
    if (!draftCfg) return;
    const d = draftCfg.discord;
    const showName = d.show_document_name && (!draftCfg.tracking.private_history || d.allow_name_with_private_history);
    $('mock-details').textContent = showName ? 'Drawing: Sample_Artwork' : 'Currently Drawing';

    const stateParts = [];
    if (d.show_canvas_dimensions) stateParts.push('3500 × 4500 px');
    if (d.show_project_time) stateParts.push('Work time: 28h 18m');
    $('mock-state').textContent = stateParts.join(' · ') || ' ';

    const badge = $('preview-small-badge');
    badge.classList.toggle('hidden', !d.csp_logo_asset_key);
  }

  function setSaveBar(visible, message, kind) {
    const bar = $('save-bar');
    const msg = $('save-message');
    bar.classList.toggle('hidden', !visible);
    msg.textContent = message || 'You have unsaved changes.';
    msg.classList.remove('ok', 'err');
    if (kind) msg.classList.add(kind);
  }

  function onFormChanged() {
    if (!savedCfg) return;
    draftCfg = readForm();
    updateDiscordMock();
    dirty = JSON.stringify(draftCfg) !== JSON.stringify(savedCfg);
    if (dirty) {
      setSaveBar(true, 'You have unsaved changes.', '');
    } else {
      setSaveBar(false, '', '');
    }
  }

  document.querySelectorAll('input, select').forEach((el) => {
    el.addEventListener('input', onFormChanged);
    el.addEventListener('change', onFormChanged);
  });

  $('btn-discard').addEventListener('click', () => {
    if (!savedCfg) return;
    draftCfg = JSON.parse(JSON.stringify(savedCfg));
    populateForm(draftCfg);
    dirty = false;
    setSaveBar(false, '', '');
  });

  $('btn-save').addEventListener('click', async () => {
    try {
      const next = readForm();
      await api('POST', '/api/config', next);
      savedCfg = next;
      draftCfg = JSON.parse(JSON.stringify(next));
      dirty = false;
      setSaveBar(true, 'Saved to config.toml — restart CSP Presence to apply watcher changes.', 'ok');
    } catch (err) {
      setSaveBar(true, err.message, 'err');
    }
  });

  $('btn-hide').addEventListener('click', async () => {
    try {
      renderStatus(await api('POST', '/api/actions/hide'));
    } catch (_) {}
  });

  $('btn-pause').addEventListener('click', async () => {
    try {
      renderStatus(await api('POST', '/api/actions/pause'));
    } catch (_) {}
  });

  async function refreshStatus() {
    try {
      renderStatus(await api('GET', '/api/status'));
    } catch (_) {}
  }

  async function init() {
    try {
      const [st, cfg] = await Promise.all([api('GET', '/api/status'), api('GET', '/api/config')]);
      renderStatus(st);
      savedCfg = cfg;
      draftCfg = JSON.parse(JSON.stringify(cfg));
      populateForm(draftCfg);
      setInterval(refreshStatus, 2500);
    } catch (err) {
      const banner = $('load-error');
      banner.textContent = err.message;
      banner.classList.remove('hidden');
    }
  }

  init();
})();
