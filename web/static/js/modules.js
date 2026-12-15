/**
 * RailCompanion — Interactive Sub-Page Controllers for All 4 Modules
 * Wires SplitRoute, BerthSwap, Coach Assistance, and Upgrade Your Seat to live Go REST APIs.
 */

(function () {
  async function apiFetch(url, options = {}) {
    const res = await fetch(url, {
      headers: { 'Content-Type': 'application/json', ...(options.headers || {}) },
      ...options,
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) {
      throw new Error(data.error || `Request failed (${res.status})`);
    }
    return data;
  }

  function getPassenger() {
    if (typeof AppState !== 'undefined' && AppState.currentPassenger) {
      return AppState.currentPassenger;
    }
    try {
      const saved = localStorage.getItem('railcompanion_passenger');
      if (saved) return JSON.parse(saved);
    } catch (_) {}
    return {
      pnr: '8291038472',
      name: 'Priya Singh',
      trainNumber: '18102',
      coachNumber: 'S1',
      berthNumber: 2,
      berthType: 'MB',
      coachClass: 'SL',
      fromStation: 'DLI',
      toStation: 'GAYA',
    };
  }

  function esc(str) {
    return String(str ?? '')
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;');
  }

  async function syncPassengerFromDB() {
    const p = getPassenger();
    try {
      const dbPnr = await apiFetch(`/api/pnr?pnr=${encodeURIComponent(p.pnr)}`);
      const updated = {
        ...p,
        name: dbPnr.passenger_name || p.name,
        coachNumber: dbPnr.coach_number || p.coachNumber,
        berthNumber: dbPnr.berth_number || p.berthNumber,
        berthType: dbPnr.berth_type || p.berthType,
        coachClass: dbPnr.coach_class || p.coachClass,
        currentStatus: dbPnr.current_status || p.currentStatus,
      };
      if (typeof AppState !== 'undefined') {
        AppState.currentPassenger = updated;
      }
      localStorage.setItem('railcompanion_passenger', JSON.stringify(updated));
      if (typeof updateDashboardHeader === 'function') {
        updateDashboardHeader();
      }
      return updated;
    } catch (_) {
      return p;
    }
  }

  // =========================================================================
  // MODULE 1: SPLITROUTE ENGINE
  // =========================================================================
  let stationsLoaded = false;

  async function initSplitRoute() {
    if (stationsLoaded) return;
    const fromSel = document.getElementById('sr-from');
    const toSel = document.getElementById('sr-to');
    if (!fromSel || !toSel) return;

    try {
      const stations = await apiFetch('/api/stations');
      const optionsHtml = stations
        .map((s) => `<option value="${esc(s.code)}">${esc(s.name)} (${esc(s.code)})</option>`)
        .join('');
      fromSel.innerHTML = optionsHtml;
      toSel.innerHTML = optionsHtml;
      fromSel.value = 'JAT';
      toSel.value = 'RNC';
      stationsLoaded = true;
    } catch (err) {
      document.getElementById('splitroute-results').innerHTML =
        `<div class="panel-card empty-state-msg">Unable to load stations: ${esc(err.message)}</div>`;
    }
  }

  async function searchSplitRoutes(e) {
    if (e) e.preventDefault();
    const from = document.getElementById('sr-from').value;
    const to = document.getElementById('sr-to').value;
    const date = document.getElementById('sr-date').value;
    const resultsEl = document.getElementById('splitroute-results');
    resultsEl.innerHTML = '<div class="panel-card empty-state-msg">Scanning 64-bit berth masks and 2-hop connections...</div>';

    try {
      const data = await apiFetch(`/api/routes/split?from=${encodeURIComponent(from)}&to=${encodeURIComponent(to)}&date=${encodeURIComponent(date)}`);
      const routes = Array.isArray(data) ? data : (data.options || []);
      if (routes.length === 0) {
        resultsEl.innerHTML = `<div class="panel-card empty-state-msg">No direct or 2-hop split routes found between <strong>${esc(from)}</strong> and <strong>${esc(to)}</strong> on ${esc(date)}.</div>`;
        return;
      }

      resultsEl.innerHTML = routes.map((opt, idx) => {
        const isSplit = opt.type === 'SPLIT_2_HOP' || opt.route_type === 'SPLIT_2HOP' || (opt.legs && opt.legs.length > 1);
        const legs = opt.legs || [];
        const duration = opt.total_duration_minutes ?? opt.total_duration_mins ?? 0;
        const distance = opt.total_distance_km ?? 0;
        const layover = opt.layover_minutes ?? opt.layover_mins ?? 0;
        const junctionCode = opt.junction_station?.code || legs[0]?.to_station?.code || '';
        const badge = isSplit
          ? '<span class="pill-badge pill-gold">★ Smart 2-Hop Split</span>'
          : '<span class="pill-badge pill-green">✓ Direct Train</span>';

        const legsHtml = isSplit && legs.length >= 2
          ? `<div class="route-legs-grid">
              ${renderLegBox(legs[0], 'Leg 1')}
              <div class="layover-connector">🕒 Layover: ${esc(layover)} mins<br>at ${esc(junctionCode)}</div>
              ${renderLegBox(legs[1], 'Leg 2')}
            </div>`
          : `<div style="margin-top:10px;">${legs.map((l, i) => renderLegBox(l, `Train ${i + 1}`)).join('')}</div>`;

        return `
          <div class="route-result-card">
            <div style="display:flex; justify-content:space-between; align-items:center; flex-wrap:wrap; gap:8px;">
              <div>
                <strong style="font-family: var(--font-serif); font-size: 17px; color: var(--navy);">Option ${idx + 1}: ${esc(from)} → ${esc(to)}</strong>
                <span style="margin-left:10px; font-size:13px; color:var(--text-secondary);">Total Duration: <strong>${esc(duration)} mins</strong> • Distance: <strong>${esc(distance)} km</strong></span>
              </div>
              ${badge}
            </div>
            ${legsHtml}
          </div>`;
      }).join('');
    } catch (err) {
      resultsEl.innerHTML = `<div class="panel-card empty-state-msg" style="color:#B91C1C;">${esc(err.message)}</div>`;
    }
  }

  function renderLegBox(leg, label) {
    const seats = leg.available_seats ?? leg.seats_available ?? 0;
    const statusCls = seats > 0 ? 'pill-green' : 'pill-red';
    const fromCode = typeof leg.from_station === 'object' ? leg.from_station?.code : (leg.from_station || leg.from_code);
    const toCode = typeof leg.to_station === 'object' ? leg.to_station?.code : (leg.to_station || leg.to_code);
    return `
      <div class="route-leg-box">
        <div style="display:flex; justify-content:space-between; align-items:center; margin-bottom:4px;">
          <span style="font-size:12px; font-weight:700; color:var(--navy);">${esc(label)}: ${esc(leg.train_number)}</span>
          <span class="pill-badge ${statusCls}">${seats > 0 ? `${seats} Seats Avail` : 'Waitlist'}</span>
        </div>
        <div style="font-size:13px; color:var(--text-secondary); margin-bottom:4px;">${esc(leg.train_name || '')}</div>
        <div style="font-size:13.5px; font-weight:600; color:var(--navy);">
          ${esc(fromCode)} (${esc(leg.departure_time)}) → ${esc(toCode)} (${esc(leg.arrival_time)})
        </div>
      </div>`;
  }

  // =========================================================================
  // MODULE 2: BERTHSWAP LOUNGE
  // =========================================================================
  let reasonsLoaded = false;
  const bsKnownSeatByPNR = {};
  let bsAutoPollTimer = null;

  function seatKey(p) {
    return `${p.coachNumber}-${p.berthNumber}-${p.berthType}`;
  }

  function renderActiveBerthSummary(p) {
    const badge = document.getElementById('bs-pnr-badge');
    const summary = document.getElementById('bs-seat-summary');
    if (badge) badge.textContent = `PNR: ${p.pnr}`;
    if (summary) {
      summary.innerHTML =
        `<strong>${esc(p.name)}</strong> • Train ${esc(p.trainNumber)} • Coach <strong>${esc(p.coachNumber)}</strong>, Berth <strong>${esc(p.berthNumber)} (${esc(p.berthType)})</strong> • Class: <strong>${esc(p.coachClass)}</strong>`;
    }
  }

  function checkAndShowSwapConfirmation(p) {
    const currentKey = seatKey(p);
    if (bsKnownSeatByPNR[p.pnr] && bsKnownSeatByPNR[p.pnr] !== currentKey) {
      bsKnownSeatByPNR[p.pnr] = currentKey;
      const matchEl = document.getElementById('bs-match-container');
      if (matchEl) {
        matchEl.innerHTML = '<div class="eft-boarding-pass"><strong>🎉 Berth Swap Confirmed!</strong> Congratulations, your berth has been swapped! Check your updated seat in <strong>Your Active Berth</strong> above.</div>';
      }
      return true;
    }
    bsKnownSeatByPNR[p.pnr] = currentKey;
    return false;
  }

  function startBerthSwapAutoPoll() {
    if (bsAutoPollTimer) clearInterval(bsAutoPollTimer);
    bsAutoPollTimer = setInterval(async () => {
      if (typeof AppState === 'undefined' || AppState.activeView !== 'view-berthswap') {
        return;
      }
      const p = await syncPassengerFromDB();
      renderActiveBerthSummary(p);
      const changed = checkAndShowSwapConfirmation(p);
      if (changed) {
        loadPendingSwaps();
      }
    }, 5000);
  }

  async function initBerthSwap() {
    const p = await syncPassengerFromDB();
    bsKnownSeatByPNR[p.pnr] = seatKey(p);
    renderActiveBerthSummary(p);
    startBerthSwapAutoPoll();

    if (!reasonsLoaded) {
      try {
        const reasons = await apiFetch('/api/swaps/reasons');
        const sel = document.getElementById('bs-reason');
        sel.innerHTML = Object.entries(reasons)
          .map(([k, v]) => `<option value="${esc(k)}">${esc(v)}</option>`)
          .join('');
        reasonsLoaded = true;
      } catch (err) {
        console.error('Failed to load swap reasons:', err);
      }
    }
    loadPendingSwaps();
  }

  async function loadPendingSwaps() {
    const p = await syncPassengerFromDB();
    renderActiveBerthSummary(p);
    checkAndShowSwapConfirmation(p);
    const listEl = document.getElementById('bs-pending-list');
    const refreshBtn = document.getElementById('bs-refresh-pending');
    const statusEl = document.getElementById('bs-refresh-status');
    if (refreshBtn) {
      refreshBtn.disabled = true;
      refreshBtn.textContent = '↻ Refreshing...';
    }
    listEl.innerHTML = '<div class="empty-state-msg">Refreshing open swap requests...</div>';
    try {
      const pending = await apiFetch(`/api/swaps/pending?class=${encodeURIComponent(p.coachClass || 'SL')}`);
      if (statusEl) {
        statusEl.textContent = `✓ Updated at ${new Date().toLocaleTimeString()} • Showing ${Array.isArray(pending) ? pending.length : 0} open request(s) in ${p.coachClass || 'SL'}`;
      }
      if (!Array.isArray(pending) || pending.length === 0) {
        listEl.innerHTML = `<div class="empty-state-msg">No open swap requests in <strong>${esc(p.coachClass)}</strong> class right now. Post yours on the left!</div>`;
        return;
      }
      listEl.innerHTML = pending.map((item) => `
        <div style="background:#FFFFFF; border:1px solid #C5D6EA; border-radius:12px; padding:12px 14px; margin-bottom:10px;">
          <div style="display:flex; justify-content:space-between; align-items:center;">
            <strong style="color:var(--navy); font-size:13.5px;">${esc(item.passenger_name || 'Passenger')} (Coach ${esc(item.coach_number || '?')}-${esc(item.current_berth_number || '?')})</strong>
            <span class="pill-badge pill-gold">${esc(item.current_berth_type)} → Wants ${esc(item.preferred_berth_type)}</span>
          </div>
          <div style="font-size:12.5px; color:var(--text-secondary); margin-top:4px;">PNR ${esc(item.requester_pnr)} • Reason: ${esc(item.reason)} • Status: ${esc(item.status)}</div>
        </div>
      `).join('');
    } catch (err) {
      listEl.innerHTML = `<div class="empty-state-msg" style="color:#B91C1C;">${esc(err.message)}</div>`;
    } finally {
      if (refreshBtn) {
        refreshBtn.disabled = false;
        refreshBtn.textContent = '↻ Refresh';
      }
    }
  }

  async function submitSwapRequest(e) {
    e.preventDefault();
    const p = await syncPassengerFromDB();
    const preferred = document.querySelector('input[name="bs-berth"]:checked')?.value || 'LB';
    const reason = document.getElementById('bs-reason').value;
    const matchEl = document.getElementById('bs-match-container');

    try {
      const res = await apiFetch('/api/swaps/request', {
        method: 'POST',
        body: JSON.stringify({
          requester_pnr: p.pnr,
          preferred_berth_type: preferred,
          reason,
        }),
      });

      const otp = res.handshake_otp || res.shared_otp;
      if (res.match && otp) {
        const matchedReqs = res.match.requests || [];
        const swapIds = res.match.swap_ids || matchedReqs.map((r) => r.id);
        const holdKey = res.match.hold_key || res.match.hold_token || '';
        const swapIDA = swapIds[0] || (res.request && res.request.id) || 0;
        const swapIDB = swapIds[1] || 0;
        const matchLabel = res.match.type || res.match.match_type || '2-Way';
        matchEl.innerHTML = `
          <div class="otp-handshake-box">
            <div style="font-weight:700; color:#92400E; font-size:14.5px;">⚡ Instant ${esc(matchLabel)} Match Found!</div>
            <div style="font-size:13px; color:#78350F; margin-top:4px;">5-minute Redis hold lease active. Share this mutual handshake OTP with your matched co-passenger:</div>
            <div class="otp-digits-display">${esc(otp)}</div>
            <div style="display:flex; gap:10px; margin-top:8px; align-items:center;">
              <input type="text" id="bs-otp-input" class="field-input" placeholder="Enter 6-digit OTP" value="${esc(otp)}" style="max-width:180px;">
              <button type="button" id="bs-confirm-otp-btn" class="btn-navy-pill">Confirm & Swap →</button>
            </div>
          </div>`;

        document.getElementById('bs-confirm-otp-btn').addEventListener('click', async () => {
          const enteredOtp = document.getElementById('bs-otp-input').value.trim();
          try {
            await apiFetch('/api/swaps/confirm', {
              method: 'POST',
              body: JSON.stringify({ swap_id_a: swapIDA, swap_id_b: swapIDB, hold_key: holdKey, otp: enteredOtp }),
            });
            matchEl.innerHTML = '<div class="eft-boarding-pass"><strong>🎉 Berth Swap Confirmed!</strong> Congratulations, your berth has been swapped! Check your updated seat in <strong>Your Active Berth</strong> above.</div>';
            const updatedP = await syncPassengerFromDB();
            bsKnownSeatByPNR[updatedP.pnr] = seatKey(updatedP);
            renderActiveBerthSummary(updatedP);
            loadPendingSwaps();
          } catch (confirmErr) {
            alert(`OTP verification failed: ${confirmErr.message}`);
          }
        });
      } else {
        matchEl.innerHTML = `
          <div style="margin-top:14px; background:#EFF6FF; border:1px solid #BFDBFE; border-radius:12px; padding:12px 14px; font-size:13px; color:#1E40AF;">
            ✓ Request posted (wants <strong>${esc(preferred)}</strong> in <strong>${esc(p.coachClass)}</strong>). Waiting for a matching co-passenger!
          </div>`;
      }
      loadPendingSwaps();
    } catch (err) {
      matchEl.innerHTML = `<div style="margin-top:12px; color:#B91C1C; font-size:13px;">${esc(err.message)}</div>`;
    }
  }

  // =========================================================================
  // MODULE 3: COACH ASSISTANCE
  // =========================================================================
  let categoriesLoaded = false;

  function renderCoachAssistSeatSummary(p) {
    const badge = document.getElementById('ca-pnr-badge');
    const summary = document.getElementById('ca-seat-summary');
    if (badge) badge.textContent = `PNR: ${p.pnr}`;
    if (summary) {
      summary.innerHTML =
        `<strong>${esc(p.name)}</strong> • Train ${esc(p.trainNumber)} • Coach <strong>${esc(p.coachNumber)}</strong>, Berth <strong>${esc(p.berthNumber)} (${esc(p.berthType)})</strong> • Class: <strong>${esc(p.coachClass)}</strong>`;
    }
  }

  async function initCoachAssist() {
    const p = await syncPassengerFromDB();
    renderCoachAssistSeatSummary(p);
    document.getElementById('ca-queue-title').textContent = `My Assistance Tickets (${p.name})`;

    if (!categoriesLoaded) {
      try {
        const cats = await apiFetch('/api/assist/categories');
        const sel = document.getElementById('ca-category');
        sel.innerHTML = Object.entries(cats)
          .map(([key, info]) => `<option value="${esc(key)}">${esc(info.Label || key)} (Priority: ${esc(info.Priority)} • Score ${esc(info.Score)})</option>`)
          .join('');
        categoriesLoaded = true;
      } catch (err) {
        console.error('Failed to load categories:', err);
      }
    }
    loadPassengerTickets();
  }

  function getSavedPassengerTickets(pnr) {
    try {
      const all = JSON.parse(localStorage.getItem('railcompanion_my_tickets') || '{}');
      return all[pnr] || [];
    } catch (_) {
      return [];
    }
  }

  function savePassengerTicket(pnr, ticket) {
    try {
      const all = JSON.parse(localStorage.getItem('railcompanion_my_tickets') || '{}');
      const list = all[pnr] || [];
      all[pnr] = [ticket, ...list.filter((t) => t.ticket_number !== ticket.ticket_number)];
      localStorage.setItem('railcompanion_my_tickets', JSON.stringify(all));
    } catch (_) {}
  }

  async function createAssistTicket(category, description) {
    const p = getPassenger();
    const feedbackEl = document.getElementById('ca-created-feedback');
    try {
      const ticket = await apiFetch('/api/assist/tickets', {
        method: 'POST',
        body: JSON.stringify({ pnr_number: p.pnr, category, description }),
      });

      savePassengerTicket(p.pnr, ticket);

      const isUrgent = ticket.priority === 'CRITICAL' || category === 'WOMEN_SAFETY_ALERT';
      feedbackEl.innerHTML = `
        <div style="background:${isUrgent ? '#FEF2F2' : '#ECFDF5'}; border:1.5px solid ${isUrgent ? '#FCA5A5' : '#6EE7B7'}; border-radius:12px; padding:14px;">
          <div style="font-weight:700; color:${isUrgent ? '#991B1B' : '#065F46'};">
            Ticket #${esc(ticket.ticket_number)} — ${esc(ticket.status)}
          </div>
          <div style="font-size:13px; color:#334155; margin-top:4px;">
            Auto-assigned to <strong>${esc(ticket.assigned_staff_id)}</strong> (${esc(ticket.assigned_staff_role)}) for Coach ${esc(ticket.coach_number)}
          </div>
          <div class="fsm-stepper">
            <span class="fsm-step done">✓ ASSIGNED</span>
            <span class="fsm-step">OPEN</span>
            <span class="fsm-step">IN_PROGRESS</span>
            <span class="fsm-step">RESOLVED</span>
          </div>
        </div>`;
      loadPassengerTickets();
    } catch (err) {
      feedbackEl.innerHTML = `<div style="color:#B91C1C; font-size:13px;">${esc(err.message)}</div>`;
    }
  }

  async function loadPassengerTickets() {
    const p = await syncPassengerFromDB();
    renderCoachAssistSeatSummary(p);
    const listEl = document.getElementById('ca-queue-list');
    const refreshBtn = document.getElementById('ca-refresh-queue');
    const statusEl = document.getElementById('ca-refresh-status');
    if (refreshBtn) {
      refreshBtn.disabled = true;
      refreshBtn.textContent = '↻ Refreshing...';
    }
    listEl.innerHTML = '<div class="empty-state-msg">Refreshing your tickets...</div>';
    try {
      const myTickets = await apiFetch(`/api/assist/my-tickets?pnr=${encodeURIComponent(p.pnr)}`);
      if (statusEl) {
        statusEl.textContent = `✓ Updated at ${new Date().toLocaleTimeString()} • ${Array.isArray(myTickets) ? myTickets.length : 0} ticket(s) found`;
      }
      if (!Array.isArray(myTickets) || myTickets.length === 0) {
        listEl.innerHTML = `<div class="empty-state-msg">No assistance tickets raised yet for PNR <strong>${esc(p.pnr)}</strong>.</div>`;
        return;
      }

      listEl.innerHTML = myTickets.map((t) => {
        const status = t.status || 'ASSIGNED';
        const stepAssigned = 'done';
        const stepOpen = status === 'OPEN' ? 'active' : (status === 'IN_PROGRESS' || status === 'RESOLVED' ? 'done' : '');
        const stepProgress = status === 'IN_PROGRESS' ? 'active' : (status === 'RESOLVED' ? 'done' : '');
        const stepResolved = status === 'RESOLVED' ? 'done' : '';

        return `
          <div style="background:#FFFFFF; border:1px solid #C5D6EA; border-radius:12px; padding:12px 14px; margin-bottom:10px;">
            <div style="display:flex; justify-content:space-between; align-items:center; gap:8px;">
              <strong style="color:var(--navy); font-size:13.5px;">#${esc(t.ticket_number)} (Coach ${esc(t.coach_number)})</strong>
              <span class="pill-badge ${t.priority === 'CRITICAL' ? 'pill-red' : 'pill-navy'}">${esc(t.category)}</span>
            </div>
            <div style="font-size:12.5px; color:var(--text-secondary); margin:4px 0;">
              ${esc(t.description)} • Assigned to: <strong>${esc(t.assigned_staff_id || 'COACH_ATTENDANT')}</strong>
            </div>
            <div class="fsm-stepper">
              <span class="fsm-step ${stepAssigned}">✓ ASSIGNED</span>
              <span class="fsm-step ${stepOpen}">OPEN</span>
              <span class="fsm-step ${stepProgress}">IN PROGRESS</span>
              <span class="fsm-step ${stepResolved}">RESOLVED</span>
            </div>
          </div>`;
      }).join('');
    } catch (err) {
      listEl.innerHTML = `<div class="empty-state-msg" style="color:#B91C1C;">${esc(err.message)}</div>`;
    } finally {
      if (refreshBtn) {
        refreshBtn.disabled = false;
        refreshBtn.textContent = '↻ Refresh';
      }
    }
  }

  // =========================================================================
  // MODULE 4: UPGRADE YOUR SEAT (VACANTRADAR)
  // =========================================================================
  const eftReceiptsByPNR = {};

  function renderEFTReceipt(p, pass, targetClass) {
    return `
      <div class="eft-boarding-pass">
        <div style="display:flex; justify-content:space-between; align-items:center; flex-wrap:wrap; gap:8px;">
          <strong style="font-size:16px; color:#065F46;">🎉 Official Digital EFT Receipt #${esc(pass.eft_receipt_number || pass.receipt_number)}</strong>
          <span class="pill-badge pill-green">UPGRADED & CONFIRMED</span>
        </div>
        <div style="margin-top:8px; font-size:14px; color:#064E3B;">
          Passenger: <strong>${esc(pass.passenger_name || p.name)}</strong> • New Seat: <strong>Coach ${esc(pass.new_coach)}, Berth ${esc(pass.new_berth)} (${esc(pass.new_coach_class || targetClass)})</strong> • Total Paid: <strong>₹${esc(pass.upgrade_fare_paid ?? pass.total_paid ?? pass.upgrade_fare)}</strong>
        </div>
      </div>`;
  }

  async function initVacantRadar() {
    const p = await syncPassengerFromDB();
    document.getElementById('vr-journey-summary').textContent =
      `${p.name} • Current Seat: Coach ${p.coachNumber}-${p.berthNumber} (${p.coachClass}) • ${p.fromStation} → ${p.toStation}`;
    const eftEl = document.getElementById('vr-eft-receipt');
    if (eftEl) {
      eftEl.innerHTML = eftReceiptsByPNR[p.pnr] || '';
    }
    if (p.coachClass === '3A') {
      document.getElementById('vr-target-class').value = '2A';
    } else if (p.coachClass === 'SL') {
      document.getElementById('vr-target-class').value = '3A';
    }
    scanVacancies();
  }

  async function scanVacancies() {
    const p = await syncPassengerFromDB();
    document.getElementById('vr-journey-summary').textContent =
      `${p.name} • Current Seat: Coach ${p.coachNumber}-${p.berthNumber} (${p.coachClass}) • ${p.fromStation} → ${p.toStation}`;
    const targetClass = document.getElementById('vr-target-class').value || '3A';
    const resultsEl = document.getElementById('vr-results-container');
    resultsEl.innerHTML = '<div class="panel-card empty-state-msg">Scanning 64-bit berth masks in AC coaches...</div>';

    try {
      const data = await apiFetch(`/api/radar/vacancies?pnr=${encodeURIComponent(p.pnr)}&class=${encodeURIComponent(targetClass)}`);
      const opts = data.options || [];
      if (opts.length === 0) {
        const msg = data.current_class === targetClass
          ? `You are already in <strong>${esc(targetClass)}</strong> (Coach ${esc(data.current_coach)}-${esc(data.current_berth)}). Select a higher class (like <strong>2A</strong>) to upgrade further.`
          : `No vacant berths found in ${esc(targetClass)} for your remaining journey.`;
        resultsEl.innerHTML = `<div class="panel-card empty-state-msg">${msg}</div>`;
        return;
      }

      const shown = opts.slice(0, 12);
      resultsEl.innerHTML = `
        <div class="panel-card">
          <div class="panel-heading">
            <span>${esc(data.total_vacancies)} Vacant Berths in ${esc(data.target_class)} (Showing Top ${shown.length})</span>
            <span class="pill-badge pill-green">Remaining: ${esc(data.remaining_distance_km)} km (${esc(data.from_station_code)} → ${esc(data.to_station_code)})</span>
          </div>
          <div class="vacancy-grid">
            ${shown.map((b) => `
              <div class="vacancy-berth-card">
                <div>
                  <div style="font-weight:700; color:var(--navy); font-size:15px;">Coach ${esc(b.coach_number)} • Berth ${esc(b.berth_number)}</div>
                  <div style="font-size:12.5px; color:var(--text-secondary);">Type: ${esc(b.berth_type)} • Class ${esc(data.target_class)}</div>
                </div>
                <div style="font-size:18px; font-weight:700; color:#15803D;">₹${esc(b.upgrade_fare)} <span style="font-size:11.5px; font-weight:500; color:var(--text-secondary);">IRCTC Diff</span></div>
                <button type="button" class="btn-navy-pill vr-upgrade-btn" data-berth-id="${esc(b.berth_id)}" style="width:100%; padding:8px 12px; font-size:12.5px;">Upgrade to Berth ${esc(b.berth_number)} →</button>
              </div>
            `).join('')}
          </div>
        </div>`;

      resultsEl.querySelectorAll('.vr-upgrade-btn').forEach((btn) => {
        btn.addEventListener('click', async () => {
          const berthId = parseInt(btn.getAttribute('data-berth-id'), 10);
          btn.disabled = true;
          btn.textContent = 'Upgrading...';
          try {
            const pass = await apiFetch('/api/radar/upgrade', {
              method: 'POST',
              body: JSON.stringify({ pnr_number: p.pnr, target_berth_id: berthId }),
            });
            const receiptHtml = renderEFTReceipt(p, pass, targetClass);
            eftReceiptsByPNR[p.pnr] = receiptHtml;
            document.getElementById('vr-eft-receipt').innerHTML = receiptHtml;
            scanVacancies();
          } catch (err) {
            alert(`Upgrade failed: ${err.message}`);
            btn.disabled = false;
            btn.textContent = 'Retry Upgrade →';
          }
        });
      });
    } catch (err) {
      resultsEl.innerHTML = `<div class="panel-card empty-state-msg" style="color:#B91C1C;">${esc(err.message)}</div>`;
    }
  }

  // =========================================================================
  // MODULE 5: COACH ASSISTANT DUTY PORTAL (STAFF LOGIN VIEW)
  // =========================================================================
  let currentStaffData = null;

  async function initAssistantPortal(staff) {
    currentStaffData = staff || (typeof AppState !== 'undefined' && AppState.currentAssistant) || {
      staffId: 'ATT_S1_01',
      name: 'Rajesh Kumar',
      role: 'COACH_ATTENDANT',
      trainNumber: '18102',
      trainName: 'Jammu Tawi - Ranchi Express',
      coachNumber: 'S1',
      coachClass: 'Sleeper (SL)',
      shiftHours: '06:00 AM – 06:00 PM (12 hrs)',
    };

    document.getElementById('staff-portal-name').textContent = `Welcome, ${currentStaffData.name}`;
    document.getElementById('staff-portal-meta').textContent =
      `Train ${currentStaffData.trainNumber} • Coach ${currentStaffData.coachNumber} • Shift: ${currentStaffData.shiftHours}`;
    document.getElementById('staff-detail-name').textContent = `${currentStaffData.name} (${currentStaffData.staffId})`;
    document.getElementById('staff-detail-train').textContent = `${currentStaffData.trainNumber} — ${currentStaffData.trainName}`;
    document.getElementById('staff-detail-coach').textContent = `Coach ${currentStaffData.coachNumber} (${currentStaffData.coachClass})`;
    document.getElementById('staff-detail-shift').textContent = currentStaffData.shiftHours;
    document.getElementById('staff-queue-heading').textContent = `Coach ${currentStaffData.coachNumber} Passenger Requests`;

    loadAssistantQueue();
  }

  async function loadAssistantQueue() {
    if (!currentStaffData) return;
    const listEl = document.getElementById('staff-queue-list');
    const refreshBtn = document.getElementById('staff-refresh-queue');
    const statusEl = document.getElementById('staff-refresh-status');
    if (refreshBtn) {
      refreshBtn.disabled = true;
      refreshBtn.textContent = '↻ Refreshing...';
    }
    listEl.innerHTML = '<div class="empty-state-msg">Loading assigned coach priority queue...</div>';

    try {
      const items = await apiFetch(`/api/assist/coach?coach=${encodeURIComponent(currentStaffData.coachNumber)}`);
      if (statusEl) {
        statusEl.textContent = `✓ Updated at ${new Date().toLocaleTimeString()} • ${Array.isArray(items) ? items.length : 0} active ticket(s) in Coach ${currentStaffData.coachNumber}`;
      }
      if (!Array.isArray(items) || items.length === 0) {
        listEl.innerHTML = `<div class="empty-state-msg">All clear! No pending passenger requests in Coach ${esc(currentStaffData.coachNumber)}.</div>`;
        return;
      }

      listEl.innerHTML = items.map((item) => {
        const ticketNo = item.ticket_number || item.TicketNumber;
        const score = item.score ?? item.Score ?? 0;
        const cat = item.category || item.Category || 'SERVICE';
        const priority = item.priority || 'MEDIUM';
        const status = item.status || item.Status || 'ASSIGNED';
        const berth = item.berth_number || item.BerthNumber || '—';
        const desc = item.description || item.Description || 'No description provided';
        const pnr = item.pnr_number || item.PNRNumber || '—';
        const passengerName = item.passenger_name || 'Passenger';
        const staff = item.assigned_staff_id || currentStaffData.staffId;
        const escalated = item.escalated_to_head_tte ? ' • 🚨 Escalated to Head TTE' : '';
        const tteWarnHtml = item.tte_warning ? `
          <div style="margin:6px 0 8px 0; padding:8px 12px; background:#FEF2F2; border:1px solid #FCA5A5; border-left:4px solid #DC2626; border-radius:8px; font-size:12.5px; color:#991B1B;">
            <strong>🚨 TTE URGENT WARNING (${esc(item.tte_warning.tte_name || item.tte_warning.tte_id)} at ${esc(item.tte_warning.created_at || '')}):</strong>
            ${esc(item.tte_warning.message)}
          </div>` : '';

        return `
          <div style="background:#FFFFFF; border:1px solid ${item.tte_warning ? '#DC2626' : '#C5D6EA'}; border-radius:12px; padding:14px 16px; margin-bottom:10px;" data-card-ticket="${esc(ticketNo)}">
            <div style="display:flex; justify-content:space-between; align-items:center; flex-wrap:wrap; gap:8px;">
              <strong style="color:var(--navy); font-size:14px;">#${esc(ticketNo)} • ${esc(passengerName)} • Berth ${esc(berth)} (PNR ${esc(pnr)})</strong>
              <span class="pill-badge ${score >= 90 ? 'pill-red' : 'pill-navy'}">Priority ${esc(score)} • ${esc(cat)}</span>
            </div>
            ${tteWarnHtml}
            <div style="font-size:13px; color:var(--text-secondary); margin:6px 0 10px 0;">
              Current Stage: <strong data-stage-label="${esc(ticketNo)}">${esc(status)}</strong>${esc(escalated)}
            </div>
            <div style="display:flex; gap:10px; flex-wrap:wrap;">
              <button type="button" class="pill-badge pill-navy staff-open-btn" data-ticket="${esc(ticketNo)}" data-status="${esc(status)}" style="border:none; cursor:pointer; padding:6px 14px;">1. Open Ticket</button>
              <button type="button" class="pill-badge pill-gold staff-progress-btn" data-ticket="${esc(ticketNo)}" data-status="${esc(status)}" style="border:none; cursor:pointer; padding:6px 14px;">2. Start Resolving (In Progress)</button>
              <button type="button" class="pill-badge pill-green staff-resolve-btn" data-ticket="${esc(ticketNo)}" data-status="${esc(status)}" style="border:none; cursor:pointer; padding:6px 14px;">3. Mark Resolved ✓</button>
            </div>
            <div id="staff-details-${esc(ticketNo)}" style="display:none; margin-top:10px; background:#F0F6FE; border:1px solid #B5CCE7; border-radius:10px; padding:12px 14px; font-size:13px; color:var(--navy);">
              <div style="font-weight:700; margin-bottom:4px;">📋 Ticket Details — #${esc(ticketNo)}</div>
              <div><strong>Raised By:</strong> ${esc(passengerName)} (PNR ${esc(pnr)}, Coach ${esc(currentStaffData.coachNumber)}, Berth ${esc(berth)})</div>
              <div><strong>Category & Priority:</strong> ${esc(cat)} (${esc(priority)})</div>
              <div><strong>Reason / Issue:</strong> ${esc(desc)}</div>
              <div><strong>Assigned Staff:</strong> ${esc(staff)}</div>
            </div>
            <div id="staff-msg-${esc(ticketNo)}" style="margin-top:8px; font-size:12.5px;"></div>
          </div>`;
      }).join('');

      // 1. Open Ticket: Moves ASSIGNED -> OPEN (once) and toggles/shows the Ticket Details Box cleanly on every click
      listEl.querySelectorAll('.staff-open-btn').forEach((btn) => {
        btn.addEventListener('click', async () => {
          const ticket_number = btn.getAttribute('data-ticket');
          const currStatus = btn.getAttribute('data-status');
          const detailsBox = document.getElementById(`staff-details-${ticket_number}`);
          const msgBox = document.getElementById(`staff-msg-${ticket_number}`);
          if (detailsBox) detailsBox.style.display = 'block';

          if (currStatus === 'ASSIGNED') {
            try {
              await apiFetch('/api/assist/transition', {
                method: 'POST',
                body: JSON.stringify({ ticket_number, status: 'OPEN', staff_id: currentStaffData.staffId }),
              });
              // Update local card stage & button statuses without hiding the details box
              document.querySelector(`[data-stage-label="${ticket_number}"]`).textContent = 'OPEN';
              document.querySelectorAll(`[data-ticket="${ticket_number}"]`).forEach((b) => b.setAttribute('data-status', 'OPEN'));
              if (msgBox) msgBox.innerHTML = '<span style="color:#15803D; font-weight:600;">✓ Ticket opened (Stage: OPEN).</span>';
            } catch (err) {
              if (msgBox) msgBox.innerHTML = `<span style="color:#B91C1C;">${esc(err.message)}</span>`;
            }
          } else if (msgBox) {
            msgBox.innerHTML = `<span style="color:#1E40AF; font-weight:600;">ℹ️ Showing ticket details (Current stage: ${esc(currStatus)}).</span>`;
          }
        });
      });

      // 2. Start Resolving: Moves OPEN -> IN_PROGRESS; friendly message if already IN_PROGRESS
      listEl.querySelectorAll('.staff-progress-btn').forEach((btn) => {
        btn.addEventListener('click', async () => {
          const ticket_number = btn.getAttribute('data-ticket');
          const currStatus = btn.getAttribute('data-status');
          const msgBox = document.getElementById(`staff-msg-${ticket_number}`);

          if (currStatus === 'IN_PROGRESS') {
            if (msgBox) msgBox.innerHTML = '<span style="color:#B45309; font-weight:600;">ℹ️ This ticket is already IN_PROGRESS.</span>';
            return;
          }
          if (currStatus === 'RESOLVED') {
            if (msgBox) msgBox.innerHTML = '<span style="color:#15803D; font-weight:600;">✓ This ticket is already RESOLVED.</span>';
            return;
          }
          if (currStatus === 'ASSIGNED') {
            if (msgBox) msgBox.innerHTML = '<span style="color:#B45309; font-weight:600;">ℹ️ Please click "1. Open Ticket" first to inspect details before starting work.</span>';
            return;
          }
          try {
            await apiFetch('/api/assist/transition', {
              method: 'POST',
              body: JSON.stringify({ ticket_number, status: 'IN_PROGRESS', staff_id: currentStaffData.staffId }),
            });
            document.querySelector(`[data-stage-label="${ticket_number}"]`).textContent = 'IN_PROGRESS';
            document.querySelectorAll(`[data-ticket="${ticket_number}"]`).forEach((b) => b.setAttribute('data-status', 'IN_PROGRESS'));
            if (msgBox) msgBox.innerHTML = '<span style="color:#15803D; font-weight:600;">✓ Moved to IN_PROGRESS.</span>';
          } catch (err) {
            if (msgBox) msgBox.innerHTML = `<span style="color:#B91C1C;">${esc(err.message)}</span>`;
          }
        });
      });

      // 3. Mark Resolved: Moves IN_PROGRESS -> RESOLVED; friendly message if already RESOLVED
      listEl.querySelectorAll('.staff-resolve-btn').forEach((btn) => {
        btn.addEventListener('click', async () => {
          const ticket_number = btn.getAttribute('data-ticket');
          const currStatus = btn.getAttribute('data-status');
          const msgBox = document.getElementById(`staff-msg-${ticket_number}`);

          if (currStatus === 'RESOLVED') {
            if (msgBox) msgBox.innerHTML = '<span style="color:#15803D; font-weight:600;">✓ This ticket is already RESOLVED.</span>';
            return;
          }
          if (currStatus !== 'IN_PROGRESS') {
            if (msgBox) msgBox.innerHTML = `<span style="color:#B45309; font-weight:600;">ℹ️ Move the ticket through Open → Start Resolving before marking Resolved (current: ${esc(currStatus)}).</span>`;
            return;
          }
          try {
            await apiFetch('/api/assist/transition', {
              method: 'POST',
              body: JSON.stringify({ ticket_number, status: 'RESOLVED', staff_id: currentStaffData.staffId }),
            });
            document.querySelector(`[data-stage-label="${ticket_number}"]`).textContent = 'RESOLVED';
            document.querySelectorAll(`[data-ticket="${ticket_number}"]`).forEach((b) => b.setAttribute('data-status', 'RESOLVED'));
            if (msgBox) msgBox.innerHTML = '<span style="color:#15803D; font-weight:700;">🎉 Ticket marked RESOLVED! Click Refresh Queue to clear completed items.</span>';
          } catch (err) {
            if (msgBox) msgBox.innerHTML = `<span style="color:#B91C1C;">${esc(err.message)}</span>`;
          }
        });
      });
    } catch (err) {
      listEl.innerHTML = `<div class="empty-state-msg" style="color:#B91C1C;">${esc(err.message)}</div>`;
    } finally {
      if (refreshBtn) {
        refreshBtn.disabled = false;
        refreshBtn.textContent = '↻ Refresh Queue';
      }
    }
  }

  window.initAssistantPortal = initAssistantPortal;

  // =========================================================================
  // EVENT HOOKS
  // =========================================================================
  document.addEventListener('DOMContentLoaded', () => {
    document.querySelectorAll('[data-service-target]').forEach((btn) => {
      btn.addEventListener('click', () => {
        const key = btn.getAttribute('data-service-target');
        if (key === 'splitroute') initSplitRoute();
        if (key === 'berthswap') initBerthSwap();
        if (key === 'coachassist') initCoachAssist();
        if (key === 'vacantradar') initVacantRadar();
      });
    });

    const srForm = document.getElementById('splitroute-form');
    if (srForm) srForm.addEventListener('submit', searchSplitRoutes);

    const srSwapBtn = document.getElementById('sr-swap-btn');
    if (srSwapBtn) {
      srSwapBtn.addEventListener('click', () => {
        const f = document.getElementById('sr-from');
        const t = document.getElementById('sr-to');
        const tmp = f.value;
        f.value = t.value;
        t.value = tmp;
      });
    }

    const bsForm = document.getElementById('berthswap-form');
    if (bsForm) bsForm.addEventListener('submit', submitSwapRequest);

    const bsRefresh = document.getElementById('bs-refresh-pending');
    if (bsRefresh) bsRefresh.addEventListener('click', loadPendingSwaps);

    const caForm = document.getElementById('coachassist-form');
    if (caForm) {
      caForm.addEventListener('submit', (e) => {
        e.preventDefault();
        const cat = document.getElementById('ca-category').value;
        const desc = document.getElementById('ca-desc').value.trim();
        if (cat && desc) createAssistTicket(cat, desc);
      });
    }

    const caSosBtn = document.getElementById('ca-sos-btn');
    if (caSosBtn) {
      caSosBtn.addEventListener('click', () => {
        createAssistTicket('WOMEN_SAFETY_ALERT', 'Immediate Women Safety Alert triggered by passenger from Coach Assistance Desk');
      });
    }

    const caRefresh = document.getElementById('ca-refresh-queue');
    if (caRefresh) caRefresh.addEventListener('click', loadPassengerTickets);

    const vrTargetClass = document.getElementById('vr-target-class');
    if (vrTargetClass) vrTargetClass.addEventListener('change', scanVacancies);

    const vrScanBtn = document.getElementById('vr-scan-btn');
    if (vrScanBtn) vrScanBtn.addEventListener('click', scanVacancies);

    const staffRefreshBtn = document.getElementById('staff-refresh-queue');
    if (staffRefreshBtn) staffRefreshBtn.addEventListener('click', loadAssistantQueue);

    const tteRefreshBtn = document.getElementById('tte-refresh-queue');
    if (tteRefreshBtn) tteRefreshBtn.addEventListener('click', loadTTEAlerts);

    // If page was reloaded while on a service sub-page, initialize that sub-page automatically
    if (typeof AppState !== 'undefined') {
      if (AppState.activeView === 'view-splitroute') initSplitRoute();
      if (AppState.activeView === 'view-berthswap') initBerthSwap();
      if (AppState.activeView === 'view-coachassist') initCoachAssist();
      if (AppState.activeView === 'view-vacantradar') initVacantRadar();
    }
  });

  // =========================================================================
  // 6. TTE / HEAD TTE SUPERVISION PORTAL
  // =========================================================================
  let currentTTEData = null;

  window.initTTEPortal = function (tteData) {
    currentTTEData = tteData || (typeof AppState !== 'undefined' && AppState.currentTTE);
    if (!currentTTEData) return;

    document.getElementById('tte-portal-name').textContent = `Welcome, ${currentTTEData.name}`;
    document.getElementById('tte-portal-meta').textContent = `Train ${currentTTEData.trainNumber} • ${currentTTEData.coachesLabel} • Shift: ${currentTTEData.shiftHours}`;
    document.getElementById('tte-detail-name').textContent = `${currentTTEData.name} (${currentTTEData.tteId})`;
    document.getElementById('tte-detail-train').textContent = `${currentTTEData.trainNumber} — ${currentTTEData.trainName}`;
    document.getElementById('tte-detail-coaches').textContent = currentTTEData.coachesLabel;
    document.getElementById('tte-detail-shift').textContent = currentTTEData.shiftHours;

    loadTTEAlerts();
  };

  async function loadTTEAlerts() {
    if (!currentTTEData) return;
    const listEl = document.getElementById('tte-queue-list');
    const refreshBtn = document.getElementById('tte-refresh-queue');
    const statusEl = document.getElementById('tte-refresh-status');

    if (refreshBtn) {
      refreshBtn.disabled = true;
      refreshBtn.textContent = '↻ Refreshing...';
    }
    listEl.innerHTML = '<div class="empty-state-msg">Loading SLA-breached & critical alerts...</div>';

    try {
      const coachesQuery = Array.isArray(currentTTEData.assignedCoaches)
        ? currentTTEData.assignedCoaches.join(',')
        : 'ALL';
      const items = await apiFetch(`/api/assist/escalated?train_id=${encodeURIComponent(currentTTEData.trainId || 1)}&coaches=${encodeURIComponent(coachesQuery)}`);

      if (statusEl) {
        statusEl.textContent = `✓ Updated at ${new Date().toLocaleTimeString()} • ${Array.isArray(items) ? items.length : 0} active alert(s) for ${currentTTEData.coachesLabel}`;
      }
      if (!Array.isArray(items) || items.length === 0) {
        listEl.innerHTML = `<div class="empty-state-msg">All clear! No unresolved SLA-breached or critical tickets in ${esc(currentTTEData.coachesLabel)}.</div>`;
        return;
      }

      listEl.innerHTML = items.map((t) => {
        const ticketNo = t.ticket_number;
        const passengerName = t.passenger_name || 'Passenger';
        const ageMins = t.created_at ? Math.max(0, Math.floor((Date.now() - new Date(t.created_at).getTime()) / 60000)) : 0;
        const warnSent = t.tte_warning
          ? `<div style="margin:6px 0; padding:6px 10px; background:#FFFBEB; border:1px solid #FCD34D; border-radius:8px; font-size:12px; color:#92400E;">⚠️ Warning sent at ${esc(t.tte_warning.created_at)}: "${esc(t.tte_warning.message)}"</div>`
          : '';

        return `
          <div style="background:#FFFFFF; border:1px solid #FCA5A5; border-left:4px solid #DC2626; border-radius:12px; padding:14px 16px; margin-bottom:12px;">
            <div style="display:flex; justify-content:space-between; align-items:center; flex-wrap:wrap; gap:8px;">
              <strong style="color:var(--navy); font-size:14px;">#${esc(ticketNo)} • ${esc(passengerName)} • Coach ${esc(t.coach_number)}, Berth ${esc(t.berth_number)}</strong>
              <span class="pill-badge pill-red">${esc(t.priority)} • ${esc(t.category)} • ${ageMins}m elapsed</span>
            </div>
            <div style="font-size:13px; color:var(--text-secondary); margin:6px 0;">
              <strong>Stage:</strong> ${esc(t.status)} &nbsp;|&nbsp;
              <strong>Assigned Staff:</strong> <span id="tte-staff-${esc(ticketNo)}">${esc(t.assigned_staff_id)} (${esc(t.assigned_staff_role)})</span>
              ${t.escalated_to_head_tte ? ' &nbsp;|&nbsp; <strong style="color:#DC2626;">🚨 SLA BREACHED (>5m)</strong>' : ''}
            </div>
            <div style="font-size:13px; color:var(--navy); margin-bottom:8px;">
              <strong>Issue:</strong> ${esc(t.description)}
            </div>
            ${warnSent}
            <div style="display:flex; gap:8px; flex-wrap:wrap; align-items:center; margin-top:8px;">
              <input type="text" id="tte-warn-input-${esc(ticketNo)}" class="field-input" style="flex:1; min-width:220px; padding:6px 10px; font-size:12.5px;" placeholder="Strict note to assistant (e.g. Attend Berth ${esc(t.berth_number)} immediately!)" value="SLA breached — attend Coach ${esc(t.coach_number)} Berth ${esc(t.berth_number)} immediately!">
              <button type="button" class="pill-badge pill-red tte-warn-btn" data-ticket="${esc(ticketNo)}" style="border:none; cursor:pointer; padding:7px 14px;">⚠️ Warn Assistant</button>
              <select id="tte-reassign-select-${esc(ticketNo)}" class="field-select" style="width:auto; padding:6px 10px; font-size:12.5px;">
                <option value="ATT_S1_01|COACH_ATTENDANT">Rajesh Kumar (ATT_S1_01)</option>
                <option value="ATT_B1_01|COACH_ATTENDANT">Akash Sharma (ATT_B1_01)</option>
                <option value="RPF_ESCORT_CMD|RPF_POLICE_ESCORT">RPF Escort (RPF_ESCORT_CMD)</option>
                <option value="DOC_EMERGENCY_ONBOARD|TRAIN_DOCTOR">Onboard Doctor (DOC_EMERGENCY_ONBOARD)</option>
              </select>
              <button type="button" class="pill-badge pill-navy tte-reassign-btn" data-ticket="${esc(ticketNo)}" style="border:none; cursor:pointer; padding:7px 14px;">🔄 Reassign</button>
            </div>
            <div id="tte-msg-${esc(ticketNo)}" style="margin-top:8px; font-size:12.5px;"></div>
          </div>`;
      }).join('');

      listEl.querySelectorAll('.tte-warn-btn').forEach((btn) => {
        btn.addEventListener('click', async () => {
          const ticket_number = btn.getAttribute('data-ticket');
          const inputEl = document.getElementById(`tte-warn-input-${ticket_number}`);
          const msgEl = document.getElementById(`tte-msg-${ticket_number}`);
          const message = inputEl ? inputEl.value.trim() : '';
          try {
            await apiFetch('/api/assist/warn', {
              method: 'POST',
              body: JSON.stringify({
                ticket_number,
                tte_id: currentTTEData.tteId,
                tte_name: currentTTEData.name,
                message,
              }),
            });
            if (msgEl) msgEl.innerHTML = '<span style="color:#15803D; font-weight:600;">✓ Urgent warning sent to Coach Assistant &amp; priority bumped!</span>';
          } catch (err) {
            if (msgEl) msgEl.innerHTML = `<span style="color:#B91C1C;">${esc(err.message)}</span>`;
          }
        });
      });

      listEl.querySelectorAll('.tte-reassign-btn').forEach((btn) => {
        btn.addEventListener('click', async () => {
          const ticket_number = btn.getAttribute('data-ticket');
          const sel = document.getElementById(`tte-reassign-select-${ticket_number}`);
          const msgEl = document.getElementById(`tte-msg-${ticket_number}`);
          const [staff_id, staff_role] = (sel ? sel.value : 'ATT_S1_01|COACH_ATTENDANT').split('|');
          try {
            await apiFetch('/api/assist/reassign', {
              method: 'POST',
              body: JSON.stringify({ ticket_number, staff_id, staff_role }),
            });
            const staffSpan = document.getElementById(`tte-staff-${ticket_number}`);
            if (staffSpan) staffSpan.textContent = `${staff_id} (${staff_role})`;
            if (msgEl) msgEl.innerHTML = `<span style="color:#15803D; font-weight:600;">✓ Ticket reassigned to ${esc(staff_id)}.</span>`;
          } catch (err) {
            if (msgEl) msgEl.innerHTML = `<span style="color:#B91C1C;">${esc(err.message)}</span>`;
          }
        });
      });
    } catch (err) {
      listEl.innerHTML = `<div class="empty-state-msg" style="color:#B91C1C;">Failed to load TTE alerts: ${esc(err.message)}</div>`;
    } finally {
      if (refreshBtn) {
        refreshBtn.disabled = false;
        refreshBtn.textContent = '↻ Refresh Alerts';
      }
    }
  }
})();
