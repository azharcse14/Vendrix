-- Shudhu local (M3): `sobujbazar.localhost` shop e category, product, variant ar stock (batch + movement, 8.12).
-- Admin product API M4 er staff session chhara 401, tai SQL. Abar chalale kichu bodlay na (slug/sku thakle bad).
-- Delivery zone (M6, 8.19 item 2): Dhaka er kichu area + Dhaka district-wide ("Onno area"), Gazipur district-wide.
-- M7a step 11: organic variant e expiry shoho batch, `staff` role er user (password `dev-staff-password-1`,
-- prothom login e bodlay ar TOTP setup, 8.3) ar coupon (WELCOME10, FLAT50); shob abar chalale bad.
-- Chobi nai: website `tint` placeholder dekhay (10.10 item 3). Chalano: make dev-seed (shop_owner).
\set ON_ERROR_STOP on
BEGIN;

DO $$
DECLARE
  sid BIGINT;
  vid BIGINT;
  cid BIGINT;
  pid BIGINT;
  var_id BIGINT;
  bid BIGINT;
  c JSONB;
  p JSONB;
  v JSONB;
BEGIN
  SELECT shop_id INTO sid FROM shop_domains WHERE domain = 'sobujbazar.localhost';
  IF sid IS NULL THEN
    RAISE EXCEPTION 'sobujbazar.localhost nai: age shop-api shop create (M1 step 7)';
  END IF;
  SELECT id INTO vid FROM vendors WHERE shop_id = sid AND is_house;

  FOR c IN SELECT * FROM jsonb_array_elements('[
    {"slug":"chal","bn":"চাল","en":"Rice","sort":1,"products":[
      {"slug":"red-rice","bn":"অর্গানিক লাল চাল","en":"Organic red rice","unit":"kg",
       "desc_bn":"পাহাড়ি জমির লাল চাল।\n\nরান্নার আগে ৩০ মিনিট ভিজিয়ে রাখুন।","desc_en":"Hill-grown red rice.\n\nSoak for 30 minutes before cooking.",
       "variants":[{"sku":"RICE-RED-1","bn":"১ কেজি","en":"1 kg","price":18000,"compare":20000,"stock":40},
                   {"sku":"RICE-RED-5","bn":"৫ কেজি","en":"5 kg","price":85000,"stock":12}]},
      {"slug":"chinigura","bn":"চিনিগুঁড়া চাল","en":"Chinigura rice","unit":"kg",
       "variants":[{"sku":"RICE-CHG-1","bn":"১ কেজি","en":"1 kg","price":16000,"stock":0}]}]},
    {"slug":"oil","bn":"তেল","en":"Oil","sort":2,"products":[
      {"slug":"mustard-oil","bn":"ঘানি ভাঙা সরিষার তেল","en":"Cold-pressed mustard oil","unit":"litre",
       "variants":[{"sku":"OIL-MUS-1","bn":"১ লিটার","en":"1 litre","price":32000,"stock":25},
                   {"sku":"OIL-MUS-5","bn":"৫ লিটার","en":"5 litre","price":155000,"stock":3}]}]},
    {"slug":"honey","bn":"মধু","en":"Honey","sort":3,"products":[
      {"slug":"sundarban-honey","bn":"সুন্দরবনের খলিশা মধু","en":"Sundarbans khalisha honey","unit":"piece",
       "variants":[{"sku":"HNY-KHL-500","bn":"৫০০ গ্রাম","en":"500 g","price":65000,"stock":18}]},
      {"slug":"mustard-honey","bn":"সরিষা ফুলের মধু","en":"Mustard flower honey","unit":"piece",
       "variants":[{"sku":"HNY-MUS-500","bn":"৫০০ গ্রাম","en":"500 g","price":45000,"compare":50000,"stock":30}]}]}
  ]'::jsonb)
  LOOP
    INSERT INTO categories (shop_id, slug, name, sort_order)
    VALUES (sid, c->>'slug', jsonb_build_object('bn', c->>'bn', 'en', c->>'en'), (c->>'sort')::int)
    ON CONFLICT (shop_id, slug) DO NOTHING;
    SELECT id INTO cid FROM categories WHERE shop_id = sid AND slug = c->>'slug';

    FOR p IN SELECT * FROM jsonb_array_elements(c->'products') LOOP
      INSERT INTO products (shop_id, vendor_id, category_id, slug, name, description, unit, search_keywords)
      VALUES (sid, vid, cid, p->>'slug', jsonb_build_object('bn', p->>'bn', 'en', p->>'en'),
              jsonb_strip_nulls(jsonb_build_object('bn', p->>'desc_bn', 'en', p->>'desc_en')),
              p->>'unit', replace(p->>'slug', '-', ' '))
      ON CONFLICT (shop_id, slug) DO NOTHING
      RETURNING id INTO pid;
      CONTINUE WHEN pid IS NULL;  -- age theke ache

      FOR v IN SELECT * FROM jsonb_array_elements(p->'variants') LOOP
        INSERT INTO product_variants (shop_id, product_id, vendor_id, sku, options, price, compare_at_price, stock, sort_order)
        VALUES (sid, pid, vid, v->>'sku',
                jsonb_build_object('size', jsonb_build_object('bn', v->>'bn', 'en', v->>'en')),
                (v->>'price')::bigint, (v->>'compare')::bigint, (v->>'stock')::int,
                (SELECT count(*) FROM product_variants WHERE product_id = pid))
        RETURNING id INTO var_id;
        -- Stock = batch er baki = movement er jog (8.12)
        IF (v->>'stock')::int > 0 THEN
          INSERT INTO inventory_batches (shop_id, variant_id, quantity_received, quantity_remaining)
          VALUES (sid, var_id, (v->>'stock')::int, (v->>'stock')::int)
          RETURNING id INTO bid;
          INSERT INTO inventory_movements (shop_id, variant_id, batch_id, change, reason, note)
          VALUES (sid, var_id, bid, (v->>'stock')::int, 'purchase', 'dev-seed');
        END IF;
      END LOOP;
    END LOOP;
  END LOOP;
