// Package habillage regroupe l'apparence commune des pages de Bogam
// (Compte, Écran, Jeu, Empire, Construire, Journal, Réglage) selon la charte DESIGN.md :
// palette Piste A (Passerelle Tactique), typographie T2 (Chakra Petch / IBM Plex Sans /
// JetBrains Mono), ratio fixe 1,200, grille et espacements base 4 px, formes 4/6/8 px
// et collection officielle des 32 icônes SVG en 24 px teinte atténuée.
//
// Attention : pas d'accent grave dans les textes de ce fichier (ils sont écrits entre accents graves).
package habillage

import "strings"

// Marqueurs à placer dans le modèle HTML d'une page.
const (
	MarqueStyle = "/*HABILLAGE_CSS*/"      // dans la balise style, avant les règles propres à la page
	MarqueBarre = "<!--HABILLAGE_BARRE-->" // juste après l'ouverture de body
)

var iconeOnglet = lienFavicon()

// Habiller remplace les marqueurs du modèle : le style commun, le favicon et la barre du haut.
// courante est l'adresse de la page affichée (par exemple "/jeu") : son onglet est mis en avant.
func Habiller(page, courante string) string {
	page = strings.Replace(page, MarqueStyle, css, 1)
	page = strings.Replace(page, "</head>", iconeOnglet+"</head>", 1)
	return strings.Replace(page, MarqueBarre, Barre(courante), 1)
}

type onglet struct{ href, nom, icone string }

var onglets = []onglet{
	{"/compte", "Compte", "nav-compte"},
	{"/ecran", "Écran", "nav-ecran"},
	{"/jeu", "Jeu", "nav-jeu"},
	{"/empire", "Empire", "reg-colonisation"},
	{"/construire", "Construire", "nav-construire"},
	{"/journal", "Journal", "nav-journal"},
	{"/reglage", "Réglage", "nav-reglage"},
}

// Barre renvoie le haut de page : marque, onglets (icônes 24 px atténuées), bouton On/Off et état du robot.
func Barre(courante string) string {
	var b strings.Builder
	b.WriteString(`<header class="haut">`)
	b.WriteString(`<a class="marque" href="/jeu" aria-label="Bogam">` + Icone("bogam-logo", 30) + `<span>Bogam</span></a>`)
	b.WriteString(`<nav class="onglets" aria-label="Pages de Bogam">`)
	for _, o := range onglets {
		b.WriteString(`<a href="` + o.href + `"`)
		if o.href == courante {
			b.WriteString(` class="cur" aria-current="page"`)
		}
		b.WriteString(`>` + Icone(o.icone, 24) + `<span>` + o.nom + `</span></a>`)
	}
	b.WriteString(`</nav>`)
	b.WriteString(`<div class="droite">`)
	b.WriteString(`<button id="onoff" type="button" class="onoff" aria-pressed="true" title="Mettre le robot sur Off (pause) ou sur On" disabled><i aria-hidden="true"></i><span>On / Off…</span></button>`)
	b.WriteString(`<a id="robot" class="robot" href="/compte" role="status" title="État de la connexion du robot"><i aria-hidden="true"></i><span>Robot…</span></a>`)
	b.WriteString(`</div>`)
	b.WriteString(`</header>`)
	b.WriteString(script)
	return b.String()
}

