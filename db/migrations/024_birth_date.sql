CREATE OR REPLACE FUNCTION check_user_age() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE today date := (CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date;
BEGIN
    IF NEW.birth_date > today OR NEW.birth_date <= today - interval '126 years' THEN
        RAISE EXCEPTION 'Invalid birth date' USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
END;
$$;

---- create above / drop below ----
CREATE OR REPLACE FUNCTION check_user_age() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.birth_date > CURRENT_DATE - interval '12 years' THEN
        RAISE EXCEPTION 'Minimum age is 12' USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
END;
$$;
