package tasks

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

func TestEndOfDayExpiryAcrossDST(t *testing.T) {
	zone := torontoZone(t)
	mode := "end_of_day"
	for _, tc := range []struct {
		due  time.Time
		want string
	}{
		{time.Date(2026, 3, 8, 1, 0, 0, 0, zone), "2026-03-09T04:00:00Z"},
		{time.Date(2026, 11, 1, 1, 0, 0, 0, zone), "2026-11-02T05:00:00Z"},
		{time.Date(2026, 10, 9, 23, 59, 59, 0, zone), "2026-10-10T04:00:00Z"},
	} {
		got := taskExpiry(tc.due, zone, &mode, nil, nil)
		if got == nil || got.Format(time.RFC3339) != tc.want {
			t.Fatalf("due %s: expiry = %v, want %s", tc.due, got, tc.want)
		}
	}
}

func TestTaskExpiryModeCreateEditAndFamilyFallback(t *testing.T) {
	f := newFixture(t)
	execSQL(t, f.db, `UPDATE families SET timezone = 'America/Toronto' WHERE id = ?`, f.a.FamilyID)
	body := oneOffBody("End of day", "2026-10-10", f.parent.memberID)
	body["due_time"] = "17:00"
	body["expiry_mode"] = "end_of_day"
	body["category_id"] = categoryIDByName(t, f, f.a.FamilyID, "Chores")
	task := createTask(t, f, f.parent, body)
	if task.ExpiryMode == nil || *task.ExpiryMode != "end_of_day" || task.ExpiresAfterMinutes != nil ||
		task.ExpiresAt == nil || *task.ExpiresAt != "2026-10-11T04:00:00Z" {
		t.Fatalf("created task = %+v", task)
	}
	rec := f.do(t, f.parent, http.MethodPatch, tasksPath+"/"+task.ID,
		map[string]any{"due_time": "18:00"}, ifMatch(task.Version))
	expectStatus(t, rec, http.StatusOK)
	task = decodeTask(t, rec.Body.Bytes())
	if *task.ExpiresAt != "2026-10-11T04:00:00Z" {
		t.Fatalf("time edit changed midnight expiry: %s", *task.ExpiresAt)
	}
	rec = f.do(t, f.parent, http.MethodPatch, tasksPath+"/"+task.ID,
		map[string]any{"expiry_mode": "duration", "expires_after_minutes": 60}, ifMatch(task.Version))
	expectStatus(t, rec, http.StatusOK)
	task = decodeTask(t, rec.Body.Bytes())
	if *task.ExpiresAt != "2026-10-10T23:00:00Z" {
		t.Fatalf("duration expiry = %s", *task.ExpiresAt)
	}
	rec = f.do(t, f.parent, http.MethodPatch, tasksPath+"/"+task.ID,
		map[string]any{"expiry_mode": "family", "expires_after_minutes": nil}, ifMatch(task.Version))
	expectStatus(t, rec, http.StatusOK)
	task = decodeTask(t, rec.Body.Bytes())
	if task.ExpiresAt != nil {
		t.Fatalf("family default without cutoff should not expire: %+v", task)
	}
}

func TestEndOfDayExpiryCompletionBoundary(t *testing.T) {
	f := newFixture(t)
	body := oneOffBody("Before", "2026-10-10", f.parent.memberID)
	body["due_time"] = "17:00"
	body["expiry_mode"] = "end_of_day"
	before := createTask(t, f, f.parent, body)
	body["title"] = "At midnight"
	at := createTask(t, f, f.parent, body)
	f.clk.now = time.Date(2026, 10, 10, 23, 59, 59, 999000000, time.UTC)
	rec := f.do(t, f.parent, http.MethodPost, actionPath(before.ID, "complete"), nil, ifMatch(before.Version))
	expectStatus(t, rec, http.StatusOK)
	f.clk.now = time.Date(2026, 10, 11, 0, 0, 0, 0, time.UTC)
	rec = f.do(t, f.parent, http.MethodPost, actionPath(at.ID, "complete"), nil, ifMatch(at.Version))
	expectError(t, rec, http.StatusConflict, "task_missed")
}

