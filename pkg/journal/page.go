package journal

const page = `<!doctype html>
<html lang="fr">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Bogam – Journal</title>
<style>
 body{font-family:system-ui,sans-serif;background:#0f1722;color:#e6edf5;margin:0;padding:24px}
 main{max-width:1320px;margin:0 auto;background:#182233;border-radius:12px;padding:24px}
 h1{font-size:1.3rem;margin:0 0 4px} p.sub{margin:0 0 16px;color:#9fb0c6;font-size:.9rem}
 nav{display:flex;flex-wrap:wrap;gap:6px;margin-bottom:18px;padding-bottom:10px;border-bottom:1px solid #26354d}
 nav a{color:#9fb0c6;text-decoration:none;padding:6px 14px;border-radius:8px;font-size:.9rem}
 nav a:hover{background:#0f1722;color:#e6edf5} nav a.cur{background:#2f7de1;color:#fff}
 .barre{display:flex;flex-wrap:wrap;gap:12px;align-items:center;margin-bottom:10px;font-size:.9rem;color:#9fb0c6}
 button{padding:8px 14px;border:0;border-radius:8px;background:#33445f;color:#fff;font-size:.9rem;cursor:pointer}
 input[type=text]{padding:8px;border-radius:8px;border:1px solid #33445f;background:#0f1722;color:#e6edf5;min-width:200px}
 #log{height:65vh;overflow:auto;background:#070e18;border-radius:8px;padding:10px;font:12.5px/1.45 ui-monospace,Consolas,monospace;white-space:pre-wrap;word-break:break-word}
 .l{display:block}.h{color:#6f819b;margin-right:8px}
 .ERRO,.CRIT{color:#ff7b7b}.WARN{color:#f1c40f}.INFO{color:#6fd3e8}.DEBU{color:#c792ea}
 #etat{margin-top:8px;font-size:.85rem;color:#9fb0c6}
</style>
</head>
<body>
<main>
 <nav><a href="/compte">Compte</a><a href="/ecran">Écran</a><a href="/jeu">Jeu</a><a href="/journal" class="cur">Journal</a><a href="/reglage">Réglage</a></nav>
 <h1>Journal</h1>
 <p class="sub">Ce que fait le robot, comme dans un terminal. Les mots de passe et les jetons sont masqués.</p>
 <div class="barre">
  <label><input type="checkbox" id="suivre" checked> Suivre la fin</label>
  <label><input type="checkbox" id="debug" checked> Détails (DEBU)</label>
  <input type="text" id="filtre" placeholder="Filtrer (texte)">
  <button id="vider">Vider</button>
 </div>
 <div id="log" role="log" aria-live="off"></div>
 <div id="etat"></div>
</main>
<script>
const $ = id => document.getElementById(id);
let dernier = 0, toutes = [];
const MAX = 2000;
function niveau(t){ const m = /^(TRAC|INFO|WARN|ERRO|CRIT|DEBU|PRIN) /.exec(t); return m ? m[1] : ''; }
function visible(l){
  if (!$('debug').checked && (niveau(l.texte) === 'DEBU' || niveau(l.texte) === 'TRAC')) return false;
  const f = $('filtre').value.trim().toLowerCase();
  return !f || l.texte.toLowerCase().includes(f);
}
function ligne(l){
  const d = document.createElement('span'); d.className = 'l ' + niveau(l.texte);
  const h = document.createElement('span'); h.className = 'h';
  h.textContent = new Date(l.heure).toLocaleTimeString('fr-FR', {timeZone:'Europe/Paris'});
  d.append(h, l.texte); return d;
}
function tout(){
  const z = $('log'); z.textContent = '';
  const f = document.createDocumentFragment();
  toutes.filter(visible).forEach(l => f.append(ligne(l)));
  z.append(f); if ($('suivre').checked) z.scrollTop = z.scrollHeight;
}
async function charger(){
  try {
    const j = await (await fetch('/journal/api?depuis=' + dernier)).json();
    if (j.lignes.length) {
      toutes = toutes.concat(j.lignes).slice(-MAX); dernier = j.dernier;
      const z = $('log'); j.lignes.filter(visible).forEach(l => z.append(ligne(l)));
      while (z.childElementCount > MAX) z.removeChild(z.firstChild);
      if ($('suivre').checked) z.scrollTop = z.scrollHeight;
    }
    $('etat').textContent = toutes.length + ' lignes gardées (les ' + MAX + ' dernières). Mise à jour toutes les 2 secondes.';
  } catch(_) { $('etat').textContent = 'Le service ne répond pas.'; }
}
$('debug').onchange = tout; $('filtre').oninput = tout;
$('vider').onclick = async () => {
  try { await fetch('/journal/api/vider', {method:'POST', headers:{'X-Bogam':'1'}}); } catch(_) {}
  toutes = []; tout();
};
charger(); setInterval(charger, 2000);
</script>
</body>
</html>`