END
$$;

-- Delivery zone (8.19 item 2): production e M7 er admin theke; ekhane shudhu local
INSERT INTO delivery_zones (shop_id, name, district, area, charge, min_order, free_delivery_over, same_city)
SELECT d.shop_id, z.name::jsonb, z.district, z.area, z.charge, z.min_order, z.free, z.same_city
FROM shop_domains d, (VALUES
  ('{"bn":"ধানমন্ডি","en":"Dhanmondi"}', 'Dhaka', 'Dhanmondi', 6000::bigint, 0::bigint, 200000::bigint, true),
  ('{"bn":"মিরপুর","en":"Mirpur"}', 'Dhaka', 'Mirpur', 6000, 0, 200000, true),
  ('{"bn":"গুলশান","en":"Gulshan"}', 'Dhaka', 'Gulshan', 6000, 0, 200000, true),
  ('{"bn":"উত্তরা","en":"Uttara"}', 'Dhaka', 'Uttara', 7000, 0, 200000, true),
  ('{"bn":"ঢাকা (অন্য এলাকা)","en":"Dhaka (other area)"}', 'Dhaka', NULL, 8000, 0, NULL, true),
  ('{"bn":"গাজীপুর","en":"Gazipur"}', 'Gazipur', NULL, 12000, 50000, NULL, false)
) AS z(name, district, area, charge, min_order, free, same_city)
WHERE d.domain = 'sobujbazar.localhost'
ON CONFLICT (shop_id, district, area) DO NOTHING;

-- M7a (8.12): madhu ar teler notun batch, harvest/expiry shoho (FIFO, expire job dekhar jonno); batch_code thakle bad
WITH b AS (
  INSERT INTO inventory_batches (shop_id, variant_id, batch_code, quantity_received, quantity_remaining, cost_price, harvest_date, expiry_date)
  SELECT v.shop_id, v.id, 'DEV-' || v.sku, x.qty, x.qty, x.cost, current_date - 30, current_date + x.days
  FROM shop_domains d
  JOIN product_variants v ON v.shop_id = d.shop_id
  JOIN (VALUES ('HNY-KHL-500', 10, 40000::bigint, 180), ('HNY-MUS-500', 10, 28000, 5), ('OIL-MUS-1', 20, 22000, 90))
    AS x(sku, qty, cost, days) ON x.sku = v.sku
  WHERE d.domain = 'sobujbazar.localhost'
    AND NOT EXISTS (SELECT 1 FROM inventory_batches o WHERE o.shop_id = v.shop_id AND o.batch_code = 'DEV-' || v.sku)
  RETURNING shop_id, variant_id, id, quantity_received
), s AS (
  UPDATE product_variants v SET stock = v.stock + b.quantity_received FROM b WHERE v.shop_id = b.shop_id AND v.id = b.variant_id
)
INSERT INTO inventory_movements (shop_id, variant_id, batch_id, change, reason, note)
SELECT shop_id, variant_id, id, quantity_received, 'purchase', 'dev-seed' FROM b;

