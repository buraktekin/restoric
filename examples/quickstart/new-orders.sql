-- Business keeps running after the full backup: 500 new orders.
INSERT INTO orders (customer_id, status, ordered_at)
SELECT 1 + (i * 104729) % 1000, 'paid', timestamptz '2026-12-01' + i * interval '1 minute'
FROM generate_series(1, 500) i;
