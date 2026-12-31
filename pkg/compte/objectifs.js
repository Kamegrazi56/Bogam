
const afficherDepenses = (() => {
 const ouvrir=$('ouvrirObjectifs'), panneau=$('objectifs'), grille=$('grillePlanetes');
 const liste=$('listeObjectifs'), titre=$('etatDepenses'), detail=$('detailDepenses');
 const fmt=n=>n.toLocaleString('fr-FR');
 const quantite=(n,mot,pluriel=mot+'s')=>fmt(n)+' '+(n===1?mot:pluriel);
 const objectifs=p=>p.objectifs||[];
 const financable=p=>objectifs(p).some(o=>o.financable);
 let choix, dernier, donnees, fiche;
 function deplier(oui){
  panneau.hidden=!oui;
  ouvrir.setAttribute('aria-expanded',String(oui));
  ouvrir.textContent=oui?'Réduire':'Voir les planètes';
 }
 ouvrir.onclick=()=>deplier(panneau.hidden);

 function ligne(o){
  const row=element('div',''), entete=element('div','');
  row.className='objectif';
  entete.className='ligne';
  const reste=o.cible-o.acquis;
  const nom=o.nom.charAt(0).toUpperCase()+o.nom.slice(1);
  entete.append(element('strong',(o.lune?'Lune · ':'')+nom),
   element('b',o.niveau?quantite(reste,'niveau','niveaux'):fmt(reste)+' à lancer'));
  let progression=o.niveau?'Niveau '+fmt(o.acquis)+' → '+fmt(o.cible):fmt(o.acquis)+' sur '+fmt(o.cible);
  if(o.file) progression+=' · dont '+fmt(o.file)+' en production';
  const info=element('small',o.source+' · '+progression);
  let raison=o.motif || (o.financable?(o.niveau?'Niveau '+fmt(o.acquis+1)+' finançable':'Lot finançable'):'Coût à vérifier au prochain contrôle');
  const etat=element('div',raison.replace(/[0-9]{4,}/g,n=>fmt(Number(n))));
  etat.className=o.financable?'ok':'att';
  row.append(entete,info,etat);
  return row;
 }

 function selection(p){
  const change=choix!==p.id;
  choix=p.id;
  for(const bouton of grille.children) bouton.setAttribute('aria-pressed',String(bouton.dataset.id===String(choix)));
  const version=JSON.stringify([p,donnees.incomplet]);
  if(fiche===version)return;
  fiche=version;
  $('nomPlanete').textContent=p.nom;
  $('coordPlanete').textContent=p.coord;
  const position=change?0:liste.scrollTop;
  const lignes=objectifs(p).map(ligne);
  if(!lignes.length) lignes.push(element('p',donnees.incomplet?.length?'Contrôles incomplets. Aucun objectif confirmé pour le moment.':'Aucun objectif en attente sur cette planète.'));
  liste.replaceChildren(...lignes);
  liste.scrollTop=position;
 }

 return d=>{
  const version=JSON.stringify(d);
  if(dernier===version)return;
  dernier=version;
  donnees=d||{};
  const planetes=d?.planetes||[], controles=d?.incomplet||[], attentes=d?.attente||[];
  const concernees=planetes.filter(p=>objectifs(p).length);
  const total=concernees.reduce((n,p)=>n+objectifs(p).length,0);
  const pretes=concernees.filter(financable).length;
  const infos=[];
  if(total){
   titre.textContent=quantite(total,'objectif')+' sur '+quantite(concernees.length,'planète');
   titre.className=pretes?'ok':'att';
   infos.push(pretes?'Lancement finançable sur '+quantite(pretes,'planète'):'Aucun lancement finançable confirmé');
  }else if(attentes.length){
   titre.textContent='Dépenses en attente';
   titre.className='ok';
   infos.push(attentes.join(', '));
  }else if(!d || controles.length){
   titre.textContent='Dépenses à vérifier';
   titre.className='';
  }else{
   titre.textContent='Aucune dépense de construction ou de recherche en attente';
   titre.className='att';
   infos.push(d.banque?'Les ressources peuvent s’accumuler en banque.':'La banque est désactivée.');
  }
  if(controles.length) infos.push('Contrôles à compléter pour '+controles.join(', '));
  if(d?.marchand && d.marchand!=='aucun achat en attente') infos.push('Import/Export · '+d.marchand);
  detail.textContent=infos.join(' · ');
  ouvrir.hidden=!planetes.length;
  if(!planetes.length){deplier(false);choix=fiche=undefined;return}
  $('mesPlanetes').textContent=planetes.length===1?'Ma planète':'Mes '+quantite(planetes.length,'planète');
  $('notesObjectifs').textContent='Commandes payées déduites · Stock évalué par objectif aux derniers contrôles.'+(d.marchand?' Import/Export · '+d.marchand+'.':'');
  const focus=grille.contains(document.activeElement)?document.activeElement.dataset.id:null;
  grille.replaceChildren(...planetes.map(p=>{
   const bouton=element('button',''), n=objectifs(p).length;
   bouton.type='button';
   bouton.dataset.id=p.id;
   bouton.title=p.nom+' '+p.coord;
   bouton.setAttribute('aria-controls','fichePlanete');
   const statut=financable(p)?'Finançable':n?'En attente':controles.length?'À vérifier':'Aucun objectif';
   const nombre=element('b',!n&&controles.length?'?':fmt(n));
   nombre.className=financable(p)?'ok':n?'att':'';
   bouton.setAttribute('aria-label',bouton.title+' · '+quantite(n,'objectif')+' · '+statut);
   bouton.onclick=()=>selection(p);
   bouton.append(element('span',p.nom),nombre);
   return bouton;
  }));
  selection(planetes.find(p=>p.id===choix)||concernees.find(financable)||concernees[0]||planetes[0]);
  if(focus) Array.from(grille.children).find(b=>b.dataset.id===focus)?.focus({preventScroll:true});
 };
})();
