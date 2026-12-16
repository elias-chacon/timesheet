-- Exportar também as abas anteriores do ano (RN36), escolha gravada por cliente; desmarcada.
ALTER TABLE padrao ADD COLUMN exportar_ano INTEGER NOT NULL DEFAULT 0;
