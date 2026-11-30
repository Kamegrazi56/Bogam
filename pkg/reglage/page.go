package reglage

const page = `<!doctype html>
<html lang="fr">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Bogam – Réglage</title>
<style>
 body{font-family:system-ui,sans-serif;background:#0f1722;color:#e6edf5;margin:0;padding:24px}
 main{max-width:860px;margin:0 auto;background:#182233;border-radius:12px;padding:24px}
 h1{font-size:1.3rem;margin:0 0 4px} p.sub{margin:0 0 16px;color:#9fb0c6;font-size:.9rem}
 nav a{color:#7fb2f5;margin-right:14px;font-size:.9rem}
 .tache{background:#0f1722;border-radius:10px;padding:12px 14px;margin-bottom:10px}
 .tete{display:flex;justify-content:space-between;align-items:center;gap:12px}
 .tete b{font-size:1rem}.desc{color:#9fb0c6;font-size:.85rem;margin-top:2px}
 .bientot{color:#f1c40f;font-size:.8rem;margin-top:6px}
 .champs{margin-top:10px;display:grid;gap:10px}
 label.ch{display:block;font-size:.88rem}
 label.ch input[type=number],label.ch input[type=text],label.ch input[type=time]{display:block;width:100%;box-sizing:border-box;margin-top:4px;padding:8px;border-radius:8px;border:1px solid #33445f;background:#182233;color:#e6edf5}
 small{color:#9fb0c6;display:block;margin-top:2px}
 .sw{display:flex;align-items:center;gap:8px;font-size:.9rem;white-space:nowrap}
 .sw input{width:18px;height:18px}
 button{margin-top:10px;padding:12px 20px;border:0;border-radius:8px;background:#2f7de1;color:#fff;font-size:1rem;cursor:pointer}
 button:disabled{opacity:.6;cursor:wait}
 #etat{margin-top:12px;font-size:.95rem}.ok{color:#5fd38d}.ko{color:#ff7b7b}
</style>
</head>
<body>
<main>
 <nav><a href="/compte">Compte</a><a href="/ecran">Écran</a><a href="/journal">Journal</a><a href="/reglage">Réglage</a></nav>
 <h1>Réglage</h1>
 <p class="sub">Choisir ce que le robot doit faire. Chaque tâche est désactivée tant que vous ne l'allumez pas. Les réglages sont conservés après un redémarrage.</p>
 <form id="f"></form>
 <button id="go" type="button">Enregistrer</button>
 <div id="etat" role="status"></div>
</main>
<script>
const $ = id => document.getElementById(id);
let sections = [];
function el(t, c, txt){ const e = document.createElement(t); if (c) e.className = c; if (txt !== undefined) e.textContent = txt; return e; }
function champ(s, c, v){
  const id = 'c_' + s.cle + '_' + c.cle;
  if (c.type === 'booleen') {
    const l = el('label', 'sw'); const i = el('input'); i.type = 'checkbox'; i.id = id; i.checked = !!v;
    l.append(i, document.createTextNode(c.libelle)); return l;
  }
  const l = el('label', 'ch'); l.append(c.libelle);
  const i = el('input'); i.id = id;
  if (c.type === 'entier') { i.type = 'number'; i.step = 1; if (c.min !== undefined) i.min = c.min; if (c.max !== undefined) i.max = c.max; }
  else if (c.type === 'heure') { i.type = 'time'; i.required = true; }
  else { i.type = 'text'; i.maxLength = c.longMax || 500; }
  i.value = v; l.append(i);
  if (c.aide) l.append(el('small', '', c.aide));
  return l;
}
function dessiner(d){
  sections = d.sections;
  const f = $('f'); f.textContent = '';
  sections.forEach(s => {
    const b = el('div', 'tache');
    const t = el('div', 'tete'); const g = el('div'); g.append(el('b', '', s.titre));
    g.append(el('div', 'desc', s.description));
    const actif = s.champs.find(c => c.cle === 'actif');
    t.append(g, champ(s, actif, d.valeurs[s.cle].actif)); b.append(t);
    if (!s.disponible) b.append(el('div', 'bientot', "Pas encore disponible : l'interrupteur est enregistré, mais le robot n'exécute pas encore cette tâche."));
    const autres = s.champs.filter(c => c.cle !== 'actif');
    if (autres.length) { const z = el('div', 'champs'); autres.forEach(c => z.append(champ(s, c, d.valeurs[s.cle][c.cle]))); b.append(z); }
    f.append(b);
  });
}
function lire(){
  const v = {};
  sections.forEach(s => { v[s.cle] = {}; s.champs.forEach(c => {
    const i = $('c_' + s.cle + '_' + c.cle);
    v[s.cle][c.cle] = c.type === 'booleen' ? i.checked : c.type === 'entier' ? (i.value === '' ? null : Number(i.value)) : i.value;
  }); });
  return v;
}
function message(ok, t){ $('etat').className = ok ? 'ok' : 'ko'; $('etat').textContent = t; }
async function charger(){
  try { dessiner(await (await fetch('/reglage/api')).json()); }
  catch(_) { message(false, 'Le service ne répond pas.'); }
}
$('go').addEventListener('click', async () => {
  $('go').disabled = true;
  try {
    const r = await fetch('/reglage/api', {method:'POST', headers:{'Content-Type':'application/json','X-Bogam':'1'}, body: JSON.stringify({valeurs: lire()})});
    const j = await r.json();
    if (!r.ok) message(false, j.error || 'Erreur.'); else { dessiner(j); message(true, 'Réglages enregistrés.'); }
  } catch(_) { message(false, 'Le service ne répond pas.'); }
  $('go').disabled = false;
});
charger();
</script>
</body>
</html>`