// script lit l'état de la connexion (page /compte, lecture seule) et celui du bouton On/Off (page
// /pause/api) et les montre dans la barre ; un clic sur On/Off met le robot en pause ou le relance.
const script = `<script>
(function(){
 var r = document.getElementById('robot'); if (!r) return;
 var t = r.querySelector('span');
 var noms = {connecte:['Robot connecté','ok'], connexion:['Connexion en cours…','att'], erreur:['Connexion en erreur','ko']};
 function maj(){
  fetch('/compte/api', {cache:'no-store'}).then(function(x){ return x.json(); }).then(function(s){
   var n = !s.configured ? ['Aucun compte','att'] : (noms[s.state] || ['Robot hors ligne','att']);
   t.textContent = n[0]; r.className = 'robot ' + n[1];
  }).catch(function(){ t.textContent = 'Service injoignable'; r.className = 'robot ko'; });
 }
 maj(); setInterval(maj, 8000);

 var o = document.getElementById('onoff'); if (!o) return;
 var ot = o.querySelector('span'), enPause = false, occupe = false;
 function montrer(s){
  enPause = !!s.enPause;
  o.className = 'onoff ' + (enPause ? 'arret' : 'marche');
  o.setAttribute('aria-pressed', enPause ? 'false' : 'true');
  ot.textContent = enPause ? 'Bot : Off' : 'Bot : On';
  var fin = s.fin ? new Date(s.fin) : null;
  o.title = enPause
   ? (fin ? 'Le robot est en pause jusqu’à ' + fin.toLocaleTimeString('fr-FR', {hour:'2-digit', minute:'2-digit'}) + '. Cliquer pour le relancer.' : 'Le robot est en pause. Cliquer pour le relancer.')
   : 'Le robot travaille. Cliquer pour le mettre en pause.';
  o.disabled = occupe;
 }
 function erreur(){ ot.textContent = 'Bot : ?'; o.className = 'onoff ko'; o.title = 'État du robot illisible'; o.disabled = true; }
 function lire(){
  if (occupe) return;
  fetch('/pause/api', {cache:'no-store'}).then(function(x){ if (!x.ok) throw 0; return x.json(); }).then(montrer).catch(erreur);
 }
 o.addEventListener('click', function(){
  if (occupe) return;
  occupe = true; o.disabled = true;
  fetch('/pause/api', {method:'POST', headers:{'Content-Type':'application/json','X-Bogam':'1'}, body:JSON.stringify({enPause: !enPause})})
   .then(function(x){ if (!x.ok) throw 0; return x.json(); })
   .then(function(s){ occupe = false; montrer(s); })
   .catch(function(){ occupe = false; lire(); });
 });
 lire(); setInterval(lire, 8000);
})();
</script>`