func TestSeriesEndOfDayEditUpdatesFutureAndDetachedCopies(t *testing.T) {
	f := newFixture(t)
	rep := createRepeat(t, f, f.parent, "Feed", "2026-10-10", f.parent.memberID)
	first := rep.FirstTask
	rec := f.do(t, f.parent, http.MethodPatch, tasksPath+"/"+first.ID+"?scope=series",
		map[string]any{"expiry_mode": "end_of_day", "expires_after_minutes": nil, "due_time": "17:00"},
		ifMatch(first.Version))
	expectStatus(t, rec, http.StatusOK)
	updated := decodeTask(t, rec.Body.Bytes())
	other := occurrenceOn(t, f, rep.DefinitionID, "2026-10-11")
	otherTask := decodeTask(t, f.do(t, f.parent, http.MethodGet, tasksPath+"/"+other, nil, nil).Body.Bytes())
	if otherTask.ExpiresAt == nil || *otherTask.ExpiresAt != "2026-10-12T00:00:00Z" {
		t.Fatalf("future expiry = %v", otherTask.ExpiresAt)
	}
	rec = f.do(t, f.parent, http.MethodPatch, tasksPath+"/"+updated.ID+"?scope=occurrence",
		map[string]any{"title": "Feed once"}, ifMatch(updated.Version))
	expectStatus(t, rec, http.StatusOK)
	detached := decodeTask(t, rec.Body.Bytes())
	if detached.ExpiryMode == nil || *detached.ExpiryMode != "end_of_day" ||
		detached.ExpiresAt == nil || *detached.ExpiresAt != "2026-10-11T00:00:00Z" {
		t.Fatalf("detached task lost mode: %+v", detached)
	}
}

func TestRepeatEndOfDayUsesEachOccurrenceDate(t *testing.T) {
	f := newFixture(t)
	execSQL(t, f.db, `UPDATE families SET timezone = 'America/Toronto' WHERE id = ?`, f.a.FamilyID)
	body := oneOffBody("Daily", "2026-10-10", f.parent.memberID)
	body["due_time"] = "17:00"
	body["expiry_mode"] = "end_of_day"
	body["recurrence_rule"] = "FREQ=DAILY;COUNT=3"
	rec := f.do(t, f.parent, http.MethodPost, definitionsPath, body, nil)
	expectStatus(t, rec, http.StatusCreated)
	var rep repeatCreated
	if err := json.Unmarshal(rec.Body.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	for _, date := range []string{"2026-10-10", "2026-10-11", "2026-10-12"} {
		id := occurrenceOn(t, f, rep.DefinitionID, date)
		rec := f.do(t, f.parent, http.MethodGet, tasksPath+"/"+id, nil, nil)
		expectStatus(t, rec, http.StatusOK)
		task := decodeTask(t, rec.Body.Bytes())
		day, _ := time.Parse("2006-01-02", date)
		want := day.AddDate(0, 0, 1).Format("2006-01-02") + "T04:00:00Z"
		if task.ExpiresAt == nil || *task.ExpiresAt != want {
			t.Fatalf("%s expires %v, want %s", date, task.ExpiresAt, want)
		}
	}
}

func TestExpiryModeTemplateAndValidation(t *testing.T) {
	f := newFixture(t)
	tpl := createTemplate(t, f, f.parent, map[string]any{"name": "Midnight", "expiry_mode": "end_of_day"})
	if tpl.ExpiryMode == nil || *tpl.ExpiryMode != "end_of_day" {
		t.Fatalf("template mode = %v", tpl.ExpiryMode)
	}
	body := oneOffBody("Template task", "2026-10-10", f.parent.memberID)
	body["template_id"] = tpl.ID
	body["category_id"] = categoryIDByName(t, f, f.a.FamilyID, "Chores")
	task := createTask(t, f, f.parent, body)
	if task.ExpiryMode == nil || *task.ExpiryMode != "end_of_day" || task.ExpiresAfterMinutes != nil {
		t.Fatalf("template was not applied: %+v", task)
	}
	for _, input := range []map[string]any{
		{"expiry_mode": "bad"},
		{"expiry_mode": "end_of_day", "expires_after_minutes": 60},
		{"expiry_mode": "duration"},
	} {
		for key, value := range oneOffBody("Invalid", "2026-10-10", f.parent.memberID) {
			input[key] = value
		}
		rec := f.do(t, f.parent, http.MethodPost, tasksPath, input, nil)
		expectStatus(t, rec, http.StatusBadRequest)
	}
}
