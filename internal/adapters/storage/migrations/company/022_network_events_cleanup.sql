UPDATE device_pulse_events SET burst_id = NULL WHERE burst_id IS NOT NULL;
DELETE FROM network_events WHERE kind = 'BURST';
DELETE FROM network_events
 WHERE kind IN ('NO_NETWORK', 'NO_EDGE_ACCESS')
   AND ended_at <> ''
   AND (julianday(ended_at) - julianday(started_at)) * 86400.0 < 20.0;
