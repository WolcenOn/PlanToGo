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


## Radar Cultural (piloto)

Radar Cultural añade un catálogo público de actualidad, convocatorias y publicaciones oficiales a la sección **Descubrir**. La primera versión no utiliza una API de IA ni genera fechas de eventos.

### Ejecutar una actualización

1. Arranca la API con la base de datos configurada; aplica automáticamente la migración `000010_radar_cultural`.
2. En otro proceso, con la misma variable `DATABASE_URL`, ejecuta:
   ```bash
   go run ./cmd/radar
   ```
3. Consulta `GET /api/v1/radar/items` y `GET /api/v1/radar/sources`. Ejemplo: `/api/v1/radar/items?q=flamenco&kind=noticia&limit=30`.
4. Si pruebas la interfaz localmente, configura el `API_BASE_URL` de `docs/config.js` apuntando a tu API de pruebas (no a producción).

El comando manual del agente ejecuta una sola actualización y termina. Guarda los resultados que han tenido éxito aunque otras fuentes fallen y devuelve un código de error si hay incidencias. Las fuentes fallidas pueden revisarse en los registros y en la sección Descubrir. El catálogo conserva el título, un extracto breve, el enlace original, la procedencia y la fecha de publicación si la fuente la declara. La fecha de detección no es una fecha de celebración ni un plazo de solicitud.

### Actualización automática en el servicio existente de Railway

En el entorno `production` de Railway, el backend inicia el recolector en segundo plano tras las migraciones. Comprueba las fuentes al arrancar y cada cinco minutos; solo consulta cada fuente si no se ha intentado recientemente (intervalo predeterminado: 6 horas). El reinicio o un nuevo despliegue no repite las consultas recientes. El bloqueo en PostgreSQL evita ejecuciones simultáneas con otras réplicas o con el comando manual.

No hace falta crear otro servicio ni configurar claves API. El consumo de CPU, memoria y red sigue contabilizándose en Railway. Si el servicio está apagado o suspendido, el recolector no se ejecuta hasta el próximo arranque.

Variables opcionales:
- `RADAR_AUTO_REFRESH=false`: desactivar la actualización automática. Fuera de Railway production está desactivada por defecto; `true` permite habilitarla explícitamente.
- `RADAR_REFRESH_INTERVAL=6h`: intervalo de actualización (mínimo 1h, máximo 168h).

Después del despliegue, consulta `GET /api/v1/radar/sources` para comprobar los estados y revisa la sección Descubrir. Las fuentes fallidas no impiden el inicio del backend.

**Alternativa:** para una ejecución independiente incluso cuando la API está suspendida, desactiva el recolector integrado y crea un servicio Railway con el mismo Dockerfile, una referencia a `DATABASE_URL`, el comando `plantogo-radar` y cron `0 */6 * * *` (UTC).

### Fuentes iniciales

Diez canales RSS y Atom, no diez portales independientes: Junta de Andalucía (noticias y BOJA), BOE (ayudas, becas, premios y legislación cultural) y Cádiz Cultura (arte, música, cine y flamenco). Sus directorios publicados son:

- [Junta de Andalucía](https://www.juntadeandalucia.es/informacion/fuentesweb.html)
- [BOE](https://www.boe.es/rss/index.php?lang=es)
- [Cádiz Cultura](https://cadizcultura.com/rss-feeds)

La conectividad real, los permisos de reutilización y la cobertura deben validarse antes de activar la recogida periódica. Las fuentes se pueden desactivar mediante `radar_sources.enabled`. El piloto filtra canales generales por términos culturales en el título; puede omitir contenidos y no verifica fechas o vigencia de convocatorias. La deduplicación se basa en URL canónica, no en equivalencia semántica entre publicaciones.

La agenda de actividades (fechas y ubicaciones verificadas), conversión a planes, cobertura municipal y clasificación con IA se añadirán en etapas posteriores.
