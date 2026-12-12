package ecran

import "github.com/alaingilbert/ogame/pkg/habillage"

const page = `<!doctype html>
<html lang="fr">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Bogam – Écran</title>
<style>
/*HABILLAGE_CSS*/
 .commandes{display:flex;flex-wrap:wrap;gap:var(--sp-3);align-items:center;margin:0 0 var(--sp-3);padding:var(--sp-3) var(--sp-4);background:var(--carte);border:1px solid var(--bord);border-radius:var(--rayon);box-shadow:var(--ombre)}
 .commandes label.vue{display:inline-flex;align-items:center;gap:var(--sp-3);min-height:44px;font-weight:500;font-size:var(--t-corps);cursor:pointer;flex:1 1 320px}
 .commandes .doux{color:var(--doux);font-weight:400;font-size:var(--t-meta)}
 #boutons{display:flex;flex-wrap:wrap;gap:var(--sp-2)}
 #etat{margin:0 0 var(--sp-3);font-size:var(--t-corps);min-height:1.5em}
 #gpu{margin:0 0 var(--sp-3);font-size:var(--t-meta);color:var(--doux);font-family:var(--mono)}
 #gpu .ko{color:var(--rouge);font-weight:500}
 #ecran{display:block;width:100%;height:auto;background:var(--creux);border:1px solid var(--bord);border-radius:var(--rayon);box-shadow:var(--ombre-creux);outline:2px solid transparent;outline-offset:2px;cursor:default}
 #ecran:focus{outline-color:var(--clair)}
 #aide{margin-top:var(--sp-3);max-width:65ch}
</style>
</head>
<body>
<!--HABILLAGE_BARRE-->
<main class="cadre large">
 <h1>Écran</h1>
 <p class="sub">Voir le navigateur de Bogam et le piloter à la main (connexion, captcha).</p>
 <div class="commandes">
  <label class="vue"><input type="checkbox" id="vue"> Vue en direct <span class="doux">(éteinte : aucune image calculée ni envoyée, le serveur est moins sollicité)</span></label>
  <div id="boutons">
   <button id="ouvrir" class="go" type="button">Ouvrir le navigateur</button>
   <button id="reprendre" type="button" hidden>Utiliser cette connexion pour le robot</button>
   <button id="fermer" type="button" hidden>Fermer le navigateur</button>
  </div>
 </div>
 <div id="etat" role="status"></div>
 <div id="gpu" role="status" hidden></div>
 <canvas id="ecran" tabindex="0" width="1280" height="720" hidden></canvas>
 <small id="aide" hidden>Cliquez sur l'image pour donner la main au clavier. Le collage (Ctrl+V) est pris en compte.
 Une fois connecté dans le jeu, cliquez sur « Utiliser cette connexion pour le robot ».</small>
</main>
<script>
const $ = id => document.getElementById(id);
const toile = $('ecran'), ctx = toile.getContext('2d');
let socket = null, ouvert = false, vue = false;
const H = {'X-Bogam':'1'};
function dire(t, c){ $('etat').textContent = t; $('etat').className = c || ''; }
// Dessin du navigateur : carte retenue, et message d'erreur de chaque carte écartée (textContent : rien n'est interprété).
function afficherGPU(g){
  const z = $('gpu'); z.textContent = '';
  if (!g || !g.mode) { z.hidden = true; return; }
  z.append('Dessin du navigateur : ' + g.libelle + (g.carte && g.mode !== 'logiciel' ? ' (' + g.carte + ')' : '') + '.');
  (g.erreurs || []).forEach(e => { const d = document.createElement('div'); d.className = 'ko'; d.textContent = 'Carte écartée – ' + e; z.append(d); });
  z.hidden = false;
}
function montrer(actif, v, g){
  afficherGPU(actif ? g : null);
  ouvert = actif; if (v !== undefined) { vue = v; $('vue').checked = v; }
  $('ouvrir').hidden = actif; $('fermer').hidden = !actif; $('reprendre').hidden = !actif;
  toile.hidden = !(actif && vue); $('aide').hidden = !(actif && vue);
}
async function api(chemin, methode, corps){
  const r = await fetch(chemin, {method: methode || 'GET', headers: corps ? {...H, 'Content-Type':'application/json'} : H, body: corps ? JSON.stringify(corps) : undefined});
  let j = {}; try { j = await r.json(); } catch(_) {}
  if (!r.ok) throw new Error(j.error || 'Erreur.');
  return j;
}
function envoyer(m){ if (socket && socket.readyState === 1) socket.send(JSON.stringify(m)); }
function flux(){
  if (socket) socket.close();
  socket = new WebSocket((location.protocol === 'https:' ? 'wss://' : 'ws://') + location.host + '/ecran/flux');
  socket.binaryType = 'blob';
  socket.onopen = () => dire('Écran en direct.', 'ok');
  socket.onmessage = async ev => {
    const img = await createImageBitmap(ev.data);
    if (toile.width !== img.width || toile.height !== img.height) { toile.width = img.width; toile.height = img.height; }
    ctx.drawImage(img, 0, 0);
  };
  socket.onclose = async () => {
    try { const s = await api('/ecran/api'); montrer(s.actif, s.vue, s.gpu); if (s.actif && s.vue) { dire('Flux interrompu, reconnexion…', 'att'); setTimeout(flux, 1500); } else if (s.actif) dire('Vue éteinte : le navigateur tourne sans afficher d\'images.'); else dire(s.error || 'Navigateur fermé.', s.error ? 'ko' : ''); }
    catch(_) { dire('Le service ne répond pas.', 'ko'); }
  };
}
$('ouvrir').onclick = async () => {
  $('ouvrir').disabled = true; dire('Ouverture du navigateur…', 'att');
  try { const s = await api('/ecran/api/demarrer', 'POST'); montrer(true, s.vue, s.gpu); if (s.vue) flux(); else dire('Navigateur ouvert, vue éteinte. Cochez « Vue en direct » pour le voir.'); }
  catch(e){ dire(e.message, 'ko'); }
  $('ouvrir').disabled = false;
};
$('fermer').onclick = async () => { try { await api('/ecran/api/arreter', 'POST'); } catch(_) {} montrer(false); dire('Navigateur fermé.'); };
$('reprendre').onclick = async () => {
  $('reprendre').disabled = true; dire('Reprise de la connexion par le robot…', 'att');
  try { await api('/ecran/api/reprendre', 'POST'); dire("Le robot se reconnecte avec cette session. Suivre l'état sur la page Compte.", "ok"); }
  catch(e){ dire(e.message, 'ko'); }
  $('reprendre').disabled = false;
};
function pos(ev){ const r = toile.getBoundingClientRect(); return {x:(ev.clientX-r.left)*toile.width/r.width, y:(ev.clientY-r.top)*toile.height/r.height}; }
const B = ['left','middle','right'];
const mods = ev => (ev.altKey?1:0)|(ev.ctrlKey?2:0)|(ev.metaKey?4:0)|(ev.shiftKey?8:0);
toile.addEventListener('mousedown', ev => { toile.focus(); envoyer({t:'mouse',type:'mousePressed',...pos(ev),button:B[ev.button]||'left',clicks:ev.detail||1,mods:mods(ev)}); ev.preventDefault(); });
toile.addEventListener('mouseup', ev => { envoyer({t:'mouse',type:'mouseReleased',...pos(ev),button:B[ev.button]||'left',clicks:ev.detail||1,mods:mods(ev)}); ev.preventDefault(); });
let dernierMvt = 0;
toile.addEventListener('mousemove', ev => { const n = Date.now(); if (n - dernierMvt < 50) return; dernierMvt = n; envoyer({t:'mouse',type:'mouseMoved',...pos(ev),button:'none',mods:mods(ev)}); });
toile.addEventListener('wheel', ev => { envoyer({t:'wheel',...pos(ev),dx:ev.deltaX,dy:ev.deltaY,mods:mods(ev)}); ev.preventDefault(); }, {passive:false});
toile.addEventListener('contextmenu', ev => ev.preventDefault());
function touche(type){ return ev => {
  if ((ev.ctrlKey||ev.metaKey) && ev.key.toLowerCase()==='v') return; // le collage passe par l'évènement « paste »
  envoyer({t:'key',type,key:ev.key,code:ev.code,mods:mods(ev)}); ev.preventDefault(); }; }
toile.addEventListener('keydown', touche('keyDown'));
toile.addEventListener('keyup', touche('keyUp'));
toile.addEventListener('paste', ev => { const t = ev.clipboardData.getData('text'); if (t) envoyer({t:'paste',text:t}); ev.preventDefault(); });
$('vue').onchange = async () => {
  const voulue = $('vue').checked; $('vue').disabled = true;
  try {
    const s = await api('/ecran/api/vue', 'POST', {vue: voulue});
    montrer(s.actif, s.vue, s.gpu);
    if (s.actif && s.vue) { flux(); } else { if (socket) socket.close(); dire(s.actif ? 'Vue éteinte : le navigateur tourne sans afficher d\'images.' : (s.vue ? 'Vue allumée : elle s\'affichera à l\'ouverture du navigateur.' : 'Vue éteinte.')); }
  } catch(e){ $('vue').checked = !voulue; dire(e.message, 'ko'); }
  $('vue').disabled = false;
};
(async () => { try { const s = await api('/ecran/api'); montrer(s.actif, s.vue, s.gpu); if (s.actif && s.vue) flux(); else if (s.actif) dire('Vue éteinte : le navigateur tourne sans afficher d\'images.'); else dire(s.error || '', s.error ? 'ko' : ''); } catch(_) {} })();
</script>
</body>
</html>`

// pageHTML est la page servie : le modèle avec l'apparence commune.
var pageHTML = []byte(habillage.Habiller(page, "/ecran"))
