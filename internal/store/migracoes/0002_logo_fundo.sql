-- Cor de fundo da célula da logo (#RRGGBB; vazio = sem cor). A planilha guarda
-- uma cópia, como o restante do cabeçalho (RN05).
ALTER TABLE padrao ADD COLUMN logo_fundo TEXT NOT NULL DEFAULT '';
ALTER TABLE planilha ADD COLUMN logo_fundo TEXT NOT NULL DEFAULT '';
