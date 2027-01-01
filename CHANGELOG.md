# Changelog

All notable changes to Isley are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## Maintainer notes

- Edit the `[Unreleased]` section as part of each dev-branch commit that lands
  a user-visible change. One-liners are fine; the idea is "describe it while
  the context is fresh," not "write perfect prose."
- When cutting a release, run `scripts/cut-release.sh X.Y.Z` on a
  `release/vX.Y.Z` branch. The script renames `[Unreleased]` to
  `[X.Y.Z] - YYYY-MM-DD` and seeds a fresh empty `[Unreleased]` block.
- The GitHub release workflow extracts the matching version's section from
  this file and uses it as the release body. Keep the headings exact.
- Historical releases prior to `0.1.42` are catalogued on GitHub Releases;
  they predate this file and were generated from commit logs.

## [Unreleased]

### Added

### Changed

### Deprecated

### Removed

### Fixed

### Security

## [2.9.0] - 2027-01-01

Two-factor login, a light schedule per zone, flowering type and THC/CBD on
strains, and water and feed reminders you can adjust.

**Before upgrading:**
- **Take a backup.** On first start Isley applies migrations 032, 033 and 034.
  To go back to 2.8.x, restore that backup: an older version won't start on
  the newer schema.
- **Two-factor login, the zone light schedule and counting feedings as
  waterings are off** until you set them up.
- **Changing the password** now asks for the current one.

### Added

