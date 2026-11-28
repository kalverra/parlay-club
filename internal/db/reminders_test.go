package db_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
)

func TestReminderTasksKeyedBySlipAndLeadMinutes(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	owner := createUser(t, store, "Ada")
	group := createTestGroup(t, store, owner)
	week := createTestWeek(t, store, 1)
	slip := createTestSlip(t, store, group, week, "Week 1", 2, owner)

	start := time.Date(2026, 9, 13, 17, 0, 0, 0, time.UTC)
	leads := []int{15, 5, 2, 1}
	for _, lead := range leads {
		require.NoError(t, store.UpsertReminderTask(t.Context(), db.ReminderTask{
			SlipID:      slip.ID,
			LeadMinutes: lead,
			Start:       start,
			ScheduledAt: start.Add(-time.Duration(lead) * time.Minute),
		}))
	}

	tasks, err := store.ReminderTasks(t.Context())
	require.NoError(t, err)
	require.Len(t, tasks, len(leads))

	for _, lead := range leads {
		key := db.ReminderTaskKey{SlipID: slip.ID, LeadMinutes: lead}
		got, ok := tasks[key]
		require.True(t, ok, "missing checkpoint %dm", lead)
		assert.Equal(t, slip.ID, got.SlipID)
		assert.Equal(t, lead, got.LeadMinutes)
		assert.True(t, start.Equal(got.Start))
		assert.True(t, start.Add(-time.Duration(lead)*time.Minute).Equal(got.ScheduledAt))
	}

	// Updating one checkpoint replaces only that (slip_id, lead_minutes) row.
	moved := start.Add(3 * time.Hour)
	require.NoError(t, store.UpsertReminderTask(t.Context(), db.ReminderTask{
		SlipID:      slip.ID,
		LeadMinutes: 5,
		Start:       moved,
		ScheduledAt: moved.Add(-5 * time.Minute),
	}))

	tasks, err = store.ReminderTasks(t.Context())
	require.NoError(t, err)
	require.Len(t, tasks, len(leads))
	got5 := tasks[db.ReminderTaskKey{SlipID: slip.ID, LeadMinutes: 5}]
	assert.True(t, moved.Equal(got5.Start))
	assert.True(t, moved.Add(-5*time.Minute).Equal(got5.ScheduledAt))
	assert.True(t, start.Equal(tasks[db.ReminderTaskKey{SlipID: slip.ID, LeadMinutes: 15}].Start))
}
