package compte

import "github.com/alaingilbert/ogame/pkg/habillage"

var page = `<!doctype html>
<html lang="fr">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Bogam – Compte</title>
<style>
/*HABILLAGE_CSS*/
 #discord{margin:20px auto}
 #discord summary{cursor:pointer;font:600 var(--t-corps) var(--police)}
 #discordEtat{font:400 var(--t-meta) var(--police);color:var(--clair);margin-left:12px}
 #discordForm{max-width:760px;margin:auto}
 #discordForm p,#discordNote{color:var(--doux)}
 #discordChamps{border:0;padding:0;min-width:0;margin:0}
 #discord .destinataires{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,260px),1fr));gap:0 20px}
 #discordActif{width:auto;vertical-align:middle}
 #discordRetour:not(:empty){margin-top:16px}
 #discordRetour.erreur{color:var(--ambre)}
 .champ{margin:0 0 var(--sp-5)}
 .champ label{display:block;margin:0 0 var(--sp-2);font-size:var(--t-corps)}
 .mdp{display:flex;gap:var(--sp-2)}
 .mdp button{flex:none}
 #go{width:100%;margin-top:var(--sp-2);min-height:48px}
 #etat{margin-top:var(--sp-5);padding:var(--sp-3) var(--sp-4);border-radius:var(--rayon-s);background:var(--creux);border:1px solid var(--bord);box-shadow:var(--ombre-creux);font-size:var(--t-corps)}
 #etat.ok{background:var(--vert-fond);border-color:var(--vert-bord)}
 #etat.att{background:var(--ambre-fond);border-color:var(--ambre-bord)}
 #etat.ko{background:var(--rouge-fond);border-color:var(--rouge-bord)}
 #etat:empty{display:none}
 #diag{margin-top:var(--sp-5);padding-top:var(--sp-4);border-top:1px solid var(--bord);font-size:var(--t-meta);color:var(--doux)}
 #diag:empty{display:none}
 #diag b{font-family:var(--mono);color:var(--texte);font-weight:500}
 #diag div{padding:var(--sp-1) 0}
` + stylesTableau + `</style>
</head>
<body>
<!--HABILLAGE_BARRE-->
<main class="cadre">
` + tableauHTML + `
 <section id="gestion" hidden>
 <h2>Compte Ogame</h2>
 <p class="sub">Le serveur et le compte que Bogam utilise pour jouer à votre place.</p>
 <div class="panneau">
 <form id="f" autocomplete="off">
  <div class="champ">
   <label for="universe">Serveur (univers)</label>
   <input id="universe" name="universe" type="text" required maxlength="60" placeholder="Nom du serveur, tel qu'affiché dans Ogame">
  </div>
  <div class="champ">
   <label for="language">Langue</label>
   <input id="language" name="language" type="text" required maxlength="3" value="fr">
   <small>Code de 2 ou 3 lettres (exemple : fr).</small>
  </div>
  <div class="champ">
   <label for="username">Identifiant (adresse e-mail)</label>
   <input id="username" name="username" type="email" required autocomplete="off">
  </div>
  <div class="champ">
   <label for="password">Mot de passe</label>
   <div class="mdp"><input id="password" name="password" type="password" autocomplete="new-password"><button id="voir" type="button">Afficher</button></div>
   <small id="pwnote"></small>
  </div>
  <button id="go" class="go" type="submit">Enregistrer et se connecter</button>
 </form>
 <div id="etat" role="status"></div>
 <div id="diag"></div>
 </div>
 </section>
<details id="discord" class="panneau">
 <summary>Discord <span id="discordEtat" role="status">Chargement…</span></summary>
 <form id="discordForm" autocomplete="off">
  <p>Recevez les alertes de connexion et de défense dans votre salon. Seul le propriétaire peut utiliser /etat, /pause et /reprise.</p>
  <fieldset id="discordChamps" disabled>
   <div class="champ">
    <label for="discordToken">Jeton du bot Discord</label>
    <input id="discordToken" type="password" maxlength="512" autocomplete="new-password" spellcheck="false">
    <small id="discordNote"></small>
   </div>
   <div class="destinataires">
    <div class="champ"><label for="discordSalon">Identifiant du salon</label><input id="discordSalon" type="text" inputmode="numeric" pattern="[1-9][0-9]{16,19}" maxlength="20" required></div>
    <div class="champ"><label for="discordProprio">Identifiant du propriétaire</label><input id="discordProprio" type="text" inputmode="numeric" pattern="[1-9][0-9]{16,19}" maxlength="20" required></div>
   </div>
   <div class="ligne"><label><input id="discordActif" type="checkbox" checked> Activer Discord</label>
   <button class="go" type="submit">Enregistrer Discord</button></div>
  </fieldset>
  <div id="discordRetour" role="status"></div>
 </form>
</details>
</main>
<script>
const $ = id => document.getElementById(id);
` + scriptTableau + `
let timer = null, rempli = false, generation=0, precedent, erreurSaisie='';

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
  if(erreurSaisie){e.className='ko';e.textContent=erreurSaisie;}
  diag(s.diagnostic);
  $('univers').textContent=s.configured?s.universe+' · '+s.language.toUpperCase():'';
  const connecte=s.configured && s.state==='connecte';
  $('gerer').hidden=!connecte;
  if(!connecte){
    bilanDisponible=false;
    $('actualise').textContent='';
    gestion(true);
  } else if(precedent!=='connecte') gestion(false);
  precedent=s.state;
  return connecte;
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
async function lire(url){
 const r=await fetch(url,{cache:'no-store',signal:AbortSignal.timeout(10000)});
 if(!r.ok) throw Error();
 return r.json();
}
async function charger(){
 const tour=++generation;
 let delai=5000;
 try {
  const s=await lire('/compte/api');
  if(tour!==generation) return;
  if(afficher(s)){
   const b=await lire('/compte/tableau');
   if(tour===generation) bilan(b);
  } else if(s.state==='connexion') delai=2000;
 } catch(_){
  if(tour===generation){
   $('actualise').textContent='Actualisation impossible. Nouvel essai automatique.';
   $('tableau').hidden=true;
   bilanDisponible=false;
  }
 } finally {
  if(tour===generation) timer=setTimeout(charger,delai);
 }
}
$('f').addEventListener('submit', async ev => {
  ev.preventDefault();
  clearTimeout(timer); timer=null; generation++;
  erreurSaisie='';
  $('go').disabled = true;
  try {
    const r = await fetch('/compte/api', {method:'POST', headers:{'Content-Type':'application/json'},
      body: JSON.stringify({universe:$('universe').value, language:$('language').value,
        username:$('username').value, password:$('password').value})});
    const j = await r.json();
    if (!r.ok) { $('etat').className='ko'; $('etat').textContent = erreurSaisie = j.error || 'Erreur.'; }
    else { $('password').value=''; rempli=false; precedent=null; afficher(j); timer=setTimeout(charger,500); }
  } catch(_) { $('etat').className='ko'; $('etat').textContent=erreurSaisie='Le service ne répond pas.'; }
  $('go').disabled = false;
  if(!timer) timer=setTimeout(charger,5000);
});
charger();

let discordCharge=false, discordTour=0;
async function discord(enregistrer){
 const tour=++discordTour, retour=$('discordRetour'), token=$('discordToken');
 const options={cache:'no-store',headers:{'X-Bogam':'1'},signal:AbortSignal.timeout(10000)};
 if(enregistrer){
  options.method='POST';
  options.headers['Content-Type']='application/json';
  options.body=JSON.stringify({actif:$('discordActif').checked,token:token.value,
   salon:$('discordSalon').value,proprietaire:$('discordProprio').value});
  $('discordChamps').disabled=true;
  retour.textContent='Enregistrement…';
 }
 try{
  const r=await fetch('/compte/discord',options);
  const s=await r.json();
  if(tour!==discordTour)return;
  if(!r.ok)throw Error(s.error || 'Réglages indisponibles.');
  $('discordEtat').textContent=s.etat;
  if(!discordCharge || enregistrer){
   $('discordSalon').value=s.salon;
   $('discordProprio').value=s.proprietaire;
   $('discordActif').checked=s.actif || !s.jetonEnregistre;
   token.value='';
   token.required=!s.jetonEnregistre;
   $('discordNote').textContent=s.jetonEnregistre?'Jeton enregistré. Laissez ce champ vide pour le conserver. Saisissez-le à nouveau pour changer de destinataire.':'Le jeton reste dans les données de Bogam.';
   retour.className='';
   retour.textContent=enregistrer?'Réglages Discord enregistrés.':'';
   discordCharge=true;
  }
 }catch(e){
  if(tour!==discordTour)return;
  if(enregistrer){retour.className='erreur';retour.textContent=e.name==='Error'?e.message:'Enregistrement non confirmé.';}
  else $('discordEtat').textContent='État indisponible';
 }finally{
  if(tour===discordTour)$('discordChamps').disabled=!discordCharge;
 }
}
$('discordForm').onsubmit=ev=>{ev.preventDefault();discord(true);};
discord(false);
setInterval(()=>{if(!document.hidden && (!$('discordChamps').disabled || !discordCharge))discord(false);},5000);
</script>
</body>
</html>`

// pageHTML est la page servie : le modèle avec l'apparence commune.
var pageHTML = []byte(habillage.Habiller(page, "/compte"))
