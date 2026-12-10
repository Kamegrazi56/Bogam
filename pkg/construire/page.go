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
 td button.petit{min-height:32px;padding:4px 12px;font-size:.85rem}
 #plan h2{margin:0 0 6px;font-size:1.1rem}
 #plan .boutons{display:flex;flex-wrap:wrap;gap:10px;margin-top:12px}
 #plan ul.envois{margin:0;padding-left:18px}
 #plan td{white-space:normal;vertical-align:top}
 .etat-prevue{color:var(--clair)}.etat-en_route{color:var(--ambre)}.etat-lancee{color:var(--vert)}.etat-ecartee,.etat-arretee{color:var(--doux)}
 .alerte{color:var(--ambre)}
</style>
</head>
<body>
<!--HABILLAGE_BARRE-->
<main class="cadre">
 <h1>Construire</h1>
 <p class="sub">Ce qui rapporte le plus pour ce que ça coûte : mines, Plasma, bâtiments et recherches de forme de vie (production et gains d'expédition), classés par temps d'amortissement. Cette page ne lance rien dans le jeu : elle lit vos planètes (une page de production par planète) et affiche une liste. Le classement ne lance rien dans le jeu. Le bouton « Construire » d'une ligne prépare un plan (transport des ressources entre planètes par grands transporteurs, puis construction) : rien ne part sans un second clic « Confirmer ».</p>

 <div class="panneau">
  <form id="f" autocomplete="off">
   <div class="rangee">
    <div class="champ"><label for="tm">Taux métal</label><input id="tm" type="number" min="0.01" max="1000" step="any" required></div>
    <div class="champ"><label for="tc">Taux cristal</label><input id="tc" type="number" min="0.01" max="1000" step="any" required></div>
    <div class="champ"><label for="td">Taux deutérium</label><input id="td" type="number" min="0.01" max="1000" step="any" required></div>
    <div class="champ"><label for="bx">Autres bonus expéditions (%)</label><input id="bx" type="number" min="0" max="1000" step="any" required></div>
    <div class="champ"><label for="rh">Nouvel essai (heures)</label><input id="rh" type="number" min="0" max="48" step="1" required></div>
    <button id="enreg" type="submit">Enregistrer</button>
   </div>
   <small class="aide">Taux d'échange du marchand (par défaut 3 : 2 : 1) : ils servent à tout compter en équivalent métal. « Autres bonus expéditions » : bonus de ressources d'expédition qui ne viennent pas de la forme de vie (classe du personnage, objets…), en pourcentage ; 0 s'il n'y en a pas. Le jeu ne les donne pas : à saisir à la main. « Nouvel essai » : quand les ressources manquent pour un plan confirmé, le robot réessaie toutes les X heures (2 par défaut, 0 pour ne jamais réessayer) ; un changement vaut pour les prochains plans.</small>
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
  <div id="plan" class="panneau" hidden aria-live="polite">
   <h2 id="ptitre"></h2>
   <div id="pmsg"></div>
   <div class="tableau"><table id="ptab">
    <thead><tr><th>Planète</th><th class="n">Niveau</th><th class="n">Coût</th><th>Envois (grands transporteurs)</th><th>État</th></tr></thead>
    <tbody></tbody></table></div>
   <div id="pquai" class="limites"></div>
   <div id="ptot" class="limites"></div>
   <div class="boutons">
    <button id="pconf" class="go" type="button" hidden>Confirmer</button>
    <button id="pscan" type="button" hidden>Scanner les ressources</button>
    <button id="parr" type="button" hidden>Arrêter le plan</button>
    <button id="pann" type="button" hidden>Annuler</button>
   </div>
   <small class="aide">Mines, bâtiments et recherches de forme de vie : chaque planète en dessous du niveau visé monte d'un niveau (son niveau + 1), payée par ses ressources puis par celles des autres planètes, sans réserve. Plasma : une seule recherche, sur une planète. Une planète n'est servie que si tout son coût (et le carburant) est couvert ; sinon rien ne part vers elle : elle reste en attente de ressources, et le robot relit les planètes toutes les X heures (réglage « Nouvel essai ») jusqu'à pouvoir la servir, même après un redémarrage, sans redemander de confirmation. « Scanner les ressources » fait cette lecture tout de suite (environ une minute) : sur un plan non confirmé, rien ne part ; sur un plan confirmé, ce qui peut être payé est envoyé et lancé. Le total à quai compte les planètes, pas les lunes ni les flottes en vol. Tant qu'un plan attend, aucun autre ne peut être lancé : « Arrêter le plan » pour y renoncer. Avant chaque envoi le robot relit le jeu ; il n'agit pas pendant la pause, le sommeil ou une attaque ; la construction n'est lancée qu'à l'arrivée des ressources. Risques : une planète vidée ne peut plus payer les autres tâches, et les ressources en vol sont exposées à une attaque. Les flottes déjà parties ne sont pas rappelées par « Arrêter le plan ».</small>
  </div>
  <div id="expe" class="limites" hidden></div>
  <div class="tableau"><table id="tab" hidden>
   <thead><tr><th class="n">#</th><th>Amélioration</th><th>Type</th><th>Planète</th><th class="n">Niveau</th><th class="n">Coût (éq. métal)</th><th class="n">Gain / jour (éq. métal)</th><th class="n">Amortissement</th><th>Action</th></tr></thead>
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
let res = null, timer = null, etatCourant = null;
const ETATS = {prevue:'Prévue', ecartee:'Écartée', attente:'En attente de ressources', en_route:'Ressources en route', lancee:'Lancée', arretee:'Arrêtée'};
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
    const ta = cellule(tr, '');
    if (etatCourant && etatCourant.actionPossible) {
      const b = document.createElement('button'); b.type = 'button'; b.className = 'petit'; b.textContent = 'Construire';
      b.title = 'Préparer le plan (rien ne part sans « Confirmer »)';
      b.disabled = planActif();
      b.addEventListener('click', () => preparer(x));
      ta.append(b);
    }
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
function planActif(){ const p = etatCourant && etatCourant.plan; return !!p && (p.etape === 'calcul' || p.etape === 'en_cours'); }
function ress(r){ const t = []; if (r.Metal) t.push('M ' + abr(r.Metal)); if (r.Crystal) t.push('C ' + abr(r.Crystal)); if (r.Deuterium) t.push('D ' + abr(r.Deuterium)); return t.join(' · ') || '–'; }
function dessinerPlan(p){
  const box = $('plan');
  if (!p) { box.hidden = true; return; }
  box.hidden = false;
  $('ptitre').textContent = 'Plan : ' + p.demande.nom + (p.demande.type === 'plasma' ? ' → niveau ' + (p.demande.niveau + 1) : ' (planètes sous le niveau ' + (p.demande.niveau + 1) + ')');
  const etapes = {calcul:'Lecture des planètes', pret:'En attente de confirmation : rien n\u2019est encore envoyé', en_cours:'En cours', fini:'Terminé', arrete:'Arrêté', erreur:'Erreur'};
  $('pmsg').textContent = (etapes[p.etape] || p.etape) + ' — ' + p.message;
  $('pmsg').className = p.etape === 'erreur' ? 'alerte' : '';
  const tb = $('ptab').querySelector('tbody'); tb.textContent = '';
  (p.cibles || []).forEach(c => {
    const tr = document.createElement('tr');
    cellule(tr, c.nom);
    cellule(tr, c.de + ' → ' + c.vers, 'n');
    cellule(tr, ress(c.cout), 'n');
    const te = cellule(tr, '');
    if (c.envois && c.envois.length) {
      const ul = document.createElement('ul'); ul.className = 'envois';
      c.envois.forEach(e => {
        const li = document.createElement('li');
        li.textContent = 'de ' + e.deNom + ' : ' + ress(e.charge) + ' — ' + e.n + ' GT, ' + abr(e.carburant) + ' deut., ' + Math.round(e.dureeS / 60) + ' min' + (e.etat === 'parti' ? ' (parti)' : e.etat === 'refuse' ? ' (refusé)' : '');
        ul.append(li);
      });
      te.append(ul);
    } else te.textContent = c.etat === 'ecartee' || c.etat === 'attente' ? '–' : 'aucun';
    const ts = cellule(tr, (ETATS[c.etat] || c.etat) + (c.message ? ' : ' + c.message : ''), 'etat-' + c.etat);
    tb.append(tr);
  });
  const lu = p.dateScan && !p.dateScan.startsWith('0001');
  $('pquai').textContent = lu ? 'À quai sur toutes les planètes le ' + new Date(p.dateScan).toLocaleString('fr-FR', {day:'2-digit', month:'2-digit', hour:'2-digit', minute:'2-digit'}) + ' : ' + ress(p.aQuai) : '';
  const attend = p.etape === 'en_cours' && p.prochainEssai && !p.prochainEssai.startsWith('0001');
  $('pscan').hidden = !(p.etape === 'pret' || p.etape === 'erreur' || attend);
  $('pscan').disabled = !!p.scanEnCours;
  $('pscan').textContent = p.scanEnCours ? 'Scan en cours…' : 'Scanner les ressources';
  $('ptot').textContent = p.cargos ? 'En tout : ' + p.cargos + ' grand(s) transporteur(s), ' + abr(p.carburant) + ' de deutérium de vol.' : '';
  $('pconf').hidden = p.etape !== 'pret' || !(p.cibles || []).some(c => c.etat === 'prevue' || c.etat === 'attente');
  $('parr').hidden = p.etape !== 'en_cours';
  $('pann').hidden = p.etape === 'en_cours';
  $('pann').textContent = p.etape === 'pret' || p.etape === 'calcul' ? 'Annuler' : 'Effacer';
}
async function preparer(x){
  try { afficher(await envoyer('/construire/api/plan', {type:x.type, id:x.id, planete:x.planete, niveau:x.niveau, nom:x.nom})); $('plan').scrollIntoView({behavior:'smooth', block:'start'}); }
  catch(e) { $('etat').className = 'ko'; $('etat').textContent = e.message; }
}
async function action(url){ try { afficher(await envoyer(url)); } catch(e) { $('etat').className = 'ko'; $('etat').textContent = e.message; charger(); } }
$('pconf').addEventListener('click', () => { const p = etatCourant.plan, n = p.cibles.filter(c => c.etat === 'attente').length; if (confirm('Envoyer les grands transporteurs et lancer les constructions de ce plan ?' + (n ? ' ' + n + ' planète(s) en attente de ressources : le robot réessaiera toutes les ' + p.repriseH + ' h et agira dès que possible, sans redemander.' : ''))) action('/construire/api/confirmer'); });
$('pscan').addEventListener('click', () => action('/construire/api/scanner'));
$('parr').addEventListener('click', () => action('/construire/api/arreter'));
$('pann').addEventListener('click', () => action('/construire/api/arreter'));
let rempli = false;
function afficher(s){
  if (!rempli) { $('tm').value = s.parametres.tauxMetal; $('tc').value = s.parametres.tauxCristal; $('td').value = s.parametres.tauxDeuterium; $('bx').value = s.parametres.bonusExpeditionAutre || 0; $('rh').value = s.parametres.repriseH; rempli = true; }
  $('calcul').disabled = s.enCours || !s.connecte;
  if (s.enCours) { $('etat').className = ''; $('etat').textContent = 'Calcul en cours : ' + s.etape + ' (' + s.faites + '/' + s.total + ')…'; }
  else if (s.erreur) { $('etat').className = 'ko'; $('etat').textContent = s.erreur; }
  else if (!s.connecte) { $('etat').className = 'ko'; $('etat').textContent = 'Le robot n’est pas connecté au jeu : onglet Compte.'; }
  const avant = etatCourant ? planActif() + '|' + etatCourant.actionPossible : '';
  etatCourant = s;
  if (s.resultat && (!res || res.date !== s.resultat.date)) { res = s.resultat; planetes(); dessiner(); }
  else if (avant !== planActif() + '|' + s.actionPossible) dessiner();
  dessinerPlan(s.plan);
  clearTimeout(timer);
  if (s.enCours || (s.plan && s.plan.etape === 'calcul')) timer = setTimeout(charger, 1500);
  else if (s.plan && s.plan.etape === 'en_cours') timer = setTimeout(charger, 5000);
}
async function charger(){ try { afficher(await (await fetch('/construire/api', {cache:'no-store'})).json()); } catch(_) { $('etat').className = 'ko'; $('etat').textContent = 'Le service ne répond pas.'; } }
async function envoyer(url, corps){
  const r = await fetch(url, {method:'POST', headers:{'Content-Type':'application/json','X-Bogam':'1'}, body: corps ? JSON.stringify(corps) : '{}'});
  const j = await r.json(); if (!r.ok) throw new Error(j.error || 'Erreur.'); return j;
}
$('f').addEventListener('submit', async ev => {
  ev.preventDefault();
  try { afficher(await envoyer('/construire/api/parametres', {tauxMetal:parseFloat($('tm').value), tauxCristal:parseFloat($('tc').value), tauxDeuterium:parseFloat($('td').value), bonusExpeditionAutre:parseFloat($('bx').value), repriseH:parseInt($('rh').value, 10)})); $('etat').className=''; $('etat').textContent = 'Réglages enregistrés. Relancez le calcul pour appliquer les taux.'; }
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
