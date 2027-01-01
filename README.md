# PlanToGo

PlanToGo es una aplicación web mobile-first para organizar planes, fechas, tareas y ubicaciones entre grupos, reduciendo el caos de coordinación en chats.

## Stack del MVP

- Backend: Go, API REST y WebSockets
- Frontend: HTML5, CSS3 y JavaScript ES6+ sin frameworks
- Base de datos: PostgreSQL
- Mapas: Leaflet.js y Nominatim/OpenStreetMap
- PWA: manifest y Service Worker
- Despliegue: Railway mediante Docker

## Arranque local

1. Copia `.env.example` a `.env`.
2. Levanta PostgreSQL con `docker compose up -d db`.
3. Ejecuta la migración `migrations/000001_init.up.sql`.
4. Inicia la API con `go run ./cmd/api`.
5. Abre `http://localhost:8080`.

## Estructura

```text
/cmd/api
/internal/config
/internal/database
/internal/handlers
/internal/models
/internal/services
/internal/ws
/migrations
/web/static
/web/templates
```

## Seguridad de enlaces públicos

Los identificadores internos de planes y grupos no actúan como credenciales. El backend genera tokens aleatorios, almacena únicamente su hash SHA-256 y permite caducarlos o revocarlos.

## Estado

Bootstrap inicial del MVP en desarrollo.


## Descubrir planes de ocio

La sección Descubrir consulta exclusivamente eventos y actividades presenciales con fecha de celebración y ubicación: conciertos, festivales, monólogos, teatro, cine, flamenco, exposiciones, fiestas y actividades familiares. Las antiguas noticias, convocatorias y publicaciones oficiales se conservan en PostgreSQL, pero no se actualizan ni se devuelven en el catálogo de ocio.

### Fuentes y actualización automática

