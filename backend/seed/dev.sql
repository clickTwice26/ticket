-- Development seed: one draft event with 200 places split across 16 shards.
-- Apply with `make seed`, then `make publish-dev` to publish it.
-- Content is placeholder only; real event details and artwork rights come
-- from the organizer before publication.
BEGIN;

INSERT INTO event (slug, title, organizer, venue_name, venue_address, description, lineup,
    starts_at, doors_at, admission_opens_at, admission_closes_at, time_zone, currency, capacity,
    max_per_order, min_age, hold_minutes, sale_opens_at, sale_closes_at)
SELECT 'kachim-live', 'Kuasha Bondi Shohor (development event)', 'Kachim Comms',
    'Zilla Stadium', 'Khulna', 'Placeholder event for local development.',
    ARRAY['Level Five', 'Karnival', 'Meghdol', 'Indalo', 'Firoze Jong'],
    -- Gates open 2:00 PM and close 6:00 PM Dhaka time, 60 days from now:
    -- the window printed on every ticket and enforced by the gate scanner.
    (d + time '18:00') AT TIME ZONE 'Asia/Dhaka', (d + time '14:00') AT TIME ZONE 'Asia/Dhaka',
    (d + time '14:00') AT TIME ZONE 'Asia/Dhaka', (d + time '18:00') AT TIME ZONE 'Asia/Dhaka',
    'Asia/Dhaka', 'BDT', 200, 6, 0, 10,
    now() - interval '1 hour', (d + time '14:00') AT TIME ZONE 'Asia/Dhaka'
FROM (SELECT ((now() + interval '60 days') AT TIME ZONE 'Asia/Dhaka')::date AS d) event_day
ON CONFLICT (slug) DO NOTHING;

INSERT INTO ticket_type (event_id, name, price_minor, fee_minor, capacity)
SELECT id, 'General admission', 62000, 0, 200 FROM event WHERE slug = 'kachim-live'
ON CONFLICT (event_id, name) DO NOTHING;

-- 200 / 16 = 12 remainder 8: the first 8 shards get 13 places.
INSERT INTO inventory_shard (ticket_type_id, shard, capacity)
SELECT t.id, s, 12 + CASE WHEN s < 8 THEN 1 ELSE 0 END
FROM ticket_type t JOIN event e ON e.id = t.event_id, generate_series(0, 15) AS s
WHERE e.slug = 'kachim-live'
ON CONFLICT DO NOTHING;

COMMIT;
