CREATE TABLE home_features (
    icon TEXT PRIMARY KEY CHECK (icon IN ('price','region','delivery')),
    position INTEGER NOT NULL UNIQUE,
    title TEXT NOT NULL,
    detail TEXT NOT NULL
);
INSERT INTO home_features (icon,position,title,detail) VALUES
    ('price',1,'Fee-transparent pricing','Listed fees shown before checkout'),
    ('region',2,'Region-aware offers','Compare keys by activation region'),
    ('delivery',3,'Instant digital delivery','Demo key delivered after payment');
