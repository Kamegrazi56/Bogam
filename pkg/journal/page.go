package journal

import "github.com/alaingilbert/ogame/pkg/habillage"

const page = `<!doctype html>
<html lang="fr">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Bogam – Journal</title>
<style>
/*HABILLAGE_CSS*/
 .cadre{display:flex;flex-direction:column;min-height:calc(100vh - 64px)}
 .barre{display:flex;flex-wrap:wrap;gap:var(--sp-3) var(--sp-5);align-items:center;margin:0 0 var(--sp-3);padding:var(--sp-3) var(--sp-4);background:var(--carte);border:1px solid var(--bord);border-radius:var(--rayon);box-shadow:var(--ombre)}
 .barre label{display:inline-flex;align-items:center;gap:var(--sp-2);min-height:44px;font-weight:500;font-size:var(--t-corps);cursor:pointer}
 .barre select{width:auto;max-width:100%}
 .barre input[type=text]{flex:1 1 180px;width:auto;min-width:0;max-width:360px;margin-left:auto}
 #log{flex:1;min-height:420px;height:calc(100vh - 280px);overflow:auto;background:var(--creux);border:1px solid var(--bord);border-radius:var(--rayon);box-shadow:var(--ombre-creux);padding:var(--sp-3) var(--sp-4);font-family:var(--mono);font-size:var(--t-meta);line-height:1.55;white-space:pre-wrap;word-break:break-word}
 .l{display:block;padding:2px var(--sp-1);border-radius:var(--r-xs)}
 .l:hover{background:rgba(77,196,255,.06)}
 .h{color:var(--discret);margin-right:var(--sp-3)}
 .ERRO,.CRIT{color:var(--rouge)}.WARN{color:var(--ambre)}.INFO{color:var(--clair)}.DEBU{color:var(--violet)}
 #etat{margin-top:var(--sp-3);font-size:var(--t-meta);color:var(--doux)}
 @media(max-width:639px){.barre select{width:100%}.barre input[type=text]{margin-left:0;max-width:none}#log{height:calc(100vh - 360px)}}
</style>
</head>
<body>
<!--HABILLAGE_BARRE-->
<main class="cadre">
 <h1>Journal</h1>
 <p class="sub">Ce que fait le robot, ligne après ligne : le plus récent en haut, le plus ancien en bas. Les mots de passe et les jetons sont masqués.</p>
 <div class="barre">
  <label><input type="checkbox" id="suivre" checked> Suivre le plus récent</label>
  <label><input type="checkbox" id="debug" checked> Détails (DEBU)</label>
  <select id="fonction" aria-label="Filtrer par fonctionnalité">
   <option value="">Toutes les fonctionnalités</option>
  </select>
  <input type="text" id="filtre" placeholder="Filtrer (texte)" aria-label="Filtrer le journal">
  <button id="vider" type="button">Vider</button>
 </div>
 <div id="log" role="log" aria-live="off" tabindex="0"></div>
 <div id="etat"><span id="compteur"></span> <span id="service"></span></div>
</main>
<script>
const $ = id => document.getElementById(id);
let dernier = 0, toutes = [];
const MAX = 2000;
const fonctions = new Set([
  'Banque', 'Bâtiments', 'Cargos', 'Centre de contrôle', 'Colonisation', 'Connexion',
  'Construction défenses', 'Construire', 'Découverte', 'Défense', 'Discord', 'Empire',
  'Expéditions', 'Farm', 'Ferraillage', 'Formes de vie', 'Jeu', 'Orion', 'Pause',
  'Recherches', 'Récolte des champs de débris', 'Sommeil', 'Vaisseaux'
]);
for (const nom of [...fonctions, 'Autres']) $('fonction').add(new Option(nom, nom));
function niveau(t){ const m = /^(TRAC|INFO|WARN|ERRO|CRIT|DEBU|PRIN) /.exec(t); return m ? m[1] : ''; }
function fonctionnalite(t){
  // Le journal Go préfixe les messages par la date et l'heure.
  if (niveau(t)) t = t.slice(5);
  t = t.replace(/^\d{4}\/\d\d\/\d\d \d\d:\d\d:\d\d(?:\.\d+)?\s+/, '');
  if (t.startsWith('Construction défenses ')) return 'Construction défenses';
  if (/^(Connexion au serveur|Connexion impossible|Connecté au serveur|Session du navigateur) /.test(t)) return 'Connexion';
  const nom = t.split(/[:(]/, 1)[0].trim();
  return fonctions.has(nom) ? nom : 'Autres';
}
function visible(l){
  if ($('fonction').value && l.fonction !== $('fonction').value) return false;
  if (!$('debug').checked && (niveau(l.texte) === 'DEBU' || niveau(l.texte) === 'TRAC')) return false;
  const f = $('filtre').value.trim().toLowerCase();
  return !f || l.texte.toLowerCase().includes(f);
}
function ligne(l){
  const d = document.createElement('span'); d.className = 'l ' + niveau(l.texte);
  d.dataset.n = l.n;
  const h = document.createElement('span'); h.className = 'h';
  h.textContent = new Date(l.heure).toLocaleTimeString('fr-FR', {timeZone:'Europe/Paris'});
  d.append(h, l.texte); return d;
}
function compter(){
  const n = $('log').childElementCount;
  $('compteur').textContent = n === 0 && toutes.length
    ? 'Aucune ligne ne correspond aux filtres.'
    : n + ' / ' + toutes.length + ' lignes affichées.';
}
function tout(){
  const z = $('log'); z.textContent = '';
  const f = document.createDocumentFragment();
  toutes.filter(visible).reverse().forEach(l => f.append(ligne(l)));
  z.append(f); if ($('suivre').checked) z.scrollTop = 0;
  compter();
}
async function charger(){
  try {
    const j = await (await fetch('/journal/api?depuis=' + dernier)).json();
    if (j.lignes.length) {
      for (const l of j.lignes) l.fonction = fonctionnalite(l.texte);
      toutes = toutes.concat(j.lignes).slice(-MAX); dernier = j.dernier;
      const z = $('log'), avant = z.scrollHeight;
      const f = document.createDocumentFragment();
      j.lignes.filter(visible).reverse().forEach(l => f.append(ligne(l)));
      z.prepend(f);
      while (z.lastElementChild && Number(z.lastElementChild.dataset.n) < toutes[0].n) z.lastElementChild.remove();
      if ($('suivre').checked) z.scrollTop = 0;
      else if (z.scrollTop > 0) z.scrollTop += z.scrollHeight - avant; // garde la ligne lue en place
    }
    compter();
    $('service').textContent = 'Les ' + MAX + ' dernières lignes sont conservées. Mise à jour toutes les 2 secondes.';
  } catch(_) { $('service').textContent = 'Le service ne répond pas.'; }
}
$('fonction').onchange = tout; $('debug').onchange = tout; $('filtre').oninput = tout;
$('vider').onclick = async () => {
  try { await fetch('/journal/api/vider', {method:'POST', headers:{'X-Bogam':'1'}}); } catch(_) {}
  toutes = []; tout();
};
charger(); setInterval(charger, 2000);
</script>
</body>
</html>`

// pageHTML est la page servie : le modèle avec l'apparence commune.
var pageHTML = []byte(habillage.Habiller(page, "/journal"))
