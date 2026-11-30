-- Extensions used by the schema (trigram search on product names, case-insensitive emails).
CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE EXTENSION IF NOT EXISTS citext;
