CREATE TABLE radar_sources (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    feed_url TEXT NOT NULL UNIQUE,
    region TEXT NOT NULL CHECK (region IN ('Andalucía', 'España')),
    province TEXT,
    kind TEXT NOT NULL CHECK (kind IN ('noticia', 'convocatoria', 'normativa', 'evento')),
    requires_cultural_match BOOLEAN NOT NULL DEFAULT false,
    enabled BOOLEAN NOT NULL DEFAULT true,
    etag TEXT NOT NULL DEFAULT '',
    last_modified TEXT NOT NULL DEFAULT '',
    last_attempt_at TIMESTAMPTZ,
    last_success_at TIMESTAMPTZ,
    last_error TEXT
);

CREATE TABLE radar_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    source_id TEXT NOT NULL REFERENCES radar_sources(id) ON DELETE CASCADE,
    url TEXT NOT NULL UNIQUE,
    title TEXT NOT NULL,
    summary TEXT NOT NULL DEFAULT '',
    kind TEXT NOT NULL CHECK (kind IN ('noticia', 'convocatoria', 'normativa', 'evento')),
    published_at TIMESTAMPTZ,
    first_seen_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    search_vector TSVECTOR GENERATED ALWAYS AS (
        setweight(to_tsvector('spanish', title), 'A') ||
        setweight(to_tsvector('spanish', summary), 'B')
    ) STORED
);

CREATE INDEX radar_items_search_idx ON radar_items USING GIN (search_vector);
CREATE INDEX radar_items_recent_idx ON radar_items ((COALESCE(published_at, first_seen_at)) DESC, id);
CREATE INDEX radar_items_source_idx ON radar_items (source_id);

-- Officially listed RSS/Atom channels. General sources are filtered for cultural relevance.
INSERT INTO radar_sources (id, name, feed_url, region, province, kind, requires_cultural_match) VALUES
    ('junta-noticias', 'Junta de Andalucía · Noticias', 'https://www.juntadeandalucia.es/noticias/ultimas-noticias.xml', 'Andalucía', NULL, 'noticia', true),
    ('boja-disposiciones', 'BOJA · Otras disposiciones', 'https://www.juntadeandalucia.es/boja/distribucion/s54.xml', 'Andalucía', NULL, 'normativa', true),
    ('boe-ayudas', 'BOE · Ayudas', 'https://www.boe.es/rss/canal.php?c=ayudas', 'España', NULL, 'convocatoria', true),
    ('boe-becas', 'BOE · Becas', 'https://www.boe.es/rss/canal.php?c=becas', 'España', NULL, 'convocatoria', true),
    ('boe-premios', 'BOE · Premios', 'https://www.boe.es/rss/canal.php?c=premios', 'España', NULL, 'convocatoria', true),
    ('boe-cultura', 'BOE · Cultura y ocio', 'https://www.boe.es/rss/canal_leg.php?c=107&l=l', 'España', NULL, 'normativa', false),
    ('cadiz-arte', 'Cádiz Cultura · Arte', 'https://cadizcultura.com/rss/category/arte', 'Andalucía', 'Cádiz', 'noticia', false),
    ('cadiz-musica', 'Cádiz Cultura · Música', 'https://cadizcultura.com/rss/category/musica', 'Andalucía', 'Cádiz', 'noticia', false),
    ('cadiz-cine', 'Cádiz Cultura · Cine', 'https://cadizcultura.com/rss/category/cine', 'Andalucía', 'Cádiz', 'noticia', false),
    ('cadiz-flamenco', 'Cádiz Cultura · Flamenco', 'https://cadizcultura.com/rss/category/flamenco', 'Andalucía', 'Cádiz', 'noticia', false);
