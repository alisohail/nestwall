# Home Assistant with NestWall

NestWall exposes a read-only REST API for dashboards and Home Assistant.

## Available endpoints

| Method and path | Required token scopes | Returns |
|---|---|---|
| `GET /api/v1/integrations/summary` | `tasks:read` and `calendar:read` | Family and child task counts, optional child point balances, all of today's visible events and a seven-day preview |

This is the only endpoint that accepts a NestWall integration token. It does not provide individual task lists or actions such as completing tasks or creating events.

## 1. Create a token

1. Open **Settings > Integrations** in NestWall.
2. Select **Create token** and give it a name, for example `Home Assistant`.
3. Keep both scopes selected: `tasks:read` and `calendar:read`. The summary needs both, so a token with only one gets 403.
4. Select `points:read` if you want each child's current point balance. If your existing token lacks that scope, create a new one and update the Home Assistant secret.
5. Choose an expiry (30 days, 90 days, 1 year or Never) and create the token. Copy it now. NestWall shows it only once. A token set to Never works until you revoke it, so revoke it if the device is lost or replaced. The token list returns `expires_at: null` for these tokens.

The token owner must retain both `tasks.view` and `calendar.view`. Per-child task counts also require family-wide task access (not `own`) and `members.view`. Balances are only shown to adult token owners with family-wide `rewards.view` and `points:read`. You can revoke a token at any time from the same page.

## 2. Add the sensors

Add this to `configuration.yaml`, replacing the host with the address Home Assistant uses to reach NestWall. For each child sensor, replace `replace-with-child-member-id` with the child's `member_id` from your own response. Use the ID rather than the name, which can change or be shared by siblings.

```yaml
rest:
  - resource: http://nestwall.local:8080/api/v1/integrations/summary
    scan_interval: 300
    headers:
      Authorization: !secret nestwall_bearer
    sensor:
      - name: "NestWall tasks due today"
        value_template: "{{ value_json.data.tasks_due_today }}"
      - name: "NestWall Ava tasks done today"
        value_template: >-
          {% set child = value_json.data.children | default([])
            | selectattr('member_id', 'equalto', 'replace-with-child-member-id')
            | first %}
          {{ child.tasks_done_today if child is defined else 'unknown' }}
      - name: "NestWall Ava points"
        value_template: >-
          {% set child = value_json.data.children | default([])
            | selectattr('member_id', 'equalto', 'replace-with-child-member-id')
            | first %}
          {{ child.points_balance if child is defined and child.points_balance is defined else 'unknown' }}
      - name: "NestWall events today"
        value_template: "{{ value_json.data.events_today }}"
        json_attributes_path: "$.data"
        json_attributes:
          - today_events
```

Then add the secret to `secrets.yaml`. Keep the word `Bearer` and the space before the token:

```yaml
nestwall_bearer: "Bearer nst_xxxxxxxxxxxxxxxxxxxxxxxxxxxx"
```

Restart Home Assistant or reload the REST configuration. All sensors share one REST request. The events sensor keeps the count as its state. Access the list with `state_attr('sensor.nestwall_events_today', 'today_events')`.

## 3. Request and JSON response

The endpoint takes no query parameters or request body. To try it directly, replace the URL and token in this example:

```sh
curl -H "Authorization: Bearer nst_your_token_here" \
  https://nestwall.example.com/api/v1/integrations/summary
```

A successful request returns HTTP `200` with the summary under `data`:

```json
{
  "data": {
    "date": "2025-01-01",
    "timezone": "Europe/London",
    "tasks_due_today": 6,
    "tasks_done_today": 2,
    "tasks_overdue": 1,
    "tasks_waiting_approval": 1,
    "children": [
      {
        "member_id": "7b1b74ea-4d89-4a2a-a49a-016e26ea557c",
        "member_name": "Ava",
        "points_balance": 42,
        "tasks_due_today": 3,
        "tasks_done_today": 2,
        "tasks_overdue": 1,
        "tasks_waiting_approval": 1
      }
    ],
    "events_today": 1,
    "today_events": [
      {
        "title": "Football practice",
        "date": "2025-01-01",
        "starts_at": "2025-01-01T17:00:00Z",
        "all_day": false
      }
    ],
    "next_events": [
      {
        "title": "Football practice",
        "date": "2025-01-01",
        "starts_at": "2025-01-01T17:00:00Z",
        "all_day": false
      }
    ]
  }
}
```

| Field under `data` | Meaning |
|---|---|
| `date` | Today's date (`YYYY-MM-DD`) in the family's time zone. |
| `timezone` | The family's IANA time zone, such as `Europe/London`. |
| `tasks_due_today` | Task copies due today, excluding skipped copies. A task assigned to two people counts twice. |
| `tasks_done_today` | Copies due today that are approved or submitted. A submitted copy also counts toward `tasks_waiting_approval`. |
| `tasks_overdue` | Open task copies that are past due. |
| `tasks_waiting_approval` | Submitted task copies awaiting approval, regardless of due date. |
| `children` | One entry per active child, including children with zero tasks. Each entry has `member_id`, `member_name`, and the four task counts above. The list is empty if there are no active children or the token owner lacks access to the breakdown. |
| `children[].points_balance` | Current ledger balance before subtracting points reserved for pending rewards. Omitted without access; `0` means the child has zero points. |
| `events_today` | Number of entries in `today_events`. |
| `today_events` | All occurrences dated today under the wall display's visibility rules, ordered by start time. Includes earlier events today, has no five-event limit and is `[]` on an empty day. |
| `next_events` | Up to five occurrences from today and the following six days, ordered by start time and using the same visibility rules. It can include events that already started today. If none match, it is `[]`. |

Both event lists use `title`, `date` (occurrence date), `starts_at` (UTC), and `all_day` (a boolean). An event can appear in both lists.

Family task counts can be higher than the sum of `children` because adults' tasks count toward the family totals too.

## Errors

| Status | Meaning |
|---|---|
| 401 `unauthenticated` | No `Authorization` header, or a malformed token. |
| 401 `token_invalid` | The token is unknown, revoked or expired, or its owner is no longer an active family member. |
| 403 `insufficient_scope` | The token lacks `tasks:read` or `calendar:read`, or its owner no longer has the permission. |

For example, a token missing `calendar:read` returns HTTP `403`:

```json
{
  "error": {
    "code": "insufficient_scope",
    "message": "API token lacks the calendar:read scope"
  }
}
```
