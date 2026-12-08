ALTER TABLE monitoring_device_buckets ADD COLUMN ping_rtt_n INTEGER NOT NULL DEFAULT 0;

-- Existing reachability-only buckets have no measured latency.
UPDATE monitoring_device_buckets
SET ping_rtt_n = ping_replies
WHERE ping_min_x10 IS NOT NULL AND ping_sum_x10 IS NOT NULL;