La [Agenda Cultural de Andalucía](https://www.juntadeandalucia.es/aaiicc/agendaculturaldeandalucia/actividades) se consulta por provincia y temática (espectáculos, cine, flamenco, exposiciones, fiestas y actividades infantiles y juveniles): 48 consultas generales más dos específicas de conciertos y festivales de música, hasta cinco páginas de espectáculos, fiestas y exposiciones y tres en las demás temáticas por consulta. Solo se extraen hechos publicados: título, fechas, recinto, horario y enlace. Gastronomía, mercadillos y subgéneros se clasifican cuando aparecen términos explícitos en el título o cartel. Las consultas musicales regionales recorren hasta doce páginas. Un segundo paso consulta progresivamente las fichas originales (hasta 12 por ciclo, revisión diaria), extrae precios textuales, artistas anunciados explícitamente, enlace al cartel original y enlace de entradas si están publicados. El buscador admite artistas y un plazo de hasta 365 días. Los datos ausentes no se inventan; no se copian imágenes. La cobertura no equivale a todas las carteleras comerciales: no incluye todavía fuentes privadas ni APIs de venta.

La aplicación ejecuta las migraciones al arrancar (incluidas `000011`, `000012`, `000013`, `000014` y `000015`). En Railway production el recolector integrado comprueba fuentes inmediatamente y cada cinco minutos; refresca las que no se han intentado en las últimas seis horas. El bloqueo en PostgreSQL evita duplicar ejecuciones. No requiere APIs de pago. Si Railway está suspendido, se reanuda al arrancar.

Variables opcionales: `RADAR_AUTO_REFRESH=true` para habilitar explícitamente, `RADAR_AUTO_REFRESH=false` para desactivar; `RADAR_REFRESH_INTERVAL=6h` (de 1h a 168h). Para una consulta manual, `go run ./cmd/radar` con la misma `DATABASE_URL` (o `plantogo-radar` en el contenedor).

### Calendario cultural personalizado

En Calendario, activa «Mostrar agenda cultural» y elige una provincia o todas las fuentes de Andalucía/España, y los colores de las categorías que te interesan. Las sugerencias se cargan solo para el rango visible (mes, semana o día) y se mantienen separadas de los planes confirmados. Las preferencias se guardan por perfil en el navegador; no se sincronizan entre dispositivos. Desde Descubrir o una sugerencia puedes añadir un evento como plan propio, seleccionando un día del rango y una hora en España peninsular. Si no consta una hora clara, se deja vacía para que el usuario la confirme. La importación es idempotente por evento y usuario, conserva título, recinto, precio y enlace de la fuente y no publica en grupos. El modelo de identidad es el mismo perfil por email de PlanToGo.

Además de la agenda de la Junta, se consultan la [programación cultural del Ayuntamiento de Cádiz](https://institucional.cadiz.es/programacion_cultural) (máximo cuatro páginas y fichas individuales, con pausa entre consultas) y los [datos abiertos de Madrid](https://datos.madrid.es/dataset/206974-0-agenda-eventos-culturales-100/resource/206974-4-agenda-eventos-culturales-100-csv) (CC BY 4.0, datos adaptados: filtrado y clasificación de eventos). No requieren credenciales. Se conservan únicamente los campos publicados y no se copian imágenes. Las series de Madrid con días excluidos o recurrencias ambiguas no se convierten en eventos diarios; se omiten si el rango no determina las fechas exactas. No se garantiza cobertura de toda España ni deduplicación entre fuentes con títulos o recintos diferentes. Ticketmaster y otras plataformas comerciales requieren una integración específica autorizada; no están conectadas aún.

### Ferias y ocio local

Se ha preparado un adaptador para el [Patronato Provincial de Turismo de Cádiz](https://www.cadizturismo.com/es/todos-los-eventos), pero permanece deshabilitado: la consulta automatizada de prueba recibió HTTP 403. No se vuelve a consultar automáticamente. Solo se habilitaría con acceso autorizado y verificación previa. La web enlaza a esta agenda y a la [agenda municipal de Jerez](https://www.jerez.es/eventos) como consultas externas, no como fuentes integradas. Las ferias tienen categoría propia; las romerías, carnavales y fiestas siguen en Fiestas y tradiciones. Si solo consta el municipio publicado por una fuente, se permite guardar el evento sin inventar un recinto.

El nuevo filtro «Municipio o lugar» funciona en Descubrir y en la configuración del calendario; coincide sin distinguir mayúsculas ni tildes con el municipio publicado o el lugar del evento. Las fuentes que no proporcionan municipio ni lo incluyen en el recinto pueden quedar fuera de este filtro. Para las ferias se amplía inicialmente el horizonte a doce meses al seleccionarlas en Descubrir. Los intervalos de varios días son periodos anunciados, no aseguran actividades cada día. No se conectan por ahora agendas cuya reutilización automatizada no esté clara; por ejemplo, la agenda regional de andalucia.org y la de Lebrija requieren revisar las condiciones u obtener autorización antes de incorporarlas al catálogo. La cobertura de cada localidad depende de lo que publiquen las fuentes.

### Comprobar un despliegue

Después de un merge, verifica que GitHub Pages publique `main` / `docs` y Railway despliegue el mismo commit. Abre `GET /api/v1/radar/items?kind=evento&limit=3` en el backend: debe contener `catalogue_version: 3` y solo eventos. `GET /api/v1/radar/sources` informa del estado de las fuentes. La web actualizada no mostrará artículos si el backend conserva una versión antigua. Recarga la PWA tras el despliegue; no hace falta borrar datos de usuario. Los eventos se muestran solo si tienen fecha válida y recinto o municipio publicado, no han finalizado y fueron vistos durante los últimos siete días. Si la fuente falla o el primer refresco está pendiente, se mostrará un catálogo vacío, no contenidos antiguos.

### Búsqueda avanzada y extensión ibérica

Descubrir admite varias provincias y categorías simultáneamente, fechas exactas inclusivas (hasta 366 días) y agrupación por fecha de inicio o provincia. Los eventos que se solapan con el intervalo también aparecen; se siguen excluyendo eventos terminados y registros obsoletos. Los contadores son de resultados cargados, no un total global. El parámetro `provinces` acepta nombres separados por comas; el parámetro anterior `province` continúa siendo válido de forma independiente. La opción Todas las fuentes incluye también los eventos sin provincia publicada. Cobertura actual: ocho provincias de Andalucía, Madrid, las cinco provincias de Castilla-La Mancha, las cuatro de Cataluña y las tres del País Vasco. El selector no anuncia provincias sin fuentes integradas.

Para ampliar España y Portugal se recomienda priorizar datos abiertos estructurados: [Agenda cultural Barcelona](https://datos.gob.es/es/catalogo/l01080193-agenda-cultural-de-la-ciudad-de-barcelona) y [Agenda Cultural de Lisboa](https://dados.cm-lisboa.pt/dataset/agenda-cultural-de-lisboa). Son candidatas, no fuentes activas. La siguiente fase requiere normalizar país, comunidad autónoma o distrito, provincia/municipio, lengua, moneda, zona horaria del evento (incluidas las islas) y licencias; validar fechas, precios, atribución y cancelaciones antes de activar cada fuente. No se debe convertir fechas u horarios portugueses a hora de Madrid sin conocer su zona original.


### Actividades flexibles y Castilla-La Mancha

El filtro «Qué buscas» distingue `kind=evento` (por defecto), `kind=actividad` (sin fechas de inicio/fin) y `kind=ocio` (ambos). Las fechas filtran solo los eventos; las actividades son opciones que el usuario puede añadir a cualquier día y hora futuros, no reservas ni garantías de disponibilidad. Los duplicados se evitan por usuario, actividad y fecha/hora elegida. El calendario automático sigue mostrando únicamente eventos fechados. La vista de planes de un día ofrece «Buscar actividades para este día» en la zona y localidad configuradas, incluso si las sugerencias automáticas están desactivadas; se elige manualmente la hora.

Se incorpora la [Agenda Cultural de Castilla-La Mancha](https://agendacultural.castillalamancha.es/) con atribución y enlaces originales, para Albacete, Ciudad Real, Cuenca, Guadalajara y Toledo. Se recogen los campos factuales publicados (título, localidad, recinto, fechas, tipo y, si están disponibles, horario y precio). Solo se considera flexible lo marcado como «Actividad permanente»; no se inventan horarios ni disponibilidad ni se reproducen imágenes o descripciones editoriales. Máximo tres páginas y doce fichas por provincia cada doce horas; los detalles no consultados pueden estar incompletos. No constituye un inventario exhaustivo de ocio comercial.

Las categorías senderismo, paintball, escape room, realidad virtual, turismo activo y visitas permanentes quedan preparadas para ampliar proveedores. De momento las actividades permanentes proceden de la agenda oficial regional; no hay una integración comercial de aventuras o salas de juego. El registro público regional de empresas de turismo activo se enlaza como consulta externa (el antiguo recurso de descarga no estaba accesible en la verificación).

Cine: se conserva la categoría de proyecciones culturales y un enlace directo a FilmAgenda. La [API de carteleras comerciales de FilmAgenda](https://data.filmagenda.es/docs) dispone de un adaptador opcional; requiere acceso de partner y su credencial privada como variable de Railway. Véase la sección de cine más abajo. No se muestran sesiones comerciales no verificadas.

Tras el despliegue, comprobar que el endpoint de búsqueda devuelve `flexible_activities: true` y `clm_search: true` además de `catalogue_version: 3`.

### Ampliación de fuentes y control de calidad

Se incorporan dos exportaciones públicas estructuradas, con consulta automática como máximo cada doce horas (o con menor frecuencia si el intervalo global es mayor):

- [Generalitat de Catalunya, Departament de Cultura — Agenda cultural por localizaciones](https://analisi.transparenciacatalunya.cat/d/rhpv-yr4f), Barcelona, Girona, Lleida y Tarragona. [Condiciones de reutilización](https://web.gencat.cat/ca/generalitat/dades-indicadors/dades-obertes/llicencies). Se conservan las fechas, ubicación, horario, precio y enlace de entradas explícito, sin reproducir imágenes ni textos editoriales. La fecha de actualización oficial procede de los metadatos de la API. Se excluyen fechas ocultas/aproximadas y actividades permanentes ocultas.
- [Gobierno Vasco — Kulturklik / Open Data Euskadi](https://opendata.euskadi.eus/catalogo/-/kulturklik-agenda-cultural/), Álava, Bizkaia y Gipuzkoa. Solo eventos presenciales con fechas y ubicación válidas; se excluyen conferencias, jornadas y concursos. Se conserva el enlace a la ficha cultural, sin copiar carteles ni textos editoriales. Los datos de Navarra que aparecen en la exportación no se incluyen en esta fase. Si la exportación pierde el símbolo de moneda, se indica que no consta en el dato sin asumir una moneda.

Se retiran de la búsqueda los registros ausentes tras una descarga completa y exitosa de estos dos catálogos; una descarga fallida o incompleta no marca desapariciones. Las referencias de los planes personales se conservan. Se descartan eventos cancelados o aplazados identificados expresamente, y duplicados exactos dentro del suministro; las sesiones con horarios diferentes se conservan. Los registros de estas dos fuentes dejan de mostrarse tras 48 horas sin nueva comprobación; los demás mantienen el límite de siete días.

La sección Estado de las fuentes informa del último intento, consulta correcta, estado (pendiente, incidencia, sin planes vigentes, sin consulta reciente o con planes) y número de fichas vigentes por canal, con horarios, precios/disponibilidad y enlace de entradas. Los recuentos no garantizan inventario total ni eventos únicos entre distintos canales. Los resultados nuevos mantienen atribución y enlaces originales, y son compatibles con filtros de provincia, región y calendario. Comprueba los campos `regional_sources: true` y `source_quality: true` tras desplegar.

Siguientes fuentes a evaluar antes de activar: agendas locales y recintos andaluces, [Institut Valencià de Cultura](https://ivc.gva.es/), agendas de Galicia, Aragón y Portugal, suministros de venta de entradas y registros turísticos con permiso de reutilización. No se declaran como fuentes activas hasta verificar datos, condiciones, fechas y cobertura.

### Cine: recintos y sesiones

En Descubrir, selecciona **Cines y salas** para localizar recintos por provincia, municipio o nombre. Esta búsqueda no depende de la fecha. La Agenda Cultural de Andalucía publica un directorio de espacios cinematográficos; PlanToGo consulta las fichas y enlaza su web/cartelera cuando se publica. También incluye una selección manual de quince enlaces directos, iniciada el 31/12/2026 y ampliada el 01/01/2027, incluida la provincia de Huelva (Artesiete Holea, La Dehesa Islantilla y Cortegana Cinema), además de Utrera, Dos Hermanas, Jerez, Sanlúcar, Chiclana, Ciudad Real y Amposta. Se completan las fichas del directorio de Punta Umbría y Lepe con enlaces a sus carteleras oficiales. No se copian sus horarios ni precios; es una lista revisada manualmente, no una importación automatizada de esas empresas. No es un censo exhaustivo.

**Cine · sesiones de películas** es una búsqueda separada de las proyecciones culturales. Para habilitar la fuente automática FilmAgenda, registra un acceso de partner en https://www.filmagenda.es/partners y crea `MFC_PARTNER_API_KEY` en las variables privadas del servicio Railway. Nunca pongas la clave en GitHub ni en el frontend. La API ofrece un acceso de registro gratuito sujeto a sus condiciones. La integración usa el snapshot de todas las ciudades, con filtros para Sevilla, Málaga, Granada, Madrid, Barcelona, Bilbao y Donostia (provincias que admite PlanToGo), atribución CC BY 4.0 del manifiesto y enlaces de sesión originales. No importa imágenes, precios no publicados ni URLs de compra inventadas. Solo se muestra una sesión futura con hora confirmada, y se retira si el snapshot supera 48 h. El calendario guarda la fecha y hora publicadas, no una reserva. Los cines sin sesiones aún pueden añadirse como planes flexibles. El API anuncia las provincias configuradas para FilmAgenda en `film_session_provinces`. Si todas las provincias seleccionadas quedan fuera de esa cobertura, o una búsqueda mixta configurada no devuelve sesiones, la búsqueda de sesiones presenta el directorio por separado, sin aplicar filtros de películas ni fechas a las salas. No confunde sus fichas con sesiones reales; si hay una selección mixta, avisa de la cobertura limitada. Para evitar saturar el radar, las sesiones FilmAgenda aparecen al buscar cine, un título/recinto concreto o seleccionar el ámbito de sesiones.

Para forzar solo FilmAgenda después de configurar o corregir su credencial, ejecuta `plantogo-radar -source filmagenda-sesiones` desde el contenedor (o `go run ./cmd/radar -source filmagenda-sesiones` con las variables del servicio). Omite las demás fuentes y el intervalo normal; si ya hay una actualización en curso, espera a que termine. El binario contiene las zonas horarias IANA, incluida Europe/Madrid, para trabajar también en Alpine sin tzdata instalado.

Sin clave, FilmAgenda muestra un estado de configuración pendiente y el directorio sigue disponible. El primer refresco automático posterior al despliegue carga las salas; se actualizan como máximo cada 24 horas en el scheduler. La cobertura y los horarios dependen de cada fuente, no garantizan todos los cines comerciales. 


### Descubrimiento de cines y costes Railway

El piloto de descubrimiento usa consultas limitadas de [OpenStreetMap/Overpass](https://wiki.openstreetmap.org/wiki/Overpass_API) en Huelva y Sevilla. Los registros de OSM están identificados por su fuente, URL de objeto y atribución **© OpenStreetMap contributors, ODbL 1.0** ([licencia](https://www.openstreetmap.org/copyright)); no son horarios, ni recintos operativos confirmados. Solo aparecen en «Cines y salas» (incluido el directorio alternativo cuando faltan sesiones), con prioridad inferior a los registros de fuentes directas. Se ocultan coincidencias exactas normalizadas con salas vigentes de fuentes directas; pueden persistir alias. El sitio indicado en OSM es un candidato sin verificar, no se consulta automáticamente. La fuente utiliza una lista cerrada de provincias/consultas, 72 h entre intentos del scheduler, tamaño máximo de 4 MiB y rechazo de snapshots vacíos, parciales o caducados. Respeta las directrices de uso y conserva las fichas anteriores ante errores. No se han activado recolectores de horarios de sitios privados: para cada plataforma se requiere una fuente autorizada y un adaptador probado. FilmAgenda se mantiene intacta.

Después del despliegue, para refrescar el piloto (uno por uno): `plantogo-radar -source osm-cines-huelva` y `plantogo-radar -source osm-cines-sevilla`. La migración 000019 añade ambos canales. La cobertura se limita a estas dos provincias; OpenStreetMap no garantiza exhaustividad ni actividad vigente.

La página [Costes Railway](docs/railway-costs.html) se abre desde Descubrir. Simula el coste con las tarifas editables de [Railway Pricing](https://docs.railway.com/pricing) consultadas el 01/01/2027; cuota mínima una vez por workspace, CPU, RAM, volumen, salida pública y carga estimada de un recolector separado. Las cifras de ejemplo no son datos de facturación. Introduce los promedios que observes en Metrics/Usage de Railway, sin compartir credenciales. Para evitar doble cómputo, deja desactivada la opción de coste de recolector separado si ya se incluye en el consumo de la API. El cálculo es local en el navegador; no consulta ni cambia la cuenta de Railway. Los impuestos, descuentos y proveedores externos quedan fuera.

El subconjunto del directorio derivado de OSM se puede consultar de forma separada y paginada, bajo ODbL, con `GET /api/v1/radar/items?kind=cines&directory_candidates=all&limit=100&offset=0`, opcionalmente filtrando la provincia. Incluye las coincidencias que se ocultan por deduplicación en la búsqueda ordinaria.

### Proyecciones públicas (migración 000020)

- `agenda-filmoteca`: programa oficial de Filmoteca de Andalucía, consulta programada como máximo cada 12 h. Se acepta una sesión solo con un día explícito y una hora única (o una hora identificada como proyección); los ciclos y horarios ambiguos se mantienen como eventos, no se inventan pases. El enriquecimiento de las fichas oficiales recoge sus precios y enlaces de reserva explícitos. Las filas con la misma URL de la Junta se consolidan en la fuente especializada.
- `huelva-teatros`: programación municipal del Gran Teatro, Casa Colón y otros recintos anunciados en el portal de entradas de Huelva, máximo cada 24 h. Extrae solo hechos publicados (título, fecha, recinto, categoría, hora y tarifa); no descarga carteles ni inicia compras, y no presume disponibilidad. El origen puede no exponer HTML interpretable a todos los clientes; el estado reflejará una incidencia, sin fabricar resultados. Las filas de este origen dejan de mostrarse tras 48 h sin confirmación. No se presupone que una página parcial permita cancelar eventos ausentes.
- `kind=sesiones` incluye proyecciones cinematográficas públicas con `event_showtime`, además de FilmAgenda. El estado de fuentes desglosa las sesiones futuras; las carteleras comerciales aún no autorizadas siguen siendo enlaces de consulta. No hacen falta credenciales nuevas.
- Tras el despliegue: `plantogo-radar -source agenda-filmoteca` y `plantogo-radar -source huelva-teatros` por separado. Tras actualizar, las fichas de Filmoteca van enriqueciéndose en segundo plano. Verificar los resultados locales antes de ampliar cobertura.
