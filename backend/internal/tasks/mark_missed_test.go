package tasks

import (
	"context"
	"net/http"
	"testing"
	"time"
)

func TestParentSkipsOpenTaskWithoutPenalty(t *testing.T) {
	f := newFixture(t)
	child := addChildMember(t, f, f.a.FamilyID)
	tk := newActionTask(t, f, false, child.memberID)

	rec := f.do(t, f.parent, http.MethodPost, actionPath(tk.ID, "miss"), nil, ifMatch(tk.Version))
	expectStatus(t, rec, http.StatusOK)
	if c := readCopy(t, f, tk.ID, child.memberID); c.status != statusSkipped {
		t.Errorf("copy status = %s, want skipped", c.status)
	}
	if s := recScalar(t, f.db, `SELECT status FROM task_occurrences WHERE id = ?`, tk.ID); s == "missed" {
		t.Errorf("occurrence status = %s, want it not forced to missed", s)
	}
	if n := countAudit(t, f, "task.skipped", tk.ID); n != 1 {
		t.Errorf("audit task.skipped rows = %d, want 1", n)
	}
	// Skipped copies leave the default Tasks list and show in the Expired tab.
	inExpired := func(list []listItem) bool {
		for _, it := range list {
			if it.ID == tk.ID {
				return true
			}
		}
		return false
	}
	if !inExpired(listTasks(t, f, f.parent, "?expired=true").Tasks) {
		t.Errorf("skipped copy missing from expired=true list")
	}
	if inExpired(listTasks(t, f, f.parent, "").Tasks) {
		t.Errorf("skipped copy still in the default list")
	}

	skipped := decodeTask(t, rec.Body.Bytes())
	rec = f.do(t, f.parent, http.MethodPost, actionPath(tk.ID, "miss"), nil, ifMatch(skipped.Version))
	expectError(t, rec, http.StatusConflict, "task_not_open")
}

func TestExpiredListFiltersMissedAndSkippedCopies(t *testing.T) {
	f := newFixture(t)
	child := addChildMember(t, f, f.a.FamilyID)

	missed := newActionTask(t, f, false, child.memberID)
	due := fixtureNow.Add(time.Hour)
	expires := due.Add(time.Hour)
	setOccurrence(t, f, missed.ID, due, &expires)
	f.clk.now = expires
	if _, err := RunSchedule(context.Background(), f.db, expires); err != nil {
		t.Fatal(err)
	}

	skipped := newActionTask(t, f, false, child.memberID)
	runAction(t, f, f.parent, skipped.ID, "miss", nil, skipped.Version)

	all := listTasks(t, f, f.parent, "?expired=true").Tasks
	missedOnly := listTasks(t, f, f.parent, "?expired=true&expired_kind=missed").Tasks
	skippedOnly := listTasks(t, f, f.parent, "?expired=true&expired_kind=skipped").Tasks
	if len(all) != 2 || len(missedOnly) != 1 || missedOnly[0].ID != missed.ID ||
		len(skippedOnly) != 1 || skippedOnly[0].ID != skipped.ID {
		t.Fatalf("all = %+v, missed = %+v, skipped = %+v", all, missedOnly, skippedOnly)
	}

	rec := f.do(t, f.parent, http.MethodGet, tasksPath+"?expired=true&expired_kind=other", nil, nil)
	expectStatus(t, rec, http.StatusBadRequest)
}

func TestParentSkipsOnlyNamedPersonsCopy(t *testing.T) {
	f := newFixture(t)
	a := addChildMember(t, f, f.a.FamilyID)
	b := addChildMember(t, f, f.a.FamilyID)
	tk := newActionTask(t, f, false, a.memberID, b.memberID)

	rec := f.do(t, f.parent, http.MethodPost, actionPath(tk.ID, "miss"),
		map[string]any{"member_id": a.memberID}, ifMatch(tk.Version))
	expectStatus(t, rec, http.StatusOK)
	if c := readCopy(t, f, tk.ID, a.memberID); c.status != statusSkipped {
		t.Errorf("named copy status = %s, want skipped", c.status)
	}
	if c := readCopy(t, f, tk.ID, b.memberID); c.status != taskStatusToDo {
		t.Errorf("other copy status = %s, want to_do", c.status)
	}
}

func TestParentCannotSkipPersonNotAssigned(t *testing.T) {
	f := newFixture(t)
	a := addChildMember(t, f, f.a.FamilyID)
	b := addChildMember(t, f, f.a.FamilyID)
	tk := newActionTask(t, f, false, a.memberID)

	rec := f.do(t, f.parent, http.MethodPost, actionPath(tk.ID, "miss"),
		map[string]any{"member_id": b.memberID}, ifMatch(tk.Version))
	expectError(t, rec, http.StatusConflict, "task_not_open")
}

func TestParentCannotSkipTaskWithNoOpenCopies(t *testing.T) {
	f := newFixture(t)
	child := addChildMember(t, f, f.a.FamilyID)
	tk := newActionTask(t, f, false, child.memberID)
	done := runAction(t, f, child, tk.ID, "complete", nil, tk.Version)

	rec := f.do(t, f.parent, http.MethodPost, actionPath(tk.ID, "miss"), nil, ifMatch(done.Version))
	expectError(t, rec, http.StatusConflict, "task_not_open")
	if c := readCopy(t, f, tk.ID, child.memberID); c.status == statusSkipped {
		t.Errorf("copy status = %s, want unchanged", c.status)
	}
}
