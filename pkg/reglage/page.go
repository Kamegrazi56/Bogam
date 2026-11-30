package reglage

const page = `<!doctype html>
<html lang="fr">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Bogam – Réglage</title>
<style>
 body{font-family:system-ui,sans-serif;background:#0f1722;color:#e6edf5;margin:0;padding:24px}
 main{max-width:960px;margin:0 auto;background:#182233;border-radius:12px;padding:24px}
 h1{font-size:1.3rem;margin:0 0 4px} p.sub{margin:0 0 16px;color:#9fb0c6;font-size:.9rem}
 nav{display:flex;flex-wrap:wrap;gap:6px;margin-bottom:18px;padding-bottom:10px;border-bottom:1px solid #26354d}
 nav a{color:#9fb0c6;text-decoration:none;padding:6px 14px;border-radius:8px;font-size:.9rem}
 nav a:hover{background:#0f1722;color:#e6edf5} nav a.cur{background:#2f7de1;color:#fff}
 .barre{position:sticky;top:0;z-index:5;display:flex;flex-wrap:wrap;align-items:center;gap:12px;background:#182233;padding:10px 0;margin-bottom:10px;border-bottom:1px solid #26354d}
 .barre button{margin:0}
 #etat{font-size:.95rem}.ok{color:#5fd38d}.ko{color:#ff7b7b}.mod{color:#f1c40f}
 .outils{margin-left:auto;display:flex;gap:8px}
 button.s{background:#33445f;padding:8px 14px;font-size:.85rem}
 .index{display:flex;flex-wrap:wrap;gap:6px;margin-bottom:14px}
 .index a{display:inline-flex;align-items:center;gap:6px;color:#e6edf5;text-decoration:none;background:#0f1722;border:1px solid #26354d;border-radius:999px;padding:4px 12px;font-size:.85rem}
 .index a:hover{border-color:#2f7de1}
 .point{width:8px;height:8px;border-radius:50%;background:#4b5b73}.point.on{background:#5fd38d}
 .tache{background:#0f1722;border:1px solid #26354d;border-radius:10px;padding:12px 14px;margin-bottom:10px;scroll-margin-top:70px}
 .tete{display:flex;justify-content:space-between;align-items:center;gap:12px}
 .tete b{font-size:1rem}.desc{color:#9fb0c6;font-size:.85rem;margin-top:2px}
 .etiq{display:inline-block;margin-left:8px;padding:1px 8px;border-radius:999px;font-size:.72rem;font-weight:600;vertical-align:middle;background:#33445f;color:#cbd6e4}
 .etiq.on{background:#1f5136;color:#8be5b0}
 .droite{display:flex;align-items:center;gap:14px}
 .plie{background:none;border:1px solid #33445f;color:#9fb0c6;margin:0;padding:4px 10px;font-size:.8rem;border-radius:8px}
 .bientot{color:#f1c40f;font-size:.8rem;margin-top:6px}
 .champs{margin-top:12px;padding-top:12px;border-top:1px solid #26354d;display:grid;grid-template-columns:repeat(auto-fit,minmax(260px,1fr));gap:12px 18px}
 .tache.ferme .champs{display:none}
 label.ch{display:block;font-size:.88rem}
 label.ch input[type=number],label.ch input[type=text],label.ch input[type=time]{display:block;width:100%;box-sizing:border-box;margin-top:4px;padding:8px;border-radius:8px;border:1px solid #33445f;background:#182233;color:#e6edf5}
 label.ch input:focus{outline:2px solid #2f7de1;outline-offset:0}
 small{color:#9fb0c6;display:block;margin-top:2px}
 .sw{display:flex;align-items:center;gap:8px;font-size:.9rem;white-space:nowrap}
 .sw input{width:18px;height:18px}
 button{padding:10px 20px;border:0;border-radius:8px;background:#2f7de1;color:#fff;font-size:1rem;cursor:pointer}
 button:disabled{opacity:.6;cursor:wait}
 @media(max-width:600px){body{padding:10px}main{padding:14px}.outils{margin-left:0}.tete{flex-wrap:wrap}}
</style>
</head>
<body>
<main>
 <nav><a href="/compte">Compte</a><a href="/ecran">Écran</a><a href="/journal">Journal</a><a href="/reglage" class="cur">Réglage</a></nav>
 <h1>Réglage</h1>
 <p class="sub">Choisir ce que le robot doit faire. Chaque tâche est désactivée tant que vous ne l'allumez pas. Les réglages sont conservés après un redémarrage.</p>
 <div class="barre">
  <button id="go" type="button">Enregistrer</button>
  <div id="etat" role="status"></div>
  <div class="outils"><button id="deplier" type="button" class="s">Tout déplier</button><button id="replier" type="button" class="s">Tout replier</button></div>
 </div>
 <div id="index" class="index"></div>
 <form id="f"></form>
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
const ouvertes = {};
let modifie = false;
function marquer(m){
  modifie = m;
  if (m) message('mod', 'Modifications non enregistrées.');
  else if ($('etat').className === 'mod') message('', '');
}
function pastille(s, on){
  const e = $('etiq_' + s.cle), p = $('pt_' + s.cle);
  e.textContent = on ? 'Actif' : 'Désactivé'; e.className = 'etiq' + (on ? ' on' : '');
  p.className = 'point' + (on ? ' on' : '');
}
function plier(s, ferme){
  const b = $('tache_' + s.cle); b.classList.toggle('ferme', ferme); ouvertes[s.cle] = !ferme;
  $('plie_' + s.cle).textContent = ferme ? 'Afficher' : 'Masquer';
}
function dessiner(d){
  sections = d.sections;
  const f = $('f'); f.textContent = '';
  const ix = $('index'); ix.textContent = '';
  sections.forEach(s => {
    const on = !!d.valeurs[s.cle].actif;
    const b = el('div', 'tache'); b.id = 'tache_' + s.cle;
    const t = el('div', 'tete'); const g = el('div');
    const ti = el('b', '', s.titre); const et = el('span', 'etiq'); et.id = 'etiq_' + s.cle; ti.append(et);
    g.append(ti, el('div', 'desc', s.description));
    const actif = s.champs.find(c => c.cle === 'actif');
    const ch = champ(s, actif, on);
    ch.querySelector('input').addEventListener('change', e => pastille(s, e.target.checked));
    const dr = el('div', 'droite');
    const autres = s.champs.filter(c => c.cle !== 'actif');
    if (autres.length) {
      const pl = el('button', 'plie'); pl.type = 'button'; pl.id = 'plie_' + s.cle;
      pl.addEventListener('click', () => plier(s, !b.classList.contains('ferme')));
      dr.append(pl);
    }
    dr.append(ch); t.append(g, dr); b.append(t);
    if (!s.disponible) b.append(el('div', 'bientot', "Pas encore disponible : l'interrupteur est enregistré, mais le robot n'exécute pas encore cette tâche."));
    if (autres.length) { const z = el('div', 'champs'); autres.forEach(c => z.append(champ(s, c, d.valeurs[s.cle][c.cle]))); b.append(z); }
    f.append(b);
    const a = el('a', '', s.titre); a.href = '#tache_' + s.cle;
    const pt = el('span', 'point'); pt.id = 'pt_' + s.cle; a.prepend(pt); ix.append(a);
    pastille(s, on);
    if (autres.length) plier(s, ouvertes[s.cle] === undefined ? !on : !ouvertes[s.cle]);
  });
  marquer(false);
}
function lire(){
  const v = {};
  sections.forEach(s => { v[s.cle] = {}; s.champs.forEach(c => {
    const i = $('c_' + s.cle + '_' + c.cle);
    v[s.cle][c.cle] = c.type === 'booleen' ? i.checked : c.type === 'entier' ? (i.value === '' ? null : Number(i.value)) : i.value;
  }); });
  return v;
}
function message(ok, t){ $('etat').className = ok === 'mod' ? 'mod' : ok === '' ? '' : ok ? 'ok' : 'ko'; $('etat').textContent = t; }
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
$('f').addEventListener('input', () => marquer(true));
$('f').addEventListener('change', () => marquer(true));
$('deplier').addEventListener('click', () => sections.forEach(s => { if ($('plie_' + s.cle)) plier(s, false); }));
$('replier').addEventListener('click', () => sections.forEach(s => { if ($('plie_' + s.cle)) plier(s, true); }));
window.addEventListener('beforeunload', e => { if (modifie) { e.preventDefault(); e.returnValue = ''; } });
charger();
</script>
</body>
</html>`
