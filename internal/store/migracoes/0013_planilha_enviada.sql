-- Planilha enviada (RN49): quando e para quem foi o último envio. Reenviar
-- atualiza os dois; editar a planilha não apaga (P42).
ALTER TABLE planilha ADD COLUMN enviada_em TEXT;
ALTER TABLE planilha ADD COLUMN enviada_para TEXT NOT NULL DEFAULT '';
