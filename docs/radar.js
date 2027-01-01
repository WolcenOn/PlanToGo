(() => {
  const section = document.getElementById("radar-section");
  if (!section) return;
  const form = section.querySelector("#radar-search");
  const results = section.querySelector("#radar-results");
  const status = section.querySelector("#radar-status");
  const more = section.querySelector("#radar-more");
  const sourceStatus = section.querySelector("#radar-source-status");
  const sourceList = section.querySelector("#radar-source-list");
  const categories = {concierto: "Concierto", festival: "Festival", monologo: "Humor y monólogos", teatro: "Teatro y artes escénicas", cine: "Cine", flamenco: "Flamenco", espectaculo: "Espectáculo", exposicion: "Exposición", feria: "Feria", fiesta: "Fiestas y tradiciones", familiar: "Plan en familia", gastronomia: "Gastronomía", mercado: "Mercadillo", senderismo: "Senderismo", paintball: "Paintball", escape: "Escape room", realidadvirtual: "Realidad virtual", turismoactivo: "Turismo activo", visita: "Visita permanente"};
  const limit = 30;
  const regionalProvinces = ["Barcelona", "Girona", "Lleida", "Tarragona", "Álava", "Bizkaia", "Gipuzkoa"];
  const sourceCatalogues = {
    "catalunya-agenda": "https://analisi.transparenciacatalunya.cat/d/rhpv-yr4f",
    "euskadi-kulturklik": "https://opendata.euskadi.eus/catalogo/-/kulturklik-agenda-cultural/",
    "agenda-cines-andalucia": "https://www.juntadeandalucia.es/aaiicc/agendaculturaldeandalucia/espacios/cines",
    "osm-cines-huelva": "https://www.openstreetmap.org/copyright",
    "osm-cines-sevilla": "https://www.openstreetmap.org/copyright",
    "filmagenda-sesiones": "https://www.filmagenda.es/partners",
    "agenda-filmoteca": "https://www.juntadeandalucia.es/aaiicc/agendaculturaldeandalucia/actividades/filmoteca-de-andalucia",
    "huelva-teatros": "https://entradas.huelva.es/"
  };
  let offset = 0;
  let sequence = 0;
  let activeRequest;
  let loaded = false;
  let filters = new URLSearchParams();
  let shownItems = [];
  let fallbackCinemas = [];
  let groupBy = "date";
  const provinceInputs = [...form.querySelectorAll('[name="selectedProvince"]')];
  const categoryInputs = [...form.querySelectorAll('[name="selectedCategory"]')];
  const provinceCount = section.querySelector("#radar-province-count");
  const categoryCount = section.querySelector("#radar-category-count");
  const dateRange = section.querySelector("#radar-date-range");
  const filterError = section.querySelector("#radar-filter-error");
  const viewToolbar = section.querySelector("#radar-view-toolbar");
  const groupButtons = [...viewToolbar.querySelectorAll("[data-radar-group]")];
  const dayMillis = 86400000;
  const todayKey = () => new Intl.DateTimeFormat("sv-SE", {timeZone: "Europe/Madrid", year: "numeric", month: "2-digit", day: "2-digit"}).format(new Date());
  const dayKey = (base, offset) => new Date(Date.parse(base + "T00:00:00Z") + offset * dayMillis).toISOString().slice(0, 10);
  const selected = inputs => inputs.filter(input => input.checked).map(input => input.value);

  function updateFilterCounts() {
    const n = selected(provinceInputs).length;
    provinceCount.textContent = n === provinceInputs.length ? "Todas las fuentes" : n === 1 ? selected(provinceInputs)[0] : n + " seleccionadas";
    const k = selected(categoryInputs).length;
    categoryCount.textContent = !k || k === categoryInputs.length ? "Todas" : k === 1 ? categories[selected(categoryInputs)[0]] : k + " seleccionadas";
  }

  function updateDateRange() {
    const cinemas = form.elements.scope.value === "cines";
    const cinemaScope = cinemas || form.elements.scope.value === "sesiones";
    form.elements.when.disabled = cinemas;
    for (const input of categoryInputs) input.disabled = cinemaScope;
    const custom = !cinemas && form.elements.when.value === "custom";
    dateRange.hidden = !custom;
    for (const input of [form.elements.from, form.elements.to]) {
      input.disabled = !custom;
      input.required = custom;
    }
    if (custom) {
      const today = todayKey();
      form.elements.from.min = today;
      form.elements.to.min = today;
      if (!form.elements.from.value) form.elements.from.value = today;
      if (!form.elements.to.value) form.elements.to.value = dayKey(today, 29);
    }
  }

  function searchParams() {
    const provinces = selected(provinceInputs);
    if (!provinces.length) throw Error("Selecciona al menos una provincia.");
    const params = new URLSearchParams({kind: form.elements.scope.value});
    if (form.elements.q.value.trim()) params.set("q", form.elements.q.value.trim());
    if (form.elements.locality.value.trim()) params.set("locality", form.elements.locality.value.trim());
    if (provinces.length === 1) params.set("province", provinces[0]);
    else if (provinces.length !== provinceInputs.length) params.set("provinces", provinces.join(","));
    const chosenCategories = selected(categoryInputs);
    if (["cines", "sesiones"].includes(params.get("kind"))) params.set("category", "cine");
    else if (chosenCategories.length && chosenCategories.length !== categoryInputs.length) params.set("categories", chosenCategories.join(","));
    if (params.get("kind") === "cines") return params;
    const when = form.elements.when.value;
    if (when === "custom") {
      const from = form.elements.from.value, to = form.elements.to.value;
      const duration = Date.parse(to + "T00:00:00Z") - Date.parse(from + "T00:00:00Z");
      if (!from || !to || !Number.isFinite(duration) || from < todayKey() || duration < 0 || duration > 365 * dayMillis) {
        throw Error("Elige fechas desde hoy, en orden y con un máximo de 366 días (ambos incluidos).");
      }
      params.set("from", from); params.set("to", to);
    } else if (when) params.set("days", when);
    return params;
  }

  const apiBase = String(window.APP_CONFIG?.API_BASE_URL || window.location.origin).replace(/\/$/, "");
  const date = value => {
    const parsed = value ? new Date(value) : null;
    return parsed && !Number.isNaN(parsed.getTime()) ? new Intl.DateTimeFormat("es-ES", {dateStyle: "medium", timeZone: "Europe/Madrid"}).format(parsed) : null;
  };

  function element(tag, className, value) {
    const node = document.createElement(tag);
    if (className) node.className = className;
    if (value) node.textContent = value;
    return node;
  }

  function safeLink(raw) {
    try {
      const url = new URL(raw);
      return ["https:", "http:"].includes(url.protocol) && !url.username && !url.password ? url.href : null;
    } catch { return null; }
  }

  function renderItem(item) {
    const flexible = item.kind === "actividad";
    const card = element("article", flexible ? "radar-item radar-flexible-item" : "radar-item");
    const badges = element("div", "radar-tags");
    badges.append(element("span", "radar-tag", categories[item.category] || "Plan"), element("span", "radar-region", item.province || item.region));
    if (flexible) badges.append(element("span", "radar-flexible-tag", item.directory_candidate ? "Cine localizado · pendiente de verificar" : item.cinema_venue ? "Cine / sala" : "Sin fecha fija"));
    if (item.showtime_at) badges.append(element("span", "radar-flexible-tag", "Sesión confirmada"));
    const title = element("h3", "", item.title || "Sin título");
    card.append(badges, title);
    const start = date(item.event_start);
    const end = date(item.event_end);
    const range = start && end && start !== end ? start + " – " + end : start;
    if (range) card.append(element("p", "radar-event-date", range));
    if (start && end && start !== end && !item.venue) card.append(element("p", "radar-meta", "Periodo anunciado · consulta los días y horarios del programa."));
    if (item.municipality) card.append(element("p", "radar-venue", item.municipality));
    if (item.venue && item.venue !== item.municipality) card.append(element("p", "radar-venue", item.venue));
    if (!item.venue && item.municipality) card.append(element("p", "radar-meta", "Recinto no especificado; consulta la fuente."));
    if (item.schedule) card.append(element("p", "radar-meta", item.schedule));
    if (flexible && !item.directory_candidate) card.append(element("p", "radar-meta", item.cinema_venue ? "Consulta películas, sesiones, disponibilidad y precios en la cartelera del cine." : "Elige día y hora; consulta apertura y reserva con la fuente."));
    if (item.price_text) {
      card.append(element("p", "radar-price", item.price_text));
    } else if (item.category === "concierto" || item.category === "festival") {
      card.append(element("p", "radar-meta", item.details_checked_at ? "Precio no publicado" : "Consulta el precio en la fuente"));
    }
    if (item.lineup_text) {
      const lineup = element("p", "radar-lineup");
      lineup.append(element("strong", "", "Artistas anunciados: "), document.createTextNode(item.lineup_text));
      card.append(lineup);
    }
    card.append(element("p", "radar-meta", "Fuente: " + item.source + (item.last_seen_at && item.source !== "PlanToGo · enlaces oficiales de salas" ? " · Consultado: " + date(item.last_seen_at) : "")));
    if (item.source_attribution) card.append(element("p", "radar-meta", item.source_attribution + " · Selección y formato adaptados por PlanToGo."));
    if (item.source_updated_at) card.append(element("p", "radar-meta", (item.source === "PlanToGo · enlaces oficiales de salas" ? "Revisión del catálogo manual: " : "Actualización del catálogo original: ") + date(item.source_updated_at)));
    if (item.summary) card.append(element("p", "radar-summary", item.summary));
    const actions = element("div", "radar-actions");
    for (const [raw, label, style] of [
      [item.website_url, item.directory_candidate ? "Web indicada (sin verificar) ↗" : "Web / cartelera oficial ↗", "primary-button"],
      [item.ticket_url, "Entradas ↗", "primary-button"],
      [item.poster_url, "Ver cartel original ↗", "secondary-button"],
      [item.url === item.website_url ? "" : item.url, item.directory_candidate ? "Ver ubicación en OpenStreetMap ↗" : item.showtime_at ? "Ver sesión original ↗" : "Fuente y detalles ↗", "secondary-button"]
    ]) {
      const url = safeLink(raw);
      if (!url) continue;
      const link = element("a", style + " radar-link", label);
      link.href = url;
      link.target = "_blank";
      link.rel = "noopener noreferrer";
      actions.append(link);
    }
    if (window.PlanRadarCalendar && !item.directory_candidate) actions.append(window.PlanRadarCalendar.addButton(item, filters.get("from") || undefined));
    if (actions.childElementCount) card.append(actions);
    return card;
  }

  function renderResults() {
    const groups = new Map();
    const threshold = filters.get("from") || todayKey();
    for (const item of shownItems) {
      const start = item.event_start ? item.event_start.slice(0, 10) : "~flex";
      const key = groupBy === "province" ? (item.province || "Provincia sin precisar") : (start === "~flex" ? start : start < threshold ? "" : start);
      if (!groups.has(key)) groups.set(key, []);
      groups.get(key).push(item);
    }
    const ordered = [...groups.entries()].sort(([a],[b]) => groupBy === "province" ? a.localeCompare(b, "es") : a.localeCompare(b));
    const nodes = ordered.map(([key, items]) => {
      const group = element("section", "radar-result-group");
      const heading = element("h3", "radar-group-title", groupBy === "province" ? key : key === "~flex" ? (filters.get("kind") === "cines" ? "Cines y salas" : "Actividades flexibles · elige el día") : key ? date(key) : "Ya iniciados al comienzo del periodo");
      heading.append(element("span", "radar-group-count", items.length + (items.length === 1 ? " plan" : " planes")));
      const cards = element("div", "radar-group-grid");
      for (const item of [...items].sort((a,b) => (a.event_start || "9999").localeCompare(b.event_start || "9999") || (a.showtime_at || "").localeCompare(b.showtime_at || "") || a.title.localeCompare(b.title, "es"))) cards.append(renderItem(item));
      group.append(heading, cards);
      return group;
    });
    if (fallbackCinemas.length) {
      const group = element("section", "radar-result-group");
      group.append(element("h3", "radar-group-title", "Cines y carteleras oficiales · sin sesiones importadas"));
      group.append(element("p", "radar-meta", "Estas fichas respetan las provincias y el municipio o lugar seleccionados. La búsqueda por película y las fechas no se aplican al directorio; algunas fichas son ubicaciones aún sin cartelera verificada."));
      const cards = element("div", "radar-group-grid");
      for (const item of [...fallbackCinemas].sort((a,b) => a.title.localeCompare(b.title, "es"))) cards.append(renderItem(item));
      group.append(cards);
      nodes.push(group);
    }
    results.replaceChildren(...nodes);
    viewToolbar.hidden = shownItems.length === 0;
  }

  async function loadSources() {
    try {
      const response = await fetch(apiBase + "/api/v1/radar/sources", {cache: "no-store"});
      if (!response.ok) throw Error("No disponible");
      const data = await response.json();
      if (data.catalogue_version !== 3) { sourceStatus.textContent = "El servidor todavía no está actualizado a la agenda de ocio."; return; }
      const sources = Array.isArray(data.sources) ? data.sources : [];
      const ok = sources.filter(item => item.status === "ok").length;
      const errors = sources.filter(item => item.status === "error").length;
      const empty = sources.filter(item => item.status === "empty").length;
      const stale = sources.filter(item => item.status === "stale").length;
      const pending = sources.filter(item => item.status === "pending").length;
      const configuration = sources.filter(item => item.status === "configuration").length;
      sourceStatus.textContent = sources.length + " canales configurados · " + ok + (data.source_quality ? " con planes vigentes" : " actualizados") + (errors ? " · " + errors + " con incidencias" : "") + (empty ? " · " + empty + " sin planes vigentes" : "") + (stale ? " · " + stale + " sin consulta reciente" : "") + (pending ? " · " + pending + " pendientes" : "") + (configuration ? " · " + configuration + " por configurar" : "");
      sourceList.replaceChildren(...sources.map(item => {
        const labels = {ok: "Consultada", error: "Incidencia de actualización", empty: "Sin planes vigentes", stale: "Sin consulta reciente", pending: "Pendiente de primera consulta", configuration: "Requiere acceso a la API de FilmAgenda"};
        const row = element("li", "", item.name + " — " + (labels[item.status] || "Estado desconocido"));
        if (item.last_success_at) row.append(element("p", "radar-meta", (item.id === "cines-enlaces-oficiales" ? "Última carga del catálogo manual: " : "Última consulta correcta: ") + new Date(item.last_success_at).toLocaleString("es-ES", {timeZone: "Europe/Madrid"})));
        if (item.source_updated_at) row.append(element("p", "radar-meta", (item.id === "cines-enlaces-oficiales" ? "Última revisión del catálogo manual: " : "Actualización publicada: ") + new Date(item.source_updated_at).toLocaleString("es-ES", {timeZone: "Europe/Madrid"})));
        if (item.last_attempt_at && item.status === "error") row.append(element("p", "radar-meta", "Último intento: " + new Date(item.last_attempt_at).toLocaleString("es-ES", {timeZone: "Europe/Madrid"})));
        if (data.source_quality) row.append(element("p", "radar-meta", item.events + " eventos · " + item.activities + " actividades · " + item.with_schedule + " con horario · " + item.with_price + " con tarifa publicada · " + item.with_tickets + " con entradas" + (item.with_sessions ? " · " + item.with_sessions + " sesiones confirmadas" : "")));
        if (sourceCatalogues[item.id]) {
          const link = element("a", "radar-link", "Catálogo original y condiciones");
          link.href = sourceCatalogues[item.id]; link.target = "_blank"; link.rel = "noopener noreferrer";
          row.append(link);
        }
        return row;
      }));
    } catch {
      sourceStatus.textContent = "Estado de las fuentes no disponible.";
    }
  }

  async function loadItems(reset = false) {
    loaded = true;
    if (reset) {
      try {
        filters = searchParams();
        filterError.hidden = true;
        filterError.textContent = "";
      } catch (error) {
        filterError.textContent = error.message;
        filterError.hidden = false;
        return;
      }
      offset = 0;
      shownItems = [];
      fallbackCinemas = [];
      renderResults();
    }
    const requestId = ++sequence;
    activeRequest?.abort();
    activeRequest = new AbortController();
    const params = new URLSearchParams(filters);
    params.set("limit", String(limit));
    params.set("offset", String(offset));
    more.hidden = true;
    status.textContent = "Consultando el radar…";
    try {
      const response = await fetch(apiBase + "/api/v1/radar/items?" + params, {signal: activeRequest.signal, cache: "no-store"});
      if (!response.ok) {
        if (response.status === 400 && ["cines", "sesiones"].includes(params.get("kind"))) throw Error("El servidor todavía no está actualizado a la búsqueda de cines.");
        if (response.status === 400 && params.has("from")) throw Error("El servidor aún no admite este intervalo de fechas o el filtro no es válido.");
        throw Error("El catálogo cultural no está disponible. Inténtalo más tarde.");
      }
      const data = await response.json();
      const chosenProvinces = (params.get("provinces") || params.get("province") || "").split(",");
      const needsRegional = chosenProvinces.some(p => regionalProvinces.includes(p)) || (!params.has("provinces") && !params.has("province"));
      if (requestId !== sequence) return;
      if (data.catalogue_version !== 3 || (params.get("locality") && !data.locality_search) ||
          (params.has("provinces") && !data.multi_province_search) || !data.flexible_activities || !data.clm_search || (needsRegional && !data.regional_sources) || (params.has("from") && !data.range_search_days)) {
        status.textContent = "La agenda de ocio está pendiente de actualización en el servidor. No se mostrarán noticias ni publicaciones antiguas.";
        return;
      }
      const scope = params.get("kind");
      if (["cines", "sesiones"].includes(scope) && !data.cinema_search) { status.textContent = "La búsqueda de cines está pendiente de actualización en el servidor."; return; }
      const rawItems = Array.isArray(data.items) ? data.items : [];
      const items = rawItems.filter(item => (scope === "cines" ? item.cinema_venue && item.kind === "actividad" : scope === "sesiones" ? item.kind === "evento" && item.showtime_at : true) && (item.kind === "evento" && params.get("kind") !== "actividad" && date(item.event_start) || item.kind === "actividad" && !item.event_start && params.get("kind") !== "evento") && (item.venue || item.municipality));
      const known = new Set(shownItems.map(item => item.id));
      for (const item of items) if (!known.has(item.id)) { shownItems.push(item); known.add(item.id); }
      offset += rawItems.length;
      more.hidden = !data.has_more || rawItems.length === 0;
      renderResults();
      const count = shownItems.length;
      const noun = scope === "cines" ? " cines y salas" : scope === "sesiones" ? " sesiones" : " planes mostrados";
      status.textContent = count ? count + noun + (more.hidden ? "." : " · hay más resultados.") : scope === "sesiones" && !data.film_sessions_configured ? (data.public_cinema_sessions ? "No hay proyecciones confirmadas con estos filtros. FilmAgenda está pendiente de configurar." : "Las sesiones automáticas de FilmAgenda están pendientes de configurar. Mientras tanto, busca Cines y salas para consultar sus carteleras oficiales.") : scope === "cines" ? "No hay salas registradas con estos filtros. Amplía las provincias o consulta los directorios externos." : "No hay próximos planes con estos filtros. Prueba otras provincias, categorías o fechas, o consulta el estado de las fuentes.";
      if (scope === "sesiones" && Array.isArray(data.film_session_provinces)) {
        const requested = chosenProvinces.filter(Boolean);
        const selectedProvinces = requested.length ? requested : provinceInputs.map(input => input.value);
        const unsupported = selectedProvinces.filter(p => !data.film_session_provinces.includes(p));
        if (data.public_cinema_sessions && count) {
          if (unsupported.length) status.textContent += " FilmAgenda no cubre " + unsupported.join(", ") + "; las proyecciones de otras fuentes también se incluyen.";
        } else if ((data.public_cinema_sessions && !count && unsupported.length) || (!data.public_cinema_sessions && (unsupported.length === selectedProvinces.length || (data.film_sessions_configured && !count && unsupported.length)))) {
          const coverageMessage = data.public_cinema_sessions
            ? "No hay sesiones confirmadas con estos filtros. FilmAgenda aún no ofrece sesiones en " + unsupported.join(", ") + "."
            : unsupported.length === selectedProvinces.length
            ? "FilmAgenda aún no ofrece sesiones en " + unsupported.join(", ") + "."
            : "No hay sesiones importadas con estos filtros. FilmAgenda solo cubre " + data.film_session_provinces.join(", ") + ".";
          status.textContent = coverageMessage + " Consultando las carteleras de las salas registradas…";
          const directory = new URLSearchParams({kind: "cines", category: "cine", limit: "100"});
          for (const key of ["province", "provinces", "region", "locality"]) {
            if (params.has(key)) directory.set(key, params.get(key));
          }
          // No film-title/date filters on a directory of flexible venues.
          try {
            const response = await fetch(apiBase + "/api/v1/radar/items?" + directory, {signal: activeRequest.signal, cache: "no-store"});
            if (requestId !== sequence) return;
            if (!response.ok) throw Error("Directorio no disponible");
            const directoryData = await response.json();
            if (requestId !== sequence) return;
            if (directoryData.catalogue_version !== 3 || !directoryData.cinema_search) throw Error("Directorio no disponible");
            fallbackCinemas = (Array.isArray(directoryData.items) ? directoryData.items : []).filter(item => item.cinema_venue && item.kind === "actividad" && !item.event_start && (item.venue || item.municipality));
            status.textContent = coverageMessage + " " + (fallbackCinemas.length ? fallbackCinemas.length + " cines y salas con ficha; consulta las carteleras disponibles y verifica las ubicaciones pendientes." + (directoryData.has_more ? " Para ver más salas, selecciona Cines y salas." : "") : "No hay salas registradas con estos filtros.");
            renderResults();
          } catch (error) {
            if (error.name === "AbortError" || requestId !== sequence) return;
            status.textContent = coverageMessage + " El directorio no está disponible en este momento.";
          }
        } else if (!data.public_cinema_sessions && (!requested.length || unsupported.length)) {
          status.textContent += " Cobertura de sesiones automáticas limitada a: " + data.film_session_provinces.join(", ") + ". Para otras provincias, selecciona Cines y salas.";
        }
      }
    } catch (error) {
      if (error.name === "AbortError" || requestId !== sequence) return;
      status.textContent = error.message || "El catálogo cultural no está disponible. Inténtalo más tarde.";
      if (shownItems.length) more.hidden = false;
    }
  }

  for (const input of [...provinceInputs, ...categoryInputs]) input.addEventListener("change", updateFilterCounts);
  for (const button of form.querySelectorAll("[data-radar-provinces]")) button.addEventListener("click", () => {
    const preset = button.dataset.radarProvinces;
    for (const input of provinceInputs) input.checked = preset === "all" || (preset === "andalucia" && ["Almería","Cádiz","Córdoba","Granada","Huelva","Jaén","Málaga","Sevilla"].includes(input.value)) || (preset === "clm" && ["Albacete","Ciudad Real","Cuenca","Guadalajara","Toledo"].includes(input.value)) || (preset === "catalunya" && regionalProvinces.slice(0,4).includes(input.value)) || (preset === "euskadi" && regionalProvinces.slice(4).includes(input.value));
    updateFilterCounts();
  });
  form.querySelector("#radar-all-categories").addEventListener("click", () => {
    for (const input of categoryInputs) input.checked = false;
    updateFilterCounts();
  });
  form.elements.when.addEventListener("change", updateDateRange);
  form.elements.scope.addEventListener("change", updateDateRange);
  for (const button of groupButtons) button.addEventListener("click", () => {
    groupBy = button.dataset.radarGroup;
    for (const choice of groupButtons) choice.setAttribute("aria-pressed", String(choice === button));
    renderResults();
  });
  updateFilterCounts();
  updateDateRange();
  form.addEventListener("submit", event => {
    event.preventDefault();
    loadItems(true);
    loadSources();
  });
  more.addEventListener("click", () => loadItems());
  const openButton = document.querySelector('[data-scroll="radar-section"]');
  openButton?.addEventListener("click", () => {
    if (!loaded) loadItems(true);
    loadSources();
  });
  if ("IntersectionObserver" in window) {
    const observer = new IntersectionObserver(entries => {
      if (entries.some(entry => entry.isIntersecting)) {
        if (!loaded) loadItems(true);
        loadSources();
        observer.disconnect();
      }
    });
    observer.observe(section);
  } else {
    loadItems(true);
    loadSources();
  }
})();
