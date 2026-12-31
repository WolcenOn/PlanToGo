(() => {
  const section = document.getElementById("radar-section");
  if (!section) return;
  const form = section.querySelector("#radar-search");
  const results = section.querySelector("#radar-results");
  const status = section.querySelector("#radar-status");
  const more = section.querySelector("#radar-more");
  const sourceStatus = section.querySelector("#radar-source-status");
  const sourceList = section.querySelector("#radar-source-list");
  const categories = {concierto: "Concierto", festival: "Festival", monologo: "Humor y monólogos", teatro: "Teatro y artes escénicas", cine: "Cine", flamenco: "Flamenco", espectaculo: "Espectáculo", exposicion: "Exposición", feria: "Feria", fiesta: "Fiestas y tradiciones", familiar: "Plan en familia", gastronomia: "Gastronomía", mercado: "Mercadillo"};
  const limit = 30;
  let offset = 0;
  let sequence = 0;
  let activeRequest;
  let loaded = false;
  let filters = new URLSearchParams();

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
    const card = element("article", "radar-item");
    const badges = element("div", "radar-tags");
    badges.append(element("span", "radar-tag", categories[item.category] || "Plan"), element("span", "radar-region", item.province || item.region));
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
    card.append(element("p", "radar-meta", "Fuente: " + item.source));
    if (item.summary) card.append(element("p", "radar-summary", item.summary));
    const actions = element("div", "radar-actions");
    for (const [raw, label, style] of [
      [item.ticket_url, "Entradas ↗", "primary-button"],
      [item.poster_url, "Ver cartel original ↗", "secondary-button"],
      [item.url, "Fuente y detalles ↗", "secondary-button"]
    ]) {
      const url = safeLink(raw);
      if (!url) continue;
      const link = element("a", style + " radar-link", label);
      link.href = url;
      link.target = "_blank";
      link.rel = "noopener noreferrer";
      actions.append(link);
    }
    if (window.PlanRadarCalendar) actions.append(window.PlanRadarCalendar.addButton(item));
    if (actions.childElementCount) card.append(actions);
    return card;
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
      sourceStatus.textContent = sources.length + " fuentes configuradas · " + ok + " actualizadas" + (errors ? " · " + errors + " con incidencias" : "");
      sourceList.replaceChildren(...sources.map(item => {
        const label = item.status === "ok" ? "Última consulta: " + (date(item.last_success_at) || "sin fecha") : item.status === "error" ? "Incidencia de actualización" : "Pendiente de primera consulta";
        return element("li", "", item.name + " — " + label);
      }));
    } catch {
      sourceStatus.textContent = "Estado de las fuentes no disponible.";
    }
  }

  async function loadItems(reset = false) {
    loaded = true;
    if (reset) {
      offset = 0;
      filters = new URLSearchParams(new FormData(form));
      if (filters.get("province") === "__andalucia") {
        filters.delete("province"); filters.set("region", "Andalucía");
      }
      results.replaceChildren();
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
      if (!response.ok) throw Error("No disponible");
      const data = await response.json();
      if (requestId !== sequence) return;
      if (data.catalogue_version !== 3 || (params.get("locality") && !data.locality_search)) {
        status.textContent = "La agenda de ocio está pendiente de actualización en el servidor. No se mostrarán noticias ni publicaciones antiguas.";
        return;
      }
      const rawItems = Array.isArray(data.items) ? data.items : [];
      const items = rawItems.filter(item => item.kind === "evento" && date(item.event_start) && (item.venue || item.municipality));
      for (const item of items) results.append(renderItem(item));
      offset += rawItems.length;
      more.hidden = !data.has_more || rawItems.length === 0;
      const count = results.childElementCount;
      status.textContent = count ? count + " planes mostrados." : "No hay próximos planes con estos filtros. Prueba otro municipio, provincia, categoría o plazo, o consulta el estado de las fuentes.";
    } catch (error) {
      if (error.name === "AbortError" || requestId !== sequence) return;
      status.textContent = "El catálogo cultural no está disponible. Inténtalo más tarde.";
    }
  }

  form.elements.category.addEventListener("change", () => {
    if (["festival", "feria"].includes(form.elements.category.value) && form.elements.days.value === "30") {
      form.elements.days.value = "365";
    }
    loadItems(true);
  });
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
