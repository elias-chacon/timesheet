-- Modelo do nome do xlsx exportado por cliente (RN30); vazio = nome da RN08.
ALTER TABLE padrao ADD COLUMN modelo_arquivo TEXT NOT NULL DEFAULT '';
