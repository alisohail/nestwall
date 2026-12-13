# NestWall: install with Docker Compose (no coding needed)

This guide installs NestWall on any computer or home server that runs Docker. You download two small files, fill in a settings file, and start NestWall with one command. You do not need to clone the code or build anything.

If you are a developer who wants to build from source, use [dev-guide.md](./dev-guide.md) instead.

## What you need

- A computer or home server that stays on. Family members reach NestWall over your home network.
- Docker with the Compose plugin:
  - **Windows or macOS:** install [Docker Desktop](https://www.docker.com/products/docker-desktop/) and open it once so it is running.
  - **Linux:** install Docker Engine and the Compose plugin (`docker compose version` should print a version).
  - **Synology, QNAP and other NAS boxes:** use the Container Manager or Container Station app, then follow the [Portainer or NAS notes](#nas-and-portainer-notes) below.
- About 1 GB of free disk space for the program, plus room for the family data.
- The processor must be Intel or AMD (`amd64`). Most NAS boxes and PCs are. Raspberry Pi and Apple Silicon Macs are not supported by the published images yet.

NestWall runs as two containers:

| Container | Role | Port on your computer |
|---|---|---|
| `web` | The app the family uses in a browser | your `WEB_PORT` (default `5842`) |
| `api` | The server with the encrypted family database | not shared (only `web` talks to it) |

## Step 1: Create a folder and download two files

Create a folder called `nestwall` anywhere you like, for example `Documents\nestwall`. Put these two files in it:

1. **`compose.release.yaml`**: copy the file from the project's [compose.release.yaml](../compose.release.yaml) page on GitHub. Open the file, choose **Raw** and save it as `compose.release.yaml`.
2. **`.env`**: copy the file from the project's [.env.example](../.env.example) page on GitHub, save it in the same folder, and rename it to `.env`.

The file name must start with a dot and have no other name in front of it. On Windows, Notepad can save it as `.env` if you choose **All files** in the save dialog.

When you're done, the folder should look like this:

```
nestwall/
├── compose.release.yaml
└── .env
```

The `database` folder is created automatically on the first start, but Docker creates it owned by `root`. NestWall runs as a non-root user (uid `100`, gid `101`) and cannot write to a root-owned folder. On Linux and NAS systems, create the folder yourself and give it to that user before the first start:

```bash
mkdir -p database
sudo chown -R 100:101 database
```

Windows and macOS (Docker Desktop) handle this for you, so the commands are not needed there.

## Step 2: Fill in the settings file

Open `.env` in a text editor. Change the values below. Keep the names on the left exactly as they are.

| Setting | What to put there |
|---|---|
| `DB_KEY` | A long passphrase that locks the family database. Use at least 24 random characters, for example from a password manager. **Without this passphrase the data cannot be opened, so save a copy somewhere safe.** |
| `SESSION_SECRET` | A second long random value (at least 48 characters) that keeps sign-ins secure. Use a password manager to generate it. |
| `APP_URL` | The address the family types into a browser, including the port, for example `http://192.168.1.20:5842`. Password reset links use it. Use `http://localhost:5842` if only this computer uses NestWall. |
| `WEB_PORT` | Optional. The port on your computer that opens NestWall. The default is `5842`, an uncommon port chosen to avoid clashes. Change it if another app uses that port too, and use the same port in `APP_URL`. |
| `TZ` | Your time zone, for example `Europe/London` or `America/New_York`. Scheduled backups run at the saved hour in this zone. |
| `NESTWALL_VERSION` | Optional. Leave it as `latest` or set a version such as `0.1.0` to stay on that release. Add the line if it is missing. |

Lines that start with `#` are notes and are ignored.

Do not share the `.env` file or post it online. It contains the keys that protect your data.

## Step 3: Start NestWall

Open a terminal in the `nestwall` folder:

- **Windows:** in File Explorer, click the address bar, type `cmd` and press Enter. Or open PowerShell in the folder.
- **macOS:** open Terminal, type `cd ` (with a space), drag the folder into the window and press Enter.
- **Linux or NAS SSH:** `cd` into the folder.

Then run:

```bash
docker compose -f compose.release.yaml up -d
```

The first start downloads the program. This takes a few minutes. Check that both containers are running:

```bash
docker compose -f compose.release.yaml ps
```

`web` should say `Up`, and `api` should say `healthy` (it can take about a minute).

## Step 4: Open NestWall

In a browser on the same network, open:

- `http://localhost:5842` on the computer that runs NestWall, or
- `http://<the computer's address>:5842` from a phone or tablet, for example `http://192.168.1.20:5842`.

The first screen is the setup screen. Follow it to create the first parent account, then sign in and add the family members.

To install NestWall on a phone or tablet, open the address in the browser and choose **Add to Home Screen** (or **Install app**).

## Bonus tasks

Parents can manage bonus tasks from the **Bonus** tab on the Tasks page or from the existing Bonus page. For an open bonus, choose **Assign** beside an eligible child to claim it on their behalf. The child then completes it from My tasks; approval and points follow the task's usual settings. A parent can also choose **Mark done** on a claimed bonus to finish it for the child: it is approved and the points are added immediately, even after the bonus has ended. Unfinished claims from earlier days show a **Mark done for** button on the Past tab. Assignment is available only during the bonus's availability window. First-come bonuses can have only one holder, while everyone-once bonuses can be assigned to each eligible child. Use **Unassign** to release an eligible claim.

## Editing tasks and repeats

New tasks start with **Can still be done for: 1 day** after the due time. You can change or clear that value, and category or template defaults can replace it. Existing tasks keep their saved value when opened for editing.

Under **When does it expire?**, choose a duration, **End of due day**, or **Use family setting**. End of due day means midnight immediately after the due date in the family's time zone; the task is missed at that instant. A task without an end time is due at 11:59:59 PM, so it has almost no late grace period with this option. Repeating tasks use each occurrence's date. Task templates can save the same expiry choice. The family setting is used when selected (or when a duration is cleared); if no family cutoff is configured, the task does not expire.

To give credit for an expired or skipped task, open **Tasks → Missed & skipped**. Use **All**, **Missed**, or **Skipped** to filter the list, then choose **Approve** on the person's row. Their copy moves to **Done** and earns the configured late-points percentage, or full points if there is no late percentage. Any points deducted when that copy expired are refunded. You can approve with required steps still unchecked; confirming does not tick them or change anyone else's copy.

The task edit form includes **From date** and **Repeat**:

- Changing the repeat or a repeating task's From date applies the saved changes to the selected occurrence and the series after it. Earlier occurrences keep their details. Other submitted, completed or partially checked copies are preserved and are not duplicated by the new schedule.
- From date is the start boundary for the new rule. The selected task moves to the first matching date that is not already occupied by a preserved copy. **After N occurrences** counts dates from this new boundary.
- Choose **Never** to keep the selected task as a one-off and remove the remaining untouched repeats. You can also add a repeat to an existing one-off task.
- When the repeat and From date are unchanged, saving a repeating task still asks whether to change only that task or the whole repeating series. Whole-series detail edits can affect the details shown on past copies.

Sent-back tasks return to the open task lists. Use the pencil to edit them. The expiry chip shows the time remaining, including a family cutoff, or **Expires: Never** if there is no cutoff.

## Requesting rewards for a child

On the parent **Rewards** page, choose **Request for child** on an available reward, then select an eligible child. The request uses that child's points and counts toward their redemption limit. If the reward requires approval, the points are held until a parent approves it in **Approvals**. The parent who submitted the request can approve it there. The child can see the request on their Rewards page.

## Calendar reminders

Open an imported event on the Calendar and select the bell to set a NestWall reminder. For a recurring event this applies to the whole series. It replaces the source alerts in NestWall only. Select the active reminder again and save to clear it.

For linked calendars, sync once after upgrading. A reminder follows the event's unique ID within that calendar, even if the title or start time changes. Removing the event from the feed or replacing its ID removes the override on the next successful refresh.

## Everyday commands

Run these in the `nestwall` folder.

| What you want | Command |
|---|---|
| Start NestWall | `docker compose -f compose.release.yaml up -d` |
| Stop NestWall (data is kept) | `docker compose -f compose.release.yaml down` |
| See whether it is running | `docker compose -f compose.release.yaml ps` |
| See the log when something is wrong | `docker compose -f compose.release.yaml logs --tail 100 api` |

## Update NestWall

1. Check the [releases page](https://github.com/alisohail/nestwall/releases) for the new version number, for example `0.2.0`.
2. Open `.env` and set `NESTWALL_VERSION=0.2.0`. If you left it as `latest`, you can skip this step.
3. Run:

   ```bash
   docker compose -f compose.release.yaml pull
   docker compose -f compose.release.yaml up -d
   ```

Before you update, back up your data (see the next section). To go back to the old version, set `NESTWALL_VERSION` to the old number and repeat step 3.

## Back up your data

Your family data is in the `database` folder. The easiest backup is to:

1. Stop NestWall with `docker compose -f compose.release.yaml down`.
2. Copy the whole `database` folder to a safe place, such as an external drive or a cloud folder.
3. Start NestWall again with `docker compose -f compose.release.yaml up -d`.

NestWall also makes its own backups inside `database/backups` on a schedule. Keep a copy of `.env` too. Without `DB_KEY`, the backups cannot be opened. For restore steps, see [backup-restore.md](./backup-restore.md).

## NAS and Portainer notes

- **Portainer:** create a new stack, paste the contents of `compose.release.yaml`, and add the values from `.env` in the **Environment variables** section. Use a folder on the NAS as the stack's data location if it asks for one, because the `database` folder has to survive restarts.
- **Synology Container Manager:** create a project from the folder that holds `compose.release.yaml` and `.env`. Start it from the project page.
- Avoid changing the `database` folder while NestWall is running.
- **Port already in use on a NAS:** NAS systems and download or media apps can use common ports such as 8080. If the default `5842` is taken, pick another free port such as `8090` and set `WEB_PORT=8090`, then use `:8090` in `APP_URL` and in the browser address. Check the port first from the NAS terminal with `ss -ltn | grep :8090` (no output means it's free).

## HTTPS and phone notifications

Phone notifications (shown in the phone's notification centre, even when NestWall is closed) need the app to open over `https://`. Browsers do not offer Web Push on plain `http://` addresses, except `localhost`. To turn them on:

1. Put NestWall behind a reverse proxy that has a certificate, for example Caddy, Nginx Proxy Manager, or the NAS's built-in reverse proxy. Forward it to the `web` port (`WEB_PORT`).
2. Set `APP_URL` in `.env` to the `https://` address, then run `docker compose -f compose.release.yaml up -d` again.
3. On the phone, open the app, tap the bell, and allow notifications when asked.

Example Caddyfile (replace the host name and port):

```
nestwall.example.com {
    reverse_proxy 127.0.0.1:5842
}
```

If you use Nginx, turn buffering off for the live updates stream, or new notices will only appear after a delay:

```
location /api/v1/notifications/stream {
    proxy_pass http://127.0.0.1:5842;
    proxy_buffering off;
    proxy_cache off;
}
```

## Problems and fixes

| What you see | What to do |
|---|---|
| The page does not open | Check that `docker compose ... ps` shows `web` as `Up`. Check that the browser uses the same port as `WEB_PORT`. Check the firewall on the computer. |
| `port is already allocated` or `address already in use` when starting | Another app uses `WEB_PORT`. Pick another port (for example `8090`) in `.env`, set `APP_URL` to match, then run `docker compose -f compose.release.yaml up -d` again. To see what uses a port, use `netstat -ano \| findstr :5842` on Windows or `ss -ltn \| grep :5842` on Linux and NAS systems. |
| `api` never says `healthy` | Run `docker compose -f compose.release.yaml logs --tail 100 api`. Most often `DB_KEY` or `SESSION_SECRET` is missing from `.env`. If the log says `unable to open database file` and `database/nestwall.db` is missing, the `database` folder is not writable by uid `100`. Run `sudo chown -R 100:101 database` (see Step 1), then `docker compose -f compose.release.yaml up -d`. |
| `pull` says `unauthorized` or `denied` | The published images must be public on GitHub. Ask the project owner, or run `docker login ghcr.io` with a GitHub account that can read them. |
| Phones cannot open the page | Use the computer's network address (not `localhost`) in `APP_URL` and in the browser. |
| No notifications on the phone (not in the bell) | Phone notifications need the `https://` address (see [HTTPS and phone notifications](#https-and-phone-notifications)). Open the bell once and allow notifications. Check that the family's browser notifications switch is on in settings. |
| The page looks out of date after an update | Close the browser tab and reopen it. If it still looks old, clear the site data for the address and reload. |

If something else goes wrong, copy the output of `docker compose -f compose.release.yaml logs --tail 100` and send it to the project owner. Do not send your `.env` file.
