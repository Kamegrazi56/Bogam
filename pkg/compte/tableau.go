package compte

import (
	_ "embed"

	"github.com/alaingilbert/ogame/pkg/habillage"
)

//go:embed gains.html
var gainsHTML string

//go:embed gains.css
var gainsCSS string

//go:embed gains.js
var gainsJS string

//go:embed objectifs.css
var objectifsCSS string

//go:embed objectifs.js
var objectifsJS string

var stylesTableau = gainsCSS + objectifsCSS + `
 .ligne,.bloc h2,.entete{display:flex;align-items:center;justify-content:space-between;gap:12px;flex-wrap:wrap}
 .entete{margin-bottom:20px}
 .entete h1{margin:0;margin-right:auto}
 #gerer:not([hidden]){display:flex;align-items:center;gap:8px}
 #gestion{margin:0 auto 20px;max-width:560px}
 #gestion h2{margin-top:0}
 #tableau{overflow-wrap:anywhere}
 #tableau small,#tableau time,#univers,#actualise{color:var(--doux);font-size:var(--t-meta)}
 .trajet{background:linear-gradient(100deg,var(--bleu-fond),var(--carte) 70%);border-color:var(--bord-actif)}
 .trajet h2{max-width:none;margin:6px 0 0}
 .trajet span,#frise li:first-child small{color:var(--clair)}
 #frise{display:grid;grid-template-columns:repeat(4,1fr);padding:0;margin:24px 0 0;list-style:none}
 #frise li{position:relative;border-top:2px solid var(--bord-fort);padding:14px 14px 0 0}
 #frise li:before{content:"";position:absolute;top:-8px;left:0;width:10px;height:10px;border-radius:50%;border:2px solid var(--doux);background:var(--carte)}
 #frise li:first-child:before{background:var(--clair);border-color:var(--clair);box-shadow:0 0 0 5px var(--bleu-fond)}
 #frise small{display:block}
 .grille{display:grid;grid-template-columns:minmax(0,1.55fr) minmax(0,1fr);gap:20px;margin-top:20px}
 .bloc{padding:0;overflow:hidden}
 .bloc h2{max-width:none;margin:0;padding:16px 20px;background:var(--carte2);font-size:var(--t-h3)}
 .bloc a{font:500 var(--t-meta) var(--police);letter-spacing:normal}
 .bloc p,.contenu{margin:0;padding:18px 20px}
 #actions{list-style:none;margin:0;padding:0 20px}
 #actions li{display:flex;align-items:center;gap:12px;padding:14px 0;border-top:1px solid var(--bord)}
 #actions time{flex:none;white-space:nowrap}
 #actions svg{flex:none;color:var(--clair)}
 #actions .alerte svg{color:var(--ambre)}
 #actions span,#message{display:-webkit-box;-webkit-line-clamp:3;-webkit-box-orient:vertical;overflow:hidden;overflow-wrap:anywhere}
 #alerte{margin-bottom:20px}
 #alerte.attention{border-color:var(--ambre-bord)}
 #alerte.attention h2{color:var(--ambre);background:var(--ambre-fond)}
 #message{margin-bottom:10px}
 #nombre{font:700 var(--t-h2) var(--police-titre)}
 #barres{display:flex;gap:4px;margin:10px 0 20px}
 #barres i{height:7px;flex:1;background:var(--bord)}
 #barres .active{background:var(--clair)}
 #sommeil{margin-top:6px}
 #actualise{margin-top:16px;text-align:right}
 @media(max-width:850px){.grille{grid-template-columns:1fr}}
 @media(max-width:620px){
 .entete h1{width:100%}
 #frise{display:block;margin-left:6px}
 #frise li{border:0;border-left:2px solid var(--bord-fort);padding:0 0 10px 20px}
 #frise li:before{top:4px;left:-8px}
 #actions li{gap:8px;font-size:15px}
 }
`

