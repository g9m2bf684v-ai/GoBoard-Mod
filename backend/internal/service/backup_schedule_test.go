package service

import (
	"testing"
	"time"
)

func TestBackupSettingsNormalizeSchedule(t *testing.T) {
	for _, tc := range []struct {
		name         string
		in           BackupSettings
		wantSchedule string
		wantInterval int32
		wantWeekday  int8
		wantTime     string
		wantCron     string
	}{
		{
			name:         "legacy empty schedule means daily",
			in:           BackupSettings{Time: "03:30", Keep: 7},
			wantSchedule: BackupScheduleDaily,
			wantTime:     "03:30",
		},
		{
			name:         "hourly alias keeps one hour",
			in:           BackupSettings{Schedule: "hourly", IntervalHours: 9, Time: "03:30", Keep: 7},
			wantSchedule: BackupScheduleHours,
			wantInterval: 1,
			wantTime:     "03:30",
		},
		{
			name:         "every three hours",
			in:           BackupSettings{Schedule: "hours", IntervalHours: 3, Time: "03:30", Keep: 7},
			wantSchedule: BackupScheduleHours,
			wantInterval: 3,
			wantTime:     "03:30",
		},
		{
			name:         "every twelve hours",
			in:           BackupSettings{Schedule: "hours", IntervalHours: 12, Time: "03:30", Keep: 7},
			wantSchedule: BackupScheduleHours,
			wantInterval: 12,
			wantTime:     "03:30",
		},
		{
			name:         "daily",
			in:           BackupSettings{Schedule: "daily", Time: "04:05", Keep: 7},
			wantSchedule: BackupScheduleDaily,
			wantTime:     "04:05",
		},
		{
			name:         "weekly",
			in:           BackupSettings{Schedule: "weekly", Weekday: 5, Time: "04:05", Keep: 7},
			wantSchedule: BackupScheduleWeekly,
			wantWeekday:  5,
			wantTime:     "04:05",
		},
		{
			name:         "custom cron is compacted",
			in:           BackupSettings{Schedule: "cron", Cron: " 0   3 * * * ", Time: "03:30", Keep: 7},
			wantSchedule: BackupScheduleCron,
			wantTime:     "03:30",
			wantCron:     "0 3 * * *",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := tc.in
			if err := s.normalize(); err != nil {
				t.Fatalf("normalize: %v", err)
			}
			if s.Schedule != tc.wantSchedule || s.IntervalHours != tc.wantInterval ||
				s.Weekday != tc.wantWeekday || s.Time != tc.wantTime || s.Cron != tc.wantCron {
				t.Fatalf("normalized = %+v, want schedule=%q interval=%d weekday=%d time=%q cron=%q",
					s, tc.wantSchedule, tc.wantInterval, tc.wantWeekday, tc.wantTime, tc.wantCron)
			}
		})
	}
}

func TestBackupSettingsRejectsInvalidSchedule(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   BackupSettings
	}{
		{name: "zero interval", in: BackupSettings{Schedule: "hours", IntervalHours: 0, Time: "03:30", Keep: 7}},
		{name: "interval too large", in: BackupSettings{Schedule: "hours", IntervalHours: 24, Time: "03:30", Keep: 7}},
		{name: "negative weekday", in: BackupSettings{Schedule: "weekly", Weekday: -1, Time: "03:30", Keep: 7}},
		{name: "weekday too large", in: BackupSettings{Schedule: "weekly", Weekday: 7, Time: "03:30", Keep: 7}},
		{name: "unknown schedule", in: BackupSettings{Schedule: "sometimes", Time: "03:30", Keep: 7}},
		{name: "empty cron", in: BackupSettings{Schedule: "cron", Cron: "", Time: "03:30", Keep: 7}},
		{name: "cron with four fields", in: BackupSettings{Schedule: "cron", Cron: "0 3 * *", Time: "03:30", Keep: 7}},
		{name: "cron with bad value", in: BackupSettings{Schedule: "cron", Cron: "61 3 * * *", Time: "03:30", Keep: 7}},
		{name: "cron never matches", in: BackupSettings{Schedule: "cron", Cron: "0 0 31 2 *", Time: "03:30", Keep: 7}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := tc.in
			if err := s.normalize(); err == nil {
				t.Fatalf("normalize accepted invalid settings: %+v", s)
			}
		})
	}
}

