(() => {
  const tokenMeta = document.querySelector('meta[name="csp-token"]');
  const token = tokenMeta ? tokenMeta.getAttribute('content') : '';
  if (window.location.search.includes('token=')) {
    window.history.replaceState(null, '', '/');
  }

  let savedCfg = null;
  let draftCfg = null;
  let dirty = false;

  // Canvas Preview & Visual Canvas Area state (kept separate from config.toml dirty tracking).
  let previewState = null;
  let snapshotWinW = 0;
  let snapshotWinH = 0;
  let draftRegion = null; // { x, y, width, height, win_width, win_height }

  const MIN_REGION_SIDE = 64;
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

    const upBtn = $('pv-btn-upload');
    const rmBtn = $('pv-btn-remove');
    if (upBtn) {
      upBtn.textContent = st.preview_enabled ? 'Update Canvas Preview' : 'Upload Canvas Preview';
      upBtn.disabled = !st.preview_configured || !st.discord;
    }
    if (rmBtn) {
      rmBtn.disabled = !st.preview_enabled;
    }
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

  document.querySelectorAll('[data-panel="general"] input, [data-panel="general"] select, [data-panel="discord"] input, [data-panel="discord"] select, [data-panel="tracking"] input, [data-panel="tracking"] select').forEach((el) => {
    el.addEventListener('input', onFormChanged);
    el.addEventListener('change', onFormChanged);
  });

  function setInlineMsg(id, message, kind) {
    const el = $(id);
    if (!el) return;
    if (!message) {
      el.classList.add('hidden');
      el.textContent = '';
      el.classList.remove('ok', 'err');
      return;
    }
    el.textContent = message;
    el.classList.remove('hidden', 'ok', 'err');
    if (kind) el.classList.add(kind);
  }

  function applyPreviewState(st) {
    previewState = st;
    $('pv-supa-url').value = st.url || '';
    $('pv-supa-bucket').value = st.bucket || 'csp-previews';
    $('pv-supa-key').value = '';
    $('pv-supa-key').placeholder = st.has_secret ? 'Saved — leave blank to keep' : 'sb_secret_...';
    $('pv-btn-forget-supa').disabled = !st.configured;
    $('pv-btn-forget-region').disabled = !(st.region && st.region.configured);

    if (st.region && st.region.configured) {
      if (!snapshotWinW) {
        $('pv-win-dims').textContent = `Saved area: ${st.region.width} × ${st.region.height} px inside ${st.region.win_width} × ${st.region.win_height} Paint window.`;
      }
      if (!draftRegion) {
        $('pv-reg-x').value = st.region.x;
        $('pv-reg-y').value = st.region.y;
        $('pv-reg-w').value = st.region.width;
        $('pv-reg-h').value = st.region.height;
      }
    } else if (!snapshotWinW) {
      $('pv-win-dims').textContent = 'No Paint snapshot captured yet — screenshots stay strictly in memory.';
      if (!draftRegion) {
        $('pv-reg-x').value = '';
        $('pv-reg-y').value = '';
        $('pv-reg-w').value = '';
        $('pv-reg-h').value = '';
      }
    }
  }

  function clampRegion(r) {
    const winW = r.win_width || snapshotWinW;
    const winH = r.win_height || snapshotWinH;
    if (winW < MIN_REGION_SIDE || winH < MIN_REGION_SIDE) return r;
    let w = Math.max(MIN_REGION_SIDE, Math.min(winW, Math.round(r.width || MIN_REGION_SIDE)));
    let h = Math.max(MIN_REGION_SIDE, Math.min(winH, Math.round(r.height || MIN_REGION_SIDE)));
    let x = Math.max(0, Math.min(winW - w, Math.round(r.x || 0)));
    let y = Math.max(0, Math.min(winH - h, Math.round(r.y || 0)));
    return { x, y, width: w, height: h, win_width: winW, win_height: winH };
  }

  function centerDefaultRegion(winW, winH) {
    const w = Math.max(MIN_REGION_SIDE, Math.round(winW * 0.55));
    const h = Math.max(MIN_REGION_SIDE, Math.round(winH * 0.7));
    return clampRegion({
      x: Math.round((winW - w) / 2),
      y: Math.round((winH - h) / 2),
      width: w,
      height: h,
      win_width: winW,
      win_height: winH,
    });
  }

  function renderCropUI() {
    if (!draftRegion || !snapshotWinW || !snapshotWinH) return;
    draftRegion = clampRegion(draftRegion);

    $('pv-reg-x').value = draftRegion.x;
    $('pv-reg-y').value = draftRegion.y;
    $('pv-reg-w').value = draftRegion.width;
    $('pv-reg-h').value = draftRegion.height;

    const img = $('pv-snapshot-img');
    const box = $('pv-crop-box');
    const dispW = img.clientWidth;
    const dispH = img.clientHeight;
    if (dispW > 0 && dispH > 0) {
      const sx = dispW / snapshotWinW;
      const sy = dispH / snapshotWinH;
      box.style.left = `${draftRegion.x * sx}px`;
      box.style.top = `${draftRegion.y * sy}px`;
      box.style.width = `${draftRegion.width * sx}px`;
      box.style.height = `${draftRegion.height * sy}px`;
    }
    $('pv-crop-badge').textContent = `${draftRegion.width} × ${draftRegion.height}`;
    $('pv-crop-meta').textContent = `${draftRegion.width} × ${draftRegion.height} px selection`;

    // Render live preview thumbnail onto square 136x136 canvas preserving aspect ratio (cover/contain).
    const canvas = $('pv-crop-canvas');
    const ctx = canvas.getContext('2d');
    ctx.fillStyle = '#0e1014';
    ctx.fillRect(0, 0, canvas.width, canvas.height);
    if (img.complete && img.naturalWidth > 0) {
      const scaleX = img.naturalWidth / snapshotWinW;
      const scaleY = img.naturalHeight / snapshotWinH;
      const srcX = draftRegion.x * scaleX;
      const srcY = draftRegion.y * scaleY;
      const srcW = draftRegion.width * scaleX;
      const srcH = draftRegion.height * scaleY;
      const fit = Math.min(canvas.width / draftRegion.width, canvas.height / draftRegion.height);
      const dw = draftRegion.width * fit;
      const dh = draftRegion.height * fit;
      const dx = (canvas.width - dw) / 2;
      const dy = (canvas.height - dh) / 2;
      ctx.drawImage(img, srcX, srcY, srcW, srcH, dx, dy, dw, dh);
    }
  }

  // Interactive drag / corner-resize / draw-new-box on Paint snapshot viewport.
  (() => {
    const viewport = $('pv-viewport');
    const box = $('pv-crop-box');
    const img = $('pv-snapshot-img');
    if (!viewport || !box || !img) return;

    let mode = null; // 'move' | 'draw' | 'nw' | 'ne' | 'sw' | 'se'
    let startPt = null;
    let origReg = null;

    function toWinCoords(ev) {
      const rect = img.getBoundingClientRect();
      const cx = Math.max(0, Math.min(rect.width, ev.clientX - rect.left));
      const cy = Math.max(0, Math.min(rect.height, ev.clientY - rect.top));
      return {
        x: Math.round((cx / Math.max(1, rect.width)) * snapshotWinW),
        y: Math.round((cy / Math.max(1, rect.height)) * snapshotWinH),
      };
    }

    viewport.addEventListener('pointerdown', (ev) => {
      if (!draftRegion || !snapshotWinW) return;
      const handle = ev.target.closest('.crop-handle');
      if (handle) {
        mode = handle.dataset.handle;
      } else if (ev.target === box || box.contains(ev.target)) {
        mode = 'move';
      } else {
        mode = 'draw';
      }
      startPt = toWinCoords(ev);
      origReg = { ...draftRegion };
      viewport.setPointerCapture(ev.pointerId);
      ev.preventDefault();
    });

    viewport.addEventListener('pointermove', (ev) => {
      if (!mode || !startPt || !origReg) return;
      const cur = toWinCoords(ev);
      const dx = cur.x - startPt.x;
      const dy = cur.y - startPt.y;

      if (mode === 'move') {
        draftRegion = clampRegion({ ...origReg, x: origReg.x + dx, y: origReg.y + dy });
      } else if (mode === 'draw') {
        const x1 = Math.max(0, Math.min(snapshotWinW, Math.min(startPt.x, cur.x)));
        const y1 = Math.max(0, Math.min(snapshotWinH, Math.min(startPt.y, cur.y)));
        const x2 = Math.max(0, Math.min(snapshotWinW, Math.max(startPt.x, cur.x)));
        const y2 = Math.max(0, Math.min(snapshotWinH, Math.max(startPt.y, cur.y)));
        draftRegion = clampRegion({
          x: x1,
          y: y1,
          width: Math.max(MIN_REGION_SIDE, x2 - x1),
          height: Math.max(MIN_REGION_SIDE, y2 - y1),
          win_width: snapshotWinW,
          win_height: snapshotWinH,
        });
      } else {
        let left = origReg.x;
        let top = origReg.y;
        let right = origReg.x + origReg.width;
        let bottom = origReg.y + origReg.height;
        if (mode === 'nw' || mode === 'sw') {
          left = Math.max(0, Math.min(right - MIN_REGION_SIDE, origReg.x + dx));
        }
        if (mode === 'ne' || mode === 'se') {
          right = Math.min(snapshotWinW, Math.max(left + MIN_REGION_SIDE, origReg.x + origReg.width + dx));
        }
        if (mode === 'nw' || mode === 'ne') {
          top = Math.max(0, Math.min(bottom - MIN_REGION_SIDE, origReg.y + dy));
        }
        if (mode === 'sw' || mode === 'se') {
          bottom = Math.min(snapshotWinH, Math.max(top + MIN_REGION_SIDE, origReg.y + origReg.height + dy));
        }
        draftRegion = clampRegion({
          x: left,
          y: top,
          width: right - left,
          height: bottom - top,
          win_width: snapshotWinW,
          win_height: snapshotWinH,
        });
      }
      renderCropUI();
    });

    const endDrag = () => {
      mode = null;
      startPt = null;
      origReg = null;
    };
    viewport.addEventListener('pointerup', endDrag);
    viewport.addEventListener('pointercancel', endDrag);
    window.addEventListener('resize', renderCropUI);
  })();

  ['pv-reg-x', 'pv-reg-y', 'pv-reg-w', 'pv-reg-h'].forEach((id) => {
    const el = $(id);
    if (!el) return;
    el.addEventListener('input', () => {
      if (!snapshotWinW || !snapshotWinH) return;
      draftRegion = {
        x: Number($('pv-reg-x').value) || 0,
        y: Number($('pv-reg-y').value) || 0,
        width: Number($('pv-reg-w').value) || MIN_REGION_SIDE,
        height: Number($('pv-reg-h').value) || MIN_REGION_SIDE,
        win_width: snapshotWinW,
        win_height: snapshotWinH,
      };
      renderCropUI();
    });
  });

  $('pv-btn-capture').addEventListener('click', async () => {
    const btn = $('pv-btn-capture');
    btn.disabled = true;
    btn.textContent = 'Capturing…';
    setInlineMsg('pv-region-msg', '');
    try {
      const snap = await api('POST', '/api/preview/snapshot');
      snapshotWinW = snap.win_width;
      snapshotWinH = snap.win_height;
      $('pv-win-dims').textContent = `Paint window: ${snapshotWinW} × ${snapshotWinH} px (in-memory only)`;

      const img = $('pv-snapshot-img');
      img.onload = () => {
        $('pv-stage-empty').classList.add('hidden');
        $('pv-viewport').classList.remove('hidden');
        const saved = previewState && previewState.region;
        if (
          saved &&
          saved.configured &&
          Math.abs(saved.win_width - snapshotWinW) <= 4 &&
          Math.abs(saved.win_height - snapshotWinH) <= 4
        ) {
          draftRegion = clampRegion({ ...saved, win_width: snapshotWinW, win_height: snapshotWinH });
        } else {
          draftRegion = centerDefaultRegion(snapshotWinW, snapshotWinH);
        }
        $('pv-btn-save-region').disabled = false;
        $('pv-btn-center-region').disabled = false;
        renderCropUI();
      };
      img.src = snap.image_data_url;
    } catch (err) {
      setInlineMsg('pv-region-msg', err.message, 'err');
    } finally {
      btn.disabled = false;
      btn.textContent = 'Capture Paint Window';
    }
  });

  $('pv-btn-center-region').addEventListener('click', () => {
    if (!snapshotWinW || !snapshotWinH) return;
    draftRegion = centerDefaultRegion(snapshotWinW, snapshotWinH);
    renderCropUI();
  });

  $('pv-btn-save-region').addEventListener('click', async () => {
    if (!draftRegion) return;
    try {
      const next = await api('POST', '/api/preview/region', clampRegion(draftRegion));
      applyPreviewState(next);
      setInlineMsg('pv-region-msg', `Saved Canvas Area (${next.region.width} × ${next.region.height} px inside ${next.region.win_width} × ${next.region.win_height} Paint window).`, 'ok');
      await refreshStatus();
    } catch (err) {
      setInlineMsg('pv-region-msg', err.message, 'err');
    }
  });

  $('pv-btn-forget-region').addEventListener('click', async () => {
    try {
      const next = await api('DELETE', '/api/preview/region');
      applyPreviewState(next);
      setInlineMsg('pv-region-msg', 'Saved docked Canvas Area cleared.', 'ok');
      await refreshStatus();
    } catch (err) {
      setInlineMsg('pv-region-msg', err.message, 'err');
    }
  });

  $('pv-btn-save-supa').addEventListener('click', async () => {
    const btn = $('pv-btn-save-supa');
    btn.disabled = true;
    btn.textContent = 'Testing…';
    setInlineMsg('pv-supa-msg', '');
    try {
      const next = await api('POST', '/api/preview/config', {
        url: $('pv-supa-url').value.trim(),
        secret_key: $('pv-supa-key').value.trim(),
        bucket: $('pv-supa-bucket').value.trim(),
      });
      applyPreviewState(next);
      setInlineMsg('pv-supa-msg', `Verified bucket "${next.bucket}" and saved credentials privately in %LOCALAPPDATA%\\CSPPresence.`, 'ok');
      await refreshStatus();
    } catch (err) {
      setInlineMsg('pv-supa-msg', err.message, 'err');
    } finally {
      btn.disabled = false;
      btn.textContent = 'Save & Test';
    }
  });

  $('pv-btn-forget-supa').addEventListener('click', async () => {
    if (!window.confirm('Remove saved BYO Supabase credentials and clear any active Canvas Preview?')) {
      return;
    }
    try {
      const next = await api('DELETE', '/api/preview/config');
      applyPreviewState(next);
      setInlineMsg('pv-supa-msg', 'Saved Supabase credentials removed.', 'ok');
      await refreshStatus();
    } catch (err) {
      setInlineMsg('pv-supa-msg', err.message, 'err');
    }
  });

  $('pv-btn-upload').addEventListener('click', async () => {
    const btn = $('pv-btn-upload');
    btn.disabled = true;
    setInlineMsg('pv-action-status', '');
    try {
      const res = await api('POST', '/api/preview/upload');
      setInlineMsg('pv-action-status', `Uploaded Canvas Preview (${(res.bytes / 1024).toFixed(1)} KiB PNG). Discord updates within ~15s.`, 'ok');
      await refreshStatus();
    } catch (err) {
      setInlineMsg('pv-action-status', err.message, 'err');
    } finally {
      await refreshStatus();
    }
  });

  $('pv-btn-remove').addEventListener('click', async () => {
    const btn = $('pv-btn-remove');
    btn.disabled = true;
    setInlineMsg('pv-action-status', '');
    try {
      await api('POST', '/api/preview/remove');
      setInlineMsg('pv-action-status', 'Canvas Preview removed from Supabase. Discord reverts to the CSP logo.', 'ok');
      await refreshStatus();
    } catch (err) {
      setInlineMsg('pv-action-status', err.message, 'err');
    } finally {
      await refreshStatus();
    }
  });

  $('pv-btn-copy-sql').addEventListener('click', async () => {
    const btn = $('pv-btn-copy-sql');
    try {
      await navigator.clipboard.writeText($('pv-sql-code').textContent);
      btn.textContent = 'Copied!';
      setTimeout(() => { btn.textContent = 'Copy SQL'; }, 1500);
    } catch (_) {
      btn.textContent = 'Select & Copy';
    }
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
    if (document.hidden) return;
    try {
      renderStatus(await api('GET', '/api/status'));
    } catch (_) {}
  }

  document.addEventListener('visibilitychange', () => {
    if (!document.hidden) {
      refreshStatus();
    }
  });

  async function init() {
    try {
      const [st, cfg, pv] = await Promise.all([
        api('GET', '/api/status'),
        api('GET', '/api/config'),
        api('GET', '/api/preview/config'),
      ]);
      renderStatus(st);
      savedCfg = cfg;
      draftCfg = JSON.parse(JSON.stringify(cfg));
      populateForm(draftCfg);
      applyPreviewState(pv);
      setInterval(refreshStatus, 2500);
    } catch (err) {
      const banner = $('load-error');
      banner.textContent = err.message;
      banner.classList.remove('hidden');
    }
  }

  init();
})();
