package queue

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// --- Config: job TTL, status shape and key ---

const JobTTL = 7 * 24 * time.Hour

// JobStatus tracks all tasks dispatched for one logical ingestion job.
type JobStatus struct {
	JobID     string
	Total     int64
	Pending   int64
	Succeeded int64
	Failed    int64
}

func jobKey(jobID string) string { return "stream:poke:job:" + jobID }

// --- Transport: atomic job counters in Redis ---

var completeScript = redis.NewScript(`
local acked = redis.call('XACK', KEYS[1], ARGV[1], ARGV[2])
if acked == 0 then
  return -1
end
if ARGV[3] == '' or redis.call('EXISTS', KEYS[2]) == 0 then
  return -1
end
local pending = redis.call('HINCRBY', KEYS[2], 'pending', -1)
if ARGV[4] == '1' then
  redis.call('HINCRBY', KEYS[2], 'failed', 1)
else
  redis.call('HINCRBY', KEYS[2], 'succeeded', 1)
end
redis.call('EXPIRE', KEYS[2], ARGV[5])
return pending
`)

// Complete acknowledges a delivery and updates its job counters atomically.
// A negative remaining count means the task had no tracked job (or was already
// acknowledged), and must not trigger the completion hook.
func (s *Stream) Complete(ctx context.Context, delivery Delivery, failed bool) (int64, error) {
	failedValue := "0"
	if failed {
		failedValue = "1"
	}
	result, err := completeScript.Run(ctx, s.client, []string{s.stream, jobKey(delivery.Message.JobID)},
		s.group, delivery.ID, delivery.Message.JobID, failedValue, int64(JobTTL.Seconds())).Int64()
	if err != nil {
		return -1, fmt.Errorf("queue: complete delivery %q: %w", delivery.ID, err)
	}
	return result, nil
}

// JobStatus returns the counters for a published job. A missing job returns a
// zero-valued status with the requested ID.
func (s *Stream) JobStatus(ctx context.Context, id string) (JobStatus, error) {
	values, err := s.client.HGetAll(ctx, jobKey(id)).Result()
	if err != nil {
		return JobStatus{}, fmt.Errorf("queue: read job %q: %w", id, err)
	}
	status := JobStatus{JobID: id}
	for field, target := range map[string]*int64{
		"total": &status.Total, "pending": &status.Pending,
		"succeeded": &status.Succeeded, "failed": &status.Failed,
	} {
		if raw, ok := values[field]; ok {
			value, err := strconv.ParseInt(raw, 10, 64)
			if err != nil {
				return JobStatus{}, fmt.Errorf("queue: parse job %q field %s: %w", id, field, err)
			}
			*target = value
		}
	}
	return status, nil
}