func TestBackupSettingsLastDue(t *testing.T) {
	utc := time.UTC
	at := func(year int, month time.Month, day, hour, minute int) time.Time {
		return time.Date(year, month, day, hour, minute, 0, 0, utc)
	}
	for _, tc := range []struct {
		name     string
		settings BackupSettings
		now      time.Time
		want     time.Time
	}{
		{
			name:     "every hour before the hour",
			settings: BackupSettings{Schedule: BackupScheduleHours, IntervalHours: 1, Time: "03:30"},
			now:      at(2027, 1, 4, 10, 23),
			want:     at(2027, 1, 4, 10, 0),
		},
		{
			name:     "every hour exactly on the hour",
			settings: BackupSettings{Schedule: BackupScheduleHours, IntervalHours: 1, Time: "03:30"},
			now:      at(2027, 1, 4, 10, 0),
			want:     at(2027, 1, 4, 10, 0),
		},
		{
			name:     "every three hours",
			settings: BackupSettings{Schedule: BackupScheduleHours, IntervalHours: 3, Time: "03:30"},
			now:      at(2027, 1, 4, 10, 23),
			want:     at(2027, 1, 4, 9, 0),
		},
		{
			name:     "every six hours",
			settings: BackupSettings{Schedule: BackupScheduleHours, IntervalHours: 6, Time: "03:30"},
			now:      at(2027, 1, 4, 10, 23),
			want:     at(2027, 1, 4, 6, 0),
		},
		{
			name:     "every twelve hours before noon",
			settings: BackupSettings{Schedule: BackupScheduleHours, IntervalHours: 12, Time: "03:30"},
			now:      at(2027, 1, 4, 11, 59),
			want:     at(2027, 1, 4, 0, 0),
		},
		{
			name:     "every twelve hours after noon",
			settings: BackupSettings{Schedule: BackupScheduleHours, IntervalHours: 12, Time: "03:30"},
			now:      at(2027, 1, 4, 13, 0),
			want:     at(2027, 1, 4, 12, 0),
		},
		{
			name:     "daily before the configured time",
			settings: BackupSettings{Schedule: BackupScheduleDaily, Time: "03:30"},
			now:      at(2027, 1, 4, 2, 0),
			want:     at(2027, 1, 3, 3, 30),
		},
		{
			name:     "daily after the configured time",
			settings: BackupSettings{Schedule: BackupScheduleDaily, Time: "03:30"},
			now:      at(2027, 1, 4, 4, 0),
			want:     at(2027, 1, 4, 3, 30),
		},
		{
			name:     "weekly before monday time",
			settings: BackupSettings{Schedule: BackupScheduleWeekly, Weekday: 1, Time: "03:30"},
			now:      at(2027, 1, 4, 2, 0), // Monday
			want:     at(2026, 12, 28, 3, 30),
		},
		{
			name:     "weekly after monday time",
			settings: BackupSettings{Schedule: BackupScheduleWeekly, Weekday: 1, Time: "03:30"},
			now:      at(2027, 1, 4, 4, 0), // Monday
			want:     at(2027, 1, 4, 3, 30),
		},
		{
			name:     "weekly later in the week",
			settings: BackupSettings{Schedule: BackupScheduleWeekly, Weekday: 1, Time: "03:30"},
			now:      at(2027, 1, 5, 10, 0), // Tuesday
			want:     at(2027, 1, 4, 3, 30),
		},
		{
			name:     "custom cron",
			settings: BackupSettings{Schedule: BackupScheduleCron, Cron: "15 4 * * *", Time: "03:30"},
			now:      at(2027, 1, 4, 5, 0),
			want:     at(2027, 1, 4, 4, 15),
		},
		{
			name:     "custom cron before today's run",
			settings: BackupSettings{Schedule: BackupScheduleCron, Cron: "15 4 * * *", Time: "03:30"},
			now:      at(2027, 1, 4, 4, 10),
			want:     at(2027, 1, 3, 4, 15),
		},
		{
			name:     "monthly cron skips a month without day 31",
			settings: BackupSettings{Schedule: BackupScheduleCron, Cron: "0 0 31 * *", Time: "03:30"},
			now:      at(2027, 10, 30, 0, 0),
			want:     at(2027, 8, 31, 0, 0),
		},
		{
			name:     "yearly leap day",
			settings: BackupSettings{Schedule: BackupScheduleCron, Cron: "0 0 29 2 *", Time: "03:30"},
			now:      at(2028, 3, 1, 12, 0),
			want:     at(2028, 2, 29, 0, 0),
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.settings.lastDue(tc.now); !got.Equal(tc.want) {
				t.Fatalf("lastDue = %s, want %s", got, tc.want)
			}
		})
	}
}
