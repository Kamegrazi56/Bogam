package construire

import "github.com/alaingilbert/ogame/pkg/habillage"

const page = `<!doctype html>
<html lang="fr">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Bogam – Construire</title>
<style>
/*HABILLAGE_CSS*/
 .rangee{display:flex;flex-wrap:wrap;gap:12px 18px;align-items:flex-end}
 .rangee .champ{flex:0 1 130px}
 .rangee label{display:block;margin:0 0 6px;font-size:.9rem;color:var(--doux)}
 .rangee input,.rangee select{width:100%}
 .panneau + .panneau{margin-top:16px}
 #etat{margin-top:12px;font-size:.95rem;color:var(--doux)}
 #etat.ko{color:var(--rouge)}
 .tableau{overflow-x:auto;margin-top:14px;border:1px solid var(--bord);border-radius:var(--rayon)}
 table{border-collapse:collapse;width:100%;font-size:.9rem}
 th,td{padding:9px 12px;text-align:left;white-space:nowrap;border-bottom:1px solid var(--bord)}
 th{position:sticky;top:0;background:var(--carte2);color:var(--doux);font-weight:600}
 td.n,th.n{text-align:right}
 tr:last-child td{border-bottom:0}
 tr:hover td{background:rgba(255,255,255,.03)}
 .type{display:inline-block;padding:1px 8px;border-radius:999px;font-size:.78rem;background:var(--bleu-fond);color:var(--clair)}
 .bon{color:var(--vert)}.moyen{color:var(--ambre)}.long{color:var(--rouge)}
 details{margin-top:16px}
 summary{cursor:pointer;color:var(--clair);min-height:44px;display:flex;align-items:center}
 .limites{margin:0;padding-left:20px;color:var(--doux);font-size:.9rem}
 .limites li{margin:4px 0}
 small.aide{display:block;margin-top:6px;color:var(--discret)}
</style>
</head>
<body>
<!--HABILLAGE_BARRE-->
<main class="cadre">
 <h1>Construire</h1>
 <p class="sub">Ce qui rapporte le plus pour ce que ça coûte : mines, Plasma, bâtiments et recherches de forme de vie (production et gains d'expédition), classés par temps d'amortissement. Cette page ne lance rien dans le jeu : elle lit vos planètes (une page de production par planète) et affiche une liste.</p>

 <div class="panneau">
  <form id="f" autocomplete="off">
   <div class="rangee">
    <div class="champ"><label for="tm">Taux métal</label><input id="tm" type="number" min="0.01" max="1000" step="any" required></div>
    <div class="champ"><label for="tc">Taux cristal</label><input id="tc" type="number" min="0.01" max="1000" step="any" required></div>
    <div class="champ"><label for="td">Taux deutérium</label><input id="td" type="number" min="0.01" max="1000" step="any" required></div>
    <div class="champ"><label for="bx">Autres bonus expéditions (%)</label><input id="bx" type="number" min="0" max="1000" step="any" required></div>
    <button id="enreg" type="submit">Enregistrer</button>
   </div>
   <small class="aide">Taux d'échange du marchand (par défaut 3 : 2 : 1) : ils servent à tout compter en équivalent métal. « Autres bonus expéditions » : bonus de ressources d'expédition qui ne viennent pas de la forme de vie (classe du personnage, objets…), en pourcentage ; 0 s'il n'y en a pas. Le jeu ne les donne pas : à saisir à la main.</small>
  </form>
 </div>

 <div class="panneau">
  <div class="rangee">
   <button id="calcul" class="go" type="button">Calculer le classement</button>
   <div class="champ"><label for="ftype">Type</label>
    <select id="ftype"><option value="">Tout</option><option value="mine">Mines</option><option value="plasma">Plasma</option><option value="batiment_lf">Bâtiments forme de vie</option><option value="tech_lf">Recherches forme de vie</option></select></div>
   <div class="champ"><label for="fpla">Planète</label><select id="fpla"><option value="">Toutes</option></select></div>
   <div class="champ"><label for="fnb">Lignes</label>
    <select id="fnb"><option value="25">25</option><option value="50" selected>50</option><option value="100">100</option><option value="0">Toutes</option></select></div>
  </div>
  <div id="etat" role="status"></div>
  <div id="expe" class="limites" hidden></div>
  <div class="tableau"><table id="tab" hidden>
   <thead><tr><th class="n">#</th><th>Amélioration</th><th>Type</th><th>Planète</th><th class="n">Niveau</th><th class="n">Coût (éq. métal)</th><th class="n">Gain / jour (éq. métal)</th><th class="n">Amortissement</th></tr></thead>
   <tbody></tbody></table></div>
  <details id="non" hidden><summary id="nonres"></summary><ul id="nonliste" class="limites"></ul></details>
 </div>

 <details>
  <summary>Ce que le classement ne compte pas</summary>
  <ul class="limites">
   <li>L'énergie en plus que demande une mine ou un bâtiment.</li>
   <li>La limite de foreuses, qui monte avec les mines.</li>
   <li>Les bâtiments de forme de vie qui améliorent le bonus technologique (effet indirect), ou qui touchent la population, l'énergie, les vaisseaux : ils sont dans la liste « non chiffrées ».</li>
   <li>Les recherches ou bâtiments de forme de vie jamais montés : le jeu n'affiche pas leur effet.</li>
   <li>Pour la forme de vie, l'effet par niveau est mesuré sur le niveau actuel et supposé proportionnel au niveau.</li>
   <li>La population demandée par les bâtiments de forme de vie, et la durée de construction.</li>
   <li>Les coûts viennent de la formule du jeu, pas d'une lecture du jeu : exacts pour les mines et les bâtiments de forme de vie, mais les recherches sont surestimées (environ 5 % pour la forme de vie, environ 9 % pour le Plasma). Leur temps d'amortissement est donc légèrement trop long.</li>
   <li>L'Astrophysique.</li>
   <li>Expéditions : seul l'effet des recherches de forme de vie qui augmentent les ressources trouvées est compté, sur le butin moyen mesuré dans tes derniers résultats d'expédition (les vaisseaux trouvés et l'antimatière ne sont pas comptés, ni la propulsion, ni les vaisseaux, ni les emplacements). Les bonus sont supposés s'additionner. Le butin varie beaucoup d'un jour à l'autre : le gain est une moyenne.</li>
  </ul>
 </details>
</main>
<script>
const $ = id => document.getElementById(id);
const NOMS = {mine:'Mine', plasma:'Plasma', batiment_lf:'Bât. forme de vie', tech_lf:'Rech. forme de vie'};
let res = null, timer = null;
function abr(n){
  const a = Math.abs(n);
  if (a >= 1e12) return (n/1e12).toLocaleString('fr-FR',{maximumFractionDigits:2}) + ' Bn';
  if (a >= 1e9) return (n/1e9).toLocaleString('fr-FR',{maximumFractionDigits:2}) + ' Md';
  if (a >= 1e6) return (n/1e6).toLocaleString('fr-FR',{maximumFractionDigits:2}) + ' M';
  if (a >= 1e3) return (n/1e3).toLocaleString('fr-FR',{maximumFractionDigits:1}) + ' k';
  return Math.round(n).toLocaleString('fr-FR');
}
function duree(j){
  if (!isFinite(j)) return '–';
  if (j < 1) return Math.max(1, Math.round(j*24)) + ' h';
  if (j < 100) return j.toLocaleString('fr-FR',{maximumFractionDigits:1}) + ' j';
  return Math.round(j).toLocaleString('fr-FR') + ' j';
}
function cellule(tr, texte, classe, titre){
  const td = document.createElement('td'); td.textContent = texte;
  if (classe) td.className = classe; if (titre) td.title = titre; tr.append(td); return td;
}
function dessiner(){
  const tab = $('tab'), tb = tab.querySelector('tbody'); tb.textContent = '';
  if (!res) { tab.hidden = true; return; }
  const ft = $('ftype').value, fp = $('fpla').value, nb = parseInt($('fnb').value, 10);
  let l = res.lignes.filter(x => (!ft || x.type === ft) && (!fp || String(x.planete) === fp || x.type === 'plasma'));
  const total = l.length; if (nb > 0) l = l.slice(0, nb);
  l.forEach((x, i) => {
    const tr = document.createElement('tr');
    cellule(tr, String(i + 1), 'n');
    cellule(tr, x.nom, '', x.note || '');
    const t = cellule(tr, '', ''); const s = document.createElement('span'); s.className = 'type'; s.textContent = NOMS[x.type] || x.type; t.append(s);
    cellule(tr, x.planeteNom + (x.coord ? ' ' + x.coord : ''));
    cellule(tr, x.niveau + ' → ' + (x.niveau + 1), 'n');
    cellule(tr, abr(x.coutEq), 'n', 'Métal ' + abr(x.coutM) + ' · Cristal ' + abr(x.coutC) + ' · Deutérium ' + abr(x.coutD));
    cellule(tr, abr(x.gainJourEq), 'n', 'Métal ' + abr(x.gainJourM) + ' · Cristal ' + abr(x.gainJourC) + ' · Deutérium ' + abr(x.gainJourD) + (x.gainExpeJourEq ? ' · dont expéditions ' + abr(x.gainExpeJourEq) : ''));
    cellule(tr, duree(x.amortissement), 'n ' + (x.amortissement < 30 ? 'bon' : x.amortissement < 120 ? 'moyen' : 'long'));
    tb.append(tr);
  });
  tab.hidden = false;
  const non = res.nonClasses || [];
  $('non').hidden = non.length === 0;
  $('nonres').textContent = non.length + ' amélioration(s) non chiffrée(s)';
  const u = $('nonliste'); u.textContent = '';
  non.forEach(n => { const li = document.createElement('li'); li.textContent = n.nom + (n.planeteNom ? ' (' + n.planeteNom + ')' : '') + ' : ' + n.raison; u.append(li); });
  const ex = $('expe'); const r = res.expedition;
  if (r && r.revenuJourEq > 0) {
    ex.hidden = false;
    ex.textContent = 'Revenu d\u2019expédition mesuré : ' + abr(r.revenuJourEq) + ' par jour (équivalent métal), sur ' + r.expeditions + ' résultats couvrant ' + Math.round(r.heures) + ' h. Bonus de forme de vie sur les ressources trouvées : ' + (r.bonusLf * 100).toLocaleString('fr-FR',{maximumFractionDigits:1}) + ' %' + (r.bonusAutre > 0 ? ', autres bonus saisis : ' + (r.bonusAutre * 100).toLocaleString('fr-FR',{maximumFractionDigits:1}) + ' %' : '') + '.';
  } else { ex.hidden = true; ex.textContent = ''; }
  const quand = new Date(res.date).toLocaleString('fr-FR', {timeZone:'Europe/Paris'});
  $('etat').className = '';
  $('etat').textContent = 'Calculé le ' + quand + ' sur ' + res.planetes + ' planète(s) : ' + total + ' améliorations classées' + (nb > 0 && total > nb ? ' (les ' + nb + ' premières affichées)' : '') + '.';
}
function planetes(){
  if (!res) return;
  const vus = new Map(); res.lignes.forEach(x => { if (x.type !== 'plasma') vus.set(String(x.planete), x.planeteNom + ' ' + x.coord); });
  const sel = $('fpla'), cur = sel.value; sel.length = 1;
  vus.forEach((n, id) => { const o = document.createElement('option'); o.value = id; o.textContent = n; sel.append(o); });
  sel.value = cur;
}
let rempli = false;
function afficher(s){
  if (!rempli) { $('tm').value = s.parametres.tauxMetal; $('tc').value = s.parametres.tauxCristal; $('td').value = s.parametres.tauxDeuterium; $('bx').value = s.parametres.bonusExpeditionAutre || 0; rempli = true; }
  $('calcul').disabled = s.enCours || !s.connecte;
  if (s.enCours) { $('etat').className = ''; $('etat').textContent = 'Calcul en cours : ' + s.etape + ' (' + s.faites + '/' + s.total + ')…'; }
  else if (s.erreur) { $('etat').className = 'ko'; $('etat').textContent = s.erreur; }
  else if (!s.connecte) { $('etat').className = 'ko'; $('etat').textContent = 'Le robot n’est pas connecté au jeu : onglet Compte.'; }
  if (s.resultat && (!res || res.date !== s.resultat.date)) { res = s.resultat; planetes(); dessiner(); }
  clearTimeout(timer); if (s.enCours) timer = setTimeout(charger, 1500);
}
async function charger(){ try { afficher(await (await fetch('/construire/api', {cache:'no-store'})).json()); } catch(_) { $('etat').className = 'ko'; $('etat').textContent = 'Le service ne répond pas.'; } }
async function envoyer(url, corps){
  const r = await fetch(url, {method:'POST', headers:{'Content-Type':'application/json','X-Bogam':'1'}, body: corps ? JSON.stringify(corps) : '{}'});
  const j = await r.json(); if (!r.ok) throw new Error(j.error || 'Erreur.'); return j;
}
$('f').addEventListener('submit', async ev => {
  ev.preventDefault();
  try { afficher(await envoyer('/construire/api/parametres', {tauxMetal:parseFloat($('tm').value), tauxCristal:parseFloat($('tc').value), tauxDeuterium:parseFloat($('td').value), bonusExpeditionAutre:parseFloat($('bx').value)})); $('etat').className=''; $('etat').textContent = 'Taux enregistrés. Relancez le calcul pour les appliquer.'; }
  catch(e) { $('etat').className = 'ko'; $('etat').textContent = e.message; }
});
$('calcul').addEventListener('click', async () => {
  try { afficher(await envoyer('/construire/api/calculer')); } catch(e) { $('etat').className = 'ko'; $('etat').textContent = e.message; }
});
['ftype','fpla','fnb'].forEach(i => $(i).addEventListener('change', dessiner));
charger();
</script>
</body>
</html>`

// pageHTML est la page servie : le modèle avec l'apparence commune.
var pageHTML = []byte(habillage.Habiller(page, "/construire"))
