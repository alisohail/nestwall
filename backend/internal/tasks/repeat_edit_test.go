package tasks

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"testing"
)

func TestRepeatScheduleEditPreservesHistoryAndProgress(t *testing.T) {
	f := newFixture(t)
	body := oneOffBody("Feed cat", "2026-10-10", f.parent.memberID)
	body["recurrence_rule"] = "FREQ=DAILY;COUNT=5"
	body["checklist"] = []string{"Feed", "Water"}
	created := f.do(t, f.parent, http.MethodPost, definitionsPath, body, nil)
	expectStatus(t, created, http.StatusCreated)
	var rep repeatCreated
	if err := json.Unmarshal(created.Body.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	oldDef := rep.DefinitionID
	earlier := occurrenceOn(t, f, oldDef, "2026-10-10")
	selected := occurrenceOn(t, f, oldDef, "2026-10-11")
	started := occurrenceOn(t, f, oldDef, "2026-10-13")
	if _, err := f.db.Exec(`UPDATE task_occurrence_assignees SET status = 'approved',
		completed_at = '2026-10-10 08:00:00.000+00:00', decided_at = '2026-10-10 08:01:00.000+00:00'
		WHERE task_occurrence_id = ?`, earlier); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`UPDATE task_occurrence_assignees SET status = 'submitted',
		completed_at = '2026-10-10 08:00:00.000+00:00' WHERE task_occurrence_id = ?`, started); err != nil {
		t.Fatal(err)
	}
	before := f.do(t, f.parent, http.MethodGet, tasksPath+"/"+selected, nil, nil)
	expectStatus(t, before, http.StatusOK)
	task := decodeTask(t, before.Body.Bytes())
	stepID := task.Checklist[0].ID

	updated := f.do(t, f.parent, http.MethodPatch, tasksPath+"/"+selected+"?scope=future", map[string]any{
		"recurrence_rule":       "FREQ=DAILY;INTERVAL=2;COUNT=4",
		"title":                 "Feed Biscuit",
		"points":                9,
		"due_time":              "11:00",
		"expires_after_minutes": 1440,
		"checklist":             []map[string]any{{"id": stepID, "text": "Food"}},
	}, ifMatch(task.Version))
	expectStatus(t, updated, http.StatusOK)
	got := decodeTask(t, updated.Body.Bytes())
	if got.ID != selected || got.RecurrenceRule == nil || *got.RecurrenceRule != "FREQ=DAILY;INTERVAL=2;COUNT=4" {
		t.Fatalf("edited task = %+v", got)
	}
	if len(got.Checklist) != 1 || got.Checklist[0].ID != stepID {
		t.Fatalf("selected checklist IDs changed: %+v", got.Checklist)
	}
	newDef := definitionOf(t, f, selected)
	want := []string{"2026-10-11", "2026-10-15", "2026-10-17"}
	if dates := copyDates(t, f, newDef, f.parent.memberID); !reflect.DeepEqual(dates, want) {
		t.Fatalf("new dates = %v, want %v", dates, want)
	}
	for _, id := range []string{earlier, started} {
		rec := f.do(t, f.parent, http.MethodGet, tasksPath+"/"+id, nil, nil)
		expectStatus(t, rec, http.StatusOK)
		old := decodeTask(t, rec.Body.Bytes())
		if *old.Title != "Feed cat" || old.Archived {
			t.Fatalf("history changed: %+v", old)
		}
		if old.Checklist[0].Text != "Feed" {
			t.Fatalf("history checklist changed: %+v", old.Checklist)
		}
	}
	futureID := occurrenceOn(t, f, newDef, "2026-10-15")
	future := decodeTask(t, f.do(t, f.parent, http.MethodGet, tasksPath+"/"+futureID, nil, nil).Body.Bytes())
	if *future.Title != "Feed Biscuit" || *future.Points != 9 || future.DueAt != "2026-10-15T11:00:00Z" ||
		len(future.Checklist) != 1 || future.Checklist[0].Text != "Food" {
		t.Fatalf("future settings = %+v", future)
	}
	tx, err := f.db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for _, def := range []string{oldDef, newDef} {
		if n, err := GenerateWindow(context.Background(), tx, f.a.FamilyID, def, f.clk.Now(), DefaultWindowDays); err != nil || n != 0 {
			t.Fatalf("regeneration = %d, %v; want no duplicates", n, err)
		}
	}
}