var tableauHTML = `
<div class="entete"><h1>Tableau de bord</h1><span id="univers"></span>
<button id="gerer" hidden aria-expanded="false" aria-controls="gestion">` + habillage.Icone("nav-compte", 20) + ` Gérer le compte</button></div>
<div id="tableau" hidden>
 <section class="panneau trajet">
  <div class="ligne"><span>État du bot</span><small>Contrôles estimés · heure locale</small></div>
  <h2 id="courant"></h2><ol id="frise"></ol>
 </section>
 <section class="panneau" id="depenses" aria-label="Dépenses en attente">
  <div class="ligne">
   <div role="status"><strong id="etatDepenses"></strong><small id="detailDepenses"></small></div>
   <button type="button" id="ouvrirObjectifs" aria-expanded="false" aria-controls="objectifs" hidden>Voir les planètes</button>
  </div>
  <div id="objectifs" hidden>
   <div class="vueObjectifs">
    <div>
     <div class="ligne"><h3 id="mesPlanetes"></h3><small>Nombre d’objectifs</small></div>
     <div id="grillePlanetes" role="group" aria-labelledby="mesPlanetes"></div>
     <div class="legendeObjectifs"><div class="ok">Finançable</div><div class="att">En attente</div><div>Aucun objectif</div></div>
    </div>
    <div id="fichePlanete">
     <div class="ligne"><h3 id="nomPlanete"></h3><small id="coordPlanete"></small></div>
     <div id="listeObjectifs" role="region" aria-labelledby="nomPlanete" tabindex="0"></div>
    </div>
   </div>
   <small id="notesObjectifs"></small>
  </div>
 </section>
` + gainsHTML + `
 <div class="grille">
  <section class="panneau bloc"><h2>Activité récente <a href="/journal">Ouvrir le journal ›</a></h2>
   <ul id="actions"></ul>
  </section>
  <div>
   <section id="alerte" class="panneau bloc"><h2>À surveiller</h2>
    <div class="contenu"><div id="message"></div><a href="/journal">Consulter le journal ›</a></div>
   </section>
   <section class="panneau bloc"><h2>Automatisations <a href="/reglage">Réglage ›</a></h2>
    <div class="contenu"><div class="ligne">Activées <strong id="nombre"></strong></div>
    <div id="barres" aria-hidden="true"></div>
    Sommeil <small>(heure du serveur)</small><div id="sommeil"></div></div>
   </section>
  </div>
 </div>
</div>
<template id="expeditionIcone">` + habillage.Icone("reg-expeditions", 22) + `</template>
<template id="batimentIcone">` + habillage.Icone("reg-batiments", 22) + `</template>
<template id="rechercheIcone">` + habillage.Icone("reg-recherches", 22) + `</template>
<template id="banqueIcone">` + habillage.Icone("reg-banque", 22) + `</template>
<template id="journalIcone">` + habillage.Icone("nav-journal", 22) + `</template>
<template id="alerteIcone">` + habillage.Icone("ui-alerte", 22) + `</template>
<div role="status" id="actualise">Chargement…</div>
`

var scriptTableau = gainsJS + objectifsJS + `
function gestion(ouvrir){
 $('gestion').hidden=!ouvrir;
 $('gerer').setAttribute('aria-expanded',String(ouvrir));
 $('tableau').hidden=ouvrir || !bilanDisponible;
}
let bilanDisponible=false;
$('gerer').onclick=()=>gestion($('gestion').hidden);
function element(tag,texte){
 const e=document.createElement(tag); e.textContent=texte; return e;
}
function heure(date){
 return new Date(date).toLocaleTimeString('fr-FR',{hour:'2-digit',minute:'2-digit'});
}
function bilan(b){
 afficherDepenses(b.depenses);
 afficherGains(b.gains,b.modeles);
 const cours=(b.enCours||[]).join(', ');
 const etat=b.pause?'Bot en pause':b.dort?'Bot endormi':!b.actives?'Aucune automatisation activée':'En attente du prochain contrôle';
 $('courant').textContent=cours?'Contrôle en cours · '+cours:etat;
 const frise=$('frise');
 frise.replaceChildren();
 function etape(quand,quoi){
  const li=element('li',''); li.append(element('small',quand),quoi); frise.append(li);
 }
 etape('Maintenant',cours || (b.pause?'Pause':b.dort?'Sommeil':'En attente'));
 for(const t of b.suite||[]){
  const d=new Date(t.date);
  const jour=d.toDateString()===new Date().toDateString()?'':d.toLocaleDateString('fr-FR',{day:'numeric',month:'short'})+' ';
  etape('Vers '+jour+heure(d),t.nom);
 }
 if(!b.suite?.length) etape('Suite','Aucun horaire disponible');
 $('nombre').textContent=b.actives+' sur '+b.total;
 $('barres').replaceChildren();
 for(let i=0;i<b.total;i++){
  const barre=element('i',''); if(i<b.actives) barre.className='active'; $('barres').append(barre);
 }
 $('sommeil').textContent=b.sommeil;
 const lignes=b.activite.filter(l=>! /^(TRAC|DEBU) /.test(l.texte));
 const alerte=l=>/^(WARN|ERRO|CRIT) |\berreur\b|impossible|illisible|insuffisant|échec|refusé/i.test(l.texte);
 const texte=l=>l.texte.replace(/^(INFO |PRIN )?(\d{4}\/\d\d\/\d\d \d\d:\d\d:\d\d )?/,'');
 $('actions').replaceChildren();
 for(const l of lignes.slice(0,5)){
  const li=element('li','');
  const msg=texte(l);
  let icone='journalIcone';
  if(alerte(l)){icone='alerteIcone';li.className='alerte';}
  else if(/expédition/i.test(msg)) icone='expeditionIcone';
  else if(/bâtiment/i.test(msg)) icone='batimentIcone';
  else if(/recherche/i.test(msg)) icone='rechercheIcone';
  else if(/banque/i.test(msg)) icone='banqueIcone';
  li.append(element('time',heure(l.heure)),$(icone).content.cloneNode(true),element('span',msg));
  $('actions').append(li);
 }
 if(!lignes.length) $('actions').append(element('li','Aucune activité récente.'));
 const avertissement=lignes.find(alerte);
 $('alerte').classList.toggle('attention',!!avertissement);
 $('message').textContent=avertissement?heure(avertissement.heure)+' · '+texte(avertissement):'Aucune alerte dans les 30 dernières lignes.';
 $('actualise').textContent='Dernière actualisation à '+heure(new Date());
 bilanDisponible=true;
 $('tableau').hidden=!$('gestion').hidden;
}
`
