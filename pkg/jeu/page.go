package jeu

import "github.com/alaingilbert/ogame/pkg/habillage"

// boutonJS est ajouté à chaque page complète du jeu : un petit bouton en haut à droite pour le mode manuel.
const boutonJS = `<script>
(function(){
 if (window.top !== window.self) return; // dans l'onglet Jeu de Bogam, le bouton est dans la barre de Bogam
 var actif = __ETAT__;
 var b = document.createElement('button');
 b.type = 'button';
 b.style.cssText = 'position:fixed;right:10px;top:10px;z-index:3001;height:24px;padding:0 10px;cursor:pointer';
 function maj(){ b.textContent = 'Mode manuel : ' + (actif ? 'allumé' : 'éteint'); b.title = actif ? 'Le robot attend. Cliquer pour lui rendre la main.' : 'Cliquer pour mettre les tâches du robot en attente pendant que vous jouez.'; }
 function appel(m, corps){ return fetch('/jeu/api' + (corps ? '/manuel' : ''), {method:m, headers:{'X-Bogam':'1','Content-Type':'application/json'}, body: corps ? JSON.stringify(corps) : undefined}).then(function(r){ return r.json(); }); }
 b.onclick = function(){ b.disabled = true; appel('POST', {actif: !actif}).then(function(s){ if (s && s.manuel !== undefined) actif = s.manuel; else alert((s && s.error) || 'Erreur.'); }).catch(function(){ alert('Erreur.'); }).then(function(){ b.disabled = false; maj(); }); };
 setInterval(function(){ appel('GET').then(function(s){ if (s && s.manuel !== undefined && s.manuel !== actif) { actif = s.manuel; maj(); } }).catch(function(){}); }, 5000);
 maj();
 document.body.appendChild(b);
})();
</script>`

const page = `<!doctype html>
<html lang="fr">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Bogam – Jeu</title>
<style>
/*HABILLAGE_CSS*/
 body{display:flex;flex-direction:column;min-height:100vh}
 .cadre{flex:1;width:100%;display:flex;flex-direction:column;padding-top:var(--sp-5);padding-bottom:var(--sp-5)}
 .barre{display:flex;flex-wrap:wrap;align-items:center;gap:var(--sp-3) var(--sp-4);margin:0 0 var(--sp-3);padding:var(--sp-3) var(--sp-4);background:var(--carte);border:1px solid var(--bord);border-radius:var(--rayon);box-shadow:var(--ombre)}
 .barre h1{font-size:var(--t-h2);margin:0}
 #etat{font-size:var(--t-corps);flex:1;min-width:200px}
 details{color:var(--doux);font-size:var(--t-meta);margin:0 0 var(--sp-3);max-width:65ch}
 summary{cursor:pointer;list-style:none;min-height:44px;display:inline-flex;align-items:center;gap:var(--sp-2);width:max-content;color:var(--clair);font-weight:600}
 summary::-webkit-details-marker{display:none}
 summary::after{content:"";width:7px;height:7px;margin-top:-3px;border-right:2px solid currentColor;border-bottom:2px solid currentColor;transform:rotate(45deg);transition:transform .2s ease-out}
 details[open]>summary::after{transform:rotate(-135deg);margin-top:3px}
 ul{line-height:1.55;padding-left:var(--sp-5);margin:var(--sp-2) 0;max-width:65ch}
 #jeu{flex:1;width:100%;min-height:700px;border:1px solid var(--bord);border-radius:var(--rayon);background:var(--creux);box-shadow:var(--ombre-creux)}
</style>
</head>
<body>
<!--HABILLAGE_BARRE-->
<main class="cadre large">
 <div class="barre">
  <h1>Jeu</h1>
  <div id="etat" role="status">Vérification…</div>
  <button id="manuel" type="button" disabled>Mode manuel : …</button>
 </div>
 <details>
  <summary>À savoir</summary>
  <ul>
   <li>Vous jouez avec la session déjà ouverte du robot : aucune seconde connexion n'est créée, la session du robot reste ouverte.</li>
   <li>Le mode manuel met les tâches du robot en attente pendant que vous jouez. Il s'éteint seul après <span id="delai">60</span> secondes sans action dans le jeu.</li>
   <li>La déconnexion du jeu est bloquée, car elle fermerait la session du robot.</li>
   <li>Le chat du jeu (temps réel) n'est pas disponible dans cette vue.</li>
  </ul>
 </details>
 <iframe id="jeu" title="Jeu Ogame" hidden></iframe>
</main>
<script>
const $ = id => document.getElementById(id);
const H = {'X-Bogam':'1'};
let manuel = false, charge = false;
async function api(chemin, methode, corps){
 const r = await fetch(chemin, {method: methode || 'GET', headers: corps ? {...H, 'Content-Type':'application/json'} : H, body: corps ? JSON.stringify(corps) : undefined});
 let j = {}; try { j = await r.json(); } catch(_) {}
 if (!r.ok) throw new Error(j.error || 'Erreur.');
 return j;
}
function montrer(s){
 manuel = s.manuel; $('delai').textContent = s.delai;
 $('manuel').disabled = !s.connecte;
 $('manuel').className = s.manuel ? 'on' : '';
 $('manuel').textContent = 'Mode manuel : ' + (s.manuel ? 'allumé' : 'éteint');
 $('etat').textContent = s.connecte ? (s.manuel ? 'Mode manuel allumé : les tâches du robot attendent.' : 'Robot connecté.') : 'Le robot n\'est pas connecté : ouvrez la page Compte.';
 $('etat').className = s.connecte ? 'ok' : 'att';
 if (s.connecte && !charge) { charge = true; $('jeu').src = '/game/index.php?page=ingame&component=overview'; $('jeu').hidden = false; }
}
async function maj(){ try { montrer(await api('/jeu/api')); } catch(e){ $('etat').textContent = e.message; $('etat').className = 'ko'; } }
$('manuel').onclick = async () => {
 $('manuel').disabled = true;
 try { montrer(await api('/jeu/api/manuel', 'POST', {actif: !manuel})); } catch(e){ $('etat').textContent = e.message; $('etat').className = 'ko'; }
 $('manuel').disabled = false;
};
maj(); setInterval(maj, 5000);
</script>
</body>
</html>`

// pageHTML est la page servie : le modèle avec l'apparence commune.
var pageHTML = []byte(habillage.Habiller(page, "/jeu"))
