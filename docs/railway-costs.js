(function () {
  "use strict";
  // USD per 30-day equivalent; users can edit the published unit rates.
  const defaults = {cpu:20, ram:10, storage:0.15, egress:0.05};
  function nonnegative(value, label) {
    if (!Number.isFinite(value) || value < 0) throw new Error(label + ": introduce un valor válido no negativo.");
    return value;
  }
  function estimate(input) {
    const {days, fee, rates, services, radar} = input;
    if (!Number.isInteger(days) || days < 1 || days > 31) throw new Error("El periodo debe tener entre 1 y 31 días.");
    nonnegative(fee, "Cuota");
    for (const key of Object.keys(defaults)) nonnegative(rates[key], key);
    const parts = {cpu:0, ram:0, storage:0, egress:0};
    for (const service of services) {
      const hours = nonnegative(service.hours, "Horas al día");
      if (hours > 24) throw new Error("Las horas diarias de un servicio no pueden superar 24.");
      const fraction = days * hours / 720;
      parts.cpu += nonnegative(service.cpu, "CPU") * fraction * rates.cpu;
      parts.ram += nonnegative(service.ram, "RAM") * fraction * rates.ram;
      parts.storage += nonnegative(service.storage, "Volumen") * days / 30 * rates.storage;
      parts.egress += nonnegative(service.egress, "Tráfico saliente") * rates.egress;
    }
    const cinemas = nonnegative(radar.cinemas, "Cines");
    const cycles = nonnegative(radar.cycles, "Consultas por día");
    const pages = nonnegative(radar.pages, "Peticiones por cine");
    if (!Number.isInteger(cinemas) || !Number.isInteger(pages)) throw new Error("Cines y peticiones por cine deben ser enteros.");
    const requests = cinemas * cycles * pages * days;
    const runHours = (cinemas * nonnegative(radar.seconds, "Segundos por cine") + nonnegative(radar.overhead, "Sobrecarga por ciclo")) * cycles * days / 3600;
    const additional = radar.add ? runHours / 720 * (nonnegative(radar.cpu, "CPU del recolector") * rates.cpu + nonnegative(radar.ram, "RAM del recolector") * rates.ram) : 0;
    const resources = Object.values(parts).reduce((a,b)=>a+b,0);
    const baseline = Math.max(fee, resources);
    const total = Math.max(fee, resources + additional);
    if (![resources, additional, requests,runHours,total].every(Number.isFinite)) throw new Error("La estimación excede el rango válido.");
    return {parts, resources, requests, runHours, additional, baseline, total, increase:total-baseline, beyond:Math.max(0, resources+additional-fee), overloaded:runHours>days*24};
  }
  if (typeof module !== "undefined" && module.exports) module.exports = {estimate, defaults};
  if (typeof document === "undefined") return;
  const form=document.querySelector("#railway-cost-form");
  if (!form) return;
  const get=id=>document.getElementById(id);
  const number=id=>get(id).value.trim()===""?NaN:Number(get(id).value);
  const currency=new Intl.NumberFormat("es-ES",{style:"currency",currency:"USD",maximumFractionDigits:2});
  const decimal=new Intl.NumberFormat("es-ES",{maximumFractionDigits:2});
  function update() {
    const plan=get("plan").value;
    get("custom-fee-label").hidden=plan!=="custom";
    get("custom-fee").disabled=plan!=="custom";
    const radarAdd=get("radar-add").checked;
    for(const id of ["radar-cpu","radar-ram"]) get(id).disabled=!radarAdd;
    try {
      const result=estimate({
        days:number("days"),fee:plan==="custom"?number("custom-fee"):Number(plan),
        rates:{cpu:number("rate-cpu"),ram:number("rate-ram"),storage:number("rate-storage"),egress:number("rate-egress")},
        services:["api","db","other"].map(name=>Object.fromEntries(["cpu","ram","hours","storage","egress"].map(key=>[key,number(name+"-"+key)]))),
        radar:{cinemas:number("cinemas"),cycles:number("cycles"),pages:number("pages"),seconds:number("seconds"),overhead:number("overhead"),cpu:number("radar-cpu"),ram:number("radar-ram"),add:radarAdd}
      });
      const budget=number("budget");
      if (!Number.isFinite(budget) || budget<0) throw new Error("Introduce un presupuesto válido.");
      for (const [key,value] of Object.entries(result.parts)) get("out-"+key).textContent=currency.format(value);
      for (const key of ["resources","additional","baseline","total","increase","beyond"]) get("out-"+key).textContent=currency.format(result[key]);
      get("out-requests").textContent=decimal.format(result.requests);
      get("out-hours").textContent=decimal.format(result.runHours)+" h";
      const warning=get("budget-status");
      warning.textContent=budget===0?"Sin límite personal indicado.":result.total>budget?"Supera el presupuesto por "+currency.format(result.total-budget)+".":"Margen respecto al presupuesto: "+currency.format(budget-result.total)+".";
      warning.dataset.over=String(budget>0&&result.total>budget);
      get("runtime-warning").hidden=!result.overloaded;
      get("cost-error").hidden=true;
      get("cost-results").hidden=false;
    } catch (error) {
      get("cost-error").textContent=error.message;
      get("cost-error").hidden=false;
      get("cost-results").hidden=true;
    }
  }
  form.addEventListener("input", update);
  form.addEventListener("change", update);
  form.addEventListener("submit", event=>{event.preventDefault();update()});
  form.addEventListener("reset", ()=>setTimeout(update,0));
  update();
})();
