package construire

import (
	"strings"

	"github.com/alaingilbert/ogame/pkg/habillage"
)

const page = `<!doctype html>
<html lang="fr">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Bogam – Construire</title>
<style>
/*HABILLAGE_CSS*/
 p.sub{max-width:none}
 .rangee{display:flex;flex-wrap:wrap;gap:var(--sp-3) var(--sp-4);align-items:flex-end}
 .rangee .champ{flex:0 1 152px}
 .rangee .champ.champ-duree{flex:0 0 auto}
 .rangee label{display:inline-flex;align-items:center;gap:var(--sp-2);margin:0 0 var(--sp-2);font-size:var(--t-meta);color:var(--doux)}
 .rangee label svg{width:16px;height:16px;flex:none}
 .lab-m svg{color:var(--res-metal)}.lab-c svg{color:var(--res-cristal)}.lab-d svg{color:var(--res-deuterium)}
 .rangee input,.rangee select{width:100%}
 .rangee .duree input{width:60px}
 .panneau + .panneau{margin-top:var(--sp-4)}
 #etat{margin-top:var(--sp-3);font-size:var(--t-corps);color:var(--doux)}
 #etat.ko{color:var(--rouge)}
 .tableau{overflow-x:auto;margin-top:var(--sp-4);border:1px solid var(--bord);border-radius:var(--rayon);background:var(--carte)}
 .tableau:has(>table[hidden]){display:none}
 table{border-collapse:collapse;width:100%;font-size:var(--t-meta)}
 th,td{padding:var(--sp-3);text-align:left;white-space:nowrap;border-bottom:1px solid var(--bord)}
 th{position:sticky;top:0;background:var(--carte2);color:var(--doux);font-family:var(--police-titre);font-weight:600;letter-spacing:.04em;text-transform:uppercase;font-size:var(--t-meta)}
 td.n,th.n{text-align:right}
 td.n{font-family:var(--mono);font-variant-numeric:tabular-nums}
 tr:last-child td{border-bottom:0}
 tbody tr:hover td{background:rgba(77,196,255,.05)}
 .type{display:inline-block;padding:2px var(--sp-2);border-radius:var(--r-xs);font-family:var(--police-titre);font-size:var(--t-meta);font-weight:600;letter-spacing:.03em;background:var(--bleu-fond);border:1px solid var(--bord-actif);color:var(--clair)}
 .type.type-lf{background:var(--violet-fond);border-color:var(--violet-bord);color:var(--violet)}
 .bon{color:var(--vert);font-weight:600}.moyen{color:var(--ambre);font-weight:600}.long{color:var(--rouge);font-weight:600}
 details{margin-top:var(--sp-4);max-width:none}
 summary{cursor:pointer;list-style:none;color:var(--clair);min-height:44px;display:inline-flex;align-items:center;gap:var(--sp-2);font-weight:600}
 summary::-webkit-details-marker{display:none}
 summary::after{content:"";width:7px;height:7px;margin-top:-3px;border-right:2px solid currentColor;border-bottom:2px solid currentColor;transform:rotate(45deg);transition:transform .2s ease-out}
 details[open]>summary::after{transform:rotate(-135deg);margin-top:3px}
 .limites{margin:var(--sp-2) 0 0;padding-left:var(--sp-5);color:var(--doux);font-size:var(--t-meta);max-width:none}
 .limites li{margin:var(--sp-1) 0}
 small.aide{display:block;margin-top:var(--sp-2);color:var(--discret);max-width:none}
 td button.petit{min-height:36px;padding:var(--sp-1) var(--sp-3);font-size:var(--t-meta)}
 #plan{margin-top:var(--sp-4);padding:var(--sp-4);background:var(--creux);border:1px solid var(--bord-actif);border-radius:var(--rayon);box-shadow:var(--ombre-creux)}
 #plan h2{margin:0 0 var(--sp-2);font-size:var(--t-h3)}
 #plan .boutons{display:flex;flex-wrap:wrap;gap:var(--sp-2);margin-top:var(--sp-3)}
 .pbilan{display:flex;flex-wrap:wrap;gap:var(--sp-2) var(--sp-6);margin-top:var(--sp-3);padding:var(--sp-3) var(--sp-4);background:var(--carte);border:1px solid var(--bord);border-radius:var(--rayon);font-size:var(--t-meta);color:var(--doux)}
 .pligne{display:flex;flex-wrap:wrap;align-items:center;gap:var(--sp-1) var(--sp-3)}
 .pligne:empty{display:none}
 .pligne .res{display:inline-flex;align-items:center;gap:var(--sp-1);margin-right:var(--sp-2);font-family:var(--mono);font-variant-numeric:tabular-nums;color:var(--texte)}
 .pligne svg{flex:none}
 .aide-dep{margin-top:var(--sp-3)}
 .aide-dep .risque{color:var(--ambre)}
 .pbarre{display:flex;flex-wrap:wrap;align-items:center;gap:var(--sp-2);margin-top:var(--sp-3);font-size:var(--t-meta);color:var(--doux)}
 .pbarre button{min-height:36px;padding:var(--sp-1) var(--sp-3);font-size:var(--t-meta)}
 .pgrille{min-width:1090px;font-size:var(--t-meta)}
 .pent,.cible>.ctete{display:grid;grid-template-columns:160px 70px 300px minmax(170px,1fr) 300px;gap:var(--sp-3);align-items:center;padding:var(--sp-3)}
 .pent{background:var(--carte2);color:var(--doux);font-family:var(--police-titre);font-weight:600;letter-spacing:.04em;text-transform:uppercase;border-bottom:1px solid var(--bord)}
 .cible{margin:0;max-width:none;border-bottom:1px solid var(--bord)}
 .cible:last-child{border-bottom:0}
 .cible>summary.ctete{display:grid;min-height:0;cursor:pointer;color:var(--texte);font-weight:400}
 .cible>summary.ctete::after{content:none}
 .cible>.ctete:hover{background:rgba(77,196,255,.05)}
 .cible .pl{display:flex;align-items:center;gap:var(--sp-2);min-width:0}
 .cible summary .pl::before{content:"";flex:none;width:6px;height:6px;margin:-3px var(--sp-1) 0 0;border-right:2px solid var(--clair);border-bottom:2px solid var(--clair);transform:rotate(-45deg);transition:transform .15s ease-out}
 .cible[open]>summary .pl::before{transform:rotate(45deg);margin-top:0}
 .cible .res{display:inline-flex;align-items:center;gap:var(--sp-1);margin-right:var(--sp-3);font-family:var(--mono);font-variant-numeric:tabular-nums}
 .cible svg{flex:none}
 .ico-m{color:var(--res-metal)}.ico-c{color:var(--res-cristal)}.ico-d{color:var(--res-deuterium)}
 .cible .refus{color:var(--rouge);font-weight:600}
 .cible .etatcol{display:flex;flex-direction:column;gap:var(--sp-1)}
 .cible .manque{display:flex;flex-wrap:wrap;align-items:center;gap:0 var(--sp-1)}
 .cible .detail{padding:0 var(--sp-3) var(--sp-3) var(--sp-8);overflow-x:auto}
 .cible .detail table{border:1px solid var(--bord);border-radius:var(--rayon-s)}
 .cible .detail th,.cible .detail td{padding:var(--sp-1) var(--sp-3);white-space:nowrap;vertical-align:middle}
 .cible .detail th{position:static}
 .cible .detail th svg{margin-right:var(--sp-1);vertical-align:-3px}
 .envoi-parti{color:var(--vert)}.envoi-refuse{color:var(--rouge)}
 #plan td{white-space:normal;vertical-align:top}
 #tab td.pl,#tab th:nth-child(2),#tab td:nth-child(2){white-space:normal}
 .etat-prevue{color:var(--clair)}.etat-en_route{color:var(--ambre)}.etat-lancee{color:var(--vert)}.etat-ecartee,.etat-arretee{color:var(--doux)}
 .alerte{color:var(--ambre)}
 @media(max-width:639px){.rangee .champ{flex:1 1 140px}}
</style>
</head>
<body>
<!--HABILLAGE_BARRE-->
<main class="cadre">
 <h1>Construire</h1>
 <p class="sub">Ce qui rapporte le plus pour ce que ça coûte : mines, Plasma, bâtiments et recherches de forme de vie (production et gains d'expédition), classés par temps d'amortissement. « Calculer le classement » lit vos planètes (production et constructions en cours) et affiche une liste : ce calcul ne lance rien dans le jeu. Une ligne par amélioration : le but est d'avoir le même niveau partout, donc le niveau montré est le plus bas qui peut être monté, avec le coût et le gain de toutes les planètes à ce niveau. Le dernier classement est gardé, même après un redémarrage : recalculer sert à mettre les niveaux à jour. Le bouton « Construire » d'une ligne agit tout de suite, sans confirmation : le robot lit les planètes, puis transporte les ressources par grands transporteurs et lance les constructions quand les ressources suffisent.</p>

 <div class="panneau">
  <form id="f" autocomplete="off">
   <div class="rangee">
    <div class="champ"><label class="lab-m" for="tm"><!--ICO_METAL-->Taux métal</label><input id="tm" type="number" min="0.01" max="1000" step="any" required></div>
    <div class="champ"><label class="lab-c" for="tc"><!--ICO_CRISTAL-->Taux cristal</label><input id="tc" type="number" min="0.01" max="1000" step="any" required></div>
    <div class="champ"><label class="lab-d" for="td"><!--ICO_DEUT-->Taux deutérium</label><input id="td" type="number" min="0.01" max="1000" step="any" required></div>
    <div class="champ"><label for="bx">Autres bonus expéditions (%)</label><input id="bx" type="number" min="0" max="1000" step="any" required></div>
    <div class="champ champ-duree"><label id="rh_lab" for="rh">Nouvel essai</label><div class="duree" role="group" aria-labelledby="rh_lab"><span class="duree-part"><input id="rh" type="number" min="0" max="48" step="1" inputmode="numeric" placeholder="0" aria-label="Nouvel essai (heures)" required><span class="duree-u" aria-hidden="true">h</span></span></div></div>
    <button id="enreg" type="submit">Enregistrer</button>
   </div>
   <small class="aide">Taux d'échange du marchand (par défaut 3 : 2 : 1) : ils servent à tout compter en équivalent métal. « Autres bonus expéditions » : bonus de ressources d'expédition qui ne viennent pas de la forme de vie (classe du personnage, objets…), en pourcentage ; 0 s'il n'y en a pas. Le jeu ne les donne pas : à saisir à la main. « Nouvel essai » : quand les ressources manquent pour un plan, le robot réessaie toutes les X heures (2 par défaut, 0 pour ne jamais réessayer) ; un changement vaut pour les prochains plans.</small>
  </form>
 </div>

 <div class="panneau">
  <div class="rangee">
   <button id="calcul" class="go" type="button">Calculer le classement</button>
   <div class="champ"><label for="ftype">Type</label>
    <select id="ftype"><option value="">Tout</option><option value="mine">Mines</option><option value="plasma">Plasma</option><option value="batiment_lf">Bâtiments forme de vie</option><option value="tech_lf">Recherches forme de vie</option></select></div>
   <div class="champ"><label for="fnb">Lignes</label>
    <select id="fnb"><option value="25">25</option><option value="50" selected>50</option><option value="100">100</option><option value="0">Toutes</option></select></div>
  </div>
  <div id="etat" role="status"></div>
  <div id="plan" hidden aria-live="polite">
   <h2 id="ptitre"></h2>
   <div id="pmsg"></div>
    <div class="pbarre"><button id="pdeplier" type="button">Tout déplier</button><button id="preplier" type="button">Tout replier</button><span>Cliquer sur une planète pour voir le détail de ses envois.</span></div>
    <div class="tableau"><div class="pgrille" role="table" aria-label="Plan de construction">
     <div class="pent" role="row"><span>Planète</span><span>Niveau</span><span>Coût</span><span>Envois (grands transporteurs)</span><span>État</span></div>
     <div id="pcorps"></div></div></div>
   <div id="pbilan" class="pbilan" hidden><div id="pquai" class="pligne"></div><div id="ptot" class="pligne"></div></div>
   <div class="boutons">
    <button id="pscan" type="button" hidden>Scanner les ressources</button>
    <button id="parr" type="button" hidden>Arrêter le plan</button>
    <button id="pann" type="button" hidden>Annuler</button>
   </div>
   <details class="aide-dep">
    <summary>Comment fonctionne le plan (et ses risques)</summary>
    <ul class="limites">
     <li>Chaque planète en dessous du niveau visé monte d'un niveau (son niveau + 1). Plasma : une seule recherche, sur une planète.</li>
     <li>Elle est payée par ses ressources, puis par celles des autres planètes, sans réserve.</li>
     <li>Une planète n'est servie que si tout son coût (et le carburant) est couvert. Sinon rien ne part : elle attend, et le robot relit les planètes toutes les X heures (réglage « Nouvel essai »), même après un redémarrage.</li>
     <li>« Scanner les ressources » fait cette lecture tout de suite (environ une minute) : ce qui peut être payé est envoyé et lancé, sans confirmation. Pendant la lecture, « Annuler » empêche tout envoi.</li>
     <li>Le total à quai compte les planètes, pas les lunes ni les flottes en vol.</li>
     <li>Un seul plan à la fois : « Arrêter le plan » pour y renoncer. Les flottes déjà parties ne sont pas rappelées.</li>
     <li>Avant chaque envoi le robot relit le jeu ; il n'agit pas pendant la pause, le sommeil ou une attaque. La construction n'est lancée qu'à l'arrivée des ressources.</li>
     <li class="risque">Risques : une planète vidée ne peut plus payer les autres tâches, et les ressources en vol sont exposées à une attaque.</li>
    </ul>
   </details>
  </div>
  <div id="expe" class="limites" hidden></div>
  <div class="tableau"><table id="tab" hidden>
   <thead><tr><th class="n">#</th><th>Amélioration</th><th>Type</th><th>Planètes</th><th class="n">Niveau</th><th class="n">Coût total (éq. métal)</th><th class="n">Gain / jour (éq. métal)</th><th class="n">Amortissement</th><th>Action</th></tr></thead>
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
  const ft = $('ftype').value, nb = parseInt($('fnb').value, 10);
  let l = (res.groupes || []).filter(x => !ft || x.type === ft);
  const total = l.length; if (nb > 0) l = l.slice(0, nb);
  l.forEach((x, i) => {
    const tr = document.createElement('tr');
    cellule(tr, String(i + 1), 'n');
    cellule(tr, x.nom, '', x.note || '');
    const t = cellule(tr, '', ''); const s = document.createElement('span'); s.className = 'type' + (x.type === 'batiment_lf' || x.type === 'tech_lf' ? ' type-lf' : ''); s.textContent = NOMS[x.type] || x.type; t.append(s);
    let pl = x.type === 'plasma' ? 'Tout le compte' : x.concernees + ' sur ' + res.planetes;
    if (!x.lancable && !x.concernees) pl = x.construction ? x.construction + " en cours" : "Niveau atteint";
    else if (x.construction) pl = x.lancable ? pl + ' (' + (x.type === 'plasma' ? 'en cours' : x.construction + ' en construction') + ')' : 'Déjà en construction';
    if (x.devant && (x.concernees || x.construction)) pl += ' (' + x.devant + ' déjà plus haut)';
    cellule(tr, pl, 'pl', x.type === 'plasma' ? '' : x.planetes.join(', '));
    cellule(tr, x.niveau + ' → ' + (x.niveau + 1), 'n');
    if (!x.concernees) {
      for (let j = 0; j < 3; j++) cellule(tr, '—', 'n');
    } else {
      cellule(tr, abr(x.coutEq), 'n', 'Métal ' + abr(x.coutM) + ' · Cristal ' + abr(x.coutC) + ' · Deutérium ' + abr(x.coutD));
      cellule(tr, abr(x.gainJourEq), 'n', 'Métal ' + abr(x.gainJourM) + ' · Cristal ' + abr(x.gainJourC) + ' · Deutérium ' + abr(x.gainJourD) + (x.gainExpeJourEq ? ' · dont expéditions ' + abr(x.gainExpeJourEq) : ''));
      cellule(tr, duree(x.amortissement), 'n ' + (x.amortissement < 30 ? 'bon' : x.amortissement < 120 ? 'moyen' : 'long'));
    }
    const ta = cellule(tr, '');
    if (etatCourant && etatCourant.actionPossible) {
      const b = document.createElement('button'); b.type = 'button'; b.className = 'petit'; b.textContent = 'Construire';
      b.title = 'Lancer tout de suite : transports puis construction sur chaque planète sous le niveau visé, sans confirmation';
      if (!x.lancable) b.title = 'Aucun lancement restant pour ce niveau. Recalculez le classement pour le niveau suivant.';
      b.disabled = planActif() || !x.lancable;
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
function planActif(){ const p = etatCourant && etatCourant.plan; return !!p && (p.etape === 'calcul' || p.etape === 'en_cours'); }
function ress(r){ const t = []; if (r.Metal) t.push('M ' + abr(r.Metal)); if (r.Crystal) t.push('C ' + abr(r.Crystal)); if (r.Deuterium) t.push('D ' + abr(r.Deuterium)); return t.join(' · ') || '–'; }
const ICO = /*ICONES_JSON*/{};
const ouverts = new Set(); let planVu = '', dernierPlan = null;
function nombre(n){ return Math.round(n).toLocaleString('fr-FR'); }
function noeud(tag, classe, texte){ const e = document.createElement(tag); if (classe) e.className = classe; if (texte !== undefined) e.textContent = texte; return e; }
function iconeRes(cle){ return '<span class="ico-' + cle[0] + '">' + ICO[cle] + '</span>'; }
function ressIcones(r){
  const s = noeud('span');
  [['Metal','metal'],['Crystal','cristal'],['Deuterium','deut']].forEach(([k, c]) => {
    if (!r || !r[k]) return;
    const x = noeud('span', 'res'); x.innerHTML = iconeRes(c); x.append(abr(r[k])); s.append(x);
  });
  if (!s.firstChild) s.textContent = '–';
  return s;
}
const ETAT_ENVOI = {parti:'parti', refuse:'refusé'};
// manques lit, dans un message du plan, ce qui manque (« manque métal 1 000, cristal 2 000 ») ; null si absent.
function manques(msg){
  const m = /manque(?:rait)?\s+((?:(?:métal|cristal|deutérium)\s+[\d ]+(?:,\s*)?)+)/.exec(msg || '');
  if (!m) return null;
  const r = {Metal:0, Crystal:0, Deuterium:0}, cle = {'métal':'Metal', 'cristal':'Crystal', 'deutérium':'Deuterium'}, re = /(métal|cristal|deutérium)\s+([\d ]+)/g;
  let x; while ((x = re.exec(m[1]))) r[cle[x[1]]] = parseInt(x[2].replace(/ /g, ''), 10) || 0;
  return r.Metal || r.Crystal || r.Deuterium ? r : null;
}
function tableEnvois(env){
  const wrap = noeud('div', 'detail'), t = noeud('table'), th = noeud('thead'), tr = noeud('tr');
  [['Origine',''],['Métal','n','metal'],['Cristal','n','cristal'],['Deut.','n','deut'],['GT','n'],['Carburant','n'],['Durée','n'],['État','']].forEach(([lib, cl, ic]) => {
    const c = noeud('th', cl); if (ic) c.innerHTML = iconeRes(ic); c.append(lib); tr.append(c);
  });
  th.append(tr); t.append(th);
  const tb = noeud('tbody');
  env.forEach(e => {
    const r = noeud('tr'), ch = e.charge || {};
    cellule(r, e.deNom);
    cellule(r, ch.Metal ? abr(ch.Metal) : '–', 'n'); cellule(r, ch.Crystal ? abr(ch.Crystal) : '–', 'n'); cellule(r, ch.Deuterium ? abr(ch.Deuterium) : '–', 'n');
    cellule(r, nombre(e.n), 'n'); cellule(r, abr(e.carburant), 'n'); cellule(r, Math.round(e.dureeS / 60) + ' min', 'n');
    cellule(r, ETAT_ENVOI[e.etat] || e.etat || '–', 'envoi-' + e.etat);
    tb.append(r);
  });
  t.append(tb); wrap.append(t); return wrap;
}
function ligneCible(c){
  const env = c.envois || [];
  const d = noeud(env.length ? 'details' : 'div', 'cible');
  const tete = noeud(env.length ? 'summary' : 'div', 'ctete');
  const pl = noeud('span', 'pl'); pl.append(noeud('b', '', c.nom)); tete.append(pl);
  tete.append(noeud('span', '', c.de + ' → ' + c.vers));
  const co = noeud('span'); co.append(ressIcones(c.cout)); tete.append(co);
  const re = noeud('span');
  if (env.length) {
    const gt = env.reduce((a, e) => a + e.n, 0), de = env.reduce((a, e) => a + e.carburant, 0), mx = env.reduce((a, e) => Math.max(a, e.dureeS), 0);
    const refus = env.filter(e => e.etat === 'refuse').length;
    re.textContent = env.length + ' envoi' + (env.length > 1 ? 's' : '') + ' · ' + nombre(gt) + ' GT · ' + abr(de) + ' deut. · ' + Math.round(mx / 60) + ' min max';
    if (refus) re.append(noeud('span', 'refus', ' · ' + refus + ' refusé' + (refus > 1 ? 's' : '')));
  } else re.textContent = c.etat === 'ecartee' || c.etat === 'attente' ? '–' : 'aucun';
  tete.append(re);
  const manq = (c.etat === 'attente' || c.etat === 'en_route') ? manques(c.message) : null;
  if (manq) {
    const et = noeud('span', 'etat-' + c.etat, (ETATS[c.etat] || c.etat) + ' · manque'); et.title = c.message;
    const mq = noeud('span', 'manque'); mq.append(ressIcones(manq));
    const bloc = noeud('span', 'etatcol'); bloc.append(et, mq); tete.append(bloc);
  } else tete.append(noeud('span', 'etat-' + c.etat, (ETATS[c.etat] || c.etat) + (c.message ? ' : ' + c.message : '')));
  d.append(tete);
  if (env.length) {
    d.append(tableEnvois(env));
    d.open = ouverts.has(c.nom);
    d.addEventListener('toggle', () => { if (d.open) ouverts.add(c.nom); else ouverts.delete(c.nom); });
  }
  return d;
}
function dessinerPlan(p){
  const box = $('plan');
  if (!p) { box.hidden = true; return; }
  box.hidden = false;
  $('ptitre').textContent = 'Plan : ' + p.demande.nom + (p.demande.type === 'plasma' ? ' → niveau ' + (p.demande.niveau + 1) : ' (planètes sous le niveau ' + (p.demande.niveau + 1) + ')');
  const etapes = {calcul:'Lecture des planètes', pret:'Prêt', en_cours:'En cours', fini:'Terminé', arrete:'Arrêté', erreur:'Erreur'};
  $('pmsg').textContent = (etapes[p.etape] || p.etape) + ' — ' + p.message;
  $('pmsg').className = p.etape === 'erreur' ? 'alerte' : '';
  const cles = p.demande.type + '|' + p.demande.nom + '|' + p.demande.niveau;
  if (cles !== planVu) { planVu = cles; ouverts.clear(); const premiere = (p.cibles || []).find(c => c.envois && c.envois.length); if (premiere) ouverts.add(premiere.nom); }
  dernierPlan = p;
  const corps = $('pcorps'); corps.textContent = '';
  (p.cibles || []).forEach(c => corps.append(ligneCible(c)));
  const lu = p.dateScan && !p.dateScan.startsWith('0001');
  const quai = $('pquai'); quai.textContent = '';
  if (lu) {
    quai.append(noeud('span', '', 'À quai sur les planètes le ' + new Date(p.dateScan).toLocaleString('fr-FR', {day:'2-digit', month:'2-digit', hour:'2-digit', minute:'2-digit'}) + ' :'), ressIcones(p.aQuai));
  }
  const attend = p.etape === 'en_cours' && p.prochainEssai && !p.prochainEssai.startsWith('0001');
  $('pscan').hidden = !(p.etape === 'erreur' || attend);
  $('pscan').disabled = !!p.scanEnCours;
  $('pscan').textContent = p.scanEnCours ? 'Scan en cours…' : 'Scanner les ressources';
  const tot = $('ptot'); tot.textContent = '';
  if (p.cargos) {
    const de = noeud('span', 'res'); de.innerHTML = iconeRes('deut'); de.append(abr(p.carburant));
    tot.append(noeud('span', '', 'En tout : ' + nombre(p.cargos) + ' grand' + (p.cargos > 1 ? 's' : '') + ' transporteur' + (p.cargos > 1 ? 's' : '') + ' ·'), de, noeud('span', '', 'de deutérium de vol'));
  }
  $('pbilan').hidden = !lu && !p.cargos;
  $('parr').hidden = p.etape !== 'en_cours';
  $('pann').hidden = p.etape === 'en_cours';
  $('pann').textContent = p.etape === 'calcul' ? 'Annuler' : 'Effacer';
}
async function preparer(x){
  try { afficher(await envoyer('/construire/api/plan', {type:x.type, id:x.id, planete:x.planete, niveau:x.niveau, nom:x.nom})); $('plan').scrollIntoView({behavior:'smooth', block:'start'}); }
  catch(e) { await charger(); $('etat').className = 'ko'; $('etat').textContent = e.message; }
}
async function action(url){ try { afficher(await envoyer(url)); } catch(e) { $('etat').className = 'ko'; $('etat').textContent = e.message; charger(); } }
$('pdeplier').addEventListener('click', () => { (dernierPlan && dernierPlan.cibles || []).forEach(c => { if (c.envois && c.envois.length) ouverts.add(c.nom); }); if (dernierPlan) dessinerPlan(dernierPlan); });
$('preplier').addEventListener('click', () => { ouverts.clear(); if (dernierPlan) dessinerPlan(dernierPlan); });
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
  if (s.resultat && (!res || res.date !== s.resultat.date || JSON.stringify(res.groupes) !== JSON.stringify(s.resultat.groupes))) { res = s.resultat; dessiner(); }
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
['ftype','fnb'].forEach(i => $(i).addEventListener('change', dessiner));
charger();
</script>
</body>
</html>`

// pageHTML est la page servie : le modèle avec l'apparence commune et les icônes de ressources.
var pageHTML = func() []byte {
	p := page
	p = strings.Replace(p, "<!--ICO_METAL-->", habillage.Icone("res-metal", 16), 1)
	p = strings.Replace(p, "<!--ICO_CRISTAL-->", habillage.Icone("res-cristal", 16), 1)
	p = strings.Replace(p, "/*ICONES_JSON*/{}", habillage.IconesJSON(map[string]string{"metal": "res-metal", "cristal": "res-cristal", "deut": "res-deuterium"}, 14), 1)
	p = strings.Replace(p, "<!--ICO_DEUT-->", habillage.Icone("res-deuterium", 16), 1)
	return []byte(habillage.Habiller(p, "/construire"))
}()