func TestRepeatScheduleEditStopsOrReschedules(t *testing.T) {
	for _, tc := range []struct {
		name string
		rule any
		date string
		want []string
	}{
		{"stop", nil, "2026-10-11", []string{"2026-10-11"}},
		{"move start", "FREQ=DAILY;COUNT=2", "2026-10-20", []string{"2026-10-20", "2026-10-21"}},
		{"weekly starts on matching day", "FREQ=WEEKLY;BYDAY=MO;COUNT=2", "2026-10-11", []string{"2026-10-12", "2026-10-19"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			rep := createRepeat(t, f, f.parent, "Feed cat", "2026-10-10", f.parent.memberID)
			selected := occurrenceOn(t, f, rep.DefinitionID, "2026-10-11")
			rec := f.do(t, f.parent, http.MethodPatch, tasksPath+"/"+selected+"?scope=future", map[string]any{
				"recurrence_rule": tc.rule, "due_date": tc.date,
			}, ifMatch(rep.FirstTask.Version))
			expectStatus(t, rec, http.StatusOK)
			got := decodeTask(t, rec.Body.Bytes())
			if got.Repeats != (tc.rule != nil) || *got.DueDate != tc.want[0] {
				t.Fatalf("updated = %+v", got)
			}
			if dates := copyDates(t, f, definitionOf(t, f, selected), f.parent.memberID); !reflect.DeepEqual(dates, tc.want) {
				t.Fatalf("dates = %v, want %v", dates, tc.want)
			}
			if dates := copyDates(t, f, rep.DefinitionID, f.parent.memberID); !reflect.DeepEqual(dates, []string{"2026-10-10"}) {
				t.Fatalf("earlier series dates = %v", dates)
			}
		})
	}
}

func TestOneOffCanBecomeRepeating(t *testing.T) {
	f := newFixture(t)
	rec := f.do(t, f.parent, http.MethodPost, tasksPath, oneOffBody("Feed", "2026-10-12", f.parent.memberID), nil)
	expectStatus(t, rec, http.StatusCreated)
	one := decodeTask(t, rec.Body.Bytes())
	rec = f.do(t, f.parent, http.MethodPatch, tasksPath+"/"+one.ID, map[string]any{
		"recurrence_rule": "FREQ=DAILY;COUNT=3",
	}, ifMatch(one.Version))
	expectStatus(t, rec, http.StatusOK)
	got := decodeTask(t, rec.Body.Bytes())
	if !got.Repeats || len(copyDates(t, f, definitionOf(t, f, one.ID), f.parent.memberID)) != 3 {
		t.Fatalf("one-off did not become a repeat: %+v", got)
	}
}

