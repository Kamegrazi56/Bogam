package jeu

// boutonJS est ajouté à chaque page complète du jeu : un petit bouton en haut à droite pour le mode manuel.
const boutonJS = `<script>
(function(){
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
 body{font-family:system-ui,sans-serif;background:#0f1722;color:#e6edf5;margin:0;padding:24px}
 main{max-width:900px;margin:0 auto;background:#182233;border-radius:12px;padding:24px}
 h1{font-size:1.3rem;margin:0 0 4px} p.sub{margin:0 0 16px;color:#9fb0c6;font-size:.9rem}
 nav{display:flex;flex-wrap:wrap;gap:6px;margin-bottom:18px;padding-bottom:10px;border-bottom:1px solid #26354d}
 nav a{color:#9fb0c6;text-decoration:none;padding:6px 14px;border-radius:8px;font-size:.9rem}
 nav a:hover{background:#0f1722;color:#e6edf5} nav a.cur{background:#2f7de1;color:#fff}
 a.bouton,button{display:inline-block;padding:10px 16px;border:0;border-radius:8px;background:#2f7de1;color:#fff;font-size:.95rem;cursor:pointer;margin:0 8px 8px 0;text-decoration:none}
 button.s{background:#33445f} button:disabled{opacity:.6;cursor:wait}
 a.bouton[aria-disabled=true]{opacity:.5;pointer-events:none}
 #etat{margin:8px 0 12px;font-size:.95rem}
 .ok{color:#5fd38d}.ko{color:#ff7b7b}.att{color:#f1c40f}
 ul{color:#9fb0c6;font-size:.9rem;line-height:1.5;padding-left:20px}
</style>
</head>
<body>
<main>
 <nav><a href="/compte">Compte</a><a href="/ecran">Écran</a><a href="/jeu" class="cur" aria-current="page">Jeu</a><a href="/journal">Journal</a><a href="/reglage">Réglage</a></nav>
 <h1>Jeu</h1>
 <p class="sub">Jouer au vrai jeu depuis votre navigateur, avec la session déjà ouverte du robot. Aucune seconde connexion n'est créée : la session du robot reste ouverte.</p>
 <div id="etat" role="status">Vérification…</div>
 <a class="bouton" id="ouvrir" href="/game/index.php?page=ingame&amp;component=overview" target="_blank" rel="noopener" aria-disabled="true">Ouvrir le jeu</a>
 <button id="manuel" class="s" disabled>Mode manuel : …</button>
 <ul>
  <li>Le mode manuel met les tâches du robot en attente pendant que vous jouez. Il s'éteint seul après <span id="delai">60</span> secondes sans action dans le jeu.</li>
  <li>Le bouton « Mode manuel » est aussi dans le jeu, en haut à droite.</li>
  <li>La déconnexion du jeu est bloquée, car elle fermerait la session du robot.</li>
  <li>Le chat du jeu (temps réel) n'est pas disponible dans cette vue.</li>
 </ul>
</main>
<script>
const $ = id => document.getElementById(id);
const H = {'X-Bogam':'1'};
let manuel = false;
async function api(chemin, methode, corps){
 const r = await fetch(chemin, {method: methode || 'GET', headers: corps ? {...H, 'Content-Type':'application/json'} : H, body: corps ? JSON.stringify(corps) : undefined});
 let j = {}; try { j = await r.json(); } catch(_) {}
 if (!r.ok) throw new Error(j.error || 'Erreur.');
 return j;
}
function montrer(s){
 manuel = s.manuel; $('delai').textContent = s.delai;
 $('ouvrir').setAttribute('aria-disabled', s.connecte ? 'false' : 'true');
 $('manuel').disabled = !s.connecte;
 $('manuel').textContent = 'Mode manuel : ' + (s.manuel ? 'allumé' : 'éteint');
 $('etat').textContent = s.connecte ? (s.manuel ? 'Robot connecté. Mode manuel allumé : les tâches du robot attendent.' : 'Robot connecté. Le jeu est prêt.') : 'Le robot n\'est pas connecté : ouvrez la page Compte.';
 $('etat').className = s.connecte ? 'ok' : 'att';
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
