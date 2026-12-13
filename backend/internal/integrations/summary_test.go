package integrations

import (
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"nestwall/backend/internal/apitokens"
	"nestwall/backend/internal/permissions"
	"nestwall/backend/internal/platform/clock"
	"nestwall/backend/internal/platform/ids"
	"nestwall/backend/internal/tasks"
	"nestwall/backend/internal/testhelper"
)

type fixture struct {
	db     *sql.DB
	clk    *clock.FakeClock
	family testhelper.Family
	tokens *apitokens.Handlers
	h      *Handlers
}

func setup(t *testing.T) fixture {
	t.Helper()
	conn := testhelper.OpenDB(t)
	f := testhelper.OneFamily(t, conn)
	clk := &clock.FakeClock{Time: time.Date(2025, 1, 1, 12, 0, 0, 0, time.UTC)}
	return fixture{db: conn, clk: clk, family: f, tokens: apitokens.NewHandlers(conn, clk, slog.Default()), h: NewHandlers(conn, clk, slog.Default())}
}

// createToken issues a token for the parent through the token handler and returns the raw value.
func (f fixture) createToken(t *testing.T, scopes string) string {
	t.Helper()
	body := `{"name":"Home Assistant","scopes":[` + scopes + `],"expires_in_days":30}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/settings/api-tokens", strings.NewReader(body))
	req = req.WithContext(context.WithValue(req.Context(), permissions.ContextKeyFamilyMemberID, f.family.MemberID))
	rec := httptest.NewRecorder()
	f.tokens.Create(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create token: status %d body %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode token: %v", err)
	}
	return resp.Token
}

// summaryRoute mirrors the wiring in server.go: one Require wrap per scope, outermost first.
func (f fixture) summaryRoute(scopes ...string) http.HandlerFunc {
	var h http.HandlerFunc = f.h.Summary
	for i := len(scopes) - 1; i >= 0; i-- {
		h = apitokens.Require(f.db, f.clk, scopes[i])(h)
	}
	return h
}

func callWith(h http.HandlerFunc, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/integrations/summary", nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h(rec, req)
	return rec
}

func (f fixture) exec(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, err := f.db.Exec(query, args...); err != nil {
		t.Fatalf("exec %q: %v", query, err)
	}
}

func (f fixture) addChild(t *testing.T, familyID, name string) string {
	t.Helper()
	userID, memberID := ids.New(), ids.New()
	f.exec(t, `INSERT INTO users (id, user_id, password_hash, display_name, is_child)
		VALUES (?, ?, 'unused', ?, 1)`, userID, "child_"+userID[:8], name)
	f.exec(t, `INSERT INTO family_members (id, family_id, user_id, role_id, colour)
		SELECT ?, ?, ?, id, '#F59E0B' FROM roles WHERE name = 'Child'`, memberID, familyID, userID)
	return memberID
}

func (f fixture) createTask(t *testing.T, dueDate string, memberIDs ...string) string {
	t.Helper()
	body, err := json.Marshal(map[string]any{
		"title": "Tidy up", "due_date": dueDate, "points": 5, "assignee_ids": memberIDs,
	})
	if err != nil {
		t.Fatalf("encode task: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/tasks", strings.NewReader(string(body)))
	ctx := context.WithValue(req.Context(), permissions.ContextKeyFamilyMemberID, f.family.MemberID)
	ctx = context.WithValue(ctx, permissions.ContextKeyUserID, f.family.ParentUserID)
	rec := httptest.NewRecorder()
	tasks.NewHandlers(f.db, f.clk, slog.Default()).CreateTask(rec, req.WithContext(ctx))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create task: status %d body %s", rec.Code, rec.Body.String())
	}
	var task struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &task); err != nil {
		t.Fatalf("decode task: %v", err)
	}
	return task.ID
}

func readSummary(t *testing.T, route http.HandlerFunc, token string) SummaryResponse {
	t.Helper()
	rec := callWith(route, token)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var resp summaryEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode summary: %v", err)
	}
	return resp.Data
}

func TestSummaryReturnsDataWithBothScopes(t *testing.T) {
	f := setup(t)
	token := f.createToken(t, `"tasks:read","calendar:read"`)

	rec := callWith(f.summaryRoute("tasks:read", "calendar:read"), token)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Data map[string]json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	for _, key := range []string{"date", "timezone", "tasks_due_today", "tasks_done_today", "tasks_overdue", "tasks_waiting_approval", "events_today", "next_events", "children"} {
		if _, ok := resp.Data[key]; !ok {
			t.Fatalf("response missing data.%s: %s", key, rec.Body.String())
		}
	}
	if string(resp.Data["next_events"]) != "[]" {
		t.Fatalf("next_events should be an empty array, got %s", resp.Data["next_events"])
	}
	if string(resp.Data["today_events"]) != "[]" {
		t.Fatalf("today_events should be an empty array, got %s", resp.Data["today_events"])
	}
	if string(resp.Data["children"]) != "[]" {
		t.Fatalf("children should be an empty array, got %s", resp.Data["children"])
	}
	if string(resp.Data["tasks_due_today"]) != "0" {
		t.Fatalf("tasks_due_today should be 0 for an empty family, got %s", resp.Data["tasks_due_today"])
	}
}

func TestSummaryIncludesCountsForActiveChildrenInTheFamily(t *testing.T) {
	f := setup(t)
	ben := f.addChild(t, f.family.FamilyID, "Ben")
	ava := f.addChild(t, f.family.FamilyID, "Ava")
	inactive := f.addChild(t, f.family.FamilyID, "Inactive")
	other := testhelper.OneFamily(t, f.db)
	f.addChild(t, other.FamilyID, "Other family")

	shared := f.createTask(t, "2025-01-01", ava, f.family.MemberID)
	f.exec(t, `UPDATE task_occurrence_assignees SET status = 'submitted', completed_at = ?
		WHERE task_occurrence_id = ? AND family_member_id = ?`, f.clk.Now(), shared, ava)
	f.exec(t, `UPDATE task_occurrence_assignees SET status = 'approved', completed_at = ?, decided_at = ?
		WHERE task_occurrence_id = ? AND family_member_id = ?`, f.clk.Now(), f.clk.Now(), shared, f.family.MemberID)
	skipped := f.createTask(t, "2025-01-01", ava)
	f.exec(t, `UPDATE task_occurrence_assignees SET status = 'skipped' WHERE task_occurrence_id = ?`, skipped)
	archived := f.createTask(t, "2025-01-01", ava)
	f.exec(t, `UPDATE task_definitions SET status = 'archived'
		WHERE id = (SELECT task_definition_id FROM task_occurrences WHERE id = ?)`, archived)
	overdue := f.createTask(t, "2024-12-31", ava)
	f.exec(t, `UPDATE task_occurrences SET status = 'past_due' WHERE id = ?`, overdue)
	priorSubmission := f.createTask(t, "2024-12-31", ava)
	f.exec(t, `UPDATE task_occurrence_assignees SET status = 'submitted', completed_at = ?
		WHERE task_occurrence_id = ?`, f.clk.Now(), priorSubmission)
	f.createTask(t, "2025-01-01", inactive)
	f.exec(t, `UPDATE family_members SET status = 'inactive' WHERE id = ?`, inactive)

	token := f.createToken(t, `"tasks:read","calendar:read"`)
	data := readSummary(t, f.summaryRoute("tasks:read", "calendar:read"), token)
	want := []ChildSummary{
		{MemberID: ava, MemberName: "Ava", TasksDueToday: 1, TasksDoneToday: 1, TasksOverdue: 1, TasksWaitingApproval: 2},
		{MemberID: ben, MemberName: "Ben"},
	}
	if !slices.Equal(data.Children, want) {
		t.Errorf("children = %+v, want %+v", data.Children, want)
	}
	if data.TasksDueToday != 2 || data.TasksDoneToday != 2 || data.TasksOverdue != 1 || data.TasksWaitingApproval != 2 {
		t.Errorf("family totals = due %d, done %d, overdue %d, waiting %d; want 2, 2, 1, 2",
			data.TasksDueToday, data.TasksDoneToday, data.TasksOverdue, data.TasksWaitingApproval)
	}
}

func TestSummaryHidesChildCountsWithoutFamilyAccess(t *testing.T) {
	f := setup(t)
	child := f.addChild(t, f.family.FamilyID, "Ava")
	f.createTask(t, "2025-01-01", child)
	token := f.createToken(t, `"tasks:read","calendar:read"`)
	route := f.summaryRoute("tasks:read", "calendar:read")

	for _, tc := range []struct {
		code  string
		level permissions.AccessLevel
	}{
		{permissions.PermTasksView, permissions.AccessOwn},
		{permissions.PermMembersView, permissions.AccessDenied},
	} {
		t.Run(tc.code, func(t *testing.T) {
			id := ids.New()
			f.exec(t, `INSERT INTO member_permission_overrides (id, family_member_id, permission_id, access_level)
				SELECT ?, ?, id, ? FROM permissions WHERE code = ?`, id, f.family.MemberID, tc.level, tc.code)
			t.Cleanup(func() { f.exec(t, `DELETE FROM member_permission_overrides WHERE id = ?`, id) })

			data := readSummary(t, route, token)
			if data.Children == nil || len(data.Children) != 0 || data.TasksDueToday != 1 {
				t.Errorf("children = %+v and family due = %d; want [] and 1", data.Children, data.TasksDueToday)
			}
		})
	}
}

func TestSummaryChildPointsRequireScopeAndFamilyRewardsAccess(t *testing.T) {
	f := setup(t)
	ava := f.addChild(t, f.family.FamilyID, "Ava")
	f.addChild(t, f.family.FamilyID, "Ben")
	for _, amount := range []int{5, 12} {
		f.exec(t, `INSERT INTO points_ledger (id, family_id, family_member_id, entry_type, amount, reference_type, reference_id, idempotency_key)
			VALUES (?, ?, ?, 'task_award', ?, 'task_award', ?, ?)`, ids.New(), f.family.FamilyID, ava, amount, ids.New(), ids.New())
	}
	route := f.summaryRoute("tasks:read", "calendar:read")
	token := f.createToken(t, `"tasks:read","calendar:read","points:read"`)
	children := readSummary(t, route, token).Children
	if len(children) != 2 || children[0].PointsBalance == nil || *children[0].PointsBalance != 17 ||
		children[1].PointsBalance == nil || *children[1].PointsBalance != 0 {
		t.Fatalf("expected balances of 17 and 0, got %+v", children)
	}

	withoutPoints := f.createToken(t, `"tasks:read","calendar:read"`)
	rec := callWith(route, withoutPoints)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `"points_balance"`) {
		t.Fatalf("expected summary without points, got %d: %s", rec.Code, rec.Body.String())
	}
	f.exec(t, `INSERT INTO member_permission_overrides (id, family_member_id, permission_id, access_level)
		SELECT ?, ?, id, 'own' FROM permissions WHERE code = 'rewards.view'`, ids.New(), f.family.MemberID)
	children = readSummary(t, route, token).Children
	if len(children) != 2 || children[0].PointsBalance != nil || children[1].PointsBalance != nil {
		t.Fatalf("own access should hide balances but keep counts, got %+v", children)
	}
}

func TestSummaryTodayEventsAreNotLimitedToFive(t *testing.T) {
	f := setup(t)
	f.exec(t, `UPDATE families SET timezone = 'UTC' WHERE id = ?`, f.family.FamilyID)
	source := ids.New()
	f.exec(t, `INSERT INTO calendar_sources (id, family_id, kind, name) VALUES (?, ?, 'local', 'Default')`, source, f.family.FamilyID)
	for _, hour := range []int{25, 15, 14, 13, 12, 11, 10} {
		start := time.Date(2025, 1, 1, hour, 0, 0, 0, time.UTC)
		f.exec(t, `INSERT INTO calendar_events (id, family_id, source_id, title, all_day, time_zone, start_date, start_time,
			duration_minutes, starts_at, ends_at, version, created_by)
			VALUES (?, ?, ?, ?, 0, 'UTC', ?, ?, 30, ?, ?, 1, ?)`,
			ids.New(), f.family.FamilyID, source, "Class "+start.Format("15:04"), start.Format(dateLayout),
			start.Format("15:04"), start, start.Add(30*time.Minute), f.family.ParentUserID)
	}
	token := f.createToken(t, `"tasks:read","calendar:read"`)
	data := readSummary(t, f.summaryRoute("tasks:read", "calendar:read"), token)
	if data.EventsToday != 6 || len(data.TodayEvents) != 6 || !slices.Equal(data.NextEvents, data.TodayEvents[:5]) {
		t.Fatalf("unexpected events: %+v", data)
	}
	for i, event := range data.TodayEvents {
		start := time.Date(2025, 1, 1, 10+i, 0, 0, 0, time.UTC)
		if event.Date != "2025-01-01" || event.Title != "Class "+start.Format("15:04") || !event.StartsAt.Equal(start) || event.AllDay {
			t.Errorf("unexpected event at index %d: %+v", i, event)
		}
	}
}

func TestSummaryNeedsBothScopes(t *testing.T) {
	f := setup(t)
	token := f.createToken(t, `"tasks:read"`)

	rec := callWith(f.summaryRoute("tasks:read", "calendar:read"), token)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("token without calendar:read: status %d, want 403", rec.Code)
	}
}

func TestSummaryRejectsMissingRevokedAndExpiredTokens(t *testing.T) {
	f := setup(t)
	route := f.summaryRoute("tasks:read", "calendar:read")

	if rec := callWith(route, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("no token: status %d, want 401", rec.Code)
	}

	token := f.createToken(t, `"tasks:read","calendar:read"`)
	if _, err := f.db.Exec(`UPDATE api_tokens SET revoked_at = ? WHERE family_id = ?`, f.clk.Now(), f.family.FamilyID); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	if rec := callWith(route, token); rec.Code != http.StatusUnauthorized {
		t.Fatalf("revoked token: status %d, want 401", rec.Code)
	}

	fresh := f.createToken(t, `"tasks:read","calendar:read"`)
	f.clk.Time = f.clk.Time.Add(31 * 24 * time.Hour)
	if rec := callWith(route, fresh); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expired token: status %d, want 401", rec.Code)
	}
}
