// Les dates représentent des jours civils du serveur, sans conversion de fuseau.
const afficherGains = (() => {
 const panel = $('gains'), nav = panel.querySelector('nav');
 const get = id => $('gain-'+id);
 const types = [...get('types').children];
 const date = (d,n=0) => new Date(d.getFullYear(), d.getMonth(), d.getDate()+n,12);
 const key = d => [d.getFullYear(),d.getMonth()+1,d.getDate()].map(x=>String(x).padStart(2,'0')).join('-');
 const label = (d,opts) => d.toLocaleDateString('fr-FR',opts);
 const fmt = n => n.toLocaleString('fr-FR');
 const compact = new Intl.NumberFormat('fr-FR',{notation:'compact',maximumFractionDigits:1});
 let now, end, selected, days, models, previous;
 let monthly=false, kind=0;

 function draw(){
  const first = monthly ? new Date(end.getFullYear(),end.getMonth(),1,12) : date(end,-6);
  const last = monthly ? new Date(end.getFullYear(),end.getMonth()+1,0,12) : end;
  const dates=[];
  for(let d=first;d<=last;d=date(d,1)) dates.push(d);
  const fields = [
   [['metal','Métal','var(--res-metal)'],['crystal','Cristal','var(--res-cristal)'],['deuterium','Deutérium','var(--res-deuterium)']],
   models.map(m=>[m.ID,m.Nom]),
   [['darkmatter','Antimatière','var(--violet)']]
  ][kind];
  const values = d => d<=now ? days[key(d)] : null;
  const sum = (list,source,keys) => list.reduce((total,d)=>{
   const gains=values(d)?.[source];
   return total+keys.reduce((n,[k])=>n+(gains?.[k]||0),0);
  },0);
  const totals=dates.map(d=>[sum([d],0,fields),sum([d],1,fields)]);
  const max=Math.max(1,...totals.flat());
  get('week').setAttribute('aria-pressed',!monthly);
  get('month').setAttribute('aria-pressed',monthly);
  types.forEach((b,i)=>b.setAttribute('aria-pressed',i===kind));
  const short={day:'numeric',month:'short'};
  get('period').textContent=monthly?label(first,{month:'long',year:'numeric'}):label(first,short)+' – '+label(last,short);
  get('next').disabled=last>=now;
  get('unit').textContent=['En millions de ressources','Nombre de vaisseaux','Unités d’antimatière'][kind];
  const focus=Array.from(nav.children).indexOf(document.activeElement);
  nav.replaceChildren();
  nav.className=monthly?'month':'';
  dates.forEach((d,j)=>{
   const b=element('button',''), [x,y]=totals[j];
   b.disabled=d>now;
   b.title=label(d)+(b.disabled?'':' · Expéditions '+fmt(x)+' · Orion '+fmt(y));
   b.setAttribute('aria-label',b.title);
   b.setAttribute('aria-pressed',+d===+selected);
   if(!monthly) b.append(element('span',compact.format(kind?x+y:(x+y)/1e6)));
   const chart=element('span','');
   chart.className='chart';
   for(const [amount,source] of [[x,'expedition'],[y,'orion']]){
    const bar=element('i','');
    bar.className=source;
    bar.style.height=100*amount/max+'%';
    chart.append(bar);
   }
   b.append(chart,element('span',monthly?d.getDate():label(d,{weekday:'short',day:'numeric'})));
   b.onclick=()=>{selected=d;draw();nav.children[j].focus({preventScroll:true})};
   nav.append(b);
  });
  nav.children[focus]?.focus({preventScroll:true});
  get('jour').textContent=selected?label(selected,{day:'numeric',month:'long',year:'numeric'}):monthly?'Cumul du mois':'Cumul des 7 jours';
  get('item').textContent=['Ressource','Vaisseau','Gain'][kind];
  const list=selected?[selected]:dates;
  const row=(name,x,y,color)=>{
   const tr=element('tr',''), th=element('th',name);
   if(color) th.style.color=color;
   tr.append(th,...[x,y,x+y].map(n=>element('td',fmt(n))));
   return tr;
  };
  const body=panel.querySelector('tbody');
  body.replaceChildren();
  for(const field of fields){
   const x=sum(list,0,[field]), y=sum(list,1,[field]);
   if(kind!==1||x+y) body.append(row(field[1],x,y,field[2]));
  }
  const x=sum(list,0,fields), y=sum(list,1,fields);
  panel.querySelector('tfoot').replaceChildren(row('Total',x,y));
  get('etat').textContent=!x&&!y?'Aucun gain enregistré':selected?(+selected===+now?'Journée en cours':''):last>=now?'Au '+label(now,short):'';
  get('all').disabled=!selected;
 }

 function move(n){
  end=monthly?new Date(end.getFullYear(),end.getMonth()+n,1,12):new Date(Math.min(+now,+date(end,n*7)));
  selected=null;
  draw();
 }
 get('prev').onclick=()=>move(-1);
 get('next').onclick=()=>move(1);
 get('month').onclick=()=>{if(!monthly){end=selected||end;monthly=true;selected=null;draw()}};
 get('week').onclick=()=>{
  if(!monthly)return;
  monthly=false;
  end=selected||new Date(Math.min(+now,+new Date(end.getFullYear(),end.getMonth()+1,0,12)));
  draw();
 };
 get('today').onclick=()=>{end=selected=now;draw()};
 get('all').onclick=()=>{selected=null;draw()};
 types.forEach((b,i)=>b.onclick=()=>{kind=i;draw()});
 return (view,catalogue)=>{
  const version=JSON.stringify(view);
  if(version===previous)return;
  previous=version;
  for(const el of panel.querySelectorAll('.detail,footer'))el.hidden=!view;
  get('sync').textContent=!view?'Historique indisponible.':(view.lecture?'Expéditions lues le '+new Date(view.lecture.replace(' ','T')).toLocaleString('fr-FR',{dateStyle:'short',timeStyle:'short'}):'En attente des rapports d’expédition.')+' · Orion au retrait accepté.';
  if(!view){now=null;return}
  const today=new Date(view.aujourdhui+'T12:00:00');
  if(!now||+now===+end){
   end=today;
   if(!now||+selected===+now)selected=today;
  }
  now=today;
  days=view.jours;
  models=catalogue;
  draw();
 };
})();
