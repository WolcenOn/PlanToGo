(() => {
  const calendar = document.getElementById("calendar");
  const calendarSection = document.getElementById("calendar-section");
  const radar = document.getElementById("radar-section");
  if (!calendar || !calendarSection || !radar) return;

  const categories = {
    concierto: ["Conciertos", "#1d4ed8"], festival: ["Festivales", "#7c3aed"],
    monologo: ["Monólogos y humor", "#c2410c"], teatro: ["Teatro", "#be185d"],
    cine: ["Cine", "#0f766e"], flamenco: ["Flamenco", "#b91c1c"],
    exposicion: ["Exposiciones", "#0369a1"], feria: ["Ferias", "#b45309"], fiesta: ["Fiestas y romerías", "#a16207"],
    familiar: ["Familia", "#15803d"], gastronomia: ["Gastronomía", "#9a3412"],
    mercado: ["Mercados", "#4d7c0f"], espectaculo: ["Espectáculos", "#475569"],
    senderismo: ["Senderismo", "#166534"], paintball: ["Paintball", "#854d0e"],
    escape: ["Escape room", "#9333ea"], realidadvirtual: ["Realidad virtual", "#0891b2"],
    turismoactivo: ["Turismo activo", "#ea580c"], visita: ["Visitas permanentes", "#64748b"]
  };
  const places = ["Almería", "Cádiz", "Córdoba", "Granada", "Huelva", "Jaén", "Málaga", "Sevilla", "Madrid", "Albacete", "Ciudad Real", "Cuenca", "Guadalajara", "Toledo", "Barcelona", "Girona", "Lleida", "Tarragona", "Álava", "Bizkaia", "Gipuzkoa"];
  const defaults = { enabled: false, area: "Andalucía", locality: "", categories: ["concierto", "festival", "monologo", "teatro", "cine", "feria", "fiesta", "exposicion"] };
  const api = String(window.APP_CONFIG?.API_BASE_URL || window.location.origin).replace(/\/$/, "");
  const storageKey = () => "plantogo.radar.calendar.v1:" + (state.profile?.email || "guest").toLowerCase();
  const dayKey = value => String(value.getFullYear()) + "-" + String(value.getMonth() + 1).padStart(2, "0") + "-" + String(value.getDate()).padStart(2, "0");
  const todayKey = () => new Intl.DateTimeFormat("sv-SE", {timeZone: "Europe/Madrid", year: "numeric", month: "2-digit", day: "2-digit"}).format(new Date());
  const offsetDay = (value, delta) => {const result = new Date(value); result.setDate(result.getDate() + delta); return result;};
  const label = category => categories[category]?.[0] || "Evento";
  const color = category => categories[category]?.[1] || "#475569";
  const eventLocation = item => [item.municipality, item.venue].filter((value, i, all) => value && all.indexOf(value) === i).join(" · ");
  const ownSaved = item => (state.plans || []).find(plan => plan.ownership === "own" && plan.radar_item_id === item.id);
  const el = (tag, cls, value) => {
    const node = document.createElement(tag);
    if (cls) node.className = cls;
    if (value) node.textContent = value;
    return node;
  };
  const button = (text, cls, action) => {
    const node = el("button", cls, text);
    node.type = "button";
    node.addEventListener("click", action);
    return node;
  };
  const safeURL = value => {
    try {const u = new URL(value); return ["https:", "http:"].includes(u.protocol) && !u.username && !u.password ? u.href : null;} catch {return null;}
  };
  const sourceLink = (raw, text) => {
    const url = safeURL(raw);
    if (!url) return null;
    const a = el("a", "secondary-button radar-link", text);
    a.href = url; a.target = "_blank"; a.rel = "noopener noreferrer";
    return a;
  };
  function readPrefs() {
    try {
      const value = JSON.parse(localStorage.getItem(storageKey()));
      if (!value) return {...defaults};
      return {
        enabled: value.enabled === true,
        area: ["Andalucía", "Castilla-La Mancha", "Cataluña", "País Vasco", "all", ...places].includes(value.area) ? value.area : defaults.area,
        locality: typeof value.locality === "string" ? value.locality.trim().slice(0, 120) : "",
        categories: Array.isArray(value.categories) ? value.categories.filter(cat => Object.hasOwn(categories, cat)) : [...defaults.categories]
      };
    } catch {return {...defaults};}
  }
  let prefs = readPrefs();
  let activeProfile = storageKey();
  let cached = null, pending = null, controller, viewSequence = 0, pageSequence = 0;
  let queue = false, importItem = null;
  let localSaved = new Map();
  let dayPanelKey = "";

  const toolbar = el("div", "radar-calendar-toolbar");
  const toolbarHead = el("div", "radar-calendar-controls");
  const toggleLabel = el("label", "radar-calendar-toggle");
  const toggle = el("input"); toggle.type = "checkbox"; toggle.checked = prefs.enabled;
  toggleLabel.append(toggle, document.createTextNode(" Mostrar agenda cultural"));
  const configure = button("Configurar agenda", "secondary-button", () => openSettings());
  toolbarHead.append(toggleLabel, configure);
  const legend = el("div", "radar-calendar-legend");
  const status = el("p", "radar-calendar-status");
  status.setAttribute("role", "status");
  toolbar.append(toolbarHead, legend, status);
  calendar.before(toolbar);
  const radarSettings = button("Personalizar mi calendario", "secondary-button", () => openSettings());
  radar.querySelector(".section-heading")?.append(radarSettings);

  function dialogShell(id, heading) {
    const dialog = el("dialog", "dialog radar-calendar-dialog");
    dialog.id = id;
    const head = el("div", "dialog-heading");
    const title = el("h2", "", heading);
    title.id = id + "-title";
    dialog.setAttribute("aria-labelledby", title.id);
    const close = button("×", "icon-button", () => dialog.close());
    close.setAttribute("aria-label", "Cerrar");
    head.append(title, close);
    dialog.append(head);
    document.body.append(dialog);
    return dialog;
  }
  const settings = dialogShell("radar-calendar-settings", "Tu agenda cultural");
  const settingsForm = el("form", "radar-preferences");
  const intro = el("p", "radar-meta", "Elige qué planes sugeridos ver junto a tus planes. Los eventos no se añaden automáticamente; puedes guardarlos cuando quieras.");
  const areaLabel = el("label", "", "Zona que te interesa");
  const areaSelect = el("select"); areaSelect.name = "area";
  for (const [value, text] of [["Andalucía", "Toda Andalucía"], ["Castilla-La Mancha", "Toda Castilla-La Mancha"], ["Cataluña", "Toda Cataluña"], ["País Vasco", "Todo País Vasco"], ...places.map(p => [p, p]), ["all", "Todas las fuentes de España"]]) {
    const option = el("option", "", text); option.value = value; areaSelect.append(option);
  }
  areaLabel.append(areaSelect);
  const localityLabel = el("label", "", "Municipio o lugar (opcional)");
  const localityInput = el("input"); localityInput.type = "text"; localityInput.name = "locality"; localityInput.maxLength = 120; localityInput.placeholder = "Ej. Lebrija, Jerez";
  localityLabel.append(localityInput);
  const enabledLabel = el("label", "radar-calendar-toggle");
  const enabled = el("input"); enabled.type = "checkbox"; enabled.name = "enabled";
  enabledLabel.append(enabled, document.createTextNode(" Mostrar eventos con fecha en el calendario"));
  const categorySet = el("fieldset", "radar-category-set");
  categorySet.append(el("legend", "", "Categorías"));
  for (const [key, [text, hue]] of Object.entries(categories)) {
    const choice = el("label", "radar-category-choice");
    const check = el("input"); check.type = "checkbox"; check.name = "category"; check.value = key;
    const dot = el("span", "radar-category-dot"); dot.style.setProperty("--culture-color", hue);
    choice.append(check, dot, document.createTextNode(text));
    categorySet.append(choice);
  }
  const prefsNote = el("p", "radar-meta", "Las preferencias se guardan en este navegador para tu perfil.");
  const save = el("button", "primary-button", "Guardar preferencias"); save.type = "submit";
  const settingsError = el("p", "status"); settingsError.setAttribute("role", "status");
  settingsForm.append(intro, enabledLabel, areaLabel, localityLabel, categorySet, prefsNote, settingsError, save);
  settings.append(settingsForm);

  function syncProfile() {
    if (storageKey() === activeProfile) return;
    activeProfile = storageKey(); prefs = readPrefs(); localSaved.clear();
    cached = null; pending = null; controller?.abort();
    viewSequence++; pageSequence++;
  }
  function persist(next) {
    try {localStorage.setItem(storageKey(), JSON.stringify(next));}
    catch {settingsError.textContent = "No se pudieron guardar las preferencias. Se aplicarán solo durante esta sesión.";}
    prefs = next;
    cached = null; pending = null; controller?.abort();
    viewSequence++; pageSequence++;
    refresh();
    refreshOpenDay();
  }
  function openSettings() {
    syncProfile();
    areaSelect.value = prefs.area; localityInput.value = prefs.locality || ""; enabled.checked = true;
    for (const input of categorySet.querySelectorAll("input")) input.checked = prefs.categories.includes(input.value);
    settingsError.textContent = "";
    settings.showModal();
  }
  settingsForm.addEventListener("submit", event => {
    event.preventDefault();
    const selected = [...categorySet.querySelectorAll("input:checked")].map(input => input.value);
    if (enabled.checked && !selected.length) {settingsError.textContent = "Selecciona al menos una categoría."; return;}
    persist({enabled: enabled.checked, area: areaSelect.value, locality: localityInput.value.trim(), categories: selected});
    settings.close();
  });
  toggle.addEventListener("change", () => {
    syncProfile();
    if (toggle.checked && !prefs.enabled) {toggle.checked = false; openSettings();}
    else persist({...prefs, enabled: false});
  });
  function renderLegend() {
    toggle.checked = prefs.enabled;
    legend.replaceChildren();
    if (!prefs.enabled) return;
    for (const category of prefs.categories) {
      const group = el("span", "radar-legend-entry");
      const dot = el("span", "radar-category-dot"); dot.style.setProperty("--culture-color", color(category));
      group.append(dot, document.createTextNode(label(category)));
      legend.append(group);
    }
  }

  const detail = dialogShell("radar-calendar-event-dialog", "Añadir al calendario");
  const detailContent = el("div", "radar-calendar-event-content");
  const importForm = el("form", "radar-calendar-import");
  const dateLabel = el("label", "", "Día del evento");
  const dateInput = el("input"); dateInput.type = "date"; dateInput.required = true;
  dateLabel.append(dateInput);
  const timeLabel = el("label", "", "Hora de tu plan (España peninsular)");
  const timeInput = el("input"); timeInput.type = "time"; timeInput.required = true;
  timeLabel.append(timeInput);
  const timeNote = el("p", "radar-meta");
  const importStatus = el("p", "status"); importStatus.setAttribute("role", "status");
  const importSubmit = el("button", "primary-button", "Añadir a mis planes"); importSubmit.type = "submit";
  importForm.append(dateLabel, timeLabel, timeNote, importStatus, importSubmit);
  detail.append(detailContent, importForm);
  const dayDialog = dialogShell("radar-calendar-day-dialog", "Eventos culturales del día");
  const dayContent = el("div", "radar-calendar-day-content"); dayDialog.append(dayContent);

  function knownTime(schedule) {
    const match = String(schedule || "").trim().match(/^(?:a las |de )?([01]?\d|2[0-3])[:.]([0-5]\d)(?:\s*(?:h(?:oras?)?\.?|a\s+\d{1,2}[:.]\d{2}\s*h?\.?))?$/i);
    return match ? match[1].padStart(2, "0") + ":" + match[2] : "";
  }
  function openEvent(item, suggestedDay) {
    if (dayDialog.open) dayDialog.close();
    syncProfile();
    importItem = item;
    detailContent.replaceChildren();
    const title = el("h3", "", item.title || "Evento cultural");
    const tag = el("span", "radar-culture-label", label(item.category)); tag.style.setProperty("--culture-color", color(item.category));
    const flexible = item.kind === "actividad";
    const dates = flexible ? (item.cinema_venue ? "Cine / sala · sin sesión asignada" : "Actividad sin fecha fija") : item.event_start === item.event_end || !item.event_end ? item.event_start : item.event_start + " – " + item.event_end;
    detailContent.append(tag, title, el("p", "", dates + " · " + eventLocation(item)), el("p", "radar-meta", "Fuente: " + item.source));
    if (!item.venue && item.municipality) detailContent.append(el("p", "radar-meta", "Recinto no especificado; consulta la fuente original."));
    if (item.event_end && item.event_end !== item.event_start) detailContent.append(el("p", "radar-meta", "Periodo anunciado: comprueba qué días y horas hay actividades."));
    if (item.schedule) detailContent.append(el("p", "", "Horario anunciado: " + item.schedule));
    if (item.price_text) detailContent.append(el("p", "radar-price", item.price_text));
    if (item.lineup_text) detailContent.append(el("p", "", item.lineup_text));
    const links = el("div", "radar-actions");
    for (const a of [sourceLink(item.url === item.website_url ? "" : item.url, "Fuente original"), sourceLink(item.website_url, "Web / cartelera oficial"), sourceLink(item.ticket_url, "Entradas"), sourceLink(item.poster_url, "Ver cartel")]) if (a) links.append(a);
    detailContent.append(links);
    if (item.source_attribution) detailContent.append(el("p", "radar-meta", item.source_attribution + " · Selección y formato adaptados por PlanToGo."));
    const existing = flexible ? null : ownSaved(item)?.id || localSaved.get(item.id);
    importForm.hidden = Boolean(existing) || !state.profile?.email;
    if (existing) detailContent.append(button("Ya añadido · Ver mi plan", "primary-button", () => { detail.close(); if (typeof openPlanDetail === "function") openPlanDetail(existing); }));
    if (!state.profile?.email) detailContent.append(el("p", "", "Configura primero tu perfil de PlanToGo para añadir el evento a tus planes."));
    const from = !flexible && item.event_start > todayKey() ? item.event_start : todayKey();
    const to = flexible ? "" : item.event_end || item.event_start;
    dateInput.min = from; dateInput.max = to;
    dateInput.value = suggestedDay && suggestedDay >= from && (!to || suggestedDay <= to) ? suggestedDay : from;
    timeInput.value = flexible ? "" : knownTime(item.schedule);
    dateInput.readOnly = Boolean(item.showtime_at);
    timeInput.readOnly = Boolean(item.showtime_at);
    timeNote.textContent = item.showtime_at ? "Sesión con fecha y hora publicadas. Guardarla no reserva entradas." : flexible ? "Elige una hora y comprueba el horario y disponibilidad. Añadir a tu calendario no es reservar." : timeInput.value ? "Comprueba la hora publicada antes de guardarlo." : "No se ha identificado una hora única. Elige la hora para tu plan; comprueba el horario en la fuente.";
    importStatus.textContent = "";
    importSubmit.disabled = false;
    detail.showModal();
  }

  importForm.addEventListener("submit", async event => {
    event.preventDefault();
    if (!importItem || !state.profile?.email || importSubmit.disabled) return;
    const item = importItem;
    const profile = storageKey();
    importSubmit.disabled = true; importStatus.textContent = "Añadiendo a tus planes…";
    try {
      const res = await fetch(api + "/api/v1/radar/items/" + encodeURIComponent(item.id) + "/add-to-calendar", {
        method: "POST", headers: {"Content-Type": "application/json"},
        body: JSON.stringify({creator_name: state.profile.name, creator_email: state.profile.email, date: dateInput.value, time: timeInput.value})
      });
      const data = await res.json().catch(() => ({}));
      if (!res.ok || !data.id) throw new Error(data.error || "No se pudo añadir. Comprueba que Railway esté actualizado.");
      if (profile !== storageKey()) {detail.close(); return;}
      if (item.kind !== "actividad") localSaved.set(item.id, data.id);
      importForm.hidden = true;
      detailContent.append(el("p", "radar-calendar-added", data.already_added ? "Este evento ya estaba en tus planes." : "Añadido a tus planes."));
      detailContent.append(button("Ver mi plan", "primary-button", () => {detail.close(); if (typeof openPlanDetail === "function") openPlanDetail(data.id);}));
      // Personal plans use the existing dashboard API and are synced across devices.
      await loadDashboard();
      refresh(); refreshOpenDay(); refreshSavedButtons();
    } catch (error) {
      importStatus.textContent = error.message || "No se pudo añadir el evento.";
    } finally {importSubmit.disabled = false;}
  });

  function refreshSavedButtons() {
    for (const id of localSaved.keys()) if (ownSaved({id})) localSaved.delete(id);
    radar.querySelectorAll("[data-radar-add]").forEach(node => {
      if (node.dataset.radarReusable === "true") {node.textContent = "Añadir al día"; return;}
      const item = {id: node.dataset.radarAdd};
      node.textContent = ownSaved(item) || localSaved.has(item.id) ? "Ver mi plan" : "Añadir a mi calendario";
    });
  }
  function addButton(item, suggestedDay) {
    const flexible = item.kind === "actividad";
    const node = button(flexible ? "Añadir al día" : ownSaved(item) || localSaved.has(item.id) ? "Ver mi plan" : "Añadir a mi calendario", "secondary-button radar-link", () => openEvent(item, suggestedDay));
    node.dataset.radarAdd = item.id;
    node.dataset.radarReusable = String(flexible);
    return node;
  }
  function visibleRange() {
    const current = new Date(state.calendarDate);
    if (state.calendarView === "month") {
      const start = startOfWeek(new Date(current.getFullYear(), current.getMonth(), 1));
      return [start, offsetDay(start, 41)];
    }
    if (state.calendarView === "week") {
      const start = startOfWeek(current);
      return [start, offsetDay(start, 6)];
    }
    return [current, current];
  }
  function areaParams(params) {
    if (["Andalucía", "Castilla-La Mancha", "Cataluña", "País Vasco"].includes(prefs.area)) params.set("region", prefs.area);
    else if (prefs.area !== "all") params.set("province", prefs.area);
  }
  function paramsFor(from, to) {
    const params = new URLSearchParams({kind: "evento", from, to, categories: prefs.categories.join(","), limit: "100"});
    areaParams(params);
    if (prefs.locality) params.set("locality", prefs.locality);
    return params;
  }
  async function fetchEvents(params, signal) {
    const items = [];
    let more = false;
    for (let offset = 0; offset < 500; offset += 100) {
      params.set("offset", String(offset));
      const response = await fetch(api + "/api/v1/radar/items?" + params, {cache: "no-store", signal});
      if (!response.ok) throw new Error("Agenda cultural no disponible");
      const data = await response.json();
      if (data.catalogue_version !== 3 || (params.get("locality") && !data.locality_search) || (["Cataluña", "País Vasco", "all", ...places.slice(14)].includes(prefs.area) && !data.regional_sources)) throw new Error("El servidor todavía no está actualizado");
      const page = Array.isArray(data.items) ? data.items : [];
      items.push(...page.filter(item => item.kind === "evento" && item.event_start && (item.venue || item.municipality) && prefs.categories.includes(item.category)));
      more = Boolean(data.has_more);
      if (!more || !page.length) break;
    }
    return {items, more};
  }
  function perDay(items, key) {
    const seen = new Set();
    return items.filter(item => {
      if (key < item.event_start || key > (item.event_end || item.event_start) || ownSaved(item) || localSaved.has(item.id)) return false;
      const normalize = value => String(value || "").normalize("NFD").replace(/[\u0300-\u036f]/g, "").toLowerCase().replace(/[^a-z0-9]/g, "");
      const identity = normalize(item.title) + "|" + normalize(eventLocation(item)) + "|" + item.event_start + "|" + (item.showtime_at || "");
      if (seen.has(identity)) return false;
      seen.add(identity); return true;
    });
  }
  function miniEvent(item, key) {
    const chip = button(item.showtime_at ? item.schedule + " · " + item.title : item.title, "radar-calendar-chip", event => {event.stopPropagation(); openEvent(item, key);});
    chip.addEventListener("keydown", event => {event.stopPropagation();});
    chip.style.setProperty("--culture-color", color(item.category));
    chip.title = label(item.category) + " · " + item.title + " · " + eventLocation(item);
    chip.setAttribute("aria-label", chip.title + ", sugerencia cultural");
    return chip;
  }
  function showDayDialog(items, key) {
    dayContent.replaceChildren(el("p", "radar-meta", key + " · " + items.length + " sugerencias culturales"));
    items.forEach(item => dayContent.append(miniEvent(item, key)));
    dayDialog.showModal();
  }
  function appendEvents(target, items, key, compact) {
    if (!items.length || !target) return;
    const group = el("div", "radar-calendar-layer");
    const maximum = compact ? 2 : 8;
    if (!compact) group.append(el("strong", "radar-layer-label", "Sugerencias culturales"));
    items.slice(0, maximum).forEach(item => group.append(miniEvent(item, key)));
    if (items.length > maximum) {
      const more = button("+" + (items.length - maximum) + " de ocio", "radar-calendar-more", event => {event.stopPropagation(); showDayDialog(items, key);});
      more.addEventListener("keydown", event => {event.stopPropagation();});
      group.append(more);
    }
    target.append(group);
  }
  function renderCalendarLayer(items, from) {
    calendar.querySelectorAll(".radar-calendar-layer").forEach(node => node.remove());
    // Saved plans retain their normal plan behavior, but use the category color
    // when the existing renderer provides the plan identifier.
    calendar.querySelectorAll(".calendar-event[data-plan-id]").forEach(node => {
      const plan = (state.plans || []).find(p => p.id === node.dataset.planId);
      if (plan?.radar_category) {
        node.classList.add("radar-saved-plan");
        node.style.setProperty("--culture-color", color(plan.radar_category));
      }
    });
    if (!prefs.enabled) return;
    if (state.calendarView === "month") {
      calendar.querySelectorAll(".calendar-day").forEach((cell, index) => {
        const key = dayKey(offsetDay(from, index));
        appendEvents(cell.querySelector(".calendar-events") || cell, perDay(items, key), key, true);
      });
    } else {
      calendar.querySelectorAll(".agenda-day").forEach((cell, index) => {
        const key = dayKey(offsetDay(from, index));
        appendEvents(cell, perDay(items, key), key, false);
      });
    }
  }
  async function refresh() {
    syncProfile(); renderLegend(); refreshSavedButtons();
    const [from, to] = visibleRange();
    if (!prefs.enabled || !state.profile?.email || !prefs.categories.length) {
      controller?.abort(); pending = null;
      status.textContent = prefs.enabled && !state.profile?.email ? "Configura tu perfil para mostrar la agenda." : "";
      renderCalendarLayer([], from);
      return;
    }
    const params = paramsFor(dayKey(from), dayKey(to));
    const key = activeProfile + "|" + params.toString();
    if (cached?.key === key && Date.now() - cached.at < 5*60*1000) {
      renderCalendarLayer(cached.items, from);
      status.textContent = cached.more ? "Hay más eventos; acota por provincia o categoría." : cached.items.length ? "Eventos sugeridos · no son planes guardados" : "No hay eventos próximos con estas preferencias.";
      return;
    }
    if (pending === key) {renderCalendarLayer([], from); return;}
    controller?.abort(); controller = new AbortController();
    const request = ++viewSequence;
    pending = key;
    renderCalendarLayer([], from);
    status.textContent = "Consultando agenda cultural…";
    try {
      const result = await fetchEvents(params, controller.signal);
      if (request !== viewSequence || pending !== key || !prefs.enabled) return;
      cached = {...result, key, at: Date.now(), from: dayKey(from), to: dayKey(to)};
      renderCalendarLayer(result.items, from);
      status.textContent = result.more ? "Hay más eventos; acota por provincia o categoría." : result.items.length ? "Eventos sugeridos · no son planes guardados" : "No hay eventos próximos con estas preferencias.";
    } catch (error) {
      if (request === viewSequence && error.name !== "AbortError") status.textContent = "Agenda cultural no disponible. Tus planes personales siguen visibles.";
    } finally {if (request === viewSequence && pending === key) pending = null;}
  }
  function queueRefresh() {
    if (queue) return;
    queue = true;
    requestAnimationFrame(() => {queue = false; refresh();});
  }

  function flexibleDayPanel(key, request) {
    const panel = el("section", "radar-flexible-day");
    panel.append(el("h3", "", "Completa tu día"));
    const note = el("p", "radar-meta", "Actividades sin fecha fija en " + (prefs.area === "all" ? "todas las zonas" : prefs.area) + (prefs.locality ? " · " + prefs.locality : "") + ". Comprueba la apertura y disponibilidad.");
    const results = el("div", "radar-flexible-day-results");
    const find = button("Buscar actividades para este día", "secondary-button", async () => {
      find.disabled = true;
      results.replaceChildren(el("p", "radar-meta", "Buscando actividades…"));
      try {
        const params = new URLSearchParams({kind: "actividad", limit: "20"});
        areaParams(params);
        if (prefs.locality) params.set("locality", prefs.locality);
        const response = await fetch(api + "/api/v1/radar/items?" + params, {cache: "no-store"});
        if (!response.ok) throw new Error("Actividades no disponibles");
        const data = await response.json();
        if (!data.flexible_activities || !data.clm_search || (["Cataluña", "País Vasco", "all", ...places.slice(14)].includes(prefs.area) && !data.regional_sources)) throw new Error("El servidor aún no está actualizado.");
        if (request !== pageSequence || !panel.isConnected || dayPanelKey !== key) return;
        const items = (Array.isArray(data.items) ? data.items : []).filter(item => item.kind === "actividad" && !item.event_start);
        results.replaceChildren();
        if (!items.length) results.append(el("p", "radar-meta", "No hay actividades flexibles en esta zona. Prueba otras provincias en Descubrir."));
        for (const item of items) {
          const entry = el("div", "radar-flexible-day-item");
          entry.append(el("strong", "", item.title), el("p", "radar-meta", [label(item.category), item.municipality || item.province, item.schedule || "Horario: consulta la fuente"].filter(Boolean).join(" · ")));
          entry.append(button("Añadir a este día", "secondary-button", () => openEvent(item, key)));
          results.append(entry);
        }
        if (data.has_more) results.append(el("p", "radar-meta", "Hay más actividades en Descubrir."));
      } catch (error) {
        if (panel.isConnected && request === pageSequence) results.replaceChildren(el("p", "radar-meta", error.message || "Actividades no disponibles."));
      } finally {find.disabled = false;}
    });
    panel.append(note, find, results);
    return panel;
  }

  async function renderDay(key) {
    dayPanelKey = key;
    syncProfile();
    const page = document.getElementById("day-plans-view");
    if (!page) return;
    page.querySelector(".radar-day-panel")?.remove();
    const request = ++pageSequence;
    if (!state.profile?.email || (!(prefs.enabled && prefs.categories.length) && key < todayKey())) return;
    const panel = el("section", "radar-day-panel");
    page.append(panel);
    if (key >= todayKey()) panel.append(flexibleDayPanel(key, request));
    if (!prefs.enabled || !prefs.categories.length) return;
    const agenda = el("div", "radar-day-agenda");
    agenda.append(el("h3", "", "Sugerencias culturales"));
    panel.append(agenda);
    try {
      const data = cached && key >= cached.from && key <= cached.to && Date.now() - cached.at < 5*60*1000
        ? cached : await fetchEvents(paramsFor(key, key));
      if (request !== pageSequence || !panel.isConnected || dayPanelKey !== key) return;
      const list = perDay(data.items, key);
      agenda.replaceChildren(el("h3", "", "Sugerencias culturales"));
      if (!list.length) agenda.append(el("p", "radar-meta", "No hay sugerencias para este día."));
      list.forEach(item => agenda.append(miniEvent(item, key)));
    } catch {if (panel.isConnected) agenda.append(el("p", "radar-meta", "Agenda cultural no disponible."));}
  }
  function refreshOpenDay() {
    const view = document.getElementById("day-plans-view");
    if (view && !view.hidden && dayPanelKey) renderDay(dayPanelKey);
  }
  // Existing calendar scripts replace the inner DOM; a direct-child observer
  // reapplies the overlay without altering plansForDate, trips or recurrence.
  new MutationObserver(queueRefresh).observe(calendar, {childList: true});
  document.getElementById("profile-form")?.addEventListener("submit", queueRefresh);
  document.getElementById("profile-button")?.addEventListener("click", queueRefresh);
  window.addEventListener("popstate", () => {queueRefresh(); refreshOpenDay();});
  window.PlanRadarCalendar = {addButton, openEvent, renderDay};
  const route = new URLSearchParams(location.search);
  if (route.get("view") === "day" && route.get("date")) renderDay(route.get("date"));
  queueRefresh();
})();