func TestRepeatScheduleEditKeepsChecklistAndDoesNotHideProgress(t *testing.T) {
	f := newFixture(t)
	body := oneOffBody("Feed cat", "2026-10-10", f.parent.memberID)
	body["recurrence_rule"] = "FREQ=DAILY;COUNT=5"
	body["checklist"] = []string{"Feed"}
	rec := f.do(t, f.parent, http.MethodPost, definitionsPath, body, nil)
	expectStatus(t, rec, http.StatusCreated)
	var rep repeatCreated
	if err := json.Unmarshal(rec.Body.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	first := rep.FirstTask
	started := occurrenceOn(t, f, rep.DefinitionID, "2026-10-11")
	if _, err := f.db.Exec(`UPDATE task_occurrence_assignees SET status = 'submitted',
		completed_at = '2026-10-10 08:00:00.000+00:00' WHERE task_occurrence_id = ?`, started); err != nil {
		t.Fatal(err)
	}
	rec = f.do(t, f.parent, http.MethodPut, tasksPath+"/"+first.ID+"/checklist/"+first.Checklist[0].ID,
		map[string]any{"done": true, "member_id": f.parent.memberID}, ifMatch(first.Version))
	expectStatus(t, rec, http.StatusOK)
	ticked := decodeTask(t, rec.Body.Bytes())
	rec = f.do(t, f.parent, http.MethodPatch, tasksPath+"/"+first.ID+"?scope=future", map[string]any{
		"recurrence_rule": "FREQ=DAILY;COUNT=3",
		"due_date":        "2026-10-11",
	}, ifMatch(ticked.Version))
	expectStatus(t, rec, http.StatusOK)
	updated := decodeTask(t, rec.Body.Bytes())
	if len(updated.Checklist) != 1 || !updated.Checklist[0].Done || updated.Checklist[0].ID != ticked.Checklist[0].ID {
		t.Fatalf("selected progress changed: %+v", updated.Checklist)
	}
	newDef := definitionOf(t, f, first.ID)
	if dates := copyDates(t, f, newDef, f.parent.memberID); !reflect.DeepEqual(dates, []string{"2026-10-12", "2026-10-13"}) {
		t.Fatalf("protected date was duplicated: %v", dates)
	}
	otherID := occurrenceOn(t, f, newDef, "2026-10-13")
	rec = f.do(t, f.parent, http.MethodGet, tasksPath+"/"+otherID, nil, nil)
	expectStatus(t, rec, http.StatusOK)
	other := decodeTask(t, rec.Body.Bytes())
	if len(other.Checklist) != 1 || other.Checklist[0].Text != "Feed" || other.Checklist[0].Done {
		t.Fatalf("future checklist was lost or copied done: %+v", other.Checklist)
	}
	rec = f.do(t, f.parent, http.MethodGet, tasksPath+"/"+started, nil, nil)
	expectStatus(t, rec, http.StatusOK)
	kept := decodeTask(t, rec.Body.Bytes())
	if kept.Archived || kept.Assignees[0].Status != "submitted" {
		t.Fatalf("submitted copy hidden or changed: %+v", kept)
	}
}

func TestRepeatScheduleEditRejectsInvalidRequestsAtomically(t *testing.T) {
	f := newFixture(t)
	rep := createRepeat(t, f, f.parent, "Feed cat", "2026-10-10", f.parent.memberID)
	first := rep.FirstTask
	for _, tc := range []struct {
		scope  string
		rule   any
		status int
	}{
		{"series", "FREQ=DAILY", http.StatusConflict},
		{"occurrence", "FREQ=DAILY", http.StatusConflict},
		{"future", "FREQ=HOURLY", http.StatusBadRequest},
		{"future", 7, http.StatusBadRequest},
		{"future", "FREQ=DAILY;UNTIL=20200101T000000Z", http.StatusBadRequest},
	} {
		rec := f.do(t, f.parent, http.MethodPatch, tasksPath+"/"+first.ID+"?scope="+tc.scope, map[string]any{
			"recurrence_rule": tc.rule, "title": "Must not save",
		}, ifMatch(first.Version))
		expectStatus(t, rec, tc.status)
		if definitionOf(t, f, first.ID) != rep.DefinitionID {
			t.Fatal("invalid request detached the occurrence")
		}
	}
	rec := f.do(t, f.parent, http.MethodPatch, tasksPath+"/"+first.ID+"?scope=future",
		map[string]any{"recurrence_rule": "FREQ=DAILY"}, ifMatch(first.Version+1))
	expectStatus(t, rec, http.StatusPreconditionFailed)
	rec = f.do(t, f.other, http.MethodPatch, tasksPath+"/"+first.ID+"?scope=future",
		map[string]any{"recurrence_rule": "FREQ=DAILY"}, nil)
	expectStatus(t, rec, http.StatusNotFound)
}

func TestRepeatEditNeedsAScope(t *testing.T) {
	f := newFixture(t)
	rep := createRepeat(t, f, f.parent, "Feed cat", "2026-10-09", f.parent.memberID)
	first := rep.FirstTask

	expectError(t, f.do(t, f.parent, http.MethodPatch, tasksPath+"/"+first.ID,
		map[string]any{"title": "Feed Biscuit"}, ifMatch(first.Version)), http.StatusConflict, "repeat_scope_required")
}

func TestRepeatSeriesEditChangesContentButKeepsSchedule(t *testing.T) {
	f := newFixture(t)
	rep := createRepeat(t, f, f.parent, "Feed cat", "2026-10-09", f.parent.memberID)
	first := rep.FirstTask
	def := definitionOf(t, f, first.ID)

	rec := f.do(t, f.parent, http.MethodPatch, tasksPath+"/"+first.ID+"?scope=series",
		map[string]any{"title": "Feed Biscuit", "points": 9, "due_date": "2026-12-01"}, ifMatch(first.Version))
	expectStatus(t, rec, http.StatusOK)
	got := decodeTask(t, rec.Body.Bytes())
	if got.Title == nil || *got.Title != "Feed Biscuit" {
		t.Fatalf("title = %v, want Feed Biscuit", got.Title)
	}
	if got.DueAt != first.DueAt {
		t.Fatalf("due_at moved from %q to %q; a series edit must keep each day's time", first.DueAt, got.DueAt)
	}

	var title, startsOn string
	var points int
	if err := f.db.QueryRow(`SELECT title, starts_on, points FROM task_definitions WHERE id = ?`, def).
		Scan(&title, &startsOn, &points); err != nil {
		t.Fatalf("load definition: %v", err)
	}
	if title != "Feed Biscuit" || points != 9 {
		t.Fatalf("definition title=%q points=%d, want Feed Biscuit and 9", title, points)
	}
	if startsOn != "2026-10-09" {
		t.Fatalf("starts_on = %s, want the series start 2026-10-09 kept", startsOn)
	}

	var other string
	if err := f.db.QueryRow(`SELECT id FROM task_occurrences WHERE task_definition_id = ? AND id <> ? LIMIT 1`, def, first.ID).
		Scan(&other); err != nil {
		t.Fatalf("find another occurrence: %v", err)
	}
	var otherTitle string
	if err := f.db.QueryRow(`SELECT title FROM task_definitions WHERE id = ?`, def).Scan(&otherTitle); err != nil {
		t.Fatalf("load other occurrence title: %v", err)
	}
	if otherTitle != "Feed Biscuit" {
		t.Fatalf("other occurrences show %q, want the series title", otherTitle)
	}
}

func TestRepeatOccurrenceEditDetachesOnlyThatDay(t *testing.T) {
	f := newFixture(t)
	rep := createRepeat(t, f, f.parent, "Feed cat", "2026-10-09", f.parent.memberID)
	first := rep.FirstTask
	series := definitionOf(t, f, first.ID)

	rec := f.do(t, f.parent, http.MethodPatch, tasksPath+"/"+first.ID+"?scope=occurrence",
		map[string]any{"title": "Feed once"}, ifMatch(first.Version))
	expectStatus(t, rec, http.StatusOK)
	got := decodeTask(t, rec.Body.Bytes())
	if got.Title == nil || *got.Title != "Feed once" {
		t.Fatalf("title = %v, want Feed once", got.Title)
	}

	detached := definitionOf(t, f, first.ID)
	if detached == series {
		t.Fatalf("occurrence still belongs to the series %s; want a detached one-off", series)
	}
	var rule string
	if err := f.db.QueryRow(`SELECT COALESCE(recurrence_rule, 'NULL') FROM task_definitions WHERE id = ?`, detached).
		Scan(&rule); err != nil {
		t.Fatalf("load detached definition: %v", err)
	}
	if rule != "NULL" {
		t.Fatalf("detached rule = %s, want NULL (one-off)", rule)
	}

	var seriesTitle string
	if err := f.db.QueryRow(`SELECT title FROM task_definitions WHERE id = ?`, series).Scan(&seriesTitle); err != nil {
		t.Fatalf("load series definition: %v", err)
	}
	if seriesTitle != "Feed cat" {
		t.Fatalf("series title = %q, want it unchanged", seriesTitle)
	}
}
