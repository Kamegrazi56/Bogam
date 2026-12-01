package compte

const page = `<!doctype html>
<html lang="fr">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Bogam – Compte</title>
<style>
 body{font-family:system-ui,sans-serif;background:#0f1722;color:#e6edf5;margin:0;padding:24px}
 main{max-width:460px;margin:0 auto;background:#182233;border-radius:12px;padding:24px}
 h1{font-size:1.3rem;margin:0 0 4px} p.sub{margin:0 0 20px;color:#9fb0c6;font-size:.9rem}
 nav{display:flex;flex-wrap:wrap;gap:6px;margin-bottom:18px;padding-bottom:10px;border-bottom:1px solid #26354d}
 nav a{color:#9fb0c6;text-decoration:none;padding:6px 14px;border-radius:8px;font-size:.9rem}
 nav a:hover{background:#0f1722;color:#e6edf5} nav a.cur{background:#2f7de1;color:#fff}
 label{display:block;margin:14px 0 4px;font-size:.9rem}
 input{width:100%;box-sizing:border-box;padding:10px;border-radius:8px;border:1px solid #33445f;background:#0f1722;color:#e6edf5;font-size:1rem}
 small{color:#9fb0c6;display:block;margin-top:3px}
 button{margin-top:20px;width:100%;padding:12px;border:0;border-radius:8px;background:#2f7de1;color:#fff;font-size:1rem;cursor:pointer}
 button:disabled{opacity:.6;cursor:wait}
 #diag{margin-top:12px;font-size:.85rem;color:#9fb0c6}#diag b{color:#e6edf5}
 #etat{margin-top:18px;padding:10px;border-radius:8px;background:#0f1722;font-size:.95rem}
 .ok{color:#5fd38d}.ko{color:#ff7b7b}.att{color:#f1c40f}
</style>
</head>
<body>
<main>
 <nav><a href="/compte" class="cur">Compte</a><a href="/ecran">Écran</a><a href="/jeu">Jeu</a><a href="/journal">Journal</a><a href="/reglage">Réglage</a></nav>
 <h1>Compte Ogame</h1>
 <p class="sub">Renseigner le serveur et le compte utilisés par Bogam.</p>
 <form id="f" autocomplete="off">
  <label for="universe">Serveur (univers)</label>
  <input id="universe" name="universe" required maxlength="60" placeholder="Nom du serveur, tel qu'affiché dans Ogame">
  <label for="language">Langue</label>
  <input id="language" name="language" required maxlength="3" value="fr">
  <small>Code de 2 ou 3 lettres (exemple : fr).</small>
  <label for="username">Identifiant (adresse e-mail)</label>
  <input id="username" name="username" type="email" required autocomplete="off">
  <label for="password">Mot de passe</label>
  <div style="display:flex;gap:8px"><input id="password" name="password" type="password" autocomplete="new-password"><button id="voir" type="button" style="margin:0;width:auto;padding:0 14px;background:#33445f">Afficher</button></div>
  <small id="pwnote"></small>
  <button id="go" type="submit">Enregistrer et se connecter</button>
 </form>
 <div id="etat" role="status"></div>
 <div id="diag"></div>
</main>
<script>
const $ = id => document.getElementById(id);
let timer = null, rempli = false;
function afficher(s){
  const e = $('etat');
  if (s.configured && !rempli) {
    $('universe').value = s.universe; $('language').value = s.language; $('username').value = s.username;
    $('pwnote').textContent = s.hasPassword ? 'Un mot de passe est enregistré. Laisser vide pour le garder.' : '';
    $('password').required = false; rempli = true;
  } else if (!s.configured) { $('password').required = true; }
  if (s.state === 'connecte') { e.className='ok'; e.textContent='Connecté.'; }
  else if (s.state === 'connexion') { e.className='att'; e.textContent='Connexion en cours…'; }
  else if (s.state === 'erreur') { e.className='ko'; e.textContent=(s.error || 'Connexion impossible.') + (s.errorCode ? ' (code Gameforge : ' + s.errorCode + ')' : ''); }
  else { e.className=''; e.textContent='Aucun compte enregistré.'; }
  diag(s.diagnostic);
  clearTimeout(timer);
  if (s.state === 'connexion') timer = setTimeout(charger, 2000);
}
function diag(d){
  const z = $('diag'); z.textContent = '';
  if (!d) return;
  const l = (t, v) => { const p = document.createElement('div'); p.append(t + ' : '); const b = document.createElement('b'); b.textContent = v; p.append(b); z.append(p); };
  const oui = x => x ? 'oui' : 'non';
  z.append('Ce que Bogam envoie à Gameforge (sans le mot de passe) :');
  l('Identifiant', d.identifiant);
  l('Longueur du mot de passe', d.longueurMotDePasse + ' caractères');
  l('Espace au début', oui(d.espaceDebut)); l('Espace à la fin', oui(d.espaceFin));
  l('Caractères accentués ou spéciaux', oui(d.caracteresNonAscii));
  l('Mot de passe', d.motDePasseConserve ? 'ancien mot de passe conservé (champ laissé vide)' : 'tel que saisi');
}
$('voir').addEventListener('click', () => {
  const p = $('password'), v = p.type === 'password';
  p.type = v ? 'text' : 'password'; $('voir').textContent = v ? 'Masquer' : 'Afficher';
});
async function charger(){ try { afficher(await (await fetch('/compte/api')).json()); } catch(_) {} }
$('f').addEventListener('submit', async ev => {
  ev.preventDefault();
  $('go').disabled = true;
  try {
    const r = await fetch('/compte/api', {method:'POST', headers:{'Content-Type':'application/json'},
      body: JSON.stringify({universe:$('universe').value, language:$('language').value,
        username:$('username').value, password:$('password').value})});
    const j = await r.json();
    if (!r.ok) { $('etat').className='ko'; $('etat').textContent = j.error || 'Erreur.'; }
    else { $('password').value=''; rempli=false; afficher(j); }
  } catch(_) { $('etat').className='ko'; $('etat').textContent='Le service ne répond pas.'; }
  $('go').disabled = false;
});
charger();
</script>
</body>
</html>`