-- M7a (11.2): `staff` role (packing, stock); shudhu local, temporary password
INSERT INTO staff (shop_id, email, name, password_hash, role)
SELECT shop_id, 'staff@sobujbazar.localhost', 'Dev Staff',
  'pbkdf2-sha256$600000$aZIYLJ50UUQ4U3nce+tArw==$5ywc0xVTjP4iib2XUCYVLWxfDG/cviadJc3+kKKCgMM=', 'staff'
FROM shop_domains WHERE domain = 'sobujbazar.localhost'
ON CONFLICT (shop_id, lower(email)) DO NOTHING;

-- M7a (8.13): coupon
INSERT INTO coupons (shop_id, code, kind, value, min_order, max_discount, usage_limit)
SELECT d.shop_id, c.code, c.kind, c.value, c.min_order, c.max_discount, c.usage_limit
FROM shop_domains d, (VALUES
  ('WELCOME10', 'percent', 10::bigint, 50000::bigint, 10000::bigint, NULL::int),
  ('FLAT50', 'fixed', 5000, 100000, NULL, 100)
) AS c(code, kind, value, min_order, max_discount, usage_limit)
WHERE d.domain = 'sobujbazar.localhost'
ON CONFLICT (shop_id, upper(code)) DO NOTHING;

-- M11 (12.1): footer er DBID/BFSA, nokol; age theke thakle bodlay na
UPDATE shop_settings s
SET draft = jsonb_set(s.draft, '{branding}', '{"dbid_number":"DEV-DBID-0000","bfsa_number":"DEV-BFSA-0000"}'::jsonb || coalesce(s.draft->'branding', '{}')),
    published = jsonb_set(s.published, '{branding}', '{"dbid_number":"DEV-DBID-0000","bfsa_number":"DEV-BFSA-0000"}'::jsonb || coalesce(s.published->'branding', '{}')),
    version = s.version + 1
FROM shop_domains d
WHERE d.domain = 'sobujbazar.localhost' AND s.shop_id = d.shop_id
  AND NOT coalesce(s.published->'branding', '{}') ? 'dbid_number';

-- M11 (10.16 item 6): /faq er nokol lekha; age theke thakle bodlay na
UPDATE shop_settings s
SET draft = s.draft || jsonb_build_object('policies', '{"faq":{"bn":"DEV: ডেলিভারি কত দিনে হয়?\n৩ থেকে ৫ দিন।","en":"DEV: How long does delivery take?\n3 to 5 days."}}'::jsonb || coalesce(s.draft->'policies', '{}')),
    published = s.published || jsonb_build_object('policies', '{"faq":{"bn":"DEV: ডেলিভারি কত দিনে হয়?\n৩ থেকে ৫ দিন।","en":"DEV: How long does delivery take?\n3 to 5 days."}}'::jsonb || coalesce(s.published->'policies', '{}')),
    version = s.version + 1
FROM shop_domains d
WHERE d.domain = 'sobujbazar.localhost' AND s.shop_id = d.shop_id
  AND NOT coalesce(s.published->'policies', '{}') ? 'faq';

-- M10 (8.9): online payment shudhu sslcommerz credential set thakle (credentials.md); na thakle publish validator er
-- moto bad, noile admin er porer settings publish `400` hoto. Credential set korar por abar `make dev-seed`.
UPDATE shop_settings s
SET draft = jsonb_set(s.draft, '{checkout,payment_methods}', ((s.draft #> '{checkout,payment_methods}') - 'sslcommerz') || '["sslcommerz"]'),
    published = jsonb_set(s.published, '{checkout,payment_methods}', (s.published #> '{checkout,payment_methods}') || '["sslcommerz"]'),
    version = s.version + 1
FROM shop_domains d
WHERE d.domain = 'sobujbazar.localhost' AND s.shop_id = d.shop_id
  AND NOT (s.published #> '{checkout,payment_methods}') ? 'sslcommerz'
  AND EXISTS (SELECT 1 FROM shop_credentials c WHERE c.shop_id = d.shop_id AND c.provider = 'sslcommerz');

COMMIT;
