package tasks

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"
)

type tabCounts struct {
	Overdue   int `json:"overdue"`
	Today     int `json:"today"`
	Upcoming  int `json:"upcoming"`
	Submitted int `json:"submitted"`
	Approved  int `json:"approved"`
	Expired   int `json:"expired"`
	Archived  int `json:"archived"`
}

func fetchCounts(t *testing.T, f fixture) tabCounts {
	t.Helper()
	rec := f.do(t, f.parent, http.MethodGet, "/api/v1/tasks/counts", nil, nil)
	expectStatus(t, rec, http.StatusOK)
	var c tabCounts
	if err := json.Unmarshal(rec.Body.Bytes(), &c); err != nil {
		t.Fatalf("decode counts: %v", err)
	}
	return c
}

func listLen(t *testing.T, f fixture, query url.Values) int {
	t.Helper()
	rec := f.do(t, f.parent, http.MethodGet, "/api/v1/tasks?"+query.Encode(), nil, nil)
	expectStatus(t, rec, http.StatusOK)
	var body struct {
		Tasks []json.RawMessage `json:"tasks"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	return len(body.Tasks)
}

func TestTaskTabCountsMatchListedTasks(t *testing.T) {
	f := newFixture(t)
	child := addChildMember(t, f, f.a.FamilyID)
	tk := newActionTask(t, f, true, child.memberID)
	runAction(t, f, child, tk.ID, "complete", nil, tk.Version)

	c := fetchCounts(t, f)
	if want := listLen(t, f, url.Values{"status": {"submitted"}}); c.Submitted != want {
		t.Errorf("submitted count = %d, list has %d", c.Submitted, want)
	}

	if want := listLen(t, f, url.Values{"expired": {"true"}}); c.Expired != want {
		t.Errorf("expired count = %d, list has %d", c.Expired, want)
	}
	if want := listLen(t, f, url.Values{"archived": {"true"}}); c.Archived != want {
		t.Errorf("archived count = %d, list has %d", c.Archived, want)
	}
}

func TestRejectedCopyReturnsToOpenListAndCanBeEdited(t *testing.T) {
	f := newFixture(t)
	child := addChildMember(t, f, f.a.FamilyID)
	setCutoff(t, f, map[string]any{"value": 2, "unit": "days"})
	body := oneOffBody("Tidy room", fixtureNow.Format("2006-01-02"), child.memberID)
	body["approval_required"] = true
	body["expiry_mode"] = "family"
	tk := createTask(t, f, f.parent, body)
	submitted := runAction(t, f, child, tk.ID, "complete", nil, tk.Version)
	rejected := runAction(t, f, f.parent, tk.ID, "reject",
		map[string]any{"member_id": child.memberID, "note": "Try again"}, submitted.Version)
	c := fetchCounts(t, f)
	if c.Today != 1 || c.Approved != 0 || c.Submitted != 0 || listLen(t, f, url.Values{"status": {"approved"}}) != 0 {
		t.Fatalf("unexpected tabs after rejection: %+v", c)
	}
	rec := f.do(t, f.parent, http.MethodPatch, tasksPath+"/"+tk.ID,
		map[string]any{"title": "Make bed"}, ifMatch(rejected.Version))
	expectStatus(t, rec, http.StatusOK)
	rec = f.do(t, f.parent, http.MethodGet, tasksPath+"?status=to_do", nil, nil)
	expectStatus(t, rec, http.StatusOK)
	var page struct{ Tasks []listItem }
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Tasks) != 1 || page.Tasks[0].Status != statusRejected || *page.Tasks[0].Title != "Make bed" || page.Tasks[0].ExpiresAt == nil {
		t.Fatalf("unexpected open tasks: %s", rec.Body)
	}
}
