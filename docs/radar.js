(() => {
  const section = document.getElementById("radar-section");
  if (!section) return;
  const form = section.querySelector("#radar-search");
  const results = section.querySelector("#radar-results");
  const status = section.querySelector("#radar-status");
  const more = section.querySelector("#radar-more");
  const sourceStatus = section.querySelector("#radar-source-status");
  const sourceList = section.querySelector("#radar-source-list");
  const labels = {noticia: "Noticia", convocatoria: "Convocatoria", normativa: "Publicación oficial", evento: "Evento"};
  const categories = {concierto: "Concierto", festival: "Festival", monologo: "Humor y monólogos", teatro: "Teatro y artes escénicas", cine: "Cine", flamenco: "Flamenco", espectaculo: "Espectáculo"};
  const kindSelect = form.elements.kind;
  const eventFilters = [...form.querySelectorAll("[data-event-filter]")];
  const toggleEventFilters = () => eventFilters.forEach(label => { label.hidden = kindSelect.value !== "evento"; label.querySelector("select").disabled = label.hidden; });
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
    badges.append(element("span", "radar-tag", (item.kind === "evento" && categories[item.category]) || labels[item.kind] || "Cultura"), element("span", "radar-region", item.province || item.region));
    const title = element("h3", "", item.title || "Sin título");
    const details = [item.source, date(item.published_at) ? "Publicado: " + date(item.published_at) : "Detectado: " + (date(item.first_seen_at) || "sin fecha")].filter(Boolean).join(" · ");
    card.append(badges, title);
    if (item.kind === "evento") {
      const start = date(item.event_start);
      const end = date(item.event_end);
      const range = start && end && start !== end ? start + " – " + end : start;
      if (range) card.append(element("p", "radar-event-date", range));
      if (item.venue) card.append(element("p", "radar-venue", item.venue));
      if (item.schedule) card.append(element("p", "radar-meta", item.schedule));
      card.append(element("p", "radar-meta", "Fuente: " + item.source));
    } else {
      card.append(element("p", "radar-meta", details));
    }
    if (item.summary) card.append(element("p", "radar-summary", item.summary));
    const url = safeLink(item.url);
    if (url) {
      const link = element("a", "secondary-button radar-link", item.kind === "evento" ? "Ver programa y entradas ↗" : "Ver fuente original ↗");
      link.href = url;
      link.target = "_blank";
      link.rel = "noopener noreferrer";
      card.append(link);
    }
    return card;
  }

  async function loadSources() {
    try {
      const response = await fetch(apiBase + "/api/v1/radar/sources", {cache: "no-store"});
      if (!response.ok) throw Error("No disponible");
      const data = await response.json();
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
      const items = Array.isArray(data.items) ? data.items : [];
      for (const item of items) results.append(renderItem(item));
      offset += items.length;
      more.hidden = !data.has_more;
      status.textContent = offset ? offset + " resultados mostrados." : (filters.get("kind") === "evento" ? "No hay próximos planes con estos filtros. Prueba otra provincia, categoría o plazo; el catálogo se actualiza automáticamente." : "No hay publicaciones recientes con estos filtros.");
    } catch (error) {
      if (error.name === "AbortError" || requestId !== sequence) return;
      status.textContent = "El catálogo cultural no está disponible. Inténtalo más tarde.";
    }
  }

  toggleEventFilters();
  kindSelect.addEventListener("change", () => { toggleEventFilters(); loadItems(true); });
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
