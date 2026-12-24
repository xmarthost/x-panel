-- Customization: pictures shown in place of the panel's own logo
CREATE TABLE brand_files (
  kind TEXT PRIMARY KEY, -- logo (dark background) | logo_light (light background) | favicon
  mime TEXT NOT NULL,
  data BLOB NOT NULL,
  tag TEXT NOT NULL -- part of the address, so browsers may keep the picture
);
