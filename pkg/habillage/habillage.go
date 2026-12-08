// Package habillage regroupe l'apparence commune des cinq pages de Bogam
// (Compte, Écran, Jeu, Journal, Réglage) : couleurs, barre du haut, boutons, champs.
// Chaque page garde ses propres règles pour ce qui lui est propre ; le reste vient d'ici,
// pour que les cinq pages se ressemblent et se modifient au même endroit.
//
// Attention : pas d'accent grave dans les textes de ce fichier (ils sont écrits entre accents graves).
package habillage

import "strings"

// Marqueurs à placer dans le modèle HTML d'une page.
const (
	MarqueStyle = "/*HABILLAGE_CSS*/"      // dans la balise style, avant les règles propres à la page
	MarqueBarre = "<!--HABILLAGE_BARRE-->" // juste après l'ouverture de body
)

// Habiller remplace les marqueurs du modèle : le style commun et la barre du haut.
// courante est l'adresse de la page affichée (par exemple "/jeu") : son onglet est mis en avant.
func Habiller(page, courante string) string {
	page = strings.Replace(page, MarqueStyle, css, 1)
	page = strings.Replace(page, "</head>", icone+"</head>", 1)
	return strings.Replace(page, MarqueBarre, Barre(courante), 1)
}

// icone : la marque de Bogam comme icône d'onglet (évite aussi une erreur 503 sur /favicon.ico).
const icone = `<link rel="icon" href="data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 24 24'%3E%3Crect width='24' height='24' rx='7' fill='%232f6fe0'/%3E%3Ccircle cx='12' cy='12' r='3.3' fill='%23fff'/%3E%3Cellipse cx='12' cy='12' rx='8' ry='3.2' transform='rotate(-28 12 12)' fill='none' stroke='%23fff' stroke-width='1.5'/%3E%3C/svg%3E">`

type onglet struct{ href, nom, icone string }

// Icônes dessinées à la main (trait de 1,75 sur une grille de 24), toutes dans le même style.
var onglets = []onglet{
	{"/compte", "Compte", `<circle cx="12" cy="8" r="3.6"/><path d="M5 20c.6-3.6 3.5-5.4 7-5.4s6.4 1.8 7 5.4"/>`},
	{"/ecran", "Écran", `<rect x="3" y="4.5" width="18" height="12" rx="2.2"/><path d="M8.5 20h7M12 16.5V20"/>`},
	{"/jeu", "Jeu", `<circle cx="12" cy="12" r="4.4"/><path d="M3.2 14.2c-.9-2.7 3.4-6.4 9.8-7.6M20.8 9.8c.9 2.7-3.4 6.4-9.8 7.6"/>`},
	{"/construire", "Construire", `<path d="M5 20v-6M12 20V8M19 20V4"/>`},
	{"/journal", "Journal", `<path d="M5 6.5h14M5 12h14M5 17.5h8.5"/>`},
	{"/reglage", "Réglage", `<path d="M4 7h9M17 7h3M4 17h3M11 17h9"/><circle cx="15" cy="7" r="2"/><circle cx="9" cy="17" r="2"/>`},
}