- Isley can be installed as an app with a sharp icon on Android, iOS and desktop browsers, and opens in its own window. Browsers offer this only over HTTPS (or on localhost). If you installed it before, remove it and install it again to get the new icon. (#321)
- The Strains page sorts by cycle time, shortest or longest first, from the sort menu or the new table column, and the cards show it. Strains without a cycle time come last. The number is seed to harvest for autoflowers and flowering time for photoperiods, so filter by type to compare like with like. (#213)
- Settings has the number of days after which a plant is due for water or feed (3 and 5 by default). The dashboard and the plant list both use them. A "Needs attention" widget set up earlier keeps its own days: choose "As in Settings" in the widget's settings to follow the shared ones. (#306)
- A setting to count a feeding as a watering, for feeding with liquid: a plant fed yesterday no longer shows as needing water. Off by default. It also applies to the last watering in the API and MCP. (#306)
- A zone can have lights-on and lights-off times and a second leaf temperature offset for the dark, used for VPD while the lights are off. Set them on the zone in Settings, or as `lights_on`, `lights_off` and `leaf_temp_offset_dark_f` in the API. It applies to new VPD readings; recorded ones stay as they are. Adds migration 032, so back up before updating. (#313)
- Optional two-factor login with an authenticator app, under Settings > Two-factor authentication. It comes with ten recovery codes, and `isley reset-2fa` on the server turns it off if you lose both. API keys work as before. Backup archives leave the secret out, and a restore keeps the instance's own two-factor login. Adds migration 033, so back up before updating. (#320)
- Strains have a flowering type: photoperiod, fast-flowering or autoflower. It replaces the autoflower yes/no in the strain form, and existing strains keep what they had. The Strains page and `flowering_type` in the API and MCP filter on it; `autoflower` still works in the API. (#101)
- Strains have THC and CBD content in percent, as a range or a single figure, shown on the strain page and the list. The Strains page filters on both, as do `thc_min`, `thc_max`, `cbd_min` and `cbd_max` in the API and MCP, and the CannaDB import fills them in where the record has them. Adds migration 034, so back up before updating. (#101)

### Changed

- Dependency updates: `golang.org/x/crypto` 0.61.0 (#314),
  `github.com/gin-contrib/sessions` 1.1.5 (#315), `github.com/pb33f/libopenapi`
  0.45.4 (#316), `golang.org/x/image` 0.49.0 (#317) and, in the release
  workflow, `softprops/action-gh-release` 3.1.1 (#323).
- The plant list marks a feeding as due on the 5th day, like the dashboard, instead of the 6th. (#306)
- German translation: addresses the reader as "du" throughout, and uses the words German growers use (Keimung, Wachstum, Auto, Photo, Blütezeit, Testbericht). (#322)
- The plant and strain forms are fully translated, including the search fields, the live preview and the lineage editor. (#322)
- Page titles, the plant and strain lists, the strain page, the calendar, sensor graphs and the VPD settings are translated instead of always English. (#322)

### Fixed

- MCP: tools accept whole numbers written as `3.0` or `1e2` again for ids and
  counts. Since 2.8.1 such a call failed with "cannot unmarshal"; fixed by
  `github.com/modelcontextprotocol/go-sdk` 1.9.1. (#318)
- The language button shows the active language. It could show EN, or the language last picked in that browser, while the page was in another one. (#322)
- Settings: the AC Infinity password, breeder name and edit stream labels were empty in every language. (#322)

### Security

- Change Password asks for the current password, so an open or stolen session is no longer enough to take over the login. The forced change at first login doesn't ask, as you have just typed it.
- Changing the password now also signs other browsers out of the endpoints behind the web pages (settings, backups, deletes). Until now only the pages themselves checked, so an old session could still call them. (#320)

## [2.8.3] - 2026-12-11

A security rebuild with dependency updates: the image and the `isley-linux`
binary are built with Go 1.27.5 on Alpine 3.25, with `golang.org/x/net` 0.64.0
and a newer SQLite driver. No database migrations.

### Security

- Built with Go 1.27.5, which fixes standard-library advisories GO-2026-7037
  and GO-2026-7038 (2.8.2 was built with Go 1.27.4). `go.mod` now requires
  Go 1.27.5 to build from source.
- `golang.org/x/net` 0.64.0 (GO-2026-7051, GO-2026-7052); `golang.org/x/crypto`
  0.60.0 comes with it.
- The image is built on Alpine 3.25, both stages (#310).

### Changed

- SQLite driver `modernc.org/sqlite` 1.64.0: on Go 1.27 rows scan without boxing
  each value, and prepared statements no longer hold a connection's lookaside
  memory. Same SQLite engine; results unchanged. (#307)
- `github.com/pb33f/libopenapi` 0.45.2 (#309).

## [2.8.2] - 2026-12-08

A small fix release: the strain editor's live preview no longer lets a crafted
link run script, and the plant, strain and sensor lists sort names naturally
with blanks last. No database migrations.

### Security

- Strain add/edit pages: the live markdown preview no longer lets a link target
  break out of its `href`. A quote in the target could add attributes such as
  an `onmouseover` handler, and `javascript:` targets could run script; quotes
  are now escaped, `javascript:`, `vbscript:` and `data:` targets become `#`,
  and preview links open with `rel="noopener noreferrer"`. Both pages now share
  one editor script. The saved description, rendered by the server, was not
  affected. (#302)

### Fixed

- The plants, strains and sensors lists sort the same way: names compare runs
  of digits as numbers, so "Plant 2" comes before "Plant 10", and rows with a
  blank value (no zone, no breeder, no harvest weight) sort last in both
  directions instead of first when ascending. (#301)

### Changed

- Internal clean-up with no change in behaviour: service queries share one
  row-scanning helper (#303), and request handlers share the JSON-binding and
  path-id helpers instead of repeating the same parse-and-400 blocks (#304).

## [2.8.1] - 2026-12-03

A small fix release: the plant timeline can back-fill earlier stages again, and
the dashboard stops downloading Video.js until a stream plays. No database
migrations.

### Fixed

- Plant page: the timeline can add earlier stages again. On a plant created in a
  later stage (Veg, say), clicking an earlier stage that has no entry now logs it,
  dated between its neighbours, and a second click edits the date. Clicking did
  nothing since the timeline replaced the status ribbon. (#298)

### Changed

- The dashboard loads Video.js and its stylesheet only when a stream starts
  playing, instead of downloading the player on every page load. Stream cards
  can also be started from the keyboard (Enter or Space). (#299)
- Dependencies: modelcontextprotocol/go-sdk 1.9.0 (#296), libopenapi 0.45.1
  (#297); CI: sigstore/cosign-installer 4.1.4 (#295).

### Removed

- The unused plant status ribbon (script, styles and two translation strings). The
  plant timeline replaced it and nothing has rendered it since. (#298)

## [2.8.0] - 2026-12-01

An activity calendar, a dashboard you can arrange yourself, and watering
detection from soil-moisture probes.

**Before upgrading:**
- **Take a backup.** On first start Isley applies migration 031 (a table for
  detected waterings and a per-plant switch). To go back to 2.7.x, restore
  that backup: an older version won't start on the newer schema.
- **Watering detection is off** until you switch it on in Settings →
  Watering detection. Nothing else changes until you use it.
- **The dashboard looks as before** until you customize it.

### Added

- **Calendar** (#289). The Activities page opens on a month calendar of
  activities, stage changes, plant starts and harvests, with the chosen
  day's entries beside it (List is a click away, and the page remembers
  which you used). The legend hides or shows each kind, and the plant and
  zone filters narrow it. Colours come from the theme.
- **Customizable dashboard.** "Customize dashboard" (at the bottom, for
  logged-in users) lets you add, remove, drag into order (or move with the
  arrow buttons) and size widgets (a quarter to the full page; side by side
  on a wide screen, stacked on a phone), and saves the layout for every
  visitor. "Reset to default" brings back the standard dashboard. Each
  widget's gear sets its look, width, and the zone or sensors it shows.
  Widgets:
  - **Summary**, **Zones** (the standard zone sections, all or one zone) and
    **Calendar** (month, week strip, or the last 7 days).
  - **Plants** (cards, table or compact list) and **Sensors** (tiles, cards
    with a 6 h / 24 h / 7 d history line, or a table; a zone's sensors or
    ones you pick).
  - **Sensor graph** (up to eight sensors, an axis per unit), **Recent
    activity** (the latest 5, 10 or 20 entries), **Needs attention** (plants
    overdue for water or feed at thresholds you choose, harvests due within
    a week) and **Grow progress** (each plant's day in its strain's cycle,
    with the estimated harvest date).
  - **Detected waterings** (below).
- **Watering detection** (Settings → Watering detection). With a
  soil-moisture probe linked to a growing plant, Isley notices the jump a
  watering makes and suggests logging it, unless a watering or feeding is
  already logged within 12 hours. Tuned on real probe data, it found 13 of
  17 logged waterings, typically within 5 minutes of the logged time.
  Probes lying out of the soil, and pushing them back into a pot, don't
  count. Settings shows what the chosen threshold would have suggested over
  the last 30 days, and each plant with a probe has its own on/off switch.
  - Suggestions show on the dashboard (a banner while any are waiting, or
    the widget), at the top of the Activities page and on the plant's page,
    as dashed markers on the calendars, and as a count on the Activity Log
    menu item. Plants watered together form one group: **Accept all** logs a
    watering on each at the detected time; **Review…** lets you untick
    plants, log it as a feed or another type with its measurements, and
    change the time or note; **Dismiss** sets it aside.
  - API v1: `GET /suggestions`, `POST /suggestions/accept` and `POST
    /suggestions/dismiss`; `GET /instance` reports
    `features.watering_detection`. The API guide has a recipe.
  - MCP: `list_watering_suggestions`, `accept_watering_suggestions` and
    `dismiss_watering_suggestions`; `get_overview` says how many are waiting.

### Changed

- The Activities page opens on the calendar; the activity log is the List
  view.
- `GET /sensors/sparklines` serves short sensor histories for the
  dashboard's sparklines and graphs.

### Deprecated

### Removed

### Fixed

- Clicking an entry in the activity log opens its edit dialog again, and the
  dialog keeps the measurements recorded with the activity.

### Security

## [2.7.2] - 2026-12-01

### Added

### Changed

- Front-end cleanup: one shared `esc()` and `debounce()` in `isley-util.js`
  (#290), one cards/table layout switch for the plants and strains lists
  (#291), and the unused `formatDateTimeLocal` wrappers removed (#292).
- CI runs the front-end checks: every script in `web/static/js` is
  syntax-checked and the `node:test` suite in `tests/js/` runs on GitHub and
  GitLab (#281).
- Pull requests now go to `dev` instead of `main`; see CONTRIBUTING.md.
- Dependencies: modernc.org/sqlite 1.63.0 (#284), libopenapi-validator 0.16.5
  (#285), libopenapi 0.44.0 (#286).

### Deprecated

### Removed

### Fixed

- Camera stream names containing `&` no longer show as `&amp;` in the image's
  alt text.
- Names containing an apostrophe or a quotation mark (a sensor called
  `Bob's tent`, say) no longer break the sensor, plant and strain lists:
  `esc()` now escapes quotes, so its output is safe inside HTML attributes.
- Autocomplete dropdowns no longer corrupt an option when the typed text matches
  part of an HTML entity, for example `amp` against `A&B Genetics`. (#290)

### Security

## [2.7.1] - 2026-11-20

### Added

### Changed

### Deprecated

### Removed

### Fixed

- Settings → Appearance: changing the default theme no longer reloads the
  page onto the Settings tab; it comes back to Appearance (#279, #280).

### Security

## [2.7.0] - 2026-11-19

### Added

- Themes. Settings → Appearance sets the instance's default theme, and the
  theme menu in the header lets each browser pick its own theme and
  light, dark or match-the-system mode. Five themes: Classic (the existing
  look), Walnut (a warm copper-on-walnut palette, dark only), Clarity (high
  contrast, colour-blind-safe stage colours, larger type), Blacklight (dark
  only) and Sherbet. A theme is one stylesheet
  in `web/static/css/themes/`, and can bring its own page background, type
  size and logo.
- A new logo for each theme, replacing the stock leaf: a fan leaf (Classic), a
  leaf growing from a notebook on a copper-on-walnut tile (Walnut), a leaf in a
  water drop (Clarity), a neon leaf (Blacklight) and a sprout (Sherbet).
  `docs/brand/` records how they were made.
- Theme packages. Settings → Appearance can add a theme from a package (a
  zip with a `theme.json` and an optional logo) and remove it again, and
  every theme, built-in ones included, downloads as a package to start a
  new one from. A package holds token values only; Isley checks them and
  writes the stylesheet, so a package cannot carry styles or scripts.
  Installed themes live in `uploads/themes/` and travel with a backup that
  includes images. The format is in `docs/themes.md`.
- A theme editor. Customize on any theme (Edit on an installed one, or
  Create a theme) opens every token with a colour picker, slider or text
  field beside a live preview, with the contrast check running as you
  change things. Customizing a built-in theme makes a new theme; a logo
  can be replaced there too. It saves through the same checks as an
  uploaded package.
- A theme token reference, linked from Settings → Appearance: every token
  a theme can set, what it paints and accepts, and its value in the theme
  on screen, with the contrast of each text-on-surface pair.
- Contrast check for installed themes. Text colours a package sets are
  measured against their surfaces; pairs under 4.5:1 are reported when the
  theme is added and listed under it in Settings. A theme is never refused
  for contrast.
- Harvest weights can be shown and entered in grams or ounces. A new
  **Weight Unit** setting picks the unit the plant forms and lists start
  with, and clicking any displayed weight flips it between the two. Weights
  are still stored in grams, so nothing changes until you change the
  setting. (#274, thanks @platentgrows)
- The breeder list in Settings → Customization scrolls inside its card and has a
  search box, so a long list no longer pushes the rest of the page down.
  The edit-breeder dialog has its title back. (#273, thanks @platentgrows)
- Sensor graphs take their colours from the theme and repaint when it changes.
- The header's links have labels: beside the icons on wide screens, and in a
  menu that opens from a button on tablets and phones.
- On phones the list pages fold their filters behind a Filters button that
  shows how many are set.
- The activity log shows 50 activities per page, and on phones and tablets
  shows each activity as a block instead of a six-column table. The server
  does the paging, searching, filtering and sorting, so the page no longer
  downloads the whole log; its exports follow the same search and sort.
- A favicon that matches no one theme: a green leaf on a dark tile, as an SVG.

### Changed

- Every colour, corner radius and font now comes from the tokens in
  `web/static/css/tokens.css`, including Bootstrap's buttons, forms and tabs.
  In dark mode, primary buttons use the same blue as the navigation, headings
  use the accent blue and form inputs are slightly lighter.
- Small controls are larger on touch screens, and every layout changes at the
  same four screen widths.
- Page scripts moved out of the HTML templates into `web/static/js/`, so
  browsers cache them; the settings page's script is split by tab.
- Stylesheets are split by area (`base.css`, `lists.css`, `plant.css`, ...)
  in place of one `isley.css`.
- Settings tabs and headings use the icon font instead of emoji, and the log
  viewer follows the theme instead of always being dark.
- Pages are rendered in the instance's theme by the server, so a light-mode
  browser no longer shows a dark page first.
- Dependencies: libopenapi 0.42.5 (#276), golang.org/x/image 0.48.0 (#277).

### Deprecated

### Removed

- The logo image upload in Settings → Appearance, and the watermark logo
  option in the plant photo decorator that used those uploads. A theme
  carries its own logo now. Files already in `uploads/logos/` are left
  where they are; nothing reads them.

### Fixed

- Pages broke (empty plants list, activity log and graphs) on an instance with
  no time zone chosen in Settings whose server zone came from `TZ` or
  `/etc/localtime`: the page was told the zone was called "Local". It is now
  told the zone's real name, and falls back to the browser's zone if it still
  cannot use it.
- The Backup tab showed raw `<strong>` and `&amp;` in its warning and
  drag-and-drop hints; the Logs tab label is translated.
- `<html lang>` follows the selected language instead of always saying `en`.
- Text and hover colours that used undefined CSS variables on the plant page,
  sensor tiles and lineage tree.
- Error messages in the add-plant, add-strain, edit-strain, edit-plant,
  activity, measurement and link-sensor dialogs showed raw template text
  (`{{ .lcl... }}`) instead of the translated message.
- The start date on the add-plant page and dialog now defaults to the current
  time; the script that set it was blocked by the content security policy.

### Security

## [2.6.1] - 2026-11-17

### Added

### Changed

### Deprecated

### Removed

### Fixed

### Security

- Built with Go 1.27.4, which fixes a crash in Go's HTTP server when a request
  body goes over its size limit while the response is being written
  (CVE-2026-97054). Isley sets such limits on image uploads, sensor ingest
  and the API.
- `golang.org/x/crypto` updated to 0.59.0.

## [2.6.0] - 2026-11-12

A versioned REST API and an MCP server for AI assistants, times stored in
UTC, and a long list of fixes, several of them to backups and sensor graphs.

**Before upgrading:**
- **Take a backup.** On first start Isley converts stored times to UTC, once
  and one way (#141), and applies migrations 024–030. To go back to 2.5.x,
  restore that backup: an older version won't start on the newer schema.
- **Existing API keys become admin keys**, so current integrations keep
  working. Narrow them in Settings → API.
- **Day counts change slightly:** the first day of flower is now day 1, and
  "days since watered/fed" counts calendar days.

### Added

- **API v1** at `/api/v1`, with a guide at `/api/v1/docs` and an OpenAPI 3.1
  description at `/api/v1/openapi.yaml`. It covers plants (with status
  history, sensors and server-worked day counts), activities and
  measurements, images, strains, breeders and lineage, zones, sensors and
  their history (raw or bucketed), streams, smoke reports, and the lookups
  needed to create things. Lists are paged, errors share one shape, and
  POSTs take an `Idempotency-Key` so a retry doesn't log the watering twice.
- **Scoped API keys:** read, write or admin, plus a separate permission to
  push sensor readings. New keys default to read only. API v1 writes are
  logged with the key's name.
- **An MCP server** at `/mcp`, off until enabled in Settings → API. A read
  key gets tools to look at plants, strains, zones and summarised sensor
  history; a write key can also start plants, log activities and
  measurements, change status, adjust seed counts and link sensors. No
  delete tools. The README shows how to connect Claude Code and Claude
  Desktop.
- **Feminized/regular strains:** a filter, sort options, a column and badges
  on the strains list, the field on the strain page and forms, and in API
  v1. Existing strains default to feminized. (#271, thanks @platentgrows)
- `scripts/smoke-api.sh`, a read-only check of an instance's API and MCP
  server.

### Changed

- **Times are stored in UTC (#141).** Pages and the API show the same times
  as before, but the server's own time zone (`TZ`) no longer shifts
  anything, and pages show and fill in times in the instance's zone from
  Settings, not the browser's. Restoring an older backup converts it the
  same way.
- Plant day counts agree everywhere: the start day is Day 1, days in flower
  count the same way, "days since watered/fed" counts calendar days, and the
  plant timeline shows whole days per stage. A plant's start is a calendar
  day.
- Sensors linked to a plant live in their own table (migration 025); links
  to sensors that no longer exist are dropped.
- Duplicate breeders (names differing only in case or spaces) are merged on
  upgrade, and breeder names are unique from then on (migration 027).
- Sensor graphs place their gridlines in the instance's zone, and short
  ranges get labels every few minutes.
- Backups include the hourly sensor summary, so a restore keeps graph
  history older than the sensor retention period, and record the real
  Isley version.
- API keys are checked once a minute rather than on every request, so
  scripts making many calls stay fast; revoking or changing a key still
  takes effect at once.
- Static files are linked by a hash of their content, so browsers pick up a
  new version straight after an upgrade.
- Stricter handling throughout: editing or deleting something that doesn't
  exist answers 404 instead of reporting success; multi-image uploads and
  CannaDB imports are all or nothing; a strain with plants can't be
  deleted, and no strain can be its own ancestor; deleting a plant or image
  removes its files.
- Go module bumps: modernc.org/sqlite 1.62.0, excelize 2.11.1 (a tagged
  release again), gin-contrib/sessions 1.1.4; cosign-installer 4.1.3.

### Fixed

- **Sensor graphs over a day showed wrong values:** the hourly summary held
  a few minutes' average instead of the hour's. Migration 028 recomputes
  every hour that still has its readings.
- **Backups couldn't be restored on Postgres** when a zone had VPD sensors
  chosen.
- **Restoring a large backup took hours** on Postgres and far longer on
  SQLite, the time growing with the square of the readings. A backup with
  4.6 million readings now restores in about a minute on Postgres. SQLite's
  rolling average no longer reads a sensor's whole history for each new
  reading (migration 029).
- Sensor retention on SQLite, and backups limited to the last N days,
  compared local time with UTC readings and cut off hours early or late.
- A zone's VPD kept being recorded from a sensor that had stopped
  reporting.
- Sensors not in a zone were missing from the sensors page.
- Adding or editing a camera stream failed with "invalid payload".
- Turning off API ingest didn't survive a restart.
- In guest mode the activity log failed to load.
- The "log an activity on several plants" button on a strain's page opened
  with nothing to pick.
- "Estimated Harvest Date 0001-01-01" for an autoflower with no cycle time.
- The photo overlay counted Day 0 and Week 0 for the start day.
- A failed restore now explains itself in your language and names the
  table it stopped on.
- Saving Settings writes every setting in one go and reloads once.

### Security

- An uploaded image is stored with the extension of its actual type, so a
  picture named `.html` can't be served as a web page.
- The CSRF check covers PATCH requests too.
- The web UI's own endpoints (settings, deletes, backups, restore) need an
  admin key, and sensor ingest needs the ingest permission.

## [2.5.4] - 2026-11-09

### Added

### Changed

- The plants, strains, sensors and activities lists share one set of search,
  filter, result-count and clear-filters helpers (`list-utils.js`) instead of
  four copies. No change in behaviour. (#263, thanks @platentgrows)
- Dependencies: go-i18n 2.7.0 (#260), modernc.org/sqlite 1.61.1 (#261),
  gin-contrib/sessions 1.1.3 (#262).

### Deprecated

### Removed

### Fixed

- Saving a measurement or activity with an earlier date picked on a phone
  failed with "Failed to add measurement". Date pickers leave out the seconds
  (`2026-11-06T18:30`), and the server rejected that format. (#264, #265,
  thanks @dermorz)
- Plant pages no longer get a 500 from `/listLogos` on installs that have never
  uploaded a watermark logo. An empty logos folder no longer breaks the
  decorate-image dialog either.

### Security

## [2.5.3] - 2026-10-25

### Added

- Integration test that round-trips the activity-log xlsx export through excelize,
  so a broken workbook fails CI rather than just a wrong status code.

### Changed

- Dependencies: excelize bumped from v2.11.0 to the v2.11.1 pre-release
  (master @ 2026-10-20), clearing all 15 open Dependabot security alerts. None of
  them were reachable in Isley, which only writes workbooks and never parses
  uploaded ones, but the pinned version carried every one of them. Also
  gin-contrib/sessions 1.1.2 (#256), golang.org/x/crypto 0.58.0 (#257) and
  golang-migrate 4.20.1 (#258).

### Deprecated

### Removed

### Fixed

### Security

## [2.5.2] - 2026-10-25

### Added

### Changed

- Go toolchain pinned to 1.27.3 in go.mod, the GitHub and GitLab test jobs
  and the Docker builder (was 1.25.8 / 1.27.2). Newer dependency releases
  require Go 1.26+. (#253)
- Static assets (`/static`, `/fonts`) now send `Cache-Control`, `ETag` and
  `Last-Modified`, so browsers and CDNs cache them instead of refetching every
  script and stylesheet on each page load. (#251)
- Dependencies: logrus 1.10.2 (#250), testify 1.12.1 (#246), x/text 0.43.0
  (#247), x/image 0.47.0 (#249), modernc.org/sqlite 1.61.0 (#248).
- Dependabot now opens its PRs against `dev` to match the release flow. (#254)

### Deprecated

### Removed

- Two redundant `sensor_data` indexes (`idx_sensor_data_sensor_id`, covered by
  the composite index, and `idx_sensor_data_hourly_bucket`, a duplicate of the
  rollup table's primary key) are dropped by migration 023. (#252)

### Fixed

- Dashboard, plant page and overlay no longer slow down as sensors stop
  reporting. The "latest reading per sensor" lookup scanned past every newer
  row from other sensors; on an instance with ten idle sensors and 4.6M
  readings the dashboard's sensor call took 1.8s and now takes ~2ms. (#251)

### Security

## [2.5.1] - 2026-10-18

### Changed

- Docker builder image bumped to golang 1.27.2. (#242)

### Fixed

- Plant age (Day / Week) now matches between the plants list, dashboard, overlay
  and plant page. Day 1 is the calendar date the plant was started, and the count
  changes at midnight. Postgres and SQLite previously disagreed, and the plant
  page could shift the start date on hosts not running in UTC. (#243, thanks
  @platentgrows)

## [2.5.0] - 2026-10-14

### Added
- New sort options on the plants, strains and sensors pages: Z–A variants,
  Zone, Status and harvest weight (plants), Breeder Z–A (strains), Device,
  Unit and Visibility (sensors). (#240, thanks @platentgrows)
- Sensor ingest accepts a JSON array of up to 60 readings per request. The
  batch is validated as a whole, stored in one transaction, and each reading
  counts toward the 60/min ingest rate limit. (#239, thanks @Rambomst)
- Ingest `429` responses include a `Retry-After` header. (#239)
- The zone leaf temperature offset can be entered in °C or °F (still stored
  in °F). (#239)
- Ingest accepts `celsius` and `fahrenheit` (any case) as temperature units
  and stores them as `°C` and `°F`. (#239)
- Smoke reports: record one or more tasting notes per harvested plant, with an
  overall 1–5 rating, a free-text description, an auto-computed cure duration
  and scores on user-configurable criteria (Settings › Customization). Strain
  pages show the average across harvests, using each plant's most recent report.
  (#228, thanks @CrazyGrower)
- Development data seeder: `go run ./cmd/seed` fills an empty database with
  generated breeders, strains, plants, activity history and sensor readings.
  (#238, thanks @platentgrows)

### Changed
- Confirmation dialogs are standardised app-wide (consistent titles, button
  labels and cancel/escape handling), with a `confirmDelete()` helper for
  destructive actions. Missing translation keys referenced from JavaScript and
  templates were added in all four locales, and a test now keeps the locales in
  sync. The Settings page keeps its active tab and scroll position across
  reloads, and breeders delete in place. (#237, thanks @platentgrows)
- Go module and Docker builder image bumps: x/image 0.45.0, x/text 0.41.0,
  x/crypto 0.55.0, testify 1.12.0, modernc.org/sqlite 1.56.0, golang 1.27.1.

### Deprecated

### Removed

### Fixed
- Column-header sorting and the "Sort by" dropdown now stay in sync on the
  plants, strains, sensors and activities pages via a shared helper. (#240)
- Ingest no longer rejects a reading of exactly `0`. (#239)
- VPD treated a temperature sensor with a lower-case `celsius` unit as
  Fahrenheit. (#239)
- A rejected ingest request no longer consumes rate-limit quota, so an
  oversized batch cannot lock an API key out for the rest of the minute.

### Security

## [2.4.0] - 2026-08-07

### Added

### Changed
- Front-end libraries (Bootstrap, Font Awesome, Video.js, Chart.js with the
  date-fns adapter and zoom plugin, and exif-js) are now bundled and served
  from `/static/vendor/` instead of the jsDelivr CDN. Font Awesome now uses
  the CSS + local webfont build rather than the JS/SVG loader.

### Deprecated

### Removed

### Fixed
- UI styles and icons no longer break when the instance has no internet
  connection; all CSS, JavaScript, and fonts are served locally rather than
  from a CDN (#219).

### Security
- Tightened the Content-Security-Policy to remove the external CDN and Google
  Fonts origins (`cdn.jsdelivr.net`, `cdnjs.cloudflare.com`,
  `fonts.googleapis.com`, `fonts.gstatic.com`) from `script-src`,
  `style-src`, `font-src`, and `connect-src`. The app now loads only
  same-origin assets.

## [2.3.0] - 2026-06-23

### Added
- EcoWitt `ch_ec` support: WH52 soil sensor reporting soil moisture, soil
  temperature, and electrical conductivity (converted to mS/cm), registered
  per channel.

### Changed

### Deprecated

### Removed

### Fixed
- Deleting a sensor that had hourly-rollup data failed with "Failed to delete
  sensor". `DeleteSensorByID` now purges `sensor_data_hourly` and
  `rolling_averages` rows alongside `sensor_data` within a single transaction,
  so the foreign key on `sensor_data_hourly` no longer blocks the delete
  (#206).

### Security

## [2.2.0] - 2026-06-18

### Added
- CannaDB strain import. When enabled under Settings → "CannaDB Strain Import",
  the strain library gains an "Import from CannaDB" button that searches the
  public CannaDB database (cannadb.org) by name and one-click imports a chosen
  strain — name, breeder, indica/sativa lean, autoflower, descriptions, cycle
  time, source URL and parent lineage — into the local library. Records are
  keyed on the CannaDB AT-URI so re-importing updates in place instead of
  duplicating, and imported strains show a "View on CannaDB" link to the full
  record (THC/CBD, yield, terpenes, effects and other fields Isley doesn't
  store locally). The integration is read-only, unauthenticated, and honors
  CannaDB's rate limits with backoff. Disabled by default. An optional API-URL
  override is available for self-hosted CannaDB endpoints.
- Per-zone derived Vapor Pressure Deficit (VPD). When a zone is configured with
  a leaf-temp offset (°F) plus temperature and humidity source sensors, Isley
  computes canopy VPD each poll cycle (Tetens formula) and stores it as a
  regular `derived` sensor reading, so it both displays on the plant page and
  graphs over time. The plant-page VPD chip is colored by the plant's current
  growth stage's ideal range — green (in range), blue + up-arrow (too low),
  red + down-arrow (too high). New per-stage ideal-range editor under
  Settings > Customization (seeded Seedling 0.4–0.8, Veg 0.8–1.2,
  Flower 1.2–1.5 kPa) and new per-zone VPD inputs in the zone edit modal.
  Adds migration 019. (PR #187, contributed by @evelinwa)

### Changed
- CI/build dependency bumps:
  - `actions/checkout` 4 → 6
  - `actions/setup-go` 5 → 6
  - `actions/github-script` 7 → 9
  - `docker/setup-buildx-action` 3 → 4
  - `crazy-max/ghaction-import-gpg` 6 → 7
  - Docker runtime base `alpine` 3.23 → 3.24

### Deprecated

### Removed

### Fixed
- The activity log's empty-state message now centers correctly, matching the
  plants/strains/sensors empty states (the `.activities-empty` block was
  missing the flex centering rules). (PR #185, contributed by @ababoude)
- Completed the French (`fr`) translations for the activity log / notebook /
  export strings (issue #148), which were still placeholder `NEEDS_TRANSLATION`
  values. (PR #184, contributed by @ababoude)

### Security
- Bump golang.org/x/crypto to 0.53.0
- Bump golang.org/x/text to 0.38.0
- Bump golang.org/x/image to 0.42.0
- Bump modernc.org/sqlite to 1.52.0

## [2.1.0] - 2026-06-06

### Added
- EcoWitt sensor support now covers `ch_aisle` (WH31/WN31 multi-channel
  temperature & humidity) and `common_list` outdoor weather-station sensors
  (WH32/WN32, WS80, WH65, WS90 — outdoor T&H, wind, rain, UV, barometric
  pressure, light). These keys appeared in the gateway's `/get_livedata_info`
  response but were previously dropped on scan, so users running outdoor or
  greenhouse stations saw nothing register. Includes defensive handling for
  mixed hex/decimal sensor-ID formats across firmware versions and for
  embedded-unit / dash-placeholder values. (PR #176, contributed by
  @evelinwa)
- The Plants view auto-switches to the Harvested tab on initial load when the
  Living tab is empty — handy after wrapping up a run and inventorying
  harvested plants only. (PR #170, contributed by @anon11215)

### Changed
- The add/edit strain forms now surface the server's validation message in the
  failure toast instead of a generic "update failed" / "Failed to add strain",
  so the offending field is actionable.
- Removed an inconsistent `html.EscapeString` on the `description` field
  returned by `/strains/in-stock` and `/strains/out-of-stock`. The list pages
  don't render the description, but the pre-escape would have seeded a
  double-escape spiral for any consumer that round-tripped the value back
  through a save.
- GitHub Actions release pipeline bumps:
  - `actions/upload-artifact` 4 → 7
  - `sigstore/cosign-installer` 3.5.0 → 4.1.1
  - `softprops/action-gh-release` 2 → 3
  - `docker/setup-qemu-action` 3 → 4
  - `docker/build-push-action` 6 → 7

### Deprecated

### Removed

### Fixed
- #146 (strain regression): v0.2.0's new strain URL validation rejected
  pre-existing URLs stored without an `http(s)://` scheme (common before
  validation existed). Because the edit modal sends the saved URL back
  verbatim, editing **any** field of such a strain — and adding a strain with
  a schemeless URL — failed with a generic `update_error` /
  `Failed to add strain` toast. Schemeless URLs are now normalized
  (`https://` prepended) on add/update and persisted clean; dangerous schemes
  (`javascript:`, `ftp://`, …) are still rejected. The `description` /
  `short_desc` length caps were also relaxed so legacy long free text no
  longer blocks updates.
- `UpdateStrainHandler` now refreshes the in-memory strain cache after a
  successful update — it regressed in the v0.2.0 ConfigStore refactor and the
  UI showed stale strain data until the next restart.
- Follow-up to #146 (strain debugging): the dedicated edit page at
  `/strain/:id/edit` was still showing a generic "Update failed" toast even
  after the previous round of validation work, because `strain-edit.js` was
  missed when `strain-add.js` and the (unused) edit modal were updated to
  parse the server's JSON `error` body. The live editor now surfaces the
  actual validation message the same way.

### Security
- Bump golang Docker base to 1.26.4-alpine3.23
- Bump golang.org/x/crypto to 0.52.0
- Bump golang.org/x/text to 0.37.0
- Bump golang.org/x/image to 0.41.0
- Bump github.com/quic-go/quic-go to 0.59.1
- Bump modernc.org/sqlite to 1.50.1

## [0.2.0] - 2026-04-29

### Added
- Fixed an ordering bug when uploading multiple plant images at once
  where descriptions and dates could be paired with the wrong image. (PR #157)
- The plant detail page now has prev/next arrows in the hero and responds to ArrowLeft / ArrowRight keyboard navigation, cycling within the plant's current top-level state (Living / Harvested / Dead). (PR #158)
- Activities can now be flagged as "watering" and/or "feeding". The built-in "Water" and "Feed" activities are migrated to set the matching flag, and the dashboard "days since last watering / feeding" calculations now use the flags rather than hardcoded names — so renaming or translating the built-in activities no longer breaks tracking. (PR #160)
- Activities can now be linked to metrics. When an activity type has linked metrics, the relevant measurement fields appear on the activity-entry form (single-plant, multi-plant, and edit modals), so values like fertilizer amount or pH can be captured alongside the activity rather than buried in the notes. Required vs. optional metrics are configurable per activity in Settings, and recorded measurements stay linked to the activity that produced them. (PR #161)
- Extensive Testing overhaul, dramatically improved test coverage
- New `ISLEY_SECURE_COOKIES` documented in the README env-var table — set to `true` when fronting Isley with a TLS reverse proxy.
- `dependabot.yml` now also tracks `docker` and `github-actions` ecosystems so base-image and action bumps surface as PRs instead of stale pins.
- New `ISLEY_HSTS_MAX_AGE`, `ISLEY_HSTS_INCLUDE_SUBDOMAINS`, and `ISLEY_HSTS_PRELOAD` environment variables documented in the README — opt-in `Strict-Transport-Security` for HTTPS-only deployments.
- `strain_lineage` now travels through the SQLite→PostgreSQL bootstrap migration tool (`model/sqlite_to_postgres.go`), so users migrating an existing SQLite install with lineage data no longer silently lose it on the Postgres side.

### Changed
- The activities page now matches the look and feel of the plants, strains, and sensors pages: in-page search, filter dropdowns, sortable column headers, and a result count, with no full-page reload between filter changes. CSV and XLSX export honor the active filters. Behind the scenes, the `/activities/list` JSON endpoint now accepts a larger `page_size` so the page can render the full activity log client-side. Shared CSS for the controls bar and table styling across the four list views was deduplicated. (PR #159)
- `/health` now pings the database with a 2-second timeout and returns 503 when the DB is unreachable, so the Dockerfile HEALTHCHECK no longer reports a container with an offline backend as healthy.
- The shipped `docker-compose.{sqlite,postgres,migration}.yml` files now resolve the Isley image as `dwot/isley:${ISLEY_VERSION:-latest}` so deployments can pin a specific release without editing the compose file.
- `ISLEY_DB_SSLMODE` README description corrected to show the actual `disable` default and the recommended values for TLS-enforcing Postgres hosts.
- AC Infinity / EcoWitt scan handlers now surface upstream network and parsing failures as `502 Bad Gateway` (with localized error keys) instead of silently returning `200 OK`.
- The `/api/overlay` endpoint now shares the ingest rate limiter (60 req/min/key) so an unauthenticated misconfiguration can no longer hammer it unbounded.
- Bumped Linux release-binary Go toolchain in `.github/workflows/release.yml` from `1.25.0` to `1.25.8`, matching the test jobs.
- GitLab CI `sign-dev` and `publish_dev_to_github` jobs upgraded from `alpine:3.20` to `alpine:3.23` to match the Dockerfile runtime base.
- All activity write paths (create, edit, delete, multi-plant create) now run inside database transactions. Partial failures no longer leave the activity log in a half-written state, and multi-plant creates pay one WAL fsync instead of N on SQLite.
- AC Infinity / EcoWitt scan handlers now route their sensor registration through the locked `findOrCreateSensor` helper, eliminating an unprotected SELECT-then-INSERT path that could create duplicate rows under concurrent scans.

### Deprecated

### Removed
- Removed the per-service `healthcheck:` blocks from the shipped
  `docker-compose.*.yml` files for the `isley` service. Compose-level
  healthchecks fully override the Dockerfile `HEALTHCHECK`, so the
  hardcoded `localhost:8080` probe ignored `ISLEY_PORT` even after the
  v0.1.42 Dockerfile fix. The Dockerfile healthcheck (which honors
  `${ISLEY_PORT:-8080}`) is now the single source of truth.
- Deleted the unused `jsonify` template helper (returned unescaped JSON; previous audits flagged it as a footgun) and the duplicate `formatDateISO` template func — `formatDate` already produced an identical ISO date.
- Removed two redundant placeholder/args slice loops in `getPlantsByStatus` whose results were immediately discarded by a re-declaration on the next line.
- Dropped the unused `ISLEY_MIGRATE_SQLITE` line from `docker-compose.migration.yml` — the variable was never read by Go code (the migration scan uses `ISLEY_DB_FILE`).

### Fixed
- Reopened #146: shipped Compose files were overriding the Dockerfile
  healthcheck and pinning the probe to port 8080. Users who changed
  `ISLEY_PORT` saw the container marked unhealthy. Resolved by removing
  the redundant Compose healthcheck blocks; existing deployments may
  need to `docker compose up -d --force-recreate` (or edit their local
  compose file) to pick up the new behavior.
- Sensor ingest endpoint no longer creates duplicate sensor rows under concurrent ingest of the same (source, device, type). Existing duplicates are merged on upgrade.

### Security
- Plant image uploads are now bounded with `http.MaxBytesReader` (250 MB per request, 50 MB per file) and rejected with `413 Request Entity Too Large` when exceeded — previously, files above the in-memory threshold spilled to disk unbounded.
- `LinkSensorsToPlant` now verifies every supplied sensor ID exists before persisting the JSON column, rejecting dangling references with `400` instead of silently storing them.
- Strain create/update endpoints now length-validate `name`, `description`, `short_desc`, and `new_breeder`, and reject `url` values that are not http/https — closes a long-standing input-validation gap on the strain form.
- Plant activity, measurement, and status edit endpoints now cap `note` at `MaxNotesLength` (5000) and reject malformed `date` values via the new `utils.ValidateDate` helper.
- Rate-limit logs no longer record raw `X-API-KEY` values; offending callers are now identified by a non-reversible 12-char SHA-256 prefix, preserving correlation while removing the credential from logs.
- `app.NewEngine` now requires `SessionSecret` to be at least 32 bytes (was: any non-empty length), preventing weak session keys.
- Trusted-proxy list now includes the IPv6 unique-local block (`fc00::/7`), so deployments that front Isley with an IPv6 reverse proxy see accurate `c.ClientIP()` values for rate limiting and audit logs.
- CSP-nonce generation now aborts the request with `500 Internal Server Error` on `crypto/rand.Read` failure instead of serving a page with a predictable empty nonce.
- Bumped bcrypt cost from 10 to 12 for password and API-key hashing. New env var `ISLEY_BCRYPT_COST` lets test suites lower the cost without weakening production defaults.
- Bounded watcher and scan response bodies with `io.LimitReader` (4 MiB cap) so a slow-drip server (notably user-supplied EcoWitt LAN addresses) cannot stream unbounded payloads inside the request timeout.
- Capped the `sensor_data_hourly` rollup queries with the same `MaxRawDataRows` limit the raw-data branches already used (defensive only).

## [0.1.42] - 2026-04-25

### Added
- Added #148 Activities list full view and export.  Activity log is now a top level item with searching / filtering /
export.  Additionally the plant details page includes an expandable "Notebook" view with activity details displayed.

### Changed
- Rebuilt the CI/CD pipeline around a CHANGELOG-driven release ceremony.
  Release notes now come from the curated `CHANGELOG.md` section matching
  `VERSION` rather than from parsed commit messages, which were structurally
  lossy after the GitLab → GitHub squash sync.
- GitHub workflow adds OCI image labels (revision, source, version, created)
  so published Docker Hub images are traceable back to the commit that built
  them.
- GitLab → GitHub squash-sync commit message now embeds the originating
  GitLab short SHA for cross-registry traceability.
- Tightened `VERSION` discipline: release workflow rejects a push to `main`
  if the tag already exists or the version string isn't strict SemVer.

### Deprecated

### Removed

### Fixed
- Fixed #146 Healthcheck didn't respect ISLEY_PORT

### Security
Bump golang to 1.25.9 for security updates
Bump modernc.org/sqlite to 1.49.1
Bump golang.org/x/text to 0.36.0
Bump golang.org/x/image to 0.39.0
Bump golang.org/x/crypto to 0.50.0

## 0.1.41b and earlier

Prior releases are recorded on
[GitHub Releases](https://github.com/dwot/isley/releases). Beginning with
`0.1.42` all user-visible changes are tracked here.
