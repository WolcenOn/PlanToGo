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

La [Agenda Cultural de Andalucía](https://www.juntadeandalucia.es/aaiicc/agendaculturaldeandalucia/actividades) se consulta por provincia y temática (espectáculos, cine, flamenco, exposiciones, fiestas y actividades infantiles y juveniles): 48 consultas generales más dos específicas de conciertos y festivales de música, hasta cinco páginas de espectáculos y tres en las demás temáticas por consulta. Solo se extraen hechos publicados: título, fechas, recinto, horario y enlace. Gastronomía, mercadillos y subgéneros se clasifican cuando aparecen términos explícitos en el título o cartel. Las consultas musicales regionales recorren hasta doce páginas. Un segundo paso consulta progresivamente las fichas originales (hasta 12 por ciclo, revisión diaria), extrae precios textuales, artistas anunciados explícitamente, enlace al cartel original y enlace de entradas si están publicados. El buscador admite artistas y un plazo de hasta 365 días. Los datos ausentes no se inventan; no se copian imágenes. La cobertura no equivale a todas las carteleras comerciales: no incluye todavía fuentes privadas ni APIs de venta.

La aplicación ejecuta las migraciones al arrancar (incluidas `000011`, `000012`, `000013`, `000014` y `000015`). En Railway production el recolector integrado comprueba fuentes inmediatamente y cada cinco minutos; refresca las que no se han intentado en las últimas seis horas. El bloqueo en PostgreSQL evita duplicar ejecuciones. No requiere APIs de pago. Si Railway está suspendido, se reanuda al arrancar.

Variables opcionales: `RADAR_AUTO_REFRESH=true` para habilitar explícitamente, `RADAR_AUTO_REFRESH=false` para desactivar; `RADAR_REFRESH_INTERVAL=6h` (de 1h a 168h). Para una consulta manual, `go run ./cmd/radar` con la misma `DATABASE_URL` (o `plantogo-radar` en el contenedor).

### Calendario cultural personalizado

En Calendario, activa «Mostrar agenda cultural» y elige una provincia o todas las fuentes de Andalucía/España, y los colores de las categorías que te interesan. Las sugerencias se cargan solo para el rango visible (mes, semana o día) y se mantienen separadas de los planes confirmados. Las preferencias se guardan por perfil en el navegador; no se sincronizan entre dispositivos. Desde Descubrir o una sugerencia puedes añadir un evento como plan propio, seleccionando un día del rango y una hora en España peninsular. Si no consta una hora clara, se deja vacía para que el usuario la confirme. La importación es idempotente por evento y usuario, conserva título, recinto, precio y enlace de la fuente y no publica en grupos. El modelo de identidad es el mismo perfil por email de PlanToGo.

Además de la agenda de la Junta, se consultan la [programación cultural del Ayuntamiento de Cádiz](https://institucional.cadiz.es/programacion_cultural) (máximo cuatro páginas y fichas individuales, con pausa entre consultas) y los [datos abiertos de Madrid](https://datos.madrid.es/dataset/206974-0-agenda-eventos-culturales-100/resource/206974-4-agenda-eventos-culturales-100-csv) (CC BY 4.0, datos adaptados: filtrado y clasificación de eventos). No requieren credenciales. Se conservan únicamente los campos publicados y no se copian imágenes. Las series de Madrid con días excluidos o recurrencias ambiguas no se convierten en eventos diarios; se omiten si el rango no determina las fechas exactas. No se garantiza cobertura de toda España ni deduplicación entre fuentes con títulos o recintos diferentes. Ticketmaster y otras plataformas comerciales requieren una integración específica autorizada; no están conectadas aún.

### Ferias y ocio local

El [Patronato Provincial de Turismo de Cádiz](https://www.cadizturismo.com/es/todos-los-eventos) aporta eventos de toda la provincia. Se consultan hasta 45 fichas por refresco, como máximo una vez cada 24 horas en el recolector automático (con pausa entre solicitudes). Se utilizan únicamente hechos publicados: título, municipio, categoría, fechas completas de la ficha y URL original. Las fechas abreviadas de la lista sin año no se interpretan. Las ferias tienen categoría propia, las romerías, carnavales y fiestas siguen en Fiestas y tradiciones. Se excluyen eventos deportivos de esta fuente y no se copian descripciones, imágenes ni se inventan horarios, precios o recintos. Si solo consta el municipio, el evento se puede consultar y añadir a un plan con ese municipio, sin asignarle un recinto ficticio.

El nuevo filtro «Municipio o lugar» funciona en Descubrir y en la configuración del calendario; coincide sin distinguir mayúsculas ni tildes con el municipio publicado o el lugar del evento. Las fuentes que no proporcionan municipio ni lo incluyen en el recinto pueden quedar fuera de este filtro. Para las ferias se amplía inicialmente el horizonte a doce meses al seleccionarlas en Descubrir. Los intervalos de varios días son periodos anunciados, no aseguran actividades cada día. No se conectan por ahora agendas cuya reutilización automatizada no esté clara; por ejemplo, la agenda regional de andalucia.org y la de Lebrija requieren revisar las condiciones u obtener autorización antes de incorporarlas al catálogo. La cobertura de cada localidad depende de lo que publiquen las fuentes.

### Comprobar un despliegue

Después de un merge, verifica que GitHub Pages publique `main` / `docs` y Railway despliegue el mismo commit. Abre `GET /api/v1/radar/items?kind=evento&limit=3` en el backend: debe contener `catalogue_version: 3` y solo eventos. `GET /api/v1/radar/sources` informa del estado de las fuentes. La web actualizada no mostrará artículos si el backend conserva una versión antigua. Recarga la PWA tras el despliegue; no hace falta borrar datos de usuario. Los eventos se muestran solo si tienen fecha y lugar válidos, no han finalizado y fueron vistos durante los últimos siete días. Si la fuente falla o el primer refresco está pendiente, se mostrará un catálogo vacío, no contenidos antiguos.