// Barre renvoie le haut de page : marque, onglets, état de la connexion du robot.
func Barre(courante string) string {
	var b strings.Builder
	b.WriteString(`<header class="haut">`)
	b.WriteString(`<a class="marque" href="/jeu" aria-label="Bogam"><svg viewBox="0 0 24 24" width="30" height="30" aria-hidden="true"><rect width="24" height="24" rx="7" fill="#2f6fe0"/><circle cx="12" cy="12" r="3.3" fill="#fff"/><ellipse cx="12" cy="12" rx="8" ry="3.2" transform="rotate(-28 12 12)" fill="none" stroke="#fff" stroke-width="1.5" opacity=".85"/></svg><span>Bogam</span></a>`)
	b.WriteString(`<nav class="onglets" aria-label="Pages de Bogam">`)
	for _, o := range onglets {
		b.WriteString(`<a href="` + o.href + `"`)
		if o.href == courante {
			b.WriteString(` class="cur" aria-current="page"`)
		}
		b.WriteString(`><svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">` + o.icone + `</svg><span>` + o.nom + `</span></a>`)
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
 :root{color-scheme:dark;
  --fond:#0a111f;--haut:#0d1626;--carte:#111b2e;--carte2:#17233b;--bord:#23324e;--bord-fort:#3a4d72;
  --texte:#e9eff9;--doux:#a3b5d0;--discret:#7d90ad;
  --bleu:#2f6fe0;--bleu-vif:#4f8ef7;--clair:#8dbaff;--bleu-fond:#182c52;
  --vert:#52d38e;--rouge:#ff8a8a;--ambre:#f3c96b;
  --rayon:14px;--rayon-s:10px;--forme-haut:10px;
  --ombre:0 1px 0 rgba(255,255,255,.04) inset,0 10px 30px rgba(2,6,16,.35);
  --police:ui-sans-serif,system-ui,-apple-system,"Segoe UI",Roboto,"Helvetica Neue",Arial,sans-serif;
  --mono:ui-monospace,SFMono-Regular,Menlo,Consolas,monospace}
 *{box-sizing:border-box}
 [hidden]{display:none!important}
 html{scrollbar-color:#2b3c5c var(--fond)}
 body{margin:0;font-family:var(--police);font-size:16px;line-height:1.5;color:var(--texte);
  background:radial-gradient(1100px 420px at 50% -160px,#15294d 0,rgba(21,41,77,0) 70%) no-repeat,var(--fond);
  font-variant-numeric:tabular-nums;-webkit-font-smoothing:antialiased}
 ::selection{background:#2f6fe0;color:#fff}
 input,select,textarea{caret-color:var(--clair)}
 ::-webkit-scrollbar{width:12px;height:12px}
 ::-webkit-scrollbar-thumb{background:#2b3c5c;border-radius:8px;border:3px solid var(--fond)}
 ::-webkit-scrollbar-track{background:transparent}
 a{color:var(--clair)}
 :focus-visible{outline:3px solid var(--clair);outline-offset:2px;border-radius:6px}
 h1{font-size:1.75rem;line-height:1.2;letter-spacing:-.01em;margin:0 0 6px;font-weight:700;text-wrap:balance}
 h1:focus{outline:none}
 p.sub,.intro{margin:0 0 22px;color:var(--doux);font-size:1rem;max-width:68ch;text-wrap:pretty}

 /* Barre du haut */
 .haut{position:sticky;top:0;z-index:20;display:flex;align-items:center;gap:20px;padding:10px 24px;min-height:64px;
  background:rgba(13,22,38,.88);backdrop-filter:blur(10px);-webkit-backdrop-filter:blur(10px);border-bottom:1px solid var(--bord)}
 .marque{display:flex;align-items:center;gap:10px;color:var(--texte);text-decoration:none;font-weight:750;font-size:1.2rem;letter-spacing:.01em;flex:none}
 .onglets{display:flex;gap:4px;flex:1 1 auto;min-width:0}
 .onglets a{display:inline-flex;align-items:center;gap:8px;min-height:44px;padding:0 14px;border-radius:var(--forme-haut);border:1px solid transparent;
  color:var(--doux);text-decoration:none;font-size:.95rem;font-weight:550;white-space:nowrap;transition:background-color .18s ease-out,color .18s ease-out}
 .onglets a:hover{background:var(--carte2);color:var(--texte)}
 .onglets a.cur{background:var(--bleu-fond);color:var(--clair);box-shadow:0 0 0 1px #2a4a85 inset}
 .droite{display:flex;align-items:center;gap:8px;flex:none}
 /* Bouton On/Off et bulle d'état : même forme que les onglets (même hauteur, même arrondi, même bordure) */
 .haut .robot,.haut .onoff{display:inline-flex;align-items:center;gap:9px;min-height:44px;padding:0 14px;border-radius:var(--forme-haut);flex:none;
  border:1px solid var(--bord);background:var(--carte);color:var(--doux);font-size:.875rem;font-weight:550;text-decoration:none;line-height:1.2}
 .haut .robot:hover,.haut .onoff:hover:not(:disabled){border-color:var(--bord-fort);color:var(--texte);background:var(--carte)}
 .haut .onoff{cursor:pointer}
 .haut .onoff:disabled{opacity:1;cursor:wait}
 .robot i,.onoff i{width:9px;height:9px;border-radius:50%;background:var(--discret);flex:none}
 .onoff.marche i{background:var(--vert);box-shadow:0 0 0 4px rgba(82,211,142,.16)}
 .onoff.arret i{background:var(--ambre);box-shadow:0 0 0 4px rgba(243,201,107,.14)}
 .onoff.ko i{background:var(--rouge);box-shadow:0 0 0 4px rgba(255,138,138,.14)}
 .onoff.marche{color:#c9f2dc}.onoff.arret{color:#f6dfae}.onoff.ko{color:#ffc4c4}
 .robot.ok i{background:var(--vert);box-shadow:0 0 0 4px rgba(82,211,142,.16)}
 .robot.att i{background:var(--ambre);box-shadow:0 0 0 4px rgba(243,201,107,.14)}
 .robot.ko i{background:var(--rouge);box-shadow:0 0 0 4px rgba(255,138,138,.14)}
 .robot.ok{color:#c9f2dc}.robot.att{color:#f6dfae}.robot.ko{color:#ffc4c4}
 @media(max-width:860px){
  .haut{flex-wrap:wrap;gap:6px 12px;padding:10px 16px}
  .marque{order:1}.droite{order:2;margin-left:auto}
  .onglets{order:3;flex:1 1 100%;overflow-x:auto;padding-bottom:2px;scrollbar-width:none}
  .onglets::-webkit-scrollbar{display:none}
  h1{font-size:1.5rem}
 }

 @media(max-width:560px){
  .onglets{gap:2px}
  .onglets a{flex:1 1 0;flex-direction:column;justify-content:center;gap:2px;min-height:52px;padding:0 4px;font-size:.75rem}
 }

 /* Mise en page, cartes */
 .cadre{max-width:1320px;margin:0 auto;padding:28px 24px 48px}
 .cadre.etroit{max-width:560px}
 @media(max-width:560px){.cadre{padding:20px 16px 40px}}
 .panneau{background:var(--carte);border:1px solid var(--bord);border-radius:var(--rayon);padding:24px;box-shadow:var(--ombre)}
 @media(max-width:560px){.panneau{padding:18px 16px}}

 /* Boutons */
 button{font:inherit;font-size:.95rem;font-weight:600;min-height:44px;padding:0 18px;border:1px solid var(--bord-fort);border-radius:var(--rayon-s);
  background:var(--carte2);color:var(--texte);cursor:pointer;transition:background-color .15s ease-out,border-color .15s ease-out,transform .1s ease-out}
 button:where(:not(:disabled)):hover{background:#1e2d4b;border-color:#4a608c}
 button:where(:not(:disabled)):active{transform:translateY(1px)}
 button:disabled{opacity:.55;cursor:not-allowed}
 button.go,button.on{background:var(--bleu);border-color:var(--bleu);color:#fff}
 button.go:hover:not(:disabled),button.on:hover:not(:disabled){background:var(--bleu-vif);border-color:var(--bleu-vif)}
 button.go:disabled{cursor:wait}

 /* Champs */
 label{font-weight:600}
 input[type=text],input[type=email],input[type=password],input[type=search],input[type=number],input[type=time],select{
  width:100%;min-height:46px;padding:9px 13px;border-radius:var(--rayon-s);border:1px solid var(--bord-fort);
  background:#0b1424;color:var(--texte);font:inherit;font-size:1rem;transition:border-color .15s ease-out,background-color .15s ease-out}
 input::placeholder{color:var(--discret)}
 input:hover,select:hover{border-color:#4a608c}
 input:focus-visible,select:focus-visible{outline:3px solid rgba(141,186,255,.45);outline-offset:0;border-color:var(--clair)}
 input[type=checkbox]{accent-color:var(--bleu-vif);width:20px;height:20px;margin:0;flex:none}
 small{display:block;color:var(--doux);font-size:.875rem;margin-top:5px}

 /* États */
 .ok{color:var(--vert)}.ko{color:var(--rouge)}.att{color:var(--ambre)}
 .info-etat{display:block;padding:12px 14px;border-radius:var(--rayon-s);background:#0b1424;border:1px solid var(--bord);font-size:.95rem}
 @media(prefers-reduced-motion:reduce){*{transition:none!important;animation:none!important}}
`
