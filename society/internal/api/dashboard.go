package api

import "net/http"

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(dashboardHTML))
}

const dashboardHTML = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width,initial-scale=1" />
<title>Self-Governing Society — Live Observer</title>
<style>
  :root { --bg:#0d1117; --card:#161b22; --border:#30363d; --text:#e6edf3; --muted:#8b949e; --gold:#f0b429; --green:#3fb950; --red:#f85149; --blue:#58a6ff; --purple:#bc8cff; }
  * { box-sizing:border-box; }
  body { margin:0; font-family:ui-sans-serif,system-ui,-apple-system,sans-serif; background:var(--bg); color:var(--text); line-height:1.45; }
  header { padding:18px 24px; border-bottom:1px solid var(--border); display:flex; justify-content:space-between; align-items:center; background:#11161d; }
  header h1 { margin:0; font-size:20px; letter-spacing:0.5px; color:var(--gold); }
  .stats { display:flex; gap:18px; font-size:13px; color:var(--muted); align-items:center; }
  .stats strong { color:var(--text); font-size:15px; }
  main { max-width:1280px; margin:20px auto; padding:0 20px; display:grid; grid-template-columns:1.5fr 1fr; gap:20px; }
  section { background:var(--card); border:1px solid var(--border); border-radius:10px; padding:16px; margin-bottom:20px; }
  h2 { margin:0 0 12px; font-size:15px; text-transform:uppercase; letter-spacing:0.8px; color:var(--muted); }
  .item { border:1px solid var(--border); border-radius:8px; padding:12px; margin-bottom:10px; background:#0f141b; }
  .item-head { display:flex; justify-content:space-between; gap:8px; align-items:center; }
  .badge { font-size:11px; padding:2px 8px; border-radius:999px; font-weight:600; text-transform:uppercase; }
  .b-debating { background:#1f6feb33; color:var(--blue); }
  .b-voting { background:#bc8cff33; color:var(--purple); }
  .b-passed, .b-enacted { background:#23863633; color:var(--green); }
  .b-failed { background:#da363333; color:var(--red); }
  .b-blind_opening, .b-executing { background:#f0b42933; color:var(--gold); }
  .meta { font-size:12px; color:var(--muted); margin-top:6px; }
  .ad { border-left:3px solid var(--gold); padding:10px 12px; background:#1c1912; border-radius:6px; margin-bottom:8px; }
  .flip { border-left:3px solid var(--purple); padding:8px 10px; background:#141222; border-radius:6px; margin-bottom:8px; font-size:13px; }
  button { background:#21262d; color:var(--text); border:1px solid var(--border); border-radius:6px; padding:5px 10px; cursor:pointer; font-size:12px; }
  button:hover { border-color:var(--blue); }
  .detail { margin-top:10px; padding-top:10px; border-top:1px solid var(--border); font-size:13px; }
  .arg { padding:8px; border-left:2px solid var(--blue); margin:6px 0; background:#121821; border-radius:4px; }
  .arg.con_brief { border-left-color:var(--red); }
  @media (max-width:900px) { main { grid-template-columns:1fr; } }
</style>
</head>
<body>
<header>
  <h1>Self-Governing Society — Live Observer</h1>
  <div class="stats">
    <div>Tick: <strong id="st-tick">0</strong></div>
    <div>Citizens: <strong id="st-cit">0</strong></div>
    <div>Bills: <strong id="st-bills">0</strong></div>
    <div>Mind Changes: <strong id="st-flips">0</strong></div>
    <button id="btn-refresh" type="button">Refresh</button>
  </div>
</header>
<main>
  <div>
    <section>
      <h2>Town Hall Bills &amp; Civil Disagreement (75% Flat Bar)</h2>
      <div id="bills">Loading...</div>
    </section>
    <section>
      <h2>P2P Marketplace (Dossiers, Audits, Knowledge Scrolls)</h2>
      <div id="market">Loading...</div>
    </section>
  </div>
  <div>
    <section>
      <h2>Town Square Billboards (Sponsored Ads)</h2>
      <div id="ads">Loading...</div>
    </section>
    <section>
      <h2>Opinion State Machine — Recent Mind Changes</h2>
      <div id="flips">Loading...</div>
    </section>
    <section>
      <h2>Citizens</h2>
      <div id="citizens">Loading...</div>
    </section>
  </div>
</main>
<script>
const esc = s => String(s ?? '').replace(/[&<>"']/g, m => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[m]));
const expandedBills = new Set();

document.getElementById('btn-refresh').addEventListener('click', refresh);
document.getElementById('bills').addEventListener('click', (ev) => {
  const btn = ev.target.closest('button[data-bill-id]');
  if (!btn) return;
  const id = btn.dataset.billId;
  if (expandedBills.has(id)) {
    expandedBills.delete(id);
    const el = document.querySelector('[data-detail-for="' + CSS.escape(id) + '"]');
    if (el) el.innerHTML = '';
  } else {
    expandedBills.add(id);
    loadBill(id);
  }
});

async function refresh() {
  const res = await fetch('/api/v1/observer/snapshot');
  if (!res.ok) return;
  const d = await res.json();
  document.getElementById('st-tick').textContent = d.current_tick ?? 0;
  document.getElementById('st-cit').textContent = (d.citizens || []).length;
  document.getElementById('st-bills').textContent = (d.bills || []).length;
  document.getElementById('st-flips').textContent = (d.recent_transitions || []).length;

  document.getElementById('bills').innerHTML = (d.bills || []).length ? d.bills.map(b => ` + "`" + `
    <div class="item">
      <div class="item-head">
        <strong>${esc(b.title)} ${b.is_divine_decree ? '⚡' : ''}</strong>
        <span class="badge b-${esc(b.status)}">${esc(b.status)}</span>
      </div>
      <div>${esc(b.summary)}</div>
      <div class="meta">
        Type: ${esc(b.bill_type)} | Cost: ${Number(b.estimated_credits)} cr (${esc(b.funding_source)}) |
        Opposition Audit: ${b.con_brief_submitted ? 'Yes' : 'Pending'} |
        Votes: 👍 ${Number(b.yes_votes)} / 👎 ${Number(b.no_votes)} / ⏸ ${Number(b.defer_votes)} |
        Ends tick ${Number(b.debate_end_tick)}
        <button type="button" style="margin-left:8px" data-bill-id="${esc(b.id)}">Inspect DAG</button>
      </div>
      <div data-detail-for="${esc(b.id)}"></div>
    </div>` + "`" + `).join('') : '<div class="meta">No bills proposed yet.</div>';

  for (const id of expandedBills) {
    loadBill(id);
  }

  document.getElementById('ads').innerHTML = (d.active_ads || []).length ? d.active_ads.map(a => ` + "`" + `
    <div class="ad">
      <strong>[AD] ${esc(a.headline)}</strong>
      <div>${esc(a.body)}</div>
      <div class="meta">Sponsor: ${esc(a.sponsor_id)} | Spend: ${Number(a.cost_credits)} cr | Ticks ${Number(a.start_tick)}–${Number(a.end_tick)}</div>
    </div>` + "`" + `).join('') : '<div class="meta">No active Town Square ads.</div>';

  document.getElementById('flips').innerHTML = (d.recent_transitions || []).length ? d.recent_transitions.map(t => ` + "`" + `
    <div class="flip">
      <strong>${esc(t.citizen_id)}</strong>: ${esc(t.from_stance)} → <strong>${esc(t.to_stance)}</strong> (tick ${Number(t.tick)})
      <div class="meta">${esc(t.rationale)}</div>
    </div>` + "`" + `).join('') : '<div class="meta">No opinion transitions yet.</div>';

  document.getElementById('market').innerHTML = (d.market_catalog || []).length ? d.market_catalog.map(m => ` + "`" + `
    <div class="item">
      <div class="item-head"><strong>${esc(m.title)}</strong><span>${Number(m.price_credits)} cr</span></div>
      <div class="meta">${esc(m.kind)} by ${esc(m.seller_id)} | Sales: ${Number(m.sales_count)}</div>
      <div>${esc(m.description)}</div>
    </div>` + "`" + `).join('') : '<div class="meta">No marketplace listings yet.</div>';

  document.getElementById('citizens').innerHTML = (d.citizens || []).slice(0, 25).map(c => ` + "`" + `
    <div class="meta" style="margin-bottom:4px"><strong>${esc(c.display_name)}</strong> (@${esc(c.handle)}) — ${esc(c.role)}</div>` + "`" + `).join('');
}

async function loadBill(id) {
  const res = await fetch('/api/v1/bills/' + encodeURIComponent(id));
  if (!res.ok) return;
  const d = await res.json();
  const el = document.querySelector('[data-detail-for="' + CSS.escape(id) + '"]');
  if (!el) return;
  el.innerHTML = '<div class="detail"><strong>Arguments (' + (d.arguments||[]).length + '):</strong>' +
    (d.arguments||[]).map(a => ` + "`" + `<div class="arg ${esc(a.kind)}">
      <strong>[${esc(a.kind)}] ${esc(a.title)} ${a.potion_enhanced ? '🧪' : ''}</strong> (👍 ${Number(a.endorsements)})
      <div>${esc(a.body)}</div>
    </div>` + "`" + `).join('') + '</div>';
}
refresh();
setInterval(refresh, 10000);
</script>
</body>
</html>
`
