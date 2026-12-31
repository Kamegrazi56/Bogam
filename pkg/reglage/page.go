package reglage

// Page Réglage : HTML, CSS et JavaScript sans dépendance. Le formulaire est construit à partir du
// catalogue (/reglage/api) et de la présentation (familles et groupes, voir presentation.go).
// Attention : pas d'accent grave dans ce texte (il est écrit entre accents graves).
const page = `<!doctype html>
<html lang="fr">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Bogam – Réglage</title>
<style>
/*HABILLAGE_CSS*/
 .page{display:grid;grid-template-columns:280px minmax(0,1fr);gap:var(--sp-6);max-width:1280px;margin:0 auto;padding:var(--sp-6) var(--sp-6) 144px}
 .lateral{background:var(--carte);border:1px solid var(--bord);border-radius:var(--rayon);padding:var(--sp-4);box-shadow:var(--ombre);align-self:start;position:sticky;top:80px;max-height:calc(100vh - 172px);overflow:auto}
 .lateral h2{font-size:var(--t-h3);font-weight:700;color:var(--texte);margin:0 0 var(--sp-3)}
 .recherche label{display:block;font-size:var(--t-meta);color:var(--doux);margin-bottom:var(--sp-1)}
 #bilan{font-size:var(--t-meta);color:var(--doux);margin:var(--sp-2) 0 var(--sp-1);min-height:1.2em}
 .famille h3{font-family:var(--police-titre);font-size:var(--t-meta);font-weight:600;letter-spacing:.07em;text-transform:uppercase;color:var(--discret);margin:var(--sp-4) 0 var(--sp-2)}
 .famille ul{list-style:none;margin:0;padding:0;display:grid;gap:var(--sp-1)}
 .rub-lien{display:flex;justify-content:flex-start;align-items:center;gap:var(--sp-2);width:100%;min-height:44px;padding:var(--sp-2) var(--sp-3);border:1px solid transparent;border-radius:var(--rayon-s);background:none;color:var(--texte);font-family:var(--police);font-size:var(--t-corps);font-weight:500;text-align:left;cursor:pointer;transition:background-color .15s ease-out,border-color .15s ease-out,color .15s ease-out}
 .rub-lien:hover{background:var(--carte2);border-color:var(--bord)}
 .rub-lien[aria-current=page]{background:var(--bleu-fond);border-color:var(--bord-actif);color:var(--clair);font-weight:600}
 .rub-lien .nom{flex:1 1 auto;min-width:0}
 .ico{display:inline-grid;place-items:center;flex:none;color:var(--doux);transition:color .15s ease-out}
 .ico svg{width:24px;height:24px;display:block}
 .rub-lien:hover .ico{color:var(--texte)}
 .rub-lien[aria-current=page] .ico{color:var(--clair)}
 .rub-lien .etat{pointer-events:none}
 .etat{font-size:0;color:var(--discret);white-space:nowrap;font-weight:500;display:inline-flex;align-items:center;gap:var(--sp-1)}
 .etat.mod{font-size:var(--t-meta);color:var(--ambre)}
 .etat::before{content:"";width:8px;height:8px;border-radius:50%;border:1.5px solid var(--discret);flex:none}
 .etat.on{color:var(--vert)}
 .etat.on::before{background:var(--vert);border-color:var(--vert);box-shadow:0 0 6px rgba(110,231,135,.65)}
 .tete,.tete-titre{display:flex;align-items:center;gap:var(--sp-4)}
 .tete{flex-wrap:wrap;margin:0 0 var(--sp-3)}
 .tete-titre{min-width:0;overflow-wrap:anywhere}
 .tete .ico{width:48px;height:48px;border-radius:var(--rayon);background:var(--bleu-fond);border:1px solid var(--bord-actif);color:var(--clair)}
 .tete .ico svg{width:24px;height:24px}
 .tete .ariane{margin:0 0 var(--sp-1)}
 .tete h1{margin:0}
 .activation{display:flex;justify-content:space-between;align-items:center;gap:var(--sp-4);transition:background-color .2s ease-out,border-color .2s ease-out}
 .activation>div{flex:1 1 auto;min-width:0}
 .passages{display:flex;justify-content:flex-end;flex-wrap:wrap;gap:var(--sp-2);margin-left:auto;max-width:100%}
 .passages [role=status]{flex-basis:100%;text-align:right;overflow-wrap:anywhere;color:var(--doux);font-size:var(--t-meta)}
 .passages [role=status]:empty{position:absolute}
 .activation.allumee{background:var(--vert-fond);border-color:var(--vert-bord)}
 .modif{color:var(--ambre);font-size:var(--t-meta);white-space:nowrap}
 .mobile{display:none;margin-bottom:var(--sp-4)}
 .mobile label{display:block;font-size:var(--t-meta);color:var(--doux);margin-bottom:var(--sp-1);font-weight:600}
 .mobile input{margin-top:var(--sp-2)}
 .ariane{font-family:var(--police-titre);font-size:var(--t-meta);letter-spacing:.05em;text-transform:uppercase;color:var(--discret);font-weight:600;margin:0 0 var(--sp-1)}
 h1:focus{outline:none}
 .carte{background:var(--carte);border:1px solid var(--bord);border-radius:var(--rayon);padding:var(--sp-4) var(--sp-5);margin-bottom:var(--sp-4);box-shadow:var(--ombre)}
 .activation b{font-family:var(--police-titre);font-size:var(--t-h3);display:block;margin-bottom:2px}
 .activation span.sous{color:var(--doux);font-size:var(--t-corps)}
 .interrupteur{display:flex;align-items:center;gap:var(--sp-3);font-weight:600}
 .interrupteur input{appearance:none;-webkit-appearance:none;width:54px;height:30px;border-radius:999px;background:var(--carte2);border:1.5px solid var(--bord-fort);position:relative;cursor:pointer;flex:none;margin:0;transition:background-color .18s ease-out,border-color .18s ease-out}
 .interrupteur input::after{content:"";position:absolute;top:2px;left:2px;width:22px;height:22px;border-radius:50%;background:var(--texte);transition:left .18s ease-out,background-color .18s ease-out;box-shadow:0 1px 3px rgba(0,0,0,.4)}
 .interrupteur input:checked{background:var(--vert);border-color:var(--vert)}
 .interrupteur input:checked::after{left:26px;background:var(--fond)}
 button.lien{min-height:44px;padding:var(--sp-2) var(--sp-1);border:0;background:none;color:var(--clair);font-family:var(--police);font-size:var(--t-meta);font-weight:600;cursor:pointer;display:inline-flex;align-items:center;gap:var(--sp-2);text-align:left}
 button.lien:hover{text-decoration:underline;background:none;border-color:transparent}
 button.lien::after{content:"";width:7px;height:7px;margin-top:-3px;border-right:2px solid currentColor;border-bottom:2px solid currentColor;transform:rotate(45deg);transition:transform .2s ease-out}
 button.lien[aria-expanded=true]::after{transform:rotate(-135deg);margin-top:3px}
 .lab-ligne{display:flex;align-items:center;justify-content:space-between;gap:var(--sp-1) var(--sp-3);flex-wrap:wrap}
 .champ>.lab-ligne label,.champ>.lab-ligne .lab-titre{margin:0}
 .champ-illustre,.champ-compact{display:grid;grid-template-columns:minmax(0,1fr) 4.5rem;align-items:center;gap:var(--sp-1) var(--sp-2);padding:var(--sp-2);border:1px solid var(--bord);border-radius:var(--rayon-s);background:var(--creux)}
 .champ-illustre>.lab-ligne{flex-wrap:nowrap;gap:0;min-width:0}
 .champ-illustre>.lab-ligne .lab-illustre{display:flex;align-items:center;gap:var(--sp-2);min-width:0;overflow-wrap:anywhere}
 .lab-illustre img{flex:none;object-fit:cover;border-radius:var(--r-xs)}
 .mosaique-formes-de-vie{display:grid;grid-template-columns:repeat(2,21px);grid-template-rows:repeat(2,21px);gap:2px;flex:none}
 .mosaique-formes-de-vie:empty{display:none}
 .champ-illustre>input,.champ-compact>input[type=number]{width:100%;min-width:0;min-height:44px;padding-inline:var(--sp-2);text-align:center;font-variant-numeric:tabular-nums}
 .champ-quantite{grid-template-columns:minmax(0,1fr) min(8rem,38%)}
 .grille-cases.grille-vaisseaux-illustres{grid-template-columns:repeat(auto-fit,minmax(min(100%,290px),1fr))}
 .grille-vaisseaux-illustres .lab-illustre{display:flex;align-items:center;gap:var(--sp-2);min-width:0;margin:0;overflow-wrap:anywhere}
 .champ-illustre>.err,.champ-compact>.err{grid-column:1/-1}
 .rub-flotte .champ-compact{grid-column:1/-1;grid-template-columns:minmax(0,1fr) min(8rem,30%)}
 .rub-flotte .champ-compact>.lab-ligne{min-width:0;justify-content:flex-start;flex-wrap:nowrap;gap:var(--sp-1);overflow-wrap:anywhere}
 .rub-flotte .champ>input[type=text]:not([hidden]){max-width:28ch}
 .rub-flotte .champ>input.coord-courte[type=text]{max-width:16ch}
 .rub-flotte .champ-quantite>input[type=text]{max-width:100%}
 .rub-flotte .choix-scan select{max-width:32ch}
 .rub-flotte .sem-texte{max-width:19ch}
 .lab-titre{font-weight:600}
 .detail-bas{margin:var(--sp-2) 0 var(--sp-4)}
 .detail-bas p{margin:0 0 var(--sp-2);color:var(--doux);font-size:var(--t-corps);max-width:65ch;text-wrap:pretty}
 .bientot{background:var(--ambre-fond);border-color:var(--ambre-bord);color:var(--ambre);font-size:var(--t-corps)}
 details.groupe>summary{cursor:pointer;list-style:none;min-height:44px;display:flex;align-items:center;gap:var(--sp-3)}
 details summary::-webkit-details-marker{display:none}
 details.groupe{background:var(--carte);border:1px solid var(--bord);border-radius:var(--rayon);padding:var(--sp-2) var(--sp-5);margin-bottom:var(--sp-3);box-shadow:var(--ombre)}
 details.groupe>summary{font-family:var(--police-titre);font-size:var(--t-h3);font-weight:600;letter-spacing:.02em;justify-content:flex-start;padding:var(--sp-2) 0}
 details.groupe>summary .titre-g{flex:1 1 auto;min-width:0;flex-wrap:nowrap}
 details.groupe>summary .titre-g-texte{min-width:0;overflow-wrap:anywhere}
 details.groupe>summary .titre-g>.info{flex:none}
 details.groupe>summary .resume{min-width:0;max-width:34%;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;font-family:var(--police);font-size:var(--t-meta);font-weight:400;letter-spacing:0;color:var(--doux);text-align:right;background:var(--carte2);border:1px solid var(--bord);border-radius:var(--r-xs);padding:2px var(--sp-3)}
 details.groupe[open]>summary .resume{display:none}
 details.groupe>summary::after{content:"";flex:none;width:8px;height:8px;margin:0 var(--sp-1) 4px var(--sp-1);border-right:2px solid var(--clair);border-bottom:2px solid var(--clair);transform:rotate(45deg);transition:transform .2s ease-out}
 details.groupe[open]>summary::after{transform:rotate(-135deg);margin-bottom:-2px}
 details.groupe>summary:hover .titre-g{color:var(--clair)}
 .corps{padding:var(--sp-2) 0 var(--sp-4)}
 .titre-info{display:inline-flex;align-items:center;gap:var(--sp-2);flex-wrap:wrap}
 .info-bouton{display:inline-grid;place-items:center;flex:none;width:44px;min-height:44px;padding:10px;border:0;background:transparent;color:var(--doux);cursor:pointer;vertical-align:middle}
 .info-bouton:hover{color:var(--clair);background:var(--carte2)}
 .info-bouton svg{width:24px;height:24px}
 .info-bulle{box-sizing:border-box;position:fixed;inset:auto;margin:0;width:min(420px,calc(100vw - 32px));max-height:calc(100dvh - 32px);overflow:auto;padding:var(--sp-4);border:1px solid var(--bord-fort);border-radius:var(--rayon);background:var(--carte2);color:var(--texte);font:400 var(--t-corps)/1.55 var(--police);letter-spacing:normal;text-align:left;white-space:pre-line;box-shadow:0 8px 24px rgba(0,0,0,.48)}
 .note{color:var(--doux);font-size:var(--t-corps);margin:0 0 var(--sp-3);max-width:65ch;text-wrap:pretty}
 .champs{display:grid;grid-template-columns:repeat(auto-fit,minmax(280px,1fr));gap:var(--sp-4) var(--sp-6)}
 .champ label{display:block;font-weight:600;margin-bottom:var(--sp-2)}
 .champ.bool{display:grid;grid-column:1/-1;grid-template-columns:auto minmax(0,1fr);gap:2px var(--sp-3);align-items:center;align-self:start;padding:var(--sp-1) var(--sp-4) var(--sp-2) var(--sp-3);border:1px solid var(--bord);border-radius:var(--rayon-s);background:var(--creux);box-shadow:var(--ombre-creux);transition:border-color .15s ease-out}
 .orion-livraison{grid-column:1/-1;display:flex;align-items:center;flex-wrap:wrap;gap:0 var(--sp-4);padding:var(--sp-1) var(--sp-3);border:1px solid var(--bord);border-radius:var(--rayon-s);background:var(--creux)}
 .orion-livraison .champ.bool{grid-column:auto;padding:0;border:0;box-shadow:none;background:transparent;column-gap:var(--sp-2)}
 .orion-livraison .champ.bool:first-child{min-width:170px;margin-right:auto}
 .orion-livraison .champ.bool:not(:first-child) label{font-weight:400}
 .champ.bool:hover{border-color:var(--bord-fort)}
 .champ.bool input{width:20px;height:20px;margin:0}
 .champ.bool>.lab-ligne{min-height:44px;justify-content:flex-start;flex-wrap:nowrap;gap:var(--sp-1)}
 .champ.bool label{margin:0;min-height:44px;display:flex;align-items:center}
 .champ.bool .aide,.champ.bool .err{grid-column:2}
 .aide{color:var(--doux);font-size:var(--t-meta);line-height:1.5;margin-top:var(--sp-1);max-width:65ch}
 .err{color:var(--rouge);font-size:var(--t-meta);font-weight:600;margin-top:var(--sp-1)}
 .champ.invalide input{border-color:var(--rouge);border-width:2px}
 .champ.hors-liste:not(.trouve){display:none}
 .vaisseaux{margin:0 0 var(--sp-4)}
 .vaisseaux-etat{color:var(--doux);margin:0 0 var(--sp-2);max-width:65ch}
 .vaisseaux-liste{display:grid;grid-template-columns:repeat(auto-fill,minmax(230px,1fr));gap:var(--sp-1) var(--sp-4);margin:var(--sp-3) 0 var(--sp-1);padding:var(--sp-3) var(--sp-4);background:var(--creux);border:1px solid var(--bord);border-radius:var(--rayon);box-shadow:var(--ombre-creux)}
 .vaisseaux-liste label{display:flex;align-items:center;gap:var(--sp-3);min-height:44px;cursor:pointer}
 .vaisseaux-liste input{width:20px;height:20px;margin:0;flex:none}
 .champ .retirer{margin-top:var(--sp-2);min-height:44px;padding:var(--sp-2) var(--sp-3);border:1px solid var(--bord);border-radius:var(--rayon-s);background:none;color:var(--doux);font:inherit;font-size:var(--t-meta);cursor:pointer}
 .champ .retirer:hover{background:var(--carte2);border-color:var(--bord-fort);color:var(--texte)}
 .champ.trouve label{background:var(--bleu-fond);border-radius:var(--r-xs);padding:0 var(--sp-2);color:var(--clair)}
 .choix-scan{margin-top:var(--sp-2)}
 .choix-scan select:disabled{opacity:.65}
 .scan-carte{display:block}
 .scan-carte .sous{color:var(--doux);font-size:var(--t-meta);display:block}
 .scan-haut{display:flex;justify-content:space-between;align-items:center;gap:var(--sp-3) var(--sp-4);flex-wrap:wrap}
 .scan-carte b{font-family:var(--police-titre);font-size:var(--t-h3);display:block}
 #scan_etat.ko{color:var(--rouge)}#scan_etat.ok{color:var(--vert)}
 .grille-barre{display:flex;flex-wrap:wrap;gap:var(--sp-2);align-items:center;margin:0 0 var(--sp-3)}
 .grille-barre select{flex:1 1 260px;width:auto;min-width:0;max-width:100%}
 .grille-barre input[type=text]{flex:0 1 190px;width:auto}
 button.sec{min-height:44px;padding:var(--sp-2) var(--sp-4);border:1px solid var(--bord-fort);border-radius:var(--rayon-s);background:var(--carte2);color:var(--texte);font-size:var(--t-meta);cursor:pointer}
 button.sec:hover:not(:disabled){background:#223044;border-color:var(--clair)}
 button.sec:disabled{opacity:.5;cursor:not-allowed}
 .grille-planete{background:var(--creux);border:1px solid var(--bord);border-radius:var(--rayon);padding:var(--sp-3) var(--sp-4);margin-bottom:var(--sp-3);box-shadow:var(--ombre-creux)}
 .grille-entete{display:flex;flex-wrap:wrap;gap:var(--sp-2) var(--sp-3);align-items:center;justify-content:space-between;margin-bottom:var(--sp-3)}
 .grille-entete b{font-family:var(--police-titre);font-size:var(--t-corps)}
 .grille-cases{display:grid;grid-template-columns:repeat(auto-fill,minmax(190px,1fr));gap:var(--sp-3) var(--sp-4)}
 .grille-cases label{display:block;font-size:var(--t-meta);color:var(--doux);margin-bottom:var(--sp-1)}
 .grille-vide{color:var(--doux);padding:var(--sp-2) 0}
 .grille-etat{color:var(--ambre);font-size:var(--t-meta);margin-top:var(--sp-2)}
 .grille.inactive .grille-corps{opacity:.55}
 .departs-liste{display:grid;gap:var(--sp-2);margin:0 0 var(--sp-3)}
 .champ.departs-expedition{grid-column:1/-1}
 .departs-grille{container-type:inline-size}
 .departs-blocs{display:grid;gap:var(--sp-2) var(--sp-4)}
 .departs-bloc{min-width:0;align-self:start}
 .departs-grille .departs-ligne{display:grid;grid-template-columns:minmax(0,1fr) 4rem 3rem;gap:0;min-height:36px;padding:0 var(--sp-2);border-radius:0;box-shadow:none}
 .departs-planetes .departs-grille .departs-ligne{grid-template-columns:minmax(0,1fr) 4rem}
 .departs-grille .departs-ligne+.departs-ligne{border-top:0}
 .departs-grille .departs-ligne b{overflow-wrap:anywhere}
 .departs-grille .departs-ligne label{display:grid;place-items:center;min-height:36px}
 .departs-grille .departs-entete{font-size:var(--t-meta);text-align:center;background:var(--carte2)}
 .departs-grille .departs-entete span:first-child{text-align:left}
 @container (min-width:42rem){.departs-blocs{grid-template-columns:repeat(2,minmax(0,1fr))}}
 .departs-ligne{display:flex;flex-wrap:wrap;gap:var(--sp-2) var(--sp-4);align-items:center;background:var(--creux);border:1px solid var(--bord);border-radius:var(--rayon);padding:var(--sp-2) var(--sp-4);box-shadow:var(--ombre-creux)}
 .departs-ligne b{flex:1 1 220px;font-weight:600}
 .departs-ligne label{display:inline-flex;gap:var(--sp-2);align-items:center;font-size:var(--t-corps)}
 .departs-ligne label.absente{color:var(--discret)}
 .departs-vide{color:var(--doux);padding:var(--sp-2) 0}
 .champ.semaine{grid-column:1/-1}
 .sem-grille{display:grid;gap:var(--sp-1);margin:var(--sp-2) 0 var(--sp-3);user-select:none;-webkit-user-select:none;touch-action:pan-y}
 .sem-ligne{display:grid;grid-template-columns:44px minmax(0,1fr) 230px;gap:var(--sp-3);align-items:center}
 .sem-jour{font-family:var(--police-titre);font-size:var(--t-meta);font-weight:700;letter-spacing:.08em;text-transform:uppercase;color:var(--clair)}
 .sem-echelle{display:grid;grid-template-columns:repeat(12,1fr);font-family:var(--mono);font-size:var(--t-meta);color:var(--discret)}
 .sem-cases{display:grid;grid-template-columns:repeat(96,1fr);height:32px;border:1px solid var(--bord);border-radius:var(--r-xs);overflow:hidden;background:var(--creux);cursor:crosshair}
 .sem-case{border-left:1px solid rgba(255,255,255,.04)}
 .sem-case.sem-heure{border-left-color:rgba(159,180,204,.18)}
 .sem-case.on{background:var(--bleu)}
 .sem-case.apercu.on{background:var(--clair)}
 .sem-case.apercu:not(.on){background:rgba(248,113,113,.38)}
 .sem-cote{display:flex;flex-direction:column;gap:2px}
 .sem-texte{min-height:44px;padding:var(--sp-1) var(--sp-3);font-family:var(--mono);font-size:var(--t-meta)}
 .sem-texte.invalide{border-color:var(--rouge);border-width:2px}
 .sem-note{color:var(--rouge);font-size:var(--t-meta)}
 .sem-note:empty{display:none}
 .sem-cle{display:inline-block;width:16px;height:10px;border-radius:2px;border:1px solid var(--bord);vertical-align:middle}
 .sem-cle.on{background:var(--bleu)}
 .sem-case.hors,.sem-cle.hors{background:repeating-linear-gradient(45deg,#1E2939,#1E2939 3px,#111822 3px,#111822 6px)}
 .sem-case.hors{cursor:not-allowed}
 .barre{position:fixed;left:0;right:0;bottom:0;z-index:10;background:var(--haut);backdrop-filter:blur(8px);-webkit-backdrop-filter:blur(8px);border-top:1px solid var(--bord);box-shadow:0 -8px 24px rgba(0,0,0,.45);transition:border-color .2s ease-out}
 .barre:has(#etat.mod){border-top-color:var(--ambre)}
 .barre-in{max-width:1280px;margin:0 auto;padding:var(--sp-3) var(--sp-6);display:flex;align-items:center;justify-content:space-between;gap:var(--sp-4);flex-wrap:wrap}
 .barre b{display:block}
 .etat-barre{font-size:var(--t-corps)}#etat{font-size:var(--t-corps)}#etat.mod{color:var(--ambre)}#etat.ok{color:var(--vert)}#etat.ko{color:var(--rouge)}
 .sous-barre{color:var(--doux);font-size:var(--t-meta)}
 button.go{min-height:44px;padding:var(--sp-2) var(--sp-6);font-size:var(--t-corps)}
 .vide{color:var(--doux);padding:var(--sp-5)}
 @media(max-width:1023px){
  .page{grid-template-columns:minmax(0,1fr);padding:var(--sp-5) var(--sp-5) 160px}
  .lateral{display:none}
  .mobile{display:block}
  .sem-ligne{grid-template-columns:40px minmax(0,1fr)}
  .sem-cote{grid-column:1/-1}
  .sem-heures>span:last-child{display:none}
  .barre-in{padding:var(--sp-3) var(--sp-5)}
 }
 @media(max-width:639px){
  .orion-livraison{display:grid;grid-template-columns:1fr 1fr auto;column-gap:var(--sp-1)}
  .orion-livraison .champ.bool:first-child{grid-column:1/-1}
  .orion-livraison .champ.bool:not(:first-child){display:flex;flex-direction:column;gap:0}
  .orion-livraison .champ.bool:not(:first-child) :is(.lab-ligne,label){min-height:32px;font-size:var(--t-meta)}
  .page{padding:var(--sp-4) var(--sp-4) 172px}
  .tete .ico{width:44px;height:44px}
  .champs{grid-template-columns:minmax(0,1fr)}
  .rub-flotte .champ-quantite{grid-template-columns:minmax(0,1fr)}
  .rub-flotte .champ-quantite>input{max-width:8rem;justify-self:end}
  .rub-flotte .champ-quantite>.lab-ligne{flex-wrap:wrap}
  .rub-flotte .champ-quantite>.lab-ligne .lab-illustre{overflow-wrap:normal}
  .barre-in{padding:var(--sp-3) var(--sp-4)}
  button.go{width:100%}
 }

 .slots-ligne{display:grid;grid-template-columns:minmax(0,1fr) 9rem 9rem;gap:var(--sp-3);align-items:center;padding:var(--sp-2) 0;border-bottom:1px solid var(--bord)}
 .delais-infos{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,18rem),1fr));gap:var(--sp-4)}
 .delais-infos h2{font-size:var(--t-h3);margin:0 0 var(--sp-2)}
 .delais-infos p{margin:0;line-height:1.55;color:var(--doux)}
 .slots-ligne:last-child{border:0}
 .slots-ligne .champ{display:grid;grid-template-columns:1fr 44px;align-items:center}
 .slots-ligne .lab-ligne{grid-column:2;grid-row:1}
 .slots-ligne .err{grid-column:1/-1}
 .slots-ligne input[type=number]{grid-column:1;grid-row:1;width:100%;min-width:0;min-height:44px;text-align:center;font-variant-numeric:tabular-nums}
 .slots-ligne label{position:absolute;width:1px;height:1px;overflow:hidden;clip-path:inset(50%)}
 .slots-partage{font-size:var(--t-meta);color:var(--doux)}
 .slots-entete{color:var(--doux);font-size:var(--t-meta)}
 @media(max-width:850px){
  .slots-ligne{grid-template-columns:repeat(2,minmax(0,1fr));gap:var(--sp-1)}
  .slots-ligne strong{grid-column:1/-1}
  .slots-entete{display:none}
  .slots-ligne .champ:before{content:attr(data-titre);grid-column:1/-1;color:var(--doux);font-size:var(--t-meta)}
  .slots-ligne .lab-ligne,.slots-ligne input[type=number]{grid-row:2}
 }
</style>
</head>
<body>
<!--HABILLAGE_BARRE-->
<div class="page">
 <aside class="lateral" aria-label="Rubriques de réglage">
  <h2>Réglages du robot</h2>
  <div class="recherche">
   <label for="q">Rechercher un réglage</label>
   <input id="q" type="search" placeholder="Rechercher un réglage…" autocomplete="off">
  </div>
  <div id="bilan" role="status" aria-live="polite"></div>
  <nav id="rubriques" aria-label="Rubriques"></nav>
 </aside>
 <main>
  <div class="mobile">
   <label for="choix">Rubrique</label>
   <select id="choix"></select>
   <input id="qm" type="search" placeholder="Rechercher un réglage…" aria-label="Rechercher un réglage" autocomplete="off">
   <div id="bilanm" class="sous-barre" role="status" aria-live="polite"></div>
  </div>
  <div id="scan_garde" hidden>
   <section id="scan_carte" class="carte scan-carte" aria-labelledby="scan_t">
    <div class="scan-haut">
     <div><span id="scan_titre" class="titre-info"><b id="scan_t">Vos planètes et lunes</b></span><span id="scan_etat" class="sous" role="status" aria-live="polite"></span></div>
     <button id="scan_go" type="button" class="go">Scanner mes planètes</button>
    </div>
    <p id="scan_aide" class="aide" hidden>Lit la liste de vos planètes et lunes dans le jeu. Lecture seule : aucun envoi ni construction. Les champs de position proposent ensuite ce résultat. Si le scan échoue, vos choix actuels sont conservés.</p>
   </section>
  </div>
  <div id="contenu"></div>
 </main>
</div>
<div class="barre">
 <div class="barre-in">
  <div><div id="etat" role="status" aria-live="polite"><b>Aucune modification</b></div><div class="sous-barre">Enregistre toutes les rubriques.</div></div>
  <button id="go" type="button" class="go">Enregistrer les réglages</button>
 </div>
</div>
<script>
const $ = id => document.getElementById(id);
const PRES = /*PRESENTATION*/null;
let sections = [], base = {}, courante = '', requete = '', envoi = false;
let scan = {fait: false, date: '', celestes: []};
const ouverts = {}, groupeDe = {};
// Icônes officielles SVG 24 px injectées depuis pkg/habillage (même trait 1,75 px que la barre du haut).
const ICONES = /*ICONES_SVG*/{};
function icone(cle){
  const s = document.createElement('span'); s.className = 'ico'; s.setAttribute('aria-hidden', 'true');
  s.innerHTML = ICONES[cle] || '<svg viewBox="0 0 24 24" width="24" height="24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="square" stroke-linejoin="miter"><polygon points="12,5 18,8.5 18,15.5 12,19 6,15.5 6,8.5"/></svg>';
  return s;
}
function el(t, c, txt){ const e = document.createElement(t); if (c) e.className = c; if (txt !== undefined) e.textContent = txt; return e; }
function norm(s){ return String(s).toLowerCase().normalize('NFD').replace(/[̀-ͯ]/g, ''); }
function idc(s, c){ return 'c_' + s.cle + '_' + c.cle; }
// Bouton qui montre ou cache un bloc (jamais au survol seulement : clic, Entrée ou Espace).
function basculeur(libelle, cible, id, nom, cls){
  const b = el('button', cls || 'lien', libelle); b.type = 'button';
  cible.id = id; cible.hidden = true;
  b.setAttribute('aria-expanded', 'false'); b.setAttribute('aria-controls', id);
  if (nom) b.setAttribute('aria-label', nom);
  b.addEventListener('click', () => { cible.hidden = !cible.hidden; b.setAttribute('aria-expanded', String(!cible.hidden)); });
  return b;
}
// Aides existantes : survol, clavier et clic tactile ; la couche native évite les panneaux coupés.
function infobulle(texte, id, nom){
  const boite = el('span', 'info'), b = el('button', 'info-bouton'), aide = el('span', 'info-bulle', texte);
  b.type = 'button'; b.setAttribute('aria-label', nom); b.setAttribute('aria-describedby', id);
  b.setAttribute('aria-expanded', 'false'); b.setAttribute('aria-controls', id);
  b.innerHTML = '<svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75"><circle cx="12" cy="12" r="9"/><path d="M12 11v6M12 7v2"/></svg>';
  aide.id = id; aide.setAttribute('popover', 'auto'); aide.setAttribute('role', 'tooltip');
  let delai;
  function fermer(){ clearTimeout(delai); if (aide.matches(':popover-open')) aide.hidePopover(); }
  function ouvrir(){
    clearTimeout(delai); if (!aide.matches(':popover-open')) aide.showPopover();
    const r = b.getBoundingClientRect(), marge = 16, espace = 4;
    const dessus = r.top - espace - marge, dessous = innerHeight - r.bottom - espace - marge;
    aide.style.removeProperty('max-height');
    const placerDessus = aide.offsetHeight > dessous && dessus > dessous;
    aide.style.maxHeight = Math.max(0, placerDessus ? dessus : dessous) + 'px';
    aide.style.left = Math.max(marge, Math.min(r.left, innerWidth - aide.offsetWidth - marge)) + 'px';
    aide.style.top = (placerDessus ? r.top - espace - aide.getBoundingClientRect().height : r.bottom + espace) + 'px';
  }
  function differer(){ delai = setTimeout(fermer, 180); }
  b.addEventListener('mouseenter', ouvrir); b.addEventListener('mouseleave', differer);
  b.addEventListener('focus', ouvrir); b.addEventListener('blur', differer);
  // Empêche le clic du bouton de replier le groupe parent.
  b.addEventListener('click', e => { e.preventDefault(); e.stopPropagation(); ouvrir(); });
  aide.addEventListener('click', e => e.stopPropagation());
  aide.addEventListener('mouseenter', () => clearTimeout(delai)); aide.addEventListener('mouseleave', differer);
  aide.addEventListener('toggle', () => b.setAttribute('aria-expanded', String(aide.matches(':popover-open'))));
  boite.append(b, aide); return boite;
}
window.addEventListener('resize', () => document.querySelectorAll('.info-bulle:popover-open').forEach(a => a.hidePopover()));

// L'infobulle suit le libellé du champ ; son identifiant sert aussi de description accessible.
function entete(id, c, lab){
  const ligne = el('div', 'lab-ligne'); ligne.append(lab);
  const aide = null;
  if (c.aide) ligne.append(infobulle(c.aide, id + '_aide', c.libelle));
  return {ligne: ligne, aide: aide};
}

// ---------- champs ----------
function unitesDuree(unite, max){
  if (unite === 's') return [{u: 'h', nom: 'heures', f: 3600}, {u: 'min', nom: 'minutes', f: 60}, {u: 's', nom: 'secondes', f: 1}];
  if (unite === 'min') {
    if (max > 1440) return [{u: 'j', nom: 'jours', f: 1440}, {u: 'h', nom: 'heures', f: 60}, {u: 'min', nom: 'minutes', f: 1}];
    return [{u: 'h', nom: 'heures', f: 60}, {u: 'min', nom: 'minutes', f: 1}];
  }
  return [{u: 'h', nom: 'heures', f: 1}];
}
function decomposerDuree(val, unites){
  let r = Math.max(0, Math.floor(Number(val) || 0));
  return unites.map(p => { const q = Math.floor(r / p.f); r %= p.f; return q; });
}
function lireDureeCases(inputs, unites){
  let tousVides = true, total = 0;
  for (let k = 0; k < inputs.length; k++) {
    if (inputs[k].validity && inputs[k].validity.badInput) return null;
    const raw = inputs[k].value.trim();
    if (raw === '') continue;
    tousVides = false;
    if (!/^\d+$/.test(raw)) return null;
    const n = Number(raw);
    if (!Number.isSafeInteger(n)) return null;
    total += n * unites[k].f;
  }
  return tousVides ? null : total;
}
function fmtDuree(v, unite){
  if (v === '' || v === null || v === undefined) return '—';
  const n = Number(v);
  if (!Number.isFinite(n) || n < 0) return '—';
  if (n === 0) return '0 ' + unite;
  const parts = [];
  if (unite === 's') {
    const h = Math.floor(n / 3600), m = Math.floor((n % 3600) / 60), s = n % 60;
    if (h) parts.push(fmtNb(h) + ' h');
    if (m) parts.push(m + ' min');
    if (s) parts.push(s + ' s');
  } else if (unite === 'min') {
    if (n > 1440) {
      const j = Math.floor(n / 1440), h = Math.floor((n % 1440) / 60), m = n % 60;
      if (j) parts.push(fmtNb(j) + ' j');
      if (h) parts.push(h + ' h');
      if (m) parts.push(m + ' min');
    } else {
      const h = Math.floor(n / 60), m = n % 60;
      if (h) parts.push(fmtNb(h) + ' h');
      if (m) parts.push(m + ' min');
    }
  } else {
    parts.push(fmtNb(n) + ' h');
  }
  return parts.join(' ');
}
function dureeChamp(s, c, v){
  const id = idc(s, c), w = el('div', 'champ champ-duree'); w.id = 'w_' + id;
  const h = el('input'); h.type = 'hidden'; h.id = id; h.value = String(v);
  const unites = unitesDuree(c.duree, c.max || 0);
  const vals = decomposerDuree(v, unites);
  const lab = el('label', '', c.libelle); lab.id = id + '_lab'; lab.htmlFor = id + '_' + unites[0].u;
  const E = entete(id, c, lab), aide = E.aide, err = el('div', 'err'); err.id = id + '_err'; err.hidden = true;
  const desc = (c.aide ? id + '_aide ' : '') + id + '_err';
  const boite = el('div', 'duree'); boite.setAttribute('role', 'group'); boite.setAttribute('aria-labelledby', lab.id);
  const inputs = [];
  h.regler = valeur => {
    h.value = valeur;
    const parts = decomposerDuree(valeur, unites);
    inputs.forEach((inp, idx) => { inp.value = valeur === '' ? '' : String(parts[idx]); });
  };
  function majHidden(){
    const tot = lireDureeCases(inputs, unites);
    h.value = tot === null ? '' : String(tot);
  }
  unites.forEach((p, idx) => {
    const part = el('span', 'duree-part');
    const inp = el('input');
    inp.id = id + '_' + p.u; inp.type = 'number'; inp.min = 0; inp.step = 1; inp.inputMode = 'numeric';
    inp.placeholder = '0'; inp.value = String(vals[idx]);
    inp.setAttribute('aria-label', c.libelle + ' (' + p.nom + ')');
    inp.setAttribute('aria-describedby', desc);
    inp.addEventListener('input', majHidden);
    const u = el('span', 'duree-u', p.u); u.setAttribute('aria-hidden', 'true');
    part.append(inp, u); boite.append(part); inputs.push(inp);
  });
  boite.addEventListener('focusout', ev => {
    if (boite.contains(ev.relatedTarget)) return;
    const tot = lireDureeCases(inputs, unites);
    if (tot === null) return;
    const nvals = decomposerDuree(tot, unites);
    inputs.forEach((inp, idx) => { inp.value = String(nvals[idx]); });
    const nv = String(tot);
    if (h.value !== nv) { h.value = nv; majEtats(); }
  });
  w.append(h, E.ligne, boite);
  if (aide) w.append(aide);
  w.append(err);
  return w;
}
// Vignettes OGame hébergées par StarEmpireX. Les variantes lunaires partagent le même visuel.
const IMAGES_BATIMENTS = {
  mine_metal: 'buildings/iron',
  mine_cristal: 'buildings/crystal',
  synthetiseur_deuterium: 'buildings/deuterium',
  centrale_solaire: 'buildings/Solar_Plant',
  centrale_fusion: 'buildings/Fusion',
  entrepot_metal: 'buildings/Metal_Storage',
  entrepot_cristal: 'buildings/Crystal_Storage',
  reservoir_deuterium: 'buildings/Deuterium_Tank',
  usine_robots: 'buildings/Robotics_Factory',
  chantier_spatial: 'buildings/Shipyard',
  laboratoire: 'buildings/Research_Lab',
  silo_missiles: 'buildings/Missile_Silo',
  usine_nanites: 'buildings/Nanite_Factory',
  terraformeur: 'buildings/Terraformer',
  dock_spatial: 'buildings/Space_Dock',
  scanner_anomalies: 'orion/ias',
  lune_base: 'buildings/moon_base',
  lune_usine_robots: 'buildings/Robotics_Factory',
  lune_porte_saut: 'buildings/Jump_Gate',
  lune_phalange: 'buildings/Sensor_Phalanx',
  lune_chantier: 'buildings/Shipyard'
};
const IMAGES_RECHERCHES = {
  energie: 'techs/Energy_Technology',
  laser: 'techs/Laser_Technology',
  ions: 'techs/Ion_Technology',
  hyperespace: 'techs/Hyperspace_Technology',
  plasma: 'techs/Plasma_Technology',
  combustion: 'techs/Combustion_Drive',
  impulsion: 'techs/Impulse_Drive',
  propulsion_hyperespace: 'techs/Hyperspace_Drive',
  espionnage: 'techs/Espionage_Technology',
  ordinateur: 'techs/Computer_Technology',
  astrophysique: 'techs/Astrophysics_and_Expedition_Technologies',
  reseau_recherche: 'techs/Intergalactic_Research_Network',
  armes: 'techs/Weapons_Technology',
  bouclier: 'techs/Shielding_Technology',
  protection: 'techs/Armour_Technology'
};
const IMAGES_CENTRE_CONTROLE = {
  collecte: 'orion/cc-recovery',
  lithium: 'orion/cc-lithium',
  recyclage_metal: 'orion/cc-metal',
  cristaux: 'orion/cc-crystal',
  analyse: 'orion/cc-analysis',
  reservoir_deuterium: 'orion/cc-deuterium',
  catalyseur: 'orion/cc-catalyst'
};
const IMAGES_NIVEAUX = {
  batiments: IMAGES_BATIMENTS,
  recherches: IMAGES_RECHERCHES,
  centre_controle: IMAGES_CENTRE_CONTROLE
};
const IMAGES_VAISSEAUX = {
  202: 'shipyard/sc',
  203: 'shipyard/lc',
  204: 'shipyard/lf',
  205: 'shipyard/hf',
  206: 'shipyard/cr',
  207: 'shipyard/bs',
  208: 'shipyard/cs',
  209: 'shipyard/rec',
  210: 'shipyard/esp',
  211: 'shipyard/bo',
  212: 'shipyard/sol',
  213: 'shipyard/de',
  214: 'shipyard/ds',
  215: 'shipyard/bc',
  217: 'shipyard/cra',
  218: 'shipyard/re',
  219: 'shipyard/pa'
};
const IMAGES_DEFENSES = {
  401: 'shipyard/Rocket_Launcher',
  402: 'shipyard/Light_Laser',
  403: 'shipyard/Heavy_Laser',
  404: 'shipyard/Gauss_Cannon',
  405: 'shipyard/Ion_Cannon',
  406: 'shipyard/Plasma_Turret',
  407: 'shipyard/Small_Shield_Dome',
  408: 'shipyard/Large_Shield_Dome',
  502: 'shipyard/Anti-Ballistic_Missile',
  503: 'shipyard/Interplanetary_Missile'
};
function imagesFormesDeVie(cle){
  const premiersBatiments = ['base_population', 'base_nourriture', 'base_techno', 'batiment_t2', 'batiment_t3'];
  const batiment = cle.match(/^batiment_([6-9]|1[0-2])$/);
  const numero = batiment ? Number(batiment[1]) : premiersBatiments.indexOf(cle) + 1;
  if (numero) {
    return ['Humans', 'Rocktal', 'Mechas', 'Kaelesh'].map(espece => 'lifeforms/Buildings/' + espece + '-buildings-' + numero + '-200px');
  }
  const recherche = cle.match(/^tech_([1-3])([1-6])$/);
  if (!recherche) return;
  const [, palier, place] = recherche;
  const rang = (Number(palier) - 1) * 6 + Number(place);
  return [
    'lifeforms/Research/Humans-research-' + rang + '-200px',
    'lifeforms/Research/Rocktal-research-' + rang + '-200px',
    'lifeforms/Research/MechaT' + palier + 'S' + place,
    'lifeforms/Research/KaeleshT' + palier + 'S' + place
  ];
}
function vignette(image, taille){
  const img = el('img');
  img.alt = '';
  img.width = img.height = taille;
  img.loading = 'lazy';
  img.referrerPolicy = 'no-referrer';
  img.addEventListener('error', () => img.remove(), {once: true});
  img.src = 'https://starempirex.hu/img/thumbs/' + image + '.webp';
  return img;
}
function illustrerLibelle(lab, nom, image){
  let visuel;
  if (Array.isArray(image)) {
    visuel = el('span', 'mosaique-formes-de-vie');
    visuel.append(...image.map(chemin => vignette(chemin, 21)));
  } else {
    visuel = vignette(image, 44);
  }
  lab.classList.add('lab-illustre');
  lab.replaceChildren(visuel, el('span', '', nom));
}
const IMAGES_REGLAGES_FLOTTE = {
  cargos: {cargos_a_garder: 203, cargos_par_passage: 203},
  debris: {min_propres: 209, min_espace_profond: 219},
  farm: {sondes: 210, cargos_garder: 203, cargos_min: 203}
};
function choixBanque(s, c, valeur){
  const w = el('div', 'champ'), select = el('select'), label = el('label', '', c.libelle);
  select.id = idc(s,c); label.htmlFor = select.id; w.id = 'w_' + select.id;
  const vol = c.cle === 'vol_designe';
  function option(id, titre){ select.add(new Option(titre,String(id))); }
  option(0,vol ? 'Aucun vol désigné' : 'Aucune empreinte');
  if (!vol) {
    for (const champ of s.champs.filter(x => x.cle.startsWith('vaisseau_'))) {
      option(champ.cle.slice(9),champ.libelle);
    }
  } else if (valeur) option(valeur,'Vol ' + valeur);
  select.value = String(valeur);
  w.append(label,select);
  if (vol) {
    const bouton = el('button','','Lister les flottes en vol'), statut = el('span','aide');
    bouton.type = 'button'; statut.setAttribute('role','status');
    bouton.onclick = async () => {
      bouton.disabled = true;
      try {
        const rep = await fetch('/bot/fleets'), data = await rep.json();
        if (!rep.ok || !Array.isArray(data.Result)) throw Error();
        const missions = {4:'Stationner',7:'Coloniser',8:'Champ de débris'};
        const vols = data.Result.filter(f => missions[f.Mission] && f.ID > 0);
        const courant = select.value;
        select.length = 1;
        const coord = c => [c.Galaxy,c.System,c.Position].join(':') + (c.Type === 3 ? ' lune' : '');
        for (const f of vols) option(f.ID, missions[f.Mission] + ' · ' + coord(f.Origin) + ' → ' + coord(f.Destination) + (f.ReturnFlight ? ' (retour)' : '') + ' · ' + f.ID);
        if (Number(courant) && !vols.some(f => String(f.ID) === courant)) option(courant,'Vol ' + courant + ' (absent)');
        select.value = courant;
        statut.textContent = vols.length ? 'Choisissez la banque puis enregistrez.' : 'Aucun vol compatible.';
      } catch (_) { statut.textContent = 'Liste des flottes indisponible.'; }
      bouton.disabled = false;
    };
    w.append(bouton,statut);
  }
  const err = el('div','err'); err.id = select.id + '_err'; err.hidden = true;
  w.append(err);
  return w;
}
function champ(s, c, v, flotte){
  if (s.cle === 'banque' && ['vol_designe','empreinte_vaisseau'].includes(c.cle)) return choixBanque(s,c,v);
  if (c.duree && c.type === 'entier') return dureeChamp(s, c, v);
  if (c.position === 'grille_vaisseaux' && c.type === 'texte') return grille(s, c, v);
  if (c.position === 'grille_semaine' && c.type === 'texte') return semaine(s, c, v);
  if ((c.position === 'cases_departs' || c.position === 'cases_planetes') && c.type === 'texte') return departs(s, c, v);
  if (c.position === 'cases_lunes' && c.type === 'texte') return lunes(s, c, v);
  const id = idc(s, c), w = el('div', 'champ' + (c.type === 'booleen' ? ' bool' : ''));
  w.id = 'w_' + id;
  const i = el(c.choix ? 'select' : 'input'); i.id = id;
  const lab = el('label', '', c.libelle); lab.htmlFor = id;
  const quantite = flotte || s.cle === 'vaisseaux' || s.cle === 'ferraillage' || s.cle === 'construction_defenses';
  const image = s.cle === 'vaisseaux' ? IMAGES_VAISSEAUX[c.cle.slice('cible_'.length)]
    : s.cle === 'expeditions' ? IMAGES_VAISSEAUX[c.cle.slice('vaisseau_'.length)]
    : s.cle === 'ferraillage' ? IMAGES_VAISSEAUX[c.cle.slice('garder_'.length)]
    : s.cle === 'construction_defenses' ? IMAGES_DEFENSES[c.cle.split('_')[1]]
    : s.cle === 'formes_de_vie' ? imagesFormesDeVie(c.cle)
    : IMAGES_NIVEAUX[s.cle]?.[c.cle] || IMAGES_VAISSEAUX[IMAGES_REGLAGES_FLOTTE[s.cle]?.[c.cle]];
  if (image) {
    w.classList.add('champ-illustre');
    if (quantite) w.classList.add('champ-quantite');
    illustrerLibelle(lab, c.libelle, image);
  } else if (flotte && c.type === 'entier') {
    w.classList.add('champ-compact');
  }
  if (flotte && c.type === 'texte' && c.position && !estListe(c)) i.classList.add('coord-courte');
  const E = entete(id, c, lab), aide = E.aide, err = el('div', 'err'); err.id = id + '_err'; err.hidden = true;
  i.setAttribute('aria-describedby', (c.aide ? id + '_aide ' : '') + id + '_err');
  if (c.type === 'booleen') { i.type = 'checkbox'; i.checked = !!v; w.append(i, E.ligne); }
  else {
    if (c.choix) c.choix.forEach(x => i.add(new Option(String(x), String(x))));
    else if (c.type === 'entier') { i.type = 'number'; i.step = 1; i.inputMode = 'numeric'; if (c.min !== undefined) i.min = c.min; if (c.max !== undefined) i.max = c.max; }
    else if (s.cle === 'banque' && c.cle === 'arret_quai') i.type = 'datetime-local';
    else if (c.type === 'heure') { i.type = 'time'; i.required = true; }
    else { i.type = 'text'; i.maxLength = c.longMax || 500; if (image && quantite) i.inputMode = 'numeric'; }
    i.value = v; w.append(E.ligne, i);
    if (c.cle === 'arret_quai') {
      w.append(el('div', 'aide', 'Heure du serveur OGame · marge de 3 minutes avant ou après. La flotte restera visible à quai.'));
      const annuler = el('button', 'sec', 'Effacer la date');
      annuler.type = 'button';
      annuler.addEventListener('click', () => {
        i.value = '';
        i.dispatchEvent(new Event('input', {bubbles:true}));
        i.focus();
      });
      w.append(annuler);
    }
  }
  if (c.position && c.type === 'texte') w.append(choixScan(s, c, i));
  if (aide) w.append(aide);
  w.append(err);
  return w;
}


// ---------- grille « planètes choisies et cases par vaisseau » (ferraillage et vaisseaux) ----------
function grille(s, c, v){
  const id = idc(s, c), w = el('div', 'champ grille'); w.id = 'w_' + id;
  const h = el('input'); h.type = 'hidden'; h.id = id; h.value = v;
  const E = entete(id, c, el('div', 'lab-titre', c.libelle));
  const estCible = s.champs.some(x => x.cle.indexOf('cible_') === 0);
  const pref = estCible ? 'cible_' : 'garder_';
  const suf = estCible ? ' à avoir' : ' à garder';
  const types = s.champs.filter(x => x.cle.indexOf(pref) === 0).map(x => ({id: x.cle.slice(pref.length), nom: x.libelle.endsWith(suf) ? x.libelle.slice(0, -suf.length) : x.libelle}));
  let etat = {};
  try {
    const j = JSON.parse(v || '{}');
    if (j && typeof j === 'object' && !Array.isArray(j)) Object.keys(j).forEach(k => {
      etat[k] = {};
      const m = j[k] && typeof j[k] === 'object' ? j[k] : {};
      Object.keys(m).forEach(t => { if (m[t] !== null && m[t] !== undefined) etat[k][t] = String(m[t]); });
    });
  } catch (_) {}
  const corps = el('div', 'grille-corps'), liste = el('div'), etatTxt = el('div', 'grille-etat'); etatTxt.setAttribute('role', 'status');
  function nomDe(coord){ const x = scan.celestes.find(y => !y.lune && y.coord === coord); return x ? x.nom : 'Planète'; }
  function ecrire(){
    const out = {};
    Object.keys(etat).forEach(k => { out[k] = {}; Object.keys(etat[k]).forEach(t => { if (String(etat[k][t]).trim() !== '') out[k][t] = String(etat[k][t]).trim(); }); });
    h.value = Object.keys(out).length ? JSON.stringify(out) : '';
    h.dispatchEvent(new Event('input', {bubbles: true}));
  }
  function ordre(a, b){ const x = a.split(':').map(Number), y = b.split(':').map(Number); for (let i = 0; i < 3; i++) if (x[i] !== y[i]) return x[i] - y[i]; return 0; }
  function ajouter(coord){ if (!etat[coord]) { etat[coord] = {}; return true; } return false; }
  function rendu(){
    liste.textContent = '';
    const ks = Object.keys(etat).sort(ordre);
    if (!ks.length) liste.append(el('div', 'grille-vide', estCible ? 'Aucune planète choisie : aucun vaisseau ne sera envoyé ni construit.' : 'Aucune planète choisie : rien ne sera ferraillé.'));
    ks.forEach(coord => {
      const carte = el('div', 'grille-planete'), tete = el('div', 'grille-entete');
      tete.append(el('b', '', nomDe(coord) + ' — ' + coord));
      const act = el('div'); act.style.display = 'flex'; act.style.gap = '8px'; act.style.flexWrap = 'wrap';
      const cp = el('button', 'sec', 'Copier ces cases sur toutes les planètes choisies'); cp.type = 'button';
      cp.addEventListener('click', () => { Object.keys(etat).forEach(k => { if (k !== coord) etat[k] = Object.assign({}, etat[coord]); }); rendu(); ecrire(); });
      const rt = el('button', 'sec', 'Retirer'); rt.type = 'button'; rt.setAttribute('aria-label', 'Retirer la planète ' + coord);
      rt.addEventListener('click', () => { delete etat[coord]; rendu(); ecrire(); });
      act.append(cp, rt); tete.append(act); carte.append(tete);
      const cases = el('div', 'grille-cases grille-vaisseaux-illustres');
      types.forEach(t => {
        const d = el('div'), l = el('label', '', t.nom + suf), i = el('input');
        const iid = id + '_' + coord.replace(/:/g, '_') + '_' + t.id; i.id = iid; l.htmlFor = iid;
        i.type = 'text'; i.inputMode = 'numeric'; i.maxLength = 12; i.placeholder = 'vide = jamais touché';
        i.value = etat[coord][t.id] || '';
        i.addEventListener('input', () => { etat[coord][t.id] = i.value; ecrire(); });
        if (IMAGES_VAISSEAUX[t.id]) {
          d.classList.add('champ-illustre', 'champ-quantite');
          illustrerLibelle(l, t.nom + suf, IMAGES_VAISSEAUX[t.id]);
          i.removeAttribute('placeholder');
        }
        d.append(l, i); cases.append(d);
      });
      carte.append(cases); liste.append(carte);
    });
  }
  const barre = el('div', 'grille-barre');
  const sel = el('select', 'scan-choix'); sel.id = id + '_scan'; sel.dataset.sec = s.cle; sel.dataset.champ = c.cle;
  sel.setAttribute('aria-label', 'Ajouter une planète depuis le scan');
  sel.addEventListener('change', () => {
    const x = sel.options[sel.selectedIndex] && sel.options[sel.selectedIndex].x; sel.selectedIndex = 0;
    if (x && ajouter(x.coord)) { rendu(); ecrire(); }
  });
  remplirChoix(sel, c);
  const tous = el('button', 'sec', 'Ajouter toutes mes planètes'); tous.type = 'button'; tous.id = id + '_tous';
  tous.addEventListener('click', () => {
    const l = scan.celestes.filter(x => !x.lune);
    if (!l.length) { etatTxt.textContent = 'Aucun scan : cliquez d\'abord sur « Scanner mes planètes ».'; return; }
    etatTxt.textContent = ''; let n = 0; l.forEach(x => { if (ajouter(x.coord)) n++; });
    if (n) { rendu(); ecrire(); }
  });
  const saisie = el('input'); saisie.type = 'text'; saisie.placeholder = 'ou G:S:P à la main'; saisie.maxLength = 12; saisie.setAttribute('aria-label', 'Ajouter une planète à la main (G:S:P)');
  const ok = el('button', 'sec', 'Ajouter'); ok.type = 'button';
  ok.addEventListener('click', () => {
    const m = /^\s*\[?(\d+):(\d+):(\d+)\]?\s*$/.exec(saisie.value);
    if (!m || Number(m[1]) < 1 || Number(m[2]) < 1 || Number(m[3]) < 1 || Number(m[3]) > 16) { etatTxt.textContent = 'Coordonnées invalides : attendu G:S:P, par exemple 3:333:15.'; return; }
    etatTxt.textContent = ''; if (ajouter(Number(m[1]) + ':' + Number(m[2]) + ':' + Number(m[3]))) { rendu(); ecrire(); } saisie.value = '';
  });
  barre.append(sel, tous, saisie, ok);
  corps.append(barre, liste, etatTxt);
  const err = el('div', 'err'); err.id = id + '_err'; err.hidden = true;
  rendu(); w.append(h, E.ligne); if (E.aide) w.append(E.aide); w.append(corps, err);
  return w;
}
// ---------- départs à cocher : une ligne par planète du scan, cases « Planète » et « Lune » (expéditions) ----------
// Le texte enregistré reste « 5:63:8 lune ; 5:64:8 » (planète sans suffixe, lune avec « lune »).
function departs(s, c, v){
  const planetesSeules = c.position === 'cases_planetes';
  const id = idc(s, c), w = el('div', 'champ departs departs-expedition' + (planetesSeules ? ' departs-planetes' : '')); w.id = 'w_' + id;
  const h = el('input'); h.type = 'hidden'; h.id = id; h.value = v;
  const E = entete(id, c, el('div', 'lab-titre', c.libelle));
  const choisis = {}; // « G:S:P » -> {p: planète cochée, l: lune cochée}
  const normal = t => t.split(':').map(n => String(Number(n))).join(':');
  String(v || '').split(/[;\n]/).forEach(part => {
    const m = /^\s*\[?(\d+):(\d+):(\d+)\]?\s*(lune|l|planete|planète|p)?\s*$/i.exec(part);
    if (!m) return;
    const k = normal(m[1] + ':' + m[2] + ':' + m[3]), lune = /^l/i.test(m[4] || '');
    if (planetesSeules && lune) return;
    if (!choisis[k]) choisis[k] = {p: false, l: false};
    if (lune) choisis[k].l = true; else choisis[k].p = true;
  });
  const liste = el('div', 'departs-liste departs-grille');
  liste.setAttribute('role', 'group'); liste.setAttribute('aria-label', c.libelle);
  const etatTxt = el('div', 'grille-etat'); etatTxt.setAttribute('role', 'status');
  function ordre(a, b){ const x = a.split(':').map(Number), y = b.split(':').map(Number); for (let i = 0; i < 3; i++) if (x[i] !== y[i]) return x[i] - y[i]; return 0; }
  function ecrire(){
    const out = [];
    Object.keys(choisis).sort(ordre).forEach(k => { if (choisis[k].p) out.push(k); if (choisis[k].l) out.push(k + ' lune'); });
    h.value = out.join(' ; ');
    h.dispatchEvent(new Event('input', {bubbles: true}));
  }
  function rendu(){
    liste.textContent = '';
    const lignes = {};
    scan.celestes.forEach(x => { if (planetesSeules && x.lune) return; const l = lignes[x.coord] || (lignes[x.coord] = {nom: '', lune: false}); if (x.lune) l.lune = true; else l.nom = x.nom; });
    Object.keys(choisis).forEach(k => { if (!lignes[k]) lignes[k] = {nom: '', lune: false}; });
    const ks = Object.keys(lignes).sort(ordre);
    if (!ks.length) { liste.append(el('div', 'departs-vide', "Aucune planète : cliquez sur « Scanner mes planètes » en haut de la page, ou écrivez des coordonnées G:S:P ci-dessous.")); return; }
    const blocs = el('div', 'departs-blocs');
    let bloc;
    ks.forEach((k, index) => {
      if (index === 0 || index === Math.ceil(ks.length / 2)) {
        bloc = el('div', 'departs-bloc');
        const entete = el('div', 'departs-ligne departs-entete');
        entete.setAttribute('aria-hidden', 'true');
        entete.append(el('span', '', 'Départ'), el('span', '', 'Planète'));
        if (!planetesSeules) entete.append(el('span', '', 'Lune'));
        bloc.append(entete);
        blocs.append(bloc);
      }
      const l = lignes[k], ligne = el('div', 'departs-ligne');
      ligne.append(el('b', '', (l.nom || 'Planète') + ' — ' + k));
      [['p', 'Planète'], ['l', 'Lune']].forEach(([cle, nom]) => {
        if (planetesSeules && cle === 'l') return;
        const absente = cle === 'l' && scan.fait && !l.lune && !(choisis[k] && choisis[k].l);
        const lb = el('label', absente ? 'absente' : ''), i = el('input');
        i.type = 'checkbox'; i.id = id + '_' + k.replace(/:/g, '_') + '_' + cle; i.checked = !!(choisis[k] && choisis[k][cle]); i.disabled = absente;
        i.setAttribute('aria-label', 'Départ depuis la ' + nom.toLowerCase() + ' ' + k + (l.nom ? ' (' + l.nom + ')' : ''));
        i.addEventListener('change', () => {
          if (!choisis[k]) choisis[k] = {p: false, l: false};
          choisis[k][cle] = i.checked;
          if (!choisis[k].p && !choisis[k].l) delete choisis[k];
          ecrire();
        });
        if (absente) lb.title = 'Aucune lune détectée';
        lb.append(i); ligne.append(lb);
      });
      bloc.append(ligne);
    });
    liste.append(blocs);
  }
  const barre = el('div', 'grille-barre');
  const saisie = el('input'); saisie.type = 'text'; saisie.placeholder = 'ou G:S:P à la main'; saisie.maxLength = 12; saisie.setAttribute('aria-label', 'Ajouter un départ à la main (G:S:P)');
  const ok = el('button', 'sec', 'Ajouter'); ok.type = 'button';
  ok.addEventListener('click', () => {
    const m = /^\s*\[?(\d+):(\d+):(\d+)\]?\s*$/.exec(saisie.value);
    if (!m || Number(m[1]) < 1 || Number(m[2]) < 1 || Number(m[3]) < 1 || Number(m[3]) > 16) { etatTxt.textContent = 'Coordonnées invalides : attendu G:S:P, par exemple 5:63:8.'; return; }
    etatTxt.textContent = ''; const k = normal(m[1] + ':' + m[2] + ':' + m[3]);
    if (!choisis[k]) choisis[k] = {p: true, l: false};
    saisie.value = ''; rendu(); ecrire();
  });
  barre.append(saisie, ok);
  const corps = el('div', 'departs-corps'); corps.append(liste, barre, etatTxt);
  const err = el('div', 'err'); err.id = id + '_err'; err.hidden = true;
  w.rendre = rendu; rendu(); w.append(h, E.ligne); if (E.aide) w.append(E.aide); w.append(corps, err);
  return w;
}
// ---------- lunes à cocher : une ligne par lune du scan (banque) ----------
// Le texte enregistré reste « 3:190:15 lune ; 3:281:14 lune » (jamais de planète).
function lunes(s, c, v){
  const id = idc(s, c), w = el('div', 'champ departs'); w.id = 'w_' + id;
  const h = el('input'); h.type = 'hidden'; h.id = id; h.value = v;
  const E = entete(id, c, el('div', 'lab-titre', c.libelle));
  const choisies = {}; // « G:S:P » -> true
  const normal = t => t.split(':').map(n => String(Number(n))).join(':');
  String(v || '').split(/[;\n]/).forEach(part => {
    const m = /^\s*\[?(\d+):(\d+):(\d+)\]?\s*(lune|l)?\s*$/i.exec(part);
    if (m) choisies[normal(m[1] + ':' + m[2] + ':' + m[3])] = true;
  });
  const liste = el('div', 'departs-liste'), etatTxt = el('div', 'grille-etat'); etatTxt.setAttribute('role', 'status');
  function ordre(a, b){ const x = a.split(':').map(Number), y = b.split(':').map(Number); for (let i = 0; i < 3; i++) if (x[i] !== y[i]) return x[i] - y[i]; return 0; }
  function ecrire(){
    h.value = Object.keys(choisies).sort(ordre).map(k => k + ' lune').join(' ; ');
    h.dispatchEvent(new Event('input', {bubbles: true}));
  }
  function rendu(){
    liste.textContent = '';
    const lignes = {}; // « G:S:P » -> nom de la planète du même emplacement ; connue = vue par le scan
    const noms = {};
    scan.celestes.forEach(x => { if (!x.lune) noms[x.coord] = x.nom; });
    scan.celestes.forEach(x => { if (x.lune) lignes[x.coord] = {connue: true, nom: noms[x.coord] || ''}; });
    Object.keys(choisies).forEach(k => { if (!lignes[k]) lignes[k] = {connue: false, nom: noms[k] || ''}; });
    const ks = Object.keys(lignes).sort(ordre);
    if (!ks.length) { liste.append(el('div', 'departs-vide', scan.fait ? "Aucune lune trouvée par le scan : écrivez des coordonnées G:S:P ci-dessous." : "Aucune lune : cliquez sur « Scanner mes planètes » en haut de la page, ou écrivez des coordonnées G:S:P ci-dessous.")); return; }
    ks.forEach(k => {
      const l = lignes[k], ligne = el('div', 'departs-ligne');
      ligne.append(el('b', '', 'Lune de ' + (l.nom || 'la planète') + ' — ' + k));
      const lb = el('label', l.connue || !scan.fait ? '' : 'absente'), i = el('input');
      i.type = 'checkbox'; i.id = id + '_' + k.replace(/:/g, '_'); i.checked = !!choisies[k];
      i.setAttribute('aria-label', 'Lune ' + k + (l.nom ? ' (' + l.nom + ')' : '') + ' dans le trajet de la banque');
      i.addEventListener('change', () => {
        if (i.checked) choisies[k] = true; else delete choisies[k];
        ecrire(); if (!l.connue) rendu();
      });
      lb.append(i, document.createTextNode(l.connue || !scan.fait ? 'Dans le trajet' : 'Dans le trajet (absente du scan)')); ligne.append(lb);
      liste.append(ligne);
    });
  }
  const barre = el('div', 'grille-barre');
  const saisie = el('input'); saisie.type = 'text'; saisie.placeholder = 'ou G:S:P de la lune à la main'; saisie.maxLength = 12; saisie.setAttribute('aria-label', 'Ajouter une lune à la main (G:S:P)');
  const ok = el('button', 'sec', 'Ajouter'); ok.type = 'button';
  ok.addEventListener('click', () => {
    const m = /^\s*\[?(\d+):(\d+):(\d+)\]?\s*$/.exec(saisie.value);
    if (!m || Number(m[1]) < 1 || Number(m[2]) < 1 || Number(m[3]) < 1 || Number(m[3]) > 16) { etatTxt.textContent = 'Coordonnées invalides : attendu G:S:P, par exemple 3:190:15.'; return; }
    etatTxt.textContent = ''; choisies[normal(m[1] + ':' + m[2] + ':' + m[3])] = true;
    saisie.value = ''; rendu(); ecrire();
  });
  barre.append(saisie, ok);
  const corps = el('div', 'departs-corps'); corps.append(liste, barre, etatTxt);
  const err = el('div', 'err'); err.id = id + '_err'; err.hidden = true;
  w.rendre = rendu; rendu(); w.append(h, E.ligne); if (E.aide) w.append(E.aide); w.append(corps, err);
  return w;
}
// ---------- grille de la semaine à « peindre » (sommeil) : 7 jours x 96 quarts d'heure ----------
// Format enregistré : {"lun":[{"start":"07:05","end":"23:15"}],...} (une plage peut passer minuit).
const SEM_JOURS = [['lun', 'Lun', 'lundi'], ['mar', 'Mar', 'mardi'], ['mer', 'Mer', 'mercredi'], ['jeu', 'Jeu', 'jeudi'], ['ven', 'Ven', 'vendredi'], ['sam', 'Sam', 'samedi'], ['dim', 'Dim', 'dimanche']];
const SEM_PAS = 15, SEM_PAR_JOUR = 1440 / SEM_PAS, SEM_TOTAL = SEM_PAR_JOUR * 7, SEM_MAX = 10;
const SEM_MOT = /(\d{1,2})(?:[:h](\d{2})?)?\s*(?:-|–|à|→|>)\s*(\d{1,2})(?:[:h](\d{2})?)?/g;
function semPad(n){ return String(n).padStart(2, '0'); }
function semFmt(m){ return semPad(Math.floor((m % 1440) / 60)) + ':' + semPad(m % 60); }
function semMin(t){ const p = t.split(':').map(Number); return p[0] * 60 + p[1]; }
function semVide(){ const j = {}; SEM_JOURS.forEach(d => j[d[0]] = []); return j; }
function semCases(jours){
  const cases = new Uint8Array(SEM_TOTAL);
  SEM_JOURS.forEach((d, n) => (jours[d[0]] || []).forEach(p => {
    const a = semMin(p.start); let b = semMin(p.end); if (b <= a) b += 1440;
    for (let i = Math.round(a / SEM_PAS); i < Math.round(b / SEM_PAS); i++) cases[(n * SEM_PAR_JOUR + i) % SEM_TOTAL] = 1;
  }));
  return cases;
}
function semPlages(cases){
  const jours = semVide();
  const pousser = (n, de, a) => jours[SEM_JOURS[n % 7][0]].push({start: semFmt(de * SEM_PAS), end: semFmt(a * SEM_PAS)});
  function couper(d, f){
    while (d < f) {
      const n = Math.floor(d / SEM_PAR_JOUR), m = d % SEM_PAR_JOUR, minuit = (n + 1) * SEM_PAR_JOUR;
      if (m === 0 && f - d >= SEM_PAR_JOUR) { pousser(n, 0, SEM_PAR_JOUR / 2); pousser(n, SEM_PAR_JOUR / 2, SEM_PAR_JOUR); }
      else if (f <= minuit || f - d < SEM_PAR_JOUR) { pousser(n, m, f - n * SEM_PAR_JOUR); return; }
      else pousser(n, m, SEM_PAR_JOUR);
      d = minuit;
    }
  }
  if (cases.every(Boolean)) { SEM_JOURS.forEach((_, n) => { pousser(n, 0, SEM_PAR_JOUR / 2); pousser(n, SEM_PAR_JOUR / 2, SEM_PAR_JOUR); }); return jours; }
  const z = cases.indexOf(0); let debut = null;
  for (let p = z + 1; p <= z + SEM_TOTAL; p++) {
    const on = cases[p % SEM_TOTAL] === 1;
    if (on && debut === null) debut = p;
    if (on && cases[(p + 1) % SEM_TOTAL] !== 1) { couper(debut, p + 1); debut = null; }
  }
  SEM_JOURS.forEach(d => jours[d[0]].sort((x, y) => x.start.localeCompare(y.start)));
  return jours;
}
function semLire(texte){
  const plages = [];
  const reste = texte.replace(SEM_MOT, (_, h1, m1, h2, m2) => {
    const v = [[h1, m1], [h2, m2]].map(x => {
      const hh = Number(x[0]), mm = Number(x[1] || 0);
      if (hh > 24 || mm > 59 || (hh === 24 && mm > 0)) throw new Error('heure impossible (' + x[0] + (x[1] ? ':' + x[1] : '') + ')');
      return (hh * 60 + mm) % 1440;
    });
    if (v[0] === v[1]) throw new Error('début et fin identiques (' + semFmt(v[0]) + ')');
    plages.push({start: semFmt(v[0]), end: semFmt(v[1])});
    return '';
  });
  if (reste.replace(/[\s,;]+/g, '')) throw new Error('« ' + reste.trim() + ' » non compris (exemple : 8-10, 16h30-20)');
  return plages.sort((x, y) => x.start.localeCompare(y.start));
}
function semAffiche(plages){ return plages.map(p => p.start + '-' + p.end).join(', '); }
function semaine(s, c, v){
  const id = idc(s, c), w = el('div', 'champ semaine'); w.id = 'w_' + id;
  const h = el('input'); h.type = 'hidden'; h.id = id; h.value = v;
  const E = entete(id, c, el('div', 'lab-titre', c.libelle));
  let jours = semVide();
  try {
    const j = JSON.parse(v || '{}');
    SEM_JOURS.forEach(d => { if (Array.isArray(j[d[0]])) jours[d[0]] = j[d[0]].filter(p => p && /^\d\d:\d\d$/.test(p.start) && /^\d\d:\d\d$/.test(p.end)).map(p => ({start: p.start, end: p.end})); });
  } catch (_) {}
  const corps = el('div', 'semaine-corps'), grille = el('div', 'sem-grille'), cellules = [], champs = {}, notes = {};
  let glisse = null;
  const echelle = el('div', 'sem-ligne sem-heures'); echelle.setAttribute('aria-hidden', 'true');
  const gradu = el('div', 'sem-echelle'); for (let i = 0; i < 12; i++) gradu.append(el('span', '', (i * 2) + 'h'));
  echelle.append(el('span'), gradu, el('span')); grille.append(echelle);
  SEM_JOURS.forEach((d, n) => {
    const bande = el('div', 'sem-cases'); bande.setAttribute('aria-hidden', 'true');
    for (let i = 0; i < SEM_PAR_JOUR; i++) {
      const k = el('div', 'sem-case' + (i % 4 === 0 ? ' sem-heure' : '')); k.dataset.d = n; k.dataset.i = i; bande.append(k); cellules[n * SEM_PAR_JOUR + i] = k;
    }
    const saisie = el('input'); saisie.type = 'text'; saisie.className = 'sem-texte'; saisie.placeholder = s.cle === 'sommeil' ? 'dort toute la journée' : s.cle === 'banque' ? 'jamais à quai' : 'aucune expédition'; saisie.setAttribute('aria-label', c.libelle + ', ' + d[2]); saisie.spellcheck = false;
    saisie.addEventListener('change', () => {
      try {
        jours[d[0]] = semLire(saisie.value); const retire = restreindre();
        note(d[0], retire ? 'Hors des heures d\'éveil du Sommeil : retiré' : ''); saisie.value = semAffiche(jours[d[0]]); rafraichir(); ecrire();
      } catch (e) { note(d[0], e.message); }
    });
    champs[d[0]] = saisie; notes[d[0]] = el('span', 'sem-note'); notes[d[0]].setAttribute('role', 'status');
    const cote = el('div', 'sem-cote'); cote.append(saisie, notes[d[0]]);
    const ligne = el('div', 'sem-ligne'); ligne.append(el('span', 'sem-jour', d[1]), bande, cote); grille.append(ligne);
  });
  function note(j, txt){ notes[j].textContent = txt; champs[j].classList.toggle('invalide', !!txt); }
  function erreurs(){
    return SEM_JOURS.map(d => notes[d[0]].textContent ? SEM_JOURS.find(x => x[0] === d[0])[2] + ' : ' + notes[d[0]].textContent : (jours[d[0]].length > SEM_MAX ? d[2] + ' : ' + SEM_MAX + ' plages au plus' : '')).filter(Boolean);
  }
  h.erreurs = erreurs;
  // Planning des expéditions (quand son interrupteur est allumé) et de la banque (toujours) : seulement
  // dans les heures d'éveil du Sommeil, quand la tâche Sommeil est allumée. null = pas de limite.
  function autorise(){
    if (s.cle !== 'expeditions' && s.cle !== 'banque') return null;
    const som = $('c_sommeil_actif'), pl = s.cle === 'expeditions' ? $('c_expeditions_planning_actif') : null, sg = $('c_sommeil_semaine');
    if (!som || !sg || !som.checked || (s.cle === 'expeditions' && (!pl || !pl.checked))) return null;
    try { return semCases(JSON.parse(sg.value || '{}')); } catch (_) { return null; }
  }
  function restreindre(){
    const ok = autorise(); if (!ok) return false;
    const cases = semCases(jours); let change = false;
    cases.forEach((x, k) => { if (x && ok[k] !== 1) { cases[k] = 0; change = true; } });
    if (change) jours = semPlages(cases);
    return change;
  }
  function peindre(apercu){
    const on = semCases(jours), ok = autorise();
    for (let k = 0; k < SEM_TOTAL; k++) {
      const hors = !!ok && ok[k] !== 1, dans = !hors && !!(apercu && apercu.cases.has(k));
      cellules[k].classList.toggle('hors', hors);
      cellules[k].classList.toggle('on', !hors && (dans ? apercu.mode : on[k] === 1));
      cellules[k].classList.toggle('apercu', dans);
    }
  }
  w.recaler = () => { const change = restreindre(); rafraichir(); if (change) ecrire(); };
  function rafraichir(){
    peindre(null);
    SEM_JOURS.forEach(d => { if (document.activeElement !== champs[d[0]]) champs[d[0]].value = semAffiche(jours[d[0]]); });
  }
  function ecrire(){ h.value = JSON.stringify(jours); h.dispatchEvent(new Event('input', {bubbles: true})); }
  const pos = k => ({d: Number(k.dataset.d), i: Number(k.dataset.i)});
  function rect(a, b){
    const r = new Set();
    for (let d = Math.min(a.d, b.d); d <= Math.max(a.d, b.d); d++) for (let i = Math.min(a.i, b.i); i <= Math.max(a.i, b.i); i++) r.add(d * SEM_PAR_JOUR + i);
    return r;
  }
  const apercu = () => peindre({cases: rect(glisse.debut, glisse.fin), mode: glisse.mode});
  grille.addEventListener('pointerdown', ev => {
    const k = ev.target.closest('.sem-case'); if (!k || ev.button !== 0 || k.classList.contains('hors')) return;
    ev.preventDefault(); glisse = {debut: pos(k), fin: pos(k), mode: !k.classList.contains('on')};
    grille.setPointerCapture(ev.pointerId); apercu();
  });
  grille.addEventListener('pointermove', ev => {
    if (!glisse) return;
    const k = document.elementFromPoint(ev.clientX, ev.clientY);
    if (!k || !k.classList.contains('sem-case') || !grille.contains(k)) return;
    glisse.fin = pos(k); apercu();
  });
  function finir(valider){
    if (!glisse) return;
    if (valider) {
      const cases = semCases(jours);
      const ok = autorise();
      rect(glisse.debut, glisse.fin).forEach(k => { if (!ok || ok[k] === 1) cases[k] = glisse.mode ? 1 : 0; });
      jours = semPlages(cases); SEM_JOURS.forEach(d => note(d[0], ''));
    }
    glisse = null; rafraichir(); if (valider) ecrire();
  }
  grille.addEventListener('pointerup', () => finir(true));
  grille.addEventListener('pointercancel', () => finir(false));
  const legende = el('div', 'aide'); legende.append(el('span', 'sem-cle on'), document.createTextNode(s.cle === 'sommeil' ? ' éveillé  ' : s.cle === 'banque' ? ' flotte autorisée à quai  ' : ' expéditions possibles  '), el('span', 'sem-cle'), document.createTextNode((s.cle === 'sommeil' ? ' endormi' : s.cle === 'banque' ? ' flotte en vol' : ' aucune expédition') + ' — heure du serveur de jeu'));
  if (s.cle === 'expeditions' || s.cle === 'banque') legende.append(document.createTextNode('  '), el('span', 'sem-cle hors'), document.createTextNode(' hors des heures d\'éveil du Sommeil (non modifiable)'));
  corps.append(grille, legende);
  const err = el('div', 'err'); err.id = id + '_err'; err.hidden = true;
  rafraichir(); w.append(h, E.ligne); if (E.aide) w.append(E.aide); w.append(corps, err);
  return w;
}
function majGrilles(){
  sections.forEach(s => {
    const sw = $(idc(s, {cle: 'toutes_planetes'}));
    document.querySelectorAll('#rub_' + s.cle + ' .grille').forEach(g => {
      const off = !!(sw && sw.checked);
      g.classList.toggle('inactive', off);
      g.querySelectorAll('.grille-corps input, .grille-corps select, .grille-corps button').forEach(e => { e.disabled = off || (e.classList.contains('scan-choix') && e.options.length < 2); });
      g.querySelector('.grille-etat').textContent = off ? "Interrupteur « Toutes les planètes » allumé : cette grille n'est pas utilisée." : '';
    });
  });
}

// ---------- choix dans le scan des planètes ----------
function sansLune(c){ return c.position === 'planete' || c.position === 'liste_planetes' || c.position === 'grille_vaisseaux'; }
function estListe(c){ return c.position === 'liste_planetes' || c.position === 'liste_celestes' || c.position === 'grille_vaisseaux'; }
function etiquette(x){ return (x.lune ? x.nom + ' (lune)' : x.nom) + ' — ' + x.coord; }
function texteChoix(c, x){ return c.position === 'celeste_suffixe' || c.position === 'liste_celestes' ? x.coord + (x.lune ? ' lune' : '') : x.coord; }
function choixScan(s, c, champ){
  const z = el('div', 'choix-scan'), sel = el('select', 'scan-choix');
  sel.id = idc(s, c) + '_scan'; sel.dataset.sec = s.cle; sel.dataset.champ = c.cle;
  sel.setAttribute('aria-label', 'Choisir dans le scan des planètes : ' + c.libelle);
  sel.addEventListener('change', () => {
    const x = sel.options[sel.selectedIndex] && sel.options[sel.selectedIndex].x;
    sel.selectedIndex = 0;
    if (x) appliquerChoix(s, c, champ, x);
  });
  z.append(sel); remplirChoix(sel, c);
  return z;
}
function remplirChoix(sel, c){
  const l = scan.celestes.filter(x => !(sansLune(c) && x.lune));
  sel.textContent = '';
  const o0 = el('option', '', !scan.fait ? 'Aucun scan : cliquez sur « Scanner mes planètes »' : l.length ? (estListe(c) ? 'Ajouter depuis le scan…' : 'Choisir dans le scan…') : 'Aucun résultat dans le scan');
  o0.value = ''; sel.append(o0);
  l.forEach(x => { const o = el('option', '', etiquette(x)); o.value = texteChoix(c, x); o.x = x; sel.append(o); });
  sel.disabled = !l.length;
}
function appliquerChoix(s, c, champ, x){
  const t = texteChoix(c, x);
  if (estListe(c)) {
    const sep = c.position === 'liste_celestes' ? ' ; ' : ', ';
    const cle = v => v.toLowerCase().replace(/[\[\]]/g, '').replace(/\s+/g, ' ').trim();
    const dejà = champ.value.split(/[,;\n]/).map(v => v.trim()).filter(Boolean);
    if (!dejà.some(v => cle(v) === cle(t))) { dejà.push(t); champ.value = dejà.join(sep); }
  } else champ.value = t;
  champ.dispatchEvent(new Event('input', {bubbles: true}));
  if (c.position === 'celeste_case' && c.caseLune) {
    const cb = $(idc(s, {cle: c.caseLune}));
    if (cb) { cb.checked = !!x.lune; cb.dispatchEvent(new Event('change', {bubbles: true})); }
  }
  champ.focus({preventScroll: true});
}
function majChoix(){
  document.querySelectorAll('select.scan-choix').forEach(sel => {
    const s = sections.find(v => v.cle === sel.dataset.sec), c = s && s.champs.find(v => v.cle === sel.dataset.champ);
    if (c) remplirChoix(sel, c);
  });
  document.querySelectorAll('.departs').forEach(d => d.rendre());
  majGrilles();
}
function dateScan(iso){
  const d = new Date(iso); if (isNaN(d)) return '';
  return d.toLocaleDateString('fr-FR') + ' à ' + d.toLocaleTimeString('fr-FR', {hour: '2-digit', minute: '2-digit'});
}
function etatScan(t, txt){ const e = $('scan_etat'); e.className = 'sous' + (t ? ' ' + t : ''); e.textContent = txt; }
function bilanScan(){
  if (!scan.fait) { etatScan('', 'Aucun scan pour le moment.'); return; }
  const p = scan.celestes.filter(x => !x.lune).length, l = scan.celestes.length - p;
  etatScan('ok', 'Dernier scan : ' + dateScan(scan.date) + ' — ' + p + (p > 1 ? ' planètes' : ' planète') + ', ' + l + (l > 1 ? ' lunes.' : ' lune.'));
}
async function lancerScan(){
  const b = $('scan_go'); b.disabled = true; etatScan('', 'Scan en cours…');
  try {
    const rep = await fetch('/reglage/scan', {method: 'POST', headers: {'X-Bogam': '1'}});
    const j = await rep.json();
    if (!rep.ok) { const m = j.error || 'Erreur.'; etatScan('ko', '✕ ' + m.charAt(0).toUpperCase() + m.slice(1)); }
    else { scan = j; majChoix(); bilanScan(); }
  } catch (_) { etatScan('ko', '✕ Le service ne répond pas.'); }
  b.disabled = false;
}
async function chargerScan(){
  try { const r = await fetch('/reglage/scan'); if (r.ok) scan = await r.json(); } catch (_) {}
  if (!Array.isArray(scan.celestes)) scan.celestes = [];
  majChoix(); bilanScan();
}
$('scan_go').addEventListener('click', lancerScan);
const scanAide = $('scan_aide');
$('scan_titre').append(infobulle(scanAide.textContent, 'scan_infobulle', $('scan_t').textContent));
scanAide.remove();
function lire(){
  const v = {};
  sections.forEach(s => { v[s.cle] = {}; s.champs.forEach(c => {
    const i = $(idc(s, c));
    v[s.cle][c.cle] = c.type === 'booleen' ? i.checked : c.type === 'entier' ? (i.value === '' ? null : Number(i.value)) : i.value;
  }); });
  return v;
}

// ---------- construction ----------
function ordreRubriques(){
  const par = {}; sections.forEach(s => par[s.cle] = s);
  const vues = {}, res = [];
  PRES.familles.forEach(f => {
    const l = f.cles.filter(k => par[k]).map(k => { vues[k] = 1; return par[k]; });
    if (par.sommeil && l.includes(par.sommeil) && par.delais) { l.push(par.delais); vues.delais = 1; }
    if (l.length) res.push({titre: f.titre, sections: l});
  });
  const reste = sections.filter(s => !vues[s.cle]);
  if (reste.length) res.push({titre: 'Autres rubriques', sections: reste});
  return res;
}
function groupesDe(s){
  const info = PRES.rubriques[s.cle] || {consequences: '', groupes: []};
  const ranges = {}, res = [];
  info.groupes.forEach(g => {
    const cles = g.cles.filter(k => s.champs.some(c => c.cle === k && c.cle !== 'actif'));
    cles.forEach(k => ranges[k] = 1);
    if (cles.length) res.push({titre: g.titre, note: g.note, cles: cles});
  });
  const autres = s.champs.filter(c => c.cle !== 'actif' && !ranges[c.cle]).map(c => c.cle);
  if (autres.length) res.push({titre: 'Autres paramètres', cles: autres});
  return {info: info, groupes: res};
}
function ouvertDefaut(cle){ return ouverts[cle] === undefined ? Number(cle.split('/')[1]) < 2 : ouverts[cle]; }
// ---------- résumés des groupes repliés (calculés depuis les valeurs du formulaire) ----------
function fmtNb(n){ return Number(n).toLocaleString('fr-FR'); }
function pluriel(n, un, plus){ return fmtNb(n) + ' ' + (n > 1 ? plus : un); }
function courtLib(c){ const t = c.libelle.replace(/\s*\([^)]*\)/g, '').replace(/\s*:.*$/, ''); return t.length > 44 ? t.slice(0, 43) + '…' : t; }
function uniteDe(c){ const m = /\(([^)]*)\)/.exec(c.libelle), u = m ? m[1].split(',')[0].trim() : ''; return u === 'minutes' ? ' min' : u === 'secondes' ? ' s' : u === 'heures' ? ' h' : u === '%' ? ' %' : u === '°C' ? ' °C' : ''; }
const RESUME_CLE = {slots_libres: v => pluriel(Number(v), 'place libre', 'places libres'), duree: v => fmtNb(v) + ' h', carburant: v => fmtNb(v) + ' deutérium'};
function valeurDe(s, c){ const i = $(idc(s, c)); return !i ? null : c.type === 'booleen' ? i.checked : i.value; }
function resumeSemaine(txt, cle){
  let j = {}; try { j = JSON.parse(txt || '{}') || {}; } catch (_) {}
  const jours = semVide();
  SEM_JOURS.forEach(d => { if (Array.isArray(j[d[0]])) jours[d[0]] = j[d[0]].filter(p => p && /^\d\d:\d\d$/.test(p.start) && /^\d\d:\d\d$/.test(p.end)); });
  const cases = semCases(jours); let n = 0; cases.forEach(x => { n += x; });
  const min = n * SEM_PAS, h = Math.floor(min / 60), m = min % 60;
  const duree = h + ' h' + (m ? ' ' + semPad(m) : '') + ' par semaine';
  if (cle === 'sommeil') return n ? 'Éveillé ' + duree : 'Jamais éveillé';
  if (cle === 'banque') return n ? 'Flotte à quai ' + duree : 'Aucune plage : rien ne part';
  return n ? 'Expéditions ' + duree : 'Aucune plage : aucune expédition';
}
function resumeGroupe(s, G){
  const champs = G.cles.map(k => s.champs.find(c => c.cle === k)).filter(Boolean);
  const val = c => valeurDe(s, c), plein = c => { const v = String(val(c) === null ? '' : val(c)).trim(); return v !== ''; };
  if (s.cle === 'orion' && G.cles.includes('livraisons_jce')) {
    return champs.filter(c => {
      if (!val(c)) return false;
      if (c.cle.startsWith('combats_')) return true;
      return champs.some(r => r.cle.startsWith(c.cle + '_') && val(r));
    }).map(c => c.libelle).join(', ') || 'Aucun type autorisé';
  }
  const sem = champs.find(c => c.position === 'grille_semaine');
  if (sem) {
    const sw = champs.find(c => c.cle === 'planning_actif');
    if (sw && !val(sw)) return 'Pas de limite (interrupteur éteint)';
    return resumeSemaine(val(sem), s.cle);
  }
  if (champs.length && champs.every(c => c.cle.indexOf('vaisseau_') === 0)) {
    const n = champs.filter(c => plein(c) && String(val(c)).trim() !== '0').length;
    return n ? pluriel(n, 'type de vaisseau choisi', 'types de vaisseaux choisis') : 'Aucun vaisseau sélectionné';
  }
  if (champs.some(c => c.cle.indexOf('garder_') === 0 || c.cle.indexOf('cible_') === 0)) {
    const tp = champs.find(c => c.cle === 'toutes_planetes'), n = champs.filter(c => (c.cle.indexOf('garder_') === 0 || c.cle.indexOf('cible_') === 0) && plein(c)).length;
    return tp && val(tp) ? 'Toutes les planètes · ' + (n ? pluriel(n, 'type réglé', 'types réglés') : 'aucune case remplie') : 'Mode « toutes les planètes » éteint';
  }
  if (champs.length >= 3 && champs.every(c => c.type === 'entier' && c.min === 0)) {
    const n = champs.filter(c => Number(val(c)) > 0).length;
    return n ? n + ' sur ' + champs.length + ' réglés' : 'Aucun niveau réglé';
  }
  const parts = []; let nbOui = 0, nbBool = 0;
  const mn = champs.find(c => c.cle === 'intervalle_min'), mx = champs.find(c => c.cle === 'intervalle_max');
  champs.forEach(c => {
    if (c === mn || c === mx) { if (c === mn && mx) parts.push((s.cle === 'orion' ? 'Pause de ' : 'Contrôle toutes les ') + fmtDuree(val(mn), mn.duree || 'min') + ' à ' + fmtDuree(val(mx), mx.duree || 'min')); return; }
    const v = val(c);
    if (c.cle === 'arret_quai') {
      const [jour, heure] = v.split('T');
      parts.push(v ? jour.split('-').reverse().join('/') + ' à ' + heure + ' (serveur)' : 'Aucun arrêt programmé');
      return;
    }
    if (c.type === 'booleen') { nbBool++; if (v) nbOui++; return; }
    if (c.position === 'grille_vaisseaux') {
      let n = 0; try { n = Object.keys(JSON.parse(v || '{}') || {}).length; } catch (_) {}
      parts.push(n ? pluriel(n, 'planète choisie', 'planètes choisies') : 'Aucune planète choisie'); return;
    }
    if ((c.position === 'cases_departs' || c.position === 'cases_planetes')) {
      const n = String(v || '').split(/[;\n]/).filter(x => x.trim()).length;
      parts.push(n ? pluriel(n, 'départ choisi', 'départs choisis') : 'Aucun départ choisi'); return;
    }
    if (c.position === 'cases_lunes') {
      const n = String(v || '').split(/[;\n]/).filter(x => x.trim()).length;
      parts.push(n ? pluriel(n, 'lune choisie', 'lunes choisies') : 'Aucune lune choisie'); return;
    }
    if (c.type === 'texte') {
      const t = String(v || '').trim();
      if (!t) { if (c.position !== 'liste_planetes' && c.position !== 'liste_celestes') parts.push(courtLib(c) + ' : vide'); return; }
      const n = c.position === 'liste_planetes' || c.position === 'liste_celestes' ? t.split(/[,;\n]/).filter(x => x.trim()).length : 0;
      parts.push(courtLib(c) + ' : ' + (n > 1 ? n + ' éléments' : t.length > 20 ? 'renseigné' : t)); return;
    }
    if (RESUME_CLE[c.cle] && v !== '') { parts.push(RESUME_CLE[c.cle](v)); return; }
    if (c.duree) { parts.push(courtLib(c) + ' : ' + fmtDuree(v, c.duree)); return; }
    parts.push(courtLib(c) + ' : ' + (v === '' ? '—' : fmtNb(v)) + uniteDe(c));
  });
  if (champs.length > 5) return pluriel(champs.length, 'réglage', 'réglages') + (nbBool ? ' · ' + nbOui + ' sur ' + nbBool + (nbBool > 1 ? ' options activées' : ' option activée') : '');
  if (nbBool) parts.push(nbOui + ' sur ' + nbBool + (nbBool > 1 ? ' options activées' : ' option activée'));
  if (!parts.length) return 'Aucun réglage particulier';
  let txt = '', reste = 0;
  parts.forEach(t => { const nv = txt ? txt + ' · ' + t : t; if (txt && (nv.length > 70)) reste++; else txt = nv; });
  return txt + (reste ? ' · …' : '');
}

// ---------- sélecteur de types de vaisseaux : on choisit les types, puis on écrit les quantités ----------
// Les cases restent toutes dans la page (rien n'est supprimé) ; seules celles des types choisis sont vues.
// Un type qui a une quantité est toujours vu. Replier ou fermer la liste n'efface jamais une valeur ;
// « Retirer » remet explicitement la quantité à zéro (case vide).
function selecteurVaisseaux(s, G, items, dg){
  const boite = el('div', 'vaisseaux'), choisis = new Set();
  const etat = el('p', 'vaisseaux-etat'), msg = el('p', 'vaisseaux-etat'); msg.setAttribute('role', 'status'); msg.setAttribute('aria-live', 'polite');
  const liste = el('div', 'vaisseaux-liste'); liste.setAttribute('role', 'group'); liste.setAttribute('aria-label', 'Types de vaisseaux');
  const bouton = basculeur('Choisir les types de vaisseaux', liste, 'vs_' + s.cle + '_' + G.cles[0], '', 'lien');
  function maj(){
    items.forEach(it => {
      const k = it.c.cle, on = choisis.has(k);
      it.w.classList.toggle('hors-liste', !on); it.cb.checked = on; it.rt.hidden = !on;
    });
    etat.textContent = choisis.size ? pluriel(choisis.size, 'type de vaisseau choisi', 'types de vaisseaux choisis') + ' : écrivez le nombre envoyé dans chaque expédition.' : 'Aucun vaisseau sélectionné.';
  }
  items.forEach(it => {
    it.i = it.w.querySelector('input');
    if (it.i.value.trim() !== '') choisis.add(it.c.cle);
    it.rt = el('button', 'retirer', 'Retirer (quantité remise à 0)'); it.rt.type = 'button';
    it.rt.setAttribute('aria-label', 'Retirer ' + it.c.libelle + ' : sa quantité sera remise à zéro');
    it.rt.addEventListener('click', () => {
      const avait = it.i.value.trim() !== '';
      it.i.value = ''; it.i.dispatchEvent(new Event('input', {bubbles: true}));
      choisis.delete(it.c.cle); maj();
      msg.textContent = it.c.libelle + ' retiré' + (avait ? ' : sa quantité est remise à zéro (case vide).' : '.');
      bouton.focus();
    });
    it.i.after(it.rt);
    const l = el('label'); it.cb = el('input'); it.cb.type = 'checkbox'; it.cb.id = idc(s, it.c) + '_choix';
    l.append(it.cb, document.createTextNode(it.c.libelle));
    it.cb.addEventListener('change', () => {
      if (it.cb.checked) { choisis.add(it.c.cle); msg.textContent = ''; maj(); }
      else if (it.i.value.trim() !== '') { it.cb.checked = true; msg.textContent = 'Pour retirer « ' + it.c.libelle + ' », utilisez « Retirer » sous sa case : sa quantité (' + it.i.value.trim() + ') sera remise à zéro.'; }
      else { choisis.delete(it.c.cle); msg.textContent = ''; maj(); }
    });
    liste.append(l);
  });
  dg.reveler = cle => { if (items.some(it => it.c.cle === cle) && !choisis.has(cle)) { choisis.add(cle); maj(); } };
  maj(); boite.append(etat, bouton, liste, msg);
  return boite;
}

let horaires = {}, lectureHoraires = false;
function textePassage(h, maintenant){
  const deux = n => String(n).padStart(2, '0');
  function date(iso){
    const d = new Date(iso);
    return deux(d.getDate()) + '/' + deux(d.getMonth()+1) + ' à ' + deux(d.getHours()) + ':' + deux(d.getMinutes());
  }
  const dernier = h.dernier ? date(h.dernier) : '—';
  let prochain = h.enCours ? 'après le passage en cours' : 'en attente';
  const minutes = Math.ceil((Date.parse(h.prochain) - maintenant) / 60000);
  if (minutes > 0) prochain = date(h.prochain) + ' (dans ' + deux(Math.floor(minutes/60)) + 'h et ' + deux(minutes%60) + 'min)';
  return 'Dernier passage : ' + dernier + ' | Prochain passage : ' + prochain;
}
function afficherHoraires(){
  const zone = $('horaires_' + courante);
  if (!zone) return;
  const actif = $('rub_' + courante).querySelector('.interrupteur input').checked;
  if (!actif) { zone.textContent = "Le robot n'exécute pas cette tâche."; return; }
  if (!horaires) { zone.textContent = 'Horaires indisponibles'; return; }
  const maintenant = Date.now();
  zone.textContent = textePassage(horaires[courante] || {}, maintenant);
  if (courante === 'banque' && horaires.rapatriement) {
    zone.append(el('br'), 'Rapatriement · ' + textePassage(horaires.rapatriement, maintenant));
  }
}
async function actualiserHoraires(){
  if (document.hidden || lectureHoraires) return;
  lectureHoraires = true;
  try {
    const rep = await fetch('/reglage/horaires', {signal: AbortSignal.timeout(8000)});
    horaires = rep.ok ? await rep.json() : null;
  } catch (_) { horaires = null; }
  lectureHoraires = false;
  afficherHoraires();
}

function commandesPassage(s){
  const zone = el('div', 'passages'), statut = el('span');
  zone.id = 'passages_' + s.cle;
  statut.setAttribute('role', 'status');
  function ajouter(action, texte){
    const b = el('button', 'sec', texte);
    b.type = 'button';
    b.dataset.action = action;
    b.addEventListener('click', async () => {
      if (b.disabled || courante !== s.cle || modifs().parRub[s.cle]) return;
      b.disabled = true;
      b.setAttribute('aria-busy', 'true');
      statut.textContent = 'Demande en cours…';
      try {
        const rep = await fetch('/reglage/passage/' + encodeURIComponent(action), {method: 'POST', headers: {'X-Bogam': '1'}});
        if (rep.status === 202) statut.textContent = action === 'rapatriement' ? 'Contrôle du rapatriement demandé.' : action === 'banque' ? 'Contrôle de la banque demandé.' : 'Passage demandé.';
        else statut.textContent = (await rep.json()).error || 'Demande refusée.';
      } catch (_) {
        statut.textContent = 'Réponse indisponible. Vérifiez le journal avant de réessayer.';
      } finally {
        b.removeAttribute('aria-busy');
        zone.maj(modifs().parRub[s.cle]);
      }
    });
    zone.append(b);
  }
  if (s.cle === 'banque') {
    ajouter('banque', 'Contrôler la banque');
    ajouter('rapatriement', 'Contrôler le rapatriement');
  } else ajouter(s.cle, 'Lancer maintenant');
  zone.append(statut);
  zone.maj = modifie => {
    const v = base[s.cle];
    const raison = modifie ? 'Enregistrez les modifications avant le lancement.' : !v.actif ? 'Activez la tâche pour la lancer.' : '';
    if (raison || statut.dataset.raison) statut.textContent = raison;
    statut.dataset.raison = raison;
    zone.querySelectorAll('button').forEach(b => {
      const inactif = b.dataset.action === 'rapatriement' && !v.rapat_actif;
      b.disabled = !!raison || inactif || b.hasAttribute('aria-busy');
      b.title = raison || (inactif ? 'Rapatriement désactivé' : 'Un passage avec les réglages enregistrés');
    });
  };
  return zone;
}

// Les anciens champs gardent leurs clés sur disque et dans l’API.
function reunirSlots(d){
  const cible = d.sections.find(s => s.cle === 'slots');
  if (!cible) return;
  for (const s of d.sections) {
    if (s === cible) continue;
    s.champs = s.champs.filter(c => {
      if (!['max_slots', 'slots_libres', 'rapat_slots_libres'].includes(c.cle)) return true;
      const fonction = c.cle === 'rapat_slots_libres' ? 'rapatriement' : s.cle;
      const cle = c.cle === 'max_slots' ? fonction : 'reserve_' + fonction;
      cible.champs.push({...c, cle, source: [s.cle, c.cle]});
      d.valeurs.slots[cle] = d.valeurs[s.cle][c.cle];
      return false;
    });
  }
}
// Vue en minutes des durées existantes. Seuls les champs d’origine sont enregistrés.
function ajouterDelais(d){
  const delais = {cle:'delais', titre:'Délais', champs:[]};
  const valeurs = {};
  for (const s of d.sections) for (const c of s.champs) {
    if (!['intervalle_min','intervalle_max','intervalle'].includes(c.cle) || c.duree !== 'min') continue;
    const cle = s.cle + '_' + c.cle;
    const titre = {intervalle_min:'Minimum',intervalle_max:'Maximum',intervalle:'Délai fixe'}[c.cle];
    delais.champs.push({...c, cle, duree:null, source:[s.cle,c.cle], nom:s.titre, titre,
      libelle:s.titre + ' · ' + titre + ' en minutes'});
    valeurs[cle] = d.valeurs[s.cle][c.cle];
  }
  if (!delais.champs.length) return;
  d.sections.push(delais);
  d.valeurs.delais = valeurs;
}
function panneauDelais(p,s,valeurs){
  p.append(el('p','note','Délais en minutes. Bogam choisit une durée entre les deux bornes. Pour un rythme fixe, indiquez deux valeurs identiques. Une fin de chantier ou un retour de flotte peut modifier le prochain passage.'));
  const table = el('div','carte'), tete = el('div','slots-ligne slots-entete');
  tete.append(el('span','','Fonction'),el('span','','Minimum (min)'),el('span','','Maximum (min)'));
  table.append(tete);
  const lignes = new Map();
  for (const c of s.champs){
    const [origine,champCle] = c.source;
    if (!lignes.has(origine)){
      const ligne = el('div','slots-ligne');
      ligne.append(el('strong','',c.nom));
      lignes.set(origine,ligne);
      table.append(ligne);
    }
    const w = champ(s,c,valeurs[c.cle],false);
    w.dataset.titre = c.titre + ' (min)';
    const ligne = lignes.get(origine);
    ligne.append(w);
    if (champCle === 'intervalle') ligne.append(el('span','slots-partage','Délai fixe'));
  }
  const infos = el('div','carte delais-infos');
  for (const [titre,texte] of [
    ['Tâches automatiques','Expéditions, Banque et Rapatriement bancaire suivent les vols et les places disponibles. Pour Projet Orion, les bornes règlent la pause après trois scans sans mission compatible. Entre deux scans de la série, Bogam attend 5 à 20 secondes au hasard. Sommeil suit le planning hebdomadaire.'],
    ['Tâches manuelles','Vous lancez le scan des planètes, le relevé Empire et le classement Construire à la demande. Une fois lancé, un plan de construction se poursuit automatiquement. Le bouton « Lancer maintenant » permet aussi d’avancer un passage.']
  ]){
    const bloc = el('div');
    bloc.append(el('h2','',titre),el('p','',texte));
    infos.append(bloc);
  }
  p.append(table,infos);
  return p;
}
function relierDelais(){
  const s = sections.find(x => x.cle === 'delais');
  if (!s) return;
  for (const c of s.champs){
    const minutes = $(idc(s,c)), id = 'c_' + c.source.join('_'), duree = $(id);
    minutes.addEventListener('input', () => duree.regler(minutes.value));
    $('w_' + id).addEventListener('input', () => { minutes.value = duree.value; });
  }
}
function valeursAPI(v){
  delete v.delais;
  // Une page restée ouverte ne doit pas réactiver une banque arrêtée entre-temps.
  if (v.banque) for (const k of ['actif', 'arret_quai']) {
    if (v.banque[k] === base.banque[k]) delete v.banque[k];
  }
  const s = sections.find(s => s.cle === 'slots');
  if (s) for (const c of s.champs) if (c.source) {
    v[c.source[0]][c.source[1]] = v.slots[c.cle];
    delete v.slots[c.cle];
  }
  return v;
}
function panneauSlots(p, s, valeurs, info){
  p.append(el('p','note','Le plafond limite les vols simultanés, retours compris. La réserve indique combien de places cette fonction laisse libres sur le compte.'));
  p.append(el('p','note','Les attaques et découvertes exigent au moins 1 place. Pour Orion, 1 utilise toutes les places autorisées par le jeu et 0 suspend les départs. Ailleurs, 0 retire le plafond.'));
  const table = el('div','carte'), tete = el('div','slots-ligne slots-entete');
  tete.append(el('span','','Fonction'),el('span','','Plafond'),el('span','','À laisser libres'));
  table.append(tete);
  const parCle = new Map(s.champs.map(c => [c.cle,c]));
  const ordre = info.groupes[0].cles.flatMap(k => k === 'expeditions' ? [k,'decouverte','farm'] : [k]);
  for (const cle of ordre){
    const nom = ({farm:'Farm · attaques',decouverte:'Découvertes'})[cle] || parCle.get(cle).libelle;
    const ligne = el('div','slots-ligne');
    const libelle = el('strong','',nom);
    ligne.append(libelle);
    for (const [k,titre] of [[cle,'Plafond'],['reserve_'+cle,'À laisser libres']]){
      const c = parCle.get(k);
      if (!c) continue;
      c.libelle = nom + ' · ' + titre;
      const w = champ(s,c,valeurs[k],false);
      w.dataset.titre = titre;
      ligne.append(w);
    }
    if (cle === 'orion') ligne.append(el('span','slots-partage','1 = limite du jeu · 0 = pause'));
    if (cle === 'espionnage') ligne.append(el('span','slots-partage','Réserve commune avec les attaques'));
    table.append(ligne);
  }
  p.append(table, el('p','note',info.consequences));
  return p;
}
function panneau(s, d, fam){
  const on = !!d.valeurs[s.cle].actif, info = PRES.rubriques[s.cle] || {consequences: '', groupes: []};
  const flotte = fam === 'Flotte et ressources';
  const p = el('section', flotte ? 'rub-flotte' : ''); p.id = 'rub_' + s.cle; p.hidden = true; p.setAttribute('aria-labelledby', 'titre_' + s.cle);
  const tete = el('div', 'tete'), teteTxt = el('div');
  teteTxt.append(el('p', 'ariane', 'Réglages / ' + fam));
  const h = el('h1', '', s.titre); h.id = 'titre_' + s.cle; h.tabIndex = -1;
  const titre = el('div', 'titre-info'); titre.append(h);
  const explications = [info.intro, s.description, s.cle === 'slots' ? '' : info.consequences].filter(Boolean).join('\n\n');
  if (explications) titre.append(infobulle(explications, 'explication_' + s.cle, s.titre));
  teteTxt.append(titre);
  const teteTitre = el('div', 'tete-titre');
  teteTitre.append(icone(s.cle), teteTxt);
  tete.append(teteTitre);
  if (s.disponible) tete.append(commandesPassage(s));
  p.append(tete);
  if (s.cle === 'delais') return panneauDelais(p,s,d.valeurs.delais);
  if (s.cle === 'slots') return panneauSlots(p,s,d.valeurs.slots,info);
  // activation : l'état est écrit en toutes lettres, distinct de l'enregistrement
  const carteAct = el('div', 'carte activation' + (on ? ' allumee' : '')), g = el('div');
  const tt = el('b', '', on ? 'Tâche activée' : 'Tâche désactivée'); tt.id = 'sw_' + s.cle;
  const st = el('span', 'sous'); st.id = 'horaires_' + s.cle;
  g.append(tt, st);
  const lab = el('label', 'interrupteur'), sw = el('input'); sw.type = 'checkbox'; sw.id = idc(s, {cle: 'actif'}); sw.checked = on; sw.setAttribute('role', 'switch'); sw.setAttribute('aria-label', 'Activer la tâche ' + s.titre);
  sw.addEventListener('change', () => {
    carteAct.classList.toggle('allumee', sw.checked);
    tt.textContent = sw.checked ? 'Tâche activée' : 'Tâche désactivée';
    afficherHoraires();
    majEtats();
  });
  lab.append(sw);
  carteAct.append(g, lab); p.append(carteAct);
  if (!s.disponible) p.append(el('div', 'carte bientot', "Pas encore disponible : l'interrupteur est enregistré, mais le robot n'exécute pas encore cette tâche."));
  const gr = groupesDe(s);
  // le scan des planètes se place ici quand la rubrique choisit des planètes (voir placerScan)
  if (s.champs.some(c => c.position && c.position !== 'grille_semaine')) { const z = el('div'); z.id = 'scanp_' + s.cle; p.append(z); }
  gr.groupes.forEach((G, n) => {
    const cle = s.cle + '/' + n;
    const dg = el('details', 'groupe'); dg.dataset.cle = cle;
    dg.open = ouvertDefaut(cle);
    const sm = el('summary'), rs = el('span', 'resume');
    sm.addEventListener('click', () => setTimeout(() => { ouverts[cle] = dg.open; }, 0));
    const titreG = el('span', 'titre-g titre-info');
    titreG.append(el('span', 'titre-g-texte', G.titre));
    if (G.note) titreG.append(infobulle(G.note, 'note_' + s.cle + '_' + n, G.titre));
    sm.append(titreG, rs); dg.append(sm);
    dg.maj = () => { rs.textContent = resumeGroupe(s, G); };
    const corps = el('div', 'corps');
    const z = el('div', 'champs'), faits = [];
    G.cles.forEach(k => { const c = s.champs.find(x => x.cle === k); const w = champ(s, c, d.valeurs[s.cle][k], flotte); groupeDe[s.cle + '/' + k] = dg; faits.push({c: c, w: w}); });
    if (faits.length && faits.every(f => f.c.cle.indexOf('vaisseau_') === 0 && f.c.type !== 'booleen')) corps.append(selecteurVaisseaux(s, G, faits, dg));
    if (s.cle === 'orion' && G.cles.includes('livraisons_jce')) {
      for (const cle of ['livraisons_jce','livraisons_jcj']) {
        const ligne = el('div', 'orion-livraison');
        ligne.setAttribute('role','group');
        ligne.setAttribute('aria-label', faits.find(f => f.c.cle === cle).c.libelle);
        faits.filter(f => f.c.cle === cle || f.c.cle.startsWith(cle + '_')).forEach(f => ligne.append(f.w));
        z.append(ligne);
      }
    }
    faits.forEach(f => { if (!f.w.parentNode) z.append(f.w); });
    corps.append(z); dg.append(corps); p.append(dg);
  });
  return p;
}
function dessiner(d){
  reunirSlots(d);
  ajouterDelais(d);
  sections = d.sections; base = d.valeurs;
  for (const k in groupeDe) delete groupeDe[k];
  const lat = $('rubriques'); lat.textContent = '';
  const ch = $('choix'); ch.textContent = '';
  $('scan_garde').append($('scan_carte'));
  const ct = $('contenu'); ct.textContent = '';
  ordreRubriques().forEach(f => {
    const bloc = el('div', 'famille'); bloc.append(el('h3', '', f.titre));
    const ul = el('ul'); const og = el('optgroup'); og.label = f.titre;
    f.sections.forEach(s => {
      const li = el('li'), b = el('button', 'rub-lien'); b.type = 'button'; b.id = 'lien_' + s.cle;
      const t = el('span', '', s.titre); t.className = 'nom';
      const e = el('span', 'etat'); e.id = 'etat_' + s.cle;
      b.append(icone(s.cle), t, e); b.addEventListener('click', () => aller(s.cle, true)); li.append(b); ul.append(li);
      const o = el('option', '', s.titre); o.value = s.cle; o.id = 'opt_' + s.cle; og.append(o);
      ct.append(panneau(s, d, f.titre));
    });
    bloc.append(ul); lat.append(bloc); ch.append(og);
  });
  relierDelais();
  const dep = decodeURIComponent((location.hash || '').slice(1));
  if (!courante || !sections.some(s => s.cle === courante)) courante = sections.some(s => s.cle === dep) ? dep : (sections[0] ? sections[0].cle : '');
  majEtats(); appliquer(); aller(courante, false);
  actualiserHoraires();
}

// ---------- états, modifications ----------
function modifs(){
  const v = lire(), res = {total: 0, parRub: {}};
  sections.forEach(s => s.champs.forEach(c => {
    if (v[s.cle][c.cle] === base[s.cle][c.cle]) return;
    if (s.cle !== 'delais') res.total++;
    res.parRub[s.cle] = (res.parRub[s.cle] || 0) + 1;
    if (s.cle === 'slots') {
      const origine = c.source ? c.source[0] : ({espionnage:'farm',rapatriement:'banque'})[c.cle] || c.cle;
      res.parRub[origine] = (res.parRub[origine] || 0) + 1;
    }
  }));
  return res;
}
function majEtats(){
  majGrilles();
  document.querySelectorAll('.champ.semaine').forEach(x => { if (x.recaler) x.recaler(); });
  document.querySelectorAll('details.groupe').forEach(g => { if (g.maj) g.maj(); });
  const m = modifs();
  sections.forEach(s => {
    const e = $('etat_' + s.cle), n = m.parRub[s.cle] || 0;
    if (s.cle === 'slots' || s.cle === 'delais') {
      e.textContent = n ? 'Modifié' : '';
      e.className = n ? 'etat mod' : 'etat';
      $('opt_' + s.cle).textContent = s.titre + (n ? ' (modifié)' : '');
      return;
    }
    const on = $(idc(s, {cle: 'actif'})).checked;
    const commandes = $('passages_' + s.cle);
    if (commandes) commandes.maj(n);
    e.textContent = (on ? 'Actif' : 'Désactivé') + (n ? ' · modifié' : '');
    e.className = 'etat' + (on ? ' on' : '') + (n ? ' mod' : ''); e.title = on ? 'Tâche activée' : 'Tâche désactivée';
    const o = $('opt_' + s.cle); o.textContent = s.titre + ' (' + (on ? 'actif' : 'désactivé') + (n ? ', modifié' : '') + ')';
  });
  if (!envoi) message(m.total ? 'mod' : 'aucune', m.total ? '● ' + m.total + (m.total > 1 ? ' modifications non enregistrées' : ' modification non enregistrée') : 'Aucune modification');
  return m;
}
function message(t, txt, detail){
  const e = $('etat'); e.dataset.t = t; e.className = t === 'aucune' ? '' : t; e.textContent = '';
  e.append(el('b', '', txt)); if (detail) e.append(document.createTextNode(detail));
}

// ---------- navigation ----------
function placerScan(cle){ const z = $('scanp_' + cle); (z || $('scan_garde')).append($('scan_carte')); }
function aller(cle, focus){
  document.querySelectorAll('.info-bulle:popover-open').forEach(a => a.hidePopover());
  courante = cle; placerScan(cle);
  sections.forEach(s => {
    $('rub_' + s.cle).hidden = s.cle !== cle;
    const l = $('lien_' + s.cle); if (s.cle === cle) l.setAttribute('aria-current', 'page'); else l.removeAttribute('aria-current');
  });
  $('choix').value = cle;
  afficherHoraires();
  try { history.replaceState(null, '', '#' + cle); } catch (_) {}
  if (focus) { const h = $('titre_' + cle); window.scrollTo(0, 0); h.focus({preventScroll: true}); }
}

// ---------- recherche ----------
function appliquer(){
  const q = norm(requete.trim());
  let champsTrouves = 0, rubTrouvees = 0, premiere = '';
  sections.forEach(s => {
    const titreOk = q && norm(s.titre).includes(q);
    let nb = 0;
    s.champs.forEach(c => {
      const w = $('w_' + idc(s, c)); if (!w) return;
      const ok = !q || titreOk || norm(c.libelle).includes(q);
      w.hidden = !ok; w.classList.toggle('trouve', !!q && norm(c.libelle).includes(q));
      if (ok && q) nb++;
    });
    document.querySelectorAll('#rub_' + s.cle + ' details.groupe').forEach(g => {
      const vis = g.querySelectorAll('.champ:not([hidden])').length > 0;
      g.hidden = !vis;
      if (q && vis) { g.open = true; }
      else if (!q) g.open = ouvertDefaut(g.dataset.cle);
    });
    if (s.cle === 'slots' || s.cle === 'delais') document.querySelectorAll('#rub_' + s.cle + ' .slots-ligne:not(.slots-entete)').forEach(l => {
      l.hidden = !l.querySelector('.champ:not([hidden])');
      if (!l.hidden) l.querySelectorAll('.champ').forEach(w => w.hidden = false);
    });
    const garde = !q || nb > 0 || titreOk;
    $('lien_' + s.cle).parentNode.hidden = !garde; $('opt_' + s.cle).hidden = !garde; $('opt_' + s.cle).disabled = !garde;
    if (q && garde) { rubTrouvees++; champsTrouves += nb; if (!premiere) premiere = s.cle; }
  });
  document.querySelectorAll('.famille').forEach(f => { f.hidden = !f.querySelector('li:not([hidden])'); });
  const txt = !q ? '' : champsTrouves ? champsTrouves + (champsTrouves > 1 ? ' réglages trouvés' : ' réglage trouvé') + ' dans ' + rubTrouvees + (rubTrouvees > 1 ? ' rubriques.' : ' rubrique.') : (rubTrouvees ? rubTrouvees + ' rubrique(s) trouvée(s).' : 'Aucun réglage trouvé.');
  $('bilan').textContent = txt; $('bilanm').textContent = txt;
  if (q && premiere && $('lien_' + courante).parentNode.hidden) aller(premiere, false);
}
function chercher(v){ requete = v; if ($('q').value !== v) $('q').value = v; if ($('qm').value !== v) $('qm').value = v; appliquer(); }
$('q').addEventListener('input', e => chercher(e.target.value));
$('qm').addEventListener('input', e => chercher(e.target.value));
$('choix').addEventListener('change', e => aller(e.target.value, false));
window.addEventListener('hashchange', () => { const k = decodeURIComponent(location.hash.slice(1)); if (k !== courante && sections.some(x => x.cle === k)) aller(k, false); });

// ---------- enregistrement et erreurs ----------
function effacerErreurs(){
  document.querySelectorAll('.champ.invalide').forEach(w => {
    w.classList.remove('invalide');
    w.querySelectorAll('input').forEach(i => i.removeAttribute('aria-invalid'));
    const e = w.querySelector('.err'); e.hidden = true; e.textContent = '';
  });
}
function valider(v){
  const ordre = sections.filter(s => s.cle === courante).concat(sections.filter(s => s.cle !== courante));
  for (const s of ordre) for (const c of s.champs) {
    const x = v[s.cle][c.cle]; let m = '';
    if (c.type === 'entier') {
      if (x === null || Number.isNaN(x) || !Number.isInteger(x)) m = c.duree ? 'durée attendue (nombres entiers positifs)' : 'nombre entier attendu';
      else if (c.min !== undefined && x < c.min) m = 'au moins ' + (c.duree ? fmtDuree(c.min, c.duree) : c.min);
      else if (c.max !== undefined && x > c.max) m = 'au plus ' + (c.duree ? fmtDuree(c.max, c.duree) : c.max);
      else if ((c.source?.[1] || c.cle) === 'intervalle_max' && x < v[s.cle][c.cle.slice(0,-3) + 'min'])
        m = 'le maximum doit être supérieur ou égal au minimum';
    } else if (c.type === 'heure') {
      if (!/^([01][0-9]|2[0-3]):[0-5][0-9]$/.test(x)) m = 'heure attendue au format HH:MM (par exemple 23:15)';
    } else if (c.type === 'texte') {
      const max = c.longMax || 500; if ([...x].length > max) m = max + ' caractères au plus';
      const hi = c.position === 'grille_semaine' ? $(idc(s, c)) : null;
      if (!m && hi && hi.erreurs && hi.erreurs().length) m = hi.erreurs()[0];
    }
    if (m) return {s: s, c: c, msg: s.titre + ' : « ' + c.libelle + ' » : ' + m, court: m};
  }
  return null;
}
function localiser(msg){
  for (const s of sections) if (msg.indexOf(s.titre + ' : ') === 0) {
    const m = /« ([^»]*) »/.exec(msg.slice(s.titre.length + 3));
    const c = m ? s.champs.find(x => x.libelle === m[1]) : null;
    return {s: s, c: c, msg: msg, court: m ? msg.slice(msg.indexOf('»') + 4) : msg};
  }
  return {s: null, c: null, msg: msg, court: msg};
}
function montrerErreur(r){
  message('ko', '✕ Erreur', ' : ' + r.msg);
  if (!r.s) return;
  chercher(''); aller(r.s.cle, false);
  if (!r.c) return;
  const g = groupeDe[r.s.cle + '/' + r.c.cle]; if (g) { g.open = true; ouverts[g.dataset.cle] = true; if (g.reveler) g.reveler(r.c.cle); }
  const w = $('w_' + idc(r.s, r.c)), i = $(idc(r.s, r.c)), e = $(idc(r.s, r.c) + '_err');
  w.classList.add('invalide');
  const vis = w.querySelectorAll('input:not([type=hidden])');
  if (vis.length) vis.forEach(x => x.setAttribute('aria-invalid', 'true'));
  else i.setAttribute('aria-invalid', 'true');
  e.hidden = false; e.textContent = '✕ ' + r.court;
  w.scrollIntoView({block: 'center'}); (vis[0] || i).focus({preventScroll: true});
}
async function enregistrer(){
  effacerErreurs();
  const v = lire(), r = valider(v);
  if (r) { montrerErreur(r); return; }
  envoi = true; $('go').disabled = true; message('envoi', '… Enregistrement en cours');
  try {
    const rep = await fetch('/reglage/api', {method: 'POST', headers: {'Content-Type': 'application/json', 'X-Bogam': '1'}, body: JSON.stringify({valeurs: valeursAPI(v)})});
    const j = await rep.json();
    envoi = false;
    if (!rep.ok) montrerErreur(localiser(j.error || 'Erreur.'));
    else { dessiner(j); message('ok', '✓ Réglages enregistrés.'); }
  } catch (_) { envoi = false; message('ko', '✕ Erreur', ' : le service ne répond pas. Vos saisies sont conservées.'); }
  $('go').disabled = false;
}
async function charger(){
  await chargerScan();
  try { dessiner(await (await fetch('/reglage/api')).json()); }
  catch (_) { message('ko', '✕ Erreur', ' : le service ne répond pas.'); }
}
$('contenu').addEventListener('input', () => { effacerErreurs(); majEtats(); });
$('contenu').addEventListener('change', () => { majEtats(); });
$('go').addEventListener('click', enregistrer);
window.addEventListener('beforeunload', e => { if (sections.length && modifs().total) { e.preventDefault(); e.returnValue = ''; } });
document.addEventListener('visibilitychange', actualiserHoraires);
setInterval(actualiserHoraires, 10000);
charger();
</script>
</body>
</html>`
