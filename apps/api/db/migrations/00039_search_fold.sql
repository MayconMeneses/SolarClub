-- PROVISÓRIO (docs/adr/0047): busca das listas sem diferenciar maiúscula nem acento ("joao" acha "João"). Função
-- própria, e não a extensão unaccent, que exige superusuário para instalar. As maiúsculas acentuadas estão na lista
-- porque lower() só trata acento quando a ordenação do banco permite (no banco com locale C, 'Ã' continua 'Ã').

-- +goose Up
CREATE FUNCTION search_fold(t text) RETURNS text LANGUAGE sql IMMUTABLE PARALLEL SAFE STRICT
RETURN translate(lower(t), 'áàâãäéèêëíìîïóòôõöúùûüçñÁÀÂÃÄÉÈÊËÍÌÎÏÓÒÔÕÖÚÙÛÜÇÑ', 'aaaaaeeeeiiiiooooouuuucnaaaaaeeeeiiiiooooouuuucn');

-- +goose Down
DROP FUNCTION search_fold(text);
