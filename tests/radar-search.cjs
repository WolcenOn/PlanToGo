const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const path = require('node:path');
class El {
  constructor(tag='div', value='') { this.tag=tag; this.value=value; this.children=[]; this.listeners={}; this.dataset={}; this.attrs={}; this.hidden=false; this.checked=false; this.textContent=''; }
  append(...nodes){this.children.push(...nodes)}
  replaceChildren(...nodes){this.children=nodes}
  addEventListener(type, fn){this.listeners[type]=fn}
  setAttribute(k,v){this.attrs[k]=v}
  get childElementCount(){return this.children.length}
  fire(type){this.listeners[type]?.({preventDefault(){}})}
}
const inputs=['Almería','Cádiz','Córdoba','Granada','Huelva','Jaén','Málaga','Sevilla','Madrid','Albacete','Ciudad Real','Cuenca','Guadalajara','Toledo','Barcelona','Girona','Lleida','Tarragona','Álava','Bizkaia','Gipuzkoa'].map((p,i)=>{const e=new El('input',p);e.checked=i<8;return e});
const cats=['concierto','festival','teatro'].map(c=>new El('input',c));
const form=new El('form'); form.elements={q:new El(),locality:new El(),when:new El('select','30'),scope:new El('select','evento'),from:new El(),to:new El()};
const presets=['andalucia','all','none','catalunya','euskadi'].map(p=>{const e=new El('button');e.dataset.radarProvinces=p;return e});
const groups=['date','province'].map(p=>{const e=new El('button');e.dataset.radarGroup=p;return e});
const clear=new El('button');form.querySelectorAll=s=>s.includes('selectedProvince')?inputs:s.includes('selectedCategory')?cats:presets;form.querySelector=()=>clear;
const elements={};for(const id of ['radar-results','radar-status','radar-more','radar-source-status','radar-source-list','radar-province-count','radar-category-count','radar-date-range','radar-filter-error','radar-view-toolbar'])elements['#'+id]=new El();
elements['#radar-search']=form;elements['#radar-view-toolbar'].querySelectorAll=()=>groups;
const section=new El();section.querySelector=s=>elements[s];
const document={getElementById:()=>section,querySelector:()=>null,createElement:t=>new El(t),createTextNode:t=>t};
const today=new Intl.DateTimeFormat('sv-SE',{timeZone:'Europe/Madrid',year:'numeric',month:'2-digit',day:'2-digit'}).format(new Date());
const plus=n=>new Date(Date.parse(today+'T00:00:00Z')+n*86400000).toISOString().slice(0,10);
let calls=[];let page=0;let sessionsConfigured=false;let candidate=false;let publicSessions=false;let publicCinemaItem=false;
const evt=(id,province,category,start)=>({id,province,category,event_start:start,event_end:start,kind:'evento',venue:'Recinto',source:'Prueba',title:'Evento '+id});
const fetch=async u=>{const url=new URL(u);if(url.pathname.endsWith('/sources'))return {ok:true,json:async()=>({catalogue_version:3,sources:[]})};
calls.push(url.searchParams);page++;return {ok:true,json:async()=>({catalogue_version:3,multi_province_search:true,locality_search:true,range_search_days:366,flexible_activities:true,clm_search:true,regional_sources:true,cinema_search:true,public_cinema_sessions:publicSessions,film_sessions_configured:sessionsConfigured,film_session_provinces:['Sevilla','Granada','Málaga','Barcelona','Madrid','Bizkaia','Gipuzkoa'],has_more:page===1,items:url.searchParams.get('kind')==='cines'?[{id:'cinema',province:url.searchParams.get('province')||'Cádiz',category:'cine',kind:'actividad',cinema_venue:true,directory_candidate:candidate,venue:'Cine',source:'Prueba',title:'Cine de prueba',website_url:'https://example.org/cartelera'}]:url.searchParams.get('kind')==='sesiones'?(publicCinemaItem?[{...evt('public','Huelva','cine',plus(2)),showtime_at:plus(2)+'T20:00:00+01:00'}]:[]):url.searchParams.get('kind')==='actividad'?[{id:'flex',province:'Cádiz',category:'escape',kind:'actividad',venue:'Sala',source:'Prueba',title:'Escape de prueba',schedule:'Consultar'}]:page===1?[evt('1','Cádiz','concierto',plus(5)),evt('2','Sevilla','festival',plus(8))]:[evt('3','Cádiz','festival',plus(8))]})}};
const context={document,window:{location:{origin:'https://test.example'},PlanRadarCalendar:{addButton:()=>new El('button')}},URL,URLSearchParams,AbortController,fetch,Intl,Date,Map,Set,console};
vm.runInNewContext(fs.readFileSync(path.join(__dirname, '../docs/radar.js'),'utf8'),context);
const tick=()=>new Promise(r=>setImmediate(r));
(async()=>{await tick();assert.equal(calls[0].get('provinces'),'Almería,Cádiz,Córdoba,Granada,Huelva,Jaén,Málaga,Sevilla');
assert.equal(elements['#radar-results'].children.length,2);
assert.equal(elements['#radar-more'].hidden,false);
groups[1].fire('click');assert.equal(elements['#radar-results'].children[0].children[0].textContent,'Cádiz');assert.equal(calls.length,1);
elements['#radar-more'].fire('click');await tick();assert.equal(elements['#radar-results'].children[0].children[1].children.length,2);assert.equal(calls[1].get('offset'),'2');
presets[2].fire('click');inputs[1].checked=true;inputs[7].checked=true;cats[0].checked=true;cats[1].checked=true;
form.elements.when.value='custom';form.elements.when.fire('change');form.elements.from.value=plus(1);form.elements.to.value=plus(180);form.fire('submit');await tick();
assert.equal(calls[2].get('provinces'),'Cádiz,Sevilla');assert.equal(calls[2].get('categories'),'concierto,festival');assert.equal(calls[2].get('from'),plus(1));assert.equal(calls[2].get('to'),plus(180));assert.equal(calls[2].has('days'),false);
form.elements.to.value=plus(500);form.fire('submit');await tick();assert.equal(calls.length,3);assert.equal(elements['#radar-filter-error'].hidden,false);
form.elements.to.value=plus(180);form.elements.scope.value='actividad';groups[0].fire('click');form.fire('submit');await tick();assert.equal(calls[3].get('kind'),'actividad');assert.match(elements['#radar-results'].children[0].children[0].textContent,/Actividades/);
presets[3].fire('click');form.fire('submit');await tick();assert.equal(calls[4].get('provinces'),'Barcelona,Girona,Lleida,Tarragona');
presets[4].fire('click');form.fire('submit');await tick();assert.equal(calls[5].get('provinces'),'Álava,Bizkaia,Gipuzkoa');
form.elements.scope.value='cines';form.elements.scope.fire('change');form.elements.to.value=plus(500);form.fire('submit');await tick();assert.equal(calls[6].get('kind'),'cines');assert.equal(calls[6].get('category'),'cine');assert.equal(calls[6].has('from'),false);assert.equal(calls[6].has('categories'),false);assert.match(elements['#radar-status'].textContent,/cines y salas/);
form.elements.scope.value='sesiones';form.elements.scope.fire('change');form.elements.to.value=plus(5);form.fire('submit');await tick();assert.equal(calls[7].get('kind'),'sesiones');assert.equal(calls[7].get('from'),plus(1));assert.match(elements['#radar-status'].textContent,/pendientes de configurar/);
sessionsConfigured=true;
presets[2].fire('click');inputs[4].checked=true;
form.elements.q.value='Ejemplo de película';form.elements.locality.value='Huelva';
form.fire('submit');await tick();
assert.equal(calls[8].get('kind'),'sesiones');assert.equal(calls[8].get('province'),'Huelva');
assert.equal(calls[9].get('kind'),'cines');assert.equal(calls[9].get('province'),'Huelva');assert.equal(calls[9].get('locality'),'Huelva');assert.equal(calls[9].has('q'),false);assert.equal(calls[9].has('from'),false);assert.equal(calls[9].has('to'),false);
assert.match(elements['#radar-status'].textContent,/FilmAgenda aún no ofrece sesiones en Huelva/);
assert.match(elements['#radar-results'].children[0].children[0].textContent,/sin sesiones importadas/);
assert.equal(elements['#radar-more'].hidden,true);
groups[1].fire('click');assert.match(elements['#radar-results'].children[0].children[0].textContent,/sin sesiones importadas/);
form.elements.scope.value='cines';form.elements.scope.fire('change');form.fire('submit');await tick();
assert.match(elements['#radar-results'].children[0].children[0].textContent,/Huelva/);
assert.equal(elements['#radar-results'].children.length,1);
candidate=true;form.fire('submit');await tick();
const card=elements['#radar-results'].children[0].children[1].children[0];
assert.match(card.children[0].children[2].textContent,/pendiente de verificar/);
const actions=card.children[card.children.length-1];
assert.equal(actions.children.some(child=>child.tag==='button'),false);
assert.match(actions.children[0].textContent,/sin verificar/);
publicSessions=true;publicCinemaItem=true;form.elements.scope.value='sesiones';form.elements.scope.fire('change');const previousCalls=calls.length;form.fire('submit');await tick();
assert.equal(calls.length,previousCalls+1);assert.match(elements['#radar-status'].textContent,/1 sesiones/);assert.match(elements['#radar-status'].textContent,/otras fuentes/);
console.log('PASS: multi-province, categories, date range, grouping without refetch, pagination, invalid range, cinema coverage, separate directory fallback and unverified OSM candidate');
})().catch(err=>{console.error(err);process.exitCode=1});