const css = `
 @font-face{font-family:"Chakra Petch";font-style:normal;font-weight:600;font-display:swap;src:url("/habillage/polices/chakra-petch-600-latin-ext.woff2") format("woff2");unicode-range:U+0100-02BA,U+02BD-02C5,U+02C7-02CC,U+02CE-02D7,U+02DD-02FF,U+0304,U+0308,U+0329,U+1D00-1DBF,U+1E00-1E9F,U+1EF2-1EFF,U+2020,U+20A0-20AB,U+20AD-20C4,U+2113,U+2C60-2C7F,U+A720-A7FF}
 @font-face{font-family:"Chakra Petch";font-style:normal;font-weight:600;font-display:swap;src:url("/habillage/polices/chakra-petch-600-latin.woff2") format("woff2");unicode-range:U+0000-00FF,U+0131,U+0152-0153,U+02BB-02BC,U+02C6,U+02DA,U+02DC,U+0304,U+0308,U+0329,U+2000-206F,U+20AC,U+2122,U+2191,U+2193,U+2212,U+2215,U+FEFF,U+FFFD}
 @font-face{font-family:"Chakra Petch";font-style:normal;font-weight:700;font-display:swap;src:url("/habillage/polices/chakra-petch-700-latin-ext.woff2") format("woff2");unicode-range:U+0100-02BA,U+02BD-02C5,U+02C7-02CC,U+02CE-02D7,U+02DD-02FF,U+0304,U+0308,U+0329,U+1D00-1DBF,U+1E00-1E9F,U+1EF2-1EFF,U+2020,U+20A0-20AB,U+20AD-20C4,U+2113,U+2C60-2C7F,U+A720-A7FF}
 @font-face{font-family:"Chakra Petch";font-style:normal;font-weight:700;font-display:swap;src:url("/habillage/polices/chakra-petch-700-latin.woff2") format("woff2");unicode-range:U+0000-00FF,U+0131,U+0152-0153,U+02BB-02BC,U+02C6,U+02DA,U+02DC,U+0304,U+0308,U+0329,U+2000-206F,U+20AC,U+2122,U+2191,U+2193,U+2212,U+2215,U+FEFF,U+FFFD}
 @font-face{font-family:"IBM Plex Sans";font-style:normal;font-weight:400 700;font-display:swap;src:url("/habillage/polices/ibm-plex-sans-latin-ext.woff2") format("woff2");unicode-range:U+0100-02BA,U+02BD-02C5,U+02C7-02CC,U+02CE-02D7,U+02DD-02FF,U+0304,U+0308,U+0329,U+1D00-1DBF,U+1E00-1E9F,U+1EF2-1EFF,U+2020,U+20A0-20AB,U+20AD-20C4,U+2113,U+2C60-2C7F,U+A720-A7FF}
 @font-face{font-family:"IBM Plex Sans";font-style:normal;font-weight:400 700;font-display:swap;src:url("/habillage/polices/ibm-plex-sans-latin.woff2") format("woff2");unicode-range:U+0000-00FF,U+0131,U+0152-0153,U+02BB-02BC,U+02C6,U+02DA,U+02DC,U+0304,U+0308,U+0329,U+2000-206F,U+20AC,U+2122,U+2191,U+2193,U+2212,U+2215,U+FEFF,U+FFFD}
 @font-face{font-family:"JetBrains Mono";font-style:normal;font-weight:400 700;font-display:swap;src:url("/habillage/polices/jetbrains-mono-latin-ext.woff2") format("woff2");unicode-range:U+0100-02BA,U+02BD-02C5,U+02C7-02CC,U+02CE-02D7,U+02DD-02FF,U+0304,U+0308,U+0329,U+1D00-1DBF,U+1E00-1E9F,U+1EF2-1EFF,U+2020,U+20A0-20AB,U+20AD-20C4,U+2113,U+2C60-2C7F,U+A720-A7FF}
 @font-face{font-family:"JetBrains Mono";font-style:normal;font-weight:400 700;font-display:swap;src:url("/habillage/polices/jetbrains-mono-latin.woff2") format("woff2");unicode-range:U+0000-00FF,U+0131,U+0152-0153,U+02BB-02BC,U+02C6,U+02DA,U+02DC,U+0304,U+0308,U+0329,U+2000-206F,U+20AC,U+2122,U+2191,U+2193,U+2212,U+2215,U+FEFF,U+FFFD}

 :root{color-scheme:dark;
  /* Couleurs — Piste A Passerelle Tactique */
  --creux:#060A0F;--fond:#080C12;--haut:rgba(14,21,32,.92);--carte:#111822;--carte2:#192331;
  --bord:#28384D;--bord-fort:#4E6B8A;--bord-actif:#2A5B82;
  --texte:#EDF3FA;--doux:#9FB4CC;--discret:#7D95B0;
  --bleu:#1868A6;--bleu-vif:#1F7BC0;--clair:#4DC4FF;--bleu-fond:#132B42;
  --vert:#6EE787;--vert-fond:#11291D;--vert-bord:#23573A;
  --ambre:#F7B733;--ambre-fond:#2C2210;--ambre-bord:#6B501C;
  --rouge:#F87171;--rouge-fond:#2E1418;--rouge-bord:#7A2D35;
  --violet:#B892FF;--violet-fond:#1B1630;--violet-bord:#4C3B82;
  /* Ressources OGame */
  --res-metal:#A8B7C7;--res-cristal:#5AC8FA;--res-deuterium:#52D999;--res-energie:#F7C948;--res-antimatiere:#C09BFF;
  /* Typographie — T2 HUD Tactique, ratio fixe 1,200 */
  --police-titre:"Chakra Petch","IBM Plex Sans",ui-sans-serif,system-ui,sans-serif;
  --police:"IBM Plex Sans",ui-sans-serif,system-ui,-apple-system,"Segoe UI",Roboto,sans-serif;
  --mono:"JetBrains Mono",ui-monospace,SFMono-Regular,Menlo,Consolas,monospace;
  --t-h1:1.728rem;--t-h2:1.44rem;--t-h3:1.2rem;--t-corps:1rem;--t-meta:.833rem;
  /* Espacement — base 4 px */
  --sp-1:4px;--sp-2:8px;--sp-3:12px;--sp-4:16px;--sp-5:20px;--sp-6:24px;--sp-8:32px;--sp-12:48px;
  /* Formes et profondeurs */
  --r-xs:4px;--r-sm:6px;--r-md:8px;--rayon:var(--r-md);--rayon-s:var(--r-sm);--forme-haut:var(--r-sm);
  --ombre:0 1px 0 rgba(255,255,255,.05) inset;
  --ombre-creux:inset 0 1px 3px rgba(0,0,0,.55);
  --ombre-flotte:0 8px 24px rgba(0,0,0,.48)}

 *{box-sizing:border-box}
 [hidden]{display:none!important}
 html{scrollbar-color:var(--bord) var(--fond)}
 body{margin:0;font-family:var(--police);font-size:var(--t-corps);line-height:1.55;color:var(--texte);
  background:radial-gradient(1080px 360px at 50% -140px,rgba(24,104,166,.22) 0,rgba(8,12,18,0) 70%) no-repeat,var(--fond);
  font-variant-numeric:tabular-nums;-webkit-font-smoothing:antialiased;overflow-x:clip}
 ::selection{background:var(--bleu);color:#fff}
 input,select,textarea{caret-color:var(--clair)}
 ::-webkit-scrollbar{width:10px;height:10px}
 ::-webkit-scrollbar-thumb{background:var(--bord);border-radius:var(--r-sm);border:2px solid var(--fond)}
 ::-webkit-scrollbar-thumb:hover{background:var(--bord-fort)}
 ::-webkit-scrollbar-track{background:transparent}
 a{color:var(--clair);text-underline-offset:3px}
 :focus-visible{outline:2px solid var(--clair);outline-offset:2px;border-radius:var(--r-xs)}
 h1,h2,h3{font-family:var(--police-titre);letter-spacing:.02em;text-wrap:balance;color:var(--texte)}
 h1{font-size:var(--t-h1);line-height:1.18;margin:0 0 var(--sp-2);font-weight:700;max-width:45ch}
 h2{font-size:var(--t-h2);line-height:1.22;margin:0 0 var(--sp-2);font-weight:700;max-width:45ch}
 h3{font-size:var(--t-h3);line-height:1.28;margin:0 0 var(--sp-2);font-weight:600}
 h1:focus{outline:none}
 p.sub,.intro{margin:0 0 var(--sp-6);color:var(--doux);font-size:var(--t-corps);line-height:1.55;max-width:65ch;text-wrap:pretty}

 /* Barre du haut — Plan +3 flottant, 64 px, icônes 24 px teinte atténuée */
 .haut{position:sticky;top:0;z-index:20;display:flex;align-items:center;gap:var(--sp-4);padding:var(--sp-2) var(--sp-6);min-height:64px;
  background:var(--haut);backdrop-filter:blur(8px);-webkit-backdrop-filter:blur(8px);
  border-bottom:1px solid var(--bord);box-shadow:var(--ombre-flotte)}
 .marque{display:flex;align-items:center;gap:var(--sp-2);color:var(--texte);text-decoration:none;
  font-family:var(--police-titre);font-weight:700;font-size:var(--t-h3);letter-spacing:.06em;text-transform:uppercase;flex:none}
 .marque svg{display:block;flex:none}
 .onglets{display:flex;gap:var(--sp-1);flex:1 1 auto;min-width:0}
 .onglets a{display:inline-flex;align-items:center;gap:var(--sp-2);min-height:44px;padding:0 var(--sp-3);
  border-radius:var(--forme-haut);border:1px solid transparent;
  color:var(--doux);text-decoration:none;font-size:var(--t-corps);font-weight:500;line-height:1.25;white-space:nowrap;
  transition:background-color .16s ease-out,border-color .16s ease-out,color .16s ease-out}
 .onglets a svg{width:24px;height:24px;flex:none;color:var(--doux);transition:color .16s ease-out}
 .onglets a:hover{background:var(--carte2);border-color:var(--bord);color:var(--texte)}
 .onglets a:hover svg{color:var(--texte)}
 .onglets a.cur{background:var(--bleu-fond);border-color:var(--bord-actif);color:var(--clair);font-weight:600}
 .onglets a.cur svg{color:var(--clair)}
 .droite{display:flex;align-items:center;gap:var(--sp-2);flex:none}
 /* Bouton On/Off et état du robot : même forme que les onglets (--forme-haut = 6 px) */
 .haut .robot,.haut .onoff{display:inline-flex;align-items:center;gap:var(--sp-2);min-height:44px;padding:0 var(--sp-3);
  border-radius:var(--forme-haut);flex:none;border:1px solid var(--bord);background:var(--carte);
  color:var(--doux);font-size:var(--t-meta);font-weight:600;text-decoration:none;line-height:1.2;
  transition:background-color .16s ease-out,border-color .16s ease-out,color .16s ease-out}
 .haut .robot:hover,.haut .onoff:hover:not(:disabled){border-color:var(--bord-fort);color:var(--texte);background:var(--carte2)}
 .haut .onoff{cursor:pointer}
 .haut .onoff:disabled{opacity:1;cursor:wait}
 .robot i,.onoff i{width:8px;height:8px;border-radius:50%;background:var(--discret);flex:none}
 .onoff.marche,.robot.ok{background:var(--vert-fond);border-color:var(--vert-bord);color:var(--vert)}
 .onoff.marche i,.robot.ok i{background:var(--vert);box-shadow:0 0 8px rgba(110,231,135,.7)}
 .onoff.arret,.robot.att{background:var(--ambre-fond);border-color:var(--ambre-bord);color:var(--ambre)}
 .onoff.arret i,.robot.att i{background:var(--ambre);box-shadow:0 0 8px rgba(247,183,51,.7)}
 .onoff.ko,.robot.ko{background:var(--rouge-fond);border-color:var(--rouge-bord);color:var(--rouge)}
 .onoff.ko i,.robot.ko i{background:var(--rouge);box-shadow:0 0 8px rgba(248,113,113,.7)}

 /* La septième page demande une ligne distincte sur les écrans intermédiaires. */
 @media(max-width:1299px){
  .haut{flex-wrap:wrap;gap:var(--sp-2) var(--sp-3);padding:var(--sp-2) var(--sp-5)}
  .marque{order:1}.droite{order:2;margin-left:auto}
  .onglets{order:3;flex:1 1 100%;overflow-x:auto;padding-bottom:2px;scrollbar-width:none}
  .onglets::-webkit-scrollbar{display:none}
 }
 @media(max-width:639px){
  .haut{padding:var(--sp-2) var(--sp-4)}
  h1{font-size:var(--t-h2)}
  h2{font-size:var(--t-h3)}
  .onglets{gap:0}
  .onglets a{flex:1 1 0;flex-direction:column;justify-content:center;gap:var(--sp-1);min-height:52px;padding:var(--sp-1) 1px;font-size:var(--t-meta)}
 }

 /* Gabarits et panneaux — Plan +1 */
 .cadre{max-width:1280px;margin:0 auto;padding:var(--sp-6) var(--sp-6) var(--sp-12)}
 .cadre.etroit{max-width:560px}
 .cadre.large{max-width:1440px}
 @media(max-width:1023px){.cadre{padding:var(--sp-5) var(--sp-5) var(--sp-12)}}
 @media(max-width:639px){.cadre{padding:var(--sp-4) var(--sp-4) var(--sp-8)}}
 .panneau{background:var(--carte);border:1px solid var(--bord);border-radius:var(--rayon);padding:var(--sp-5);box-shadow:var(--ombre)}
 @media(max-width:639px){.panneau{padding:var(--sp-4)}}

 /* Boutons — Plan +2 secondaire, action principale cyan/bleu Piste A */
 button{font-family:var(--police);font-size:var(--t-corps);font-weight:600;line-height:1.25;min-height:44px;padding:0 var(--sp-4);
  border:1px solid var(--bord-fort);border-radius:var(--rayon-s);background:var(--carte2);color:var(--texte);cursor:pointer;
  transition:background-color .15s ease-out,border-color .15s ease-out,color .15s ease-out,transform .1s ease-out}
 button:where(:not(:disabled)):hover{background:#223044;border-color:var(--clair)}
 button:where(:not(:disabled)):active{transform:translateY(1px)}
 button:disabled{opacity:.5;cursor:not-allowed}
 button.go,button.on{background:var(--bleu);border-color:var(--clair);color:#fff}
 button.go:hover:not(:disabled),button.on:hover:not(:disabled){background:var(--bleu-vif);border-color:var(--clair)}
 button.go:disabled{cursor:wait}

 /* Champs — Plan -1 creusé */
 label{font-weight:600;color:var(--texte)}
 input[type=text],input[type=email],input[type=password],input[type=search],input[type=number],input[type=time],select{
  width:100%;min-height:44px;padding:var(--sp-2) var(--sp-3);border-radius:var(--rayon-s);border:1px solid var(--bord-fort);
  background:var(--creux);color:var(--texte);font-family:var(--police);font-size:var(--t-corps);line-height:1.4;
  box-shadow:var(--ombre-creux);transition:border-color .15s ease-out,background-color .15s ease-out}
 input::placeholder{color:var(--discret)}
 input:hover:not(:disabled),select:hover:not(:disabled){border-color:var(--clair)}
 input:focus-visible,select:focus-visible{outline:2px solid var(--clair);outline-offset:2px;border-color:var(--clair)}
 input[type=checkbox]{accent-color:var(--bleu-vif);width:20px;height:20px;margin:0;flex:none;cursor:pointer}
 small{display:block;color:var(--doux);font-size:var(--t-meta);line-height:1.5;margin-top:var(--sp-1);max-width:65ch}

 /* Champs de durée et rythme : cases par unité de temps avec texte d'unité non modifiable */
 .duree{display:flex;flex-wrap:wrap;align-items:center;gap:var(--sp-2) var(--sp-3)}
 .duree-part{display:inline-flex;align-items:center;gap:var(--sp-2)}
 .duree input[type=number]{width:60px;min-width:60px;padding:var(--sp-2);text-align:center;font-family:var(--mono);font-size:var(--t-corps);font-variant-numeric:tabular-nums;-moz-appearance:textfield}
 .duree input[type=number]::-webkit-outer-spin-button,.duree input[type=number]::-webkit-inner-spin-button{-webkit-appearance:none;margin:0}
 .duree-u{color:var(--doux);font-family:var(--police);font-size:var(--t-meta);font-weight:600;user-select:none;-webkit-user-select:none;pointer-events:none;white-space:nowrap}

 /* États */
 .ok{color:var(--vert)}.ko{color:var(--rouge)}.att{color:var(--ambre)}
 .info-etat{display:block;padding:var(--sp-3) var(--sp-4);border-radius:var(--rayon-s);background:var(--creux);border:1px solid var(--bord);font-size:var(--t-corps)}
 @media(prefers-reduced-motion:reduce){*{transition:none!important;animation:none!important}}
`
