-- The picture that the user chose for a category. The app knows how to draw it, and its colour.
ALTER TABLE categories ADD icon text NOT NULL DEFAULT 'tag' CHECK (icon ~ '^[a-z]{1,20}$');
GRANT UPDATE (icon) ON categories TO comanda_app;

CREATE FUNCTION default_icon(category text) RETURNS text
LANGUAGE sql IMMUTABLE
AS $$ SELECT CASE category
	WHEN 'Mercado' THEN 'cart' WHEN 'Restaurantes' THEN 'food' WHEN 'Transporte' THEN 'car' WHEN 'Moradia' THEN 'home'
	WHEN 'Saúde' THEN 'heart' WHEN 'Lazer' THEN 'ticket' WHEN 'Compras' THEN 'bag' WHEN 'Assinaturas' THEN 'repeat'
	WHEN 'Educação' THEN 'school' WHEN 'Renda' THEN 'money' ELSE 'tag' END $$;

UPDATE categories SET icon = default_icon(name);

-- Same as in 0003, plus the icons.
CREATE OR REPLACE FUNCTION auth_sign_in(p_provider text, p_subject text, p_name text) RETURNS uuid
LANGUAGE plpgsql SECURITY DEFINER SET search_path = public, pg_temp
AS $$
DECLARE
	found_id uuid;
BEGIN
	-- Two first logins at the same time must not create two users.
	PERFORM pg_advisory_xact_lock(hashtextextended(p_provider || ':' || p_subject, 0));
	SELECT user_id INTO found_id FROM identities WHERE provider = p_provider AND subject = p_subject;
	IF found_id IS NULL THEN
		INSERT INTO users (name) VALUES (p_name) RETURNING id INTO found_id;
		INSERT INTO identities (provider, subject, user_id) VALUES (p_provider, p_subject, found_id);
		INSERT INTO categories (user_id, name, icon) SELECT found_id, name, default_icon(name) FROM default_categories() AS name;
	END IF;
	RETURN found_id;
END $$;
