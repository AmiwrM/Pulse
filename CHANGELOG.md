# Changelog

## 1.11.1

- Complete the English translations for first-run setup, sign-in and
  password errors, confirmation dialogs, follow-up messages, and remaining
  API errors.
- Clean up Persian and English UI copy, remove duplicate and unreachable
  translation rules, and tighten the README and changelog.
- Bump the service worker cache version so installed PWAs pick up the new
  assets.

## 1.11.0

- Embed the standard Vazirmatn variable font, use Latin digits in both
  languages, and correct English byte units and relative times.
- Require the one-time setup code in `pulse.db.setup-token` for first-run
  setup; the installer reads it automatically. Existing administrators must
  sign in again on upgrade.
- Revoke sessions on logout and password change. Read forwarded headers only
  from loopback or `PULSE_TRUSTED_PROXIES`.
- Leave private monitor options and credential-bearing URLs out of exports,
  outbound events, and request errors. Do not forward headers or credentials
  across origins on redirects, and record only the sanitized final URL.
  Custom Xray executables require `PULSE_XRAY_BIN` so the panel cannot launch
  an arbitrary path from settings.
- Verify official release downloads, harden update file handling, and update
  Go dependencies.
- Fix bulk Xray update timing, stale command results, duplicate alerts,
  Telegram titles, resource alert status, and form draft restoration.

## 1.10.0

- Server cards now keep a stable creation order; online/offline updates never
  reshuffle the list.
- Added multi-select bulk commands for servers: restart, agent update and
  Xray core update, with per-server results and audit logging.
- Added manual Xray core updates for the panel (through the root path-unit
  helper or Docker root mode) and for agents over the live command channel.
  Updates download the official XTLS release, verify its `.dgst` SHA256
  digest, validate the binary and atomically replace only
  `/usr/local/lib/pulse/xray`. System Xray and VPN services are never touched.
- Added `pulse xray update` to the CLI.
- Installers and Docker now verify the Xray release SHA256 digest before
  installing Xray.
- Added time-based manual data cleanup in Settings → System with row counts,
  category selection and confirmation. It can purge app logs, notification
  history, audit history, check history, agent metrics, daily summary and closed
  incidents while preserving settings, monitors, agents, rules and active
  incidents.
- Notifications now support a server-side language (`fa`/`en`), separate
  templates for Telegram, Web Push and webhook (falling back to the global
  template), richer placeholders (`{link}`, `{channel}`, `{severity}`,
  `{date}`, `{count}`, `{trigger}`), and HTML-safe Telegram message splitting.
- Test notifications and stored notification details follow the selected
  notification language.

## 1.9.0

- Virtualizor traffic thresholds can use either used percentage or remaining
  GB, with separate warning and critical values.
- Settings tabs are centered and restyled; the desktop sidebar can collapse to
  an icon rail and remembers its state.
- Unified the agent CLI on `pulse-a` in the UI, installer output and docs.
  `pulse-agent` remains as a compatibility alias.
- Agent public-IP detection now prefers valid IPv4 addresses, and REST reports
  keep the agent-reported IP instead of replacing it with the connection peer.
  The UI labels public and peer IPs separately.
- Dashboard server rows and server cards show the server IP and its
  country/city instead of the OS.
- Settings → System can change the panel listen port. A root path unit applies
  the request safely, updates Caddy when applicable, and the page explains
  `--behind-proxy`.
- Regenerated rounded PNG icons and busted favicon caches.

## 1.8.1

- Recovery, certificate-expiry and resource notifications now get a readable
  fallback reason and full incident details when the raw error is empty.

## 1.8.0

- Added multiple Cloudflare accounts with create, edit, enable/disable and
  delete actions. Each account keeps its own token and is never returned to the
  browser.
- Added DNS record create, edit and delete from the panel for A, AAAA, CNAME,
  TXT, MX, NS, SRV and CAA records, including TTL, priority and proxied state.
- Monitors can now select their own Cloudflare account; automatic failover uses
  that account instead of a single global token.
- The legacy single Cloudflare token is migrated to the first account on
  upgrade, and deleting an account disables monitors that pointed at it.
- Monitor and server detail modals open immediately with a loading skeleton,
  then fill in after the API responds. The new-monitor form no longer waits for
  the agent list before opening.
- The Cloudflare page paints the account panel first and loads zones/records in
  the background.

## 1.7.1

- Removed the remaining Persian digits from UI strings, translation keys,
  charts and server-side formatted messages; all numbers are Latin now.
- Split Settings into General, Xray Core and System tabs.
- Added a notification template editor with `{emoji}`, `{title}`, `{monitor}`,
  `{reason}`, `{details}`, `{failed_configs}`, `{message}`, `{time}` and more,
  plus a live preview and HTML support for Telegram.
- Proxy failures now include the names and errors of failed configs in the
  incident reason and notification placeholders.
- Added a Virtualizor VPS monitor type using the admin API. It reports
  running/suspended state, monthly traffic used and remaining, and raises
  warning/critical incidents at configurable thresholds.
- The agent now reports its own public IP in Hello and every report, so gRPC
  links behind Caddy no longer show the proxy's `127.0.0.1` as the server IP.
- Agent updates can now run from the panel in a transient systemd unit; the
  server list also exposes restart and update buttons.

## 1.7.0

- All panel numbers now use Latin digits, including the Persian UI and charts.
  Dates remain Jalali in Persian but use Latin digits too.
- The Logs page is English-only and has a persisted Auto refresh switch.
  Auto refresh is off by default and polls every 4 seconds when enabled.
- Modals no longer close when the backdrop is clicked, and closing a dialog
  with unsaved fields asks for confirmation first. Mobile sheets now have a
  grab handle, use `dvh`, respect the safe area and load with a shorter
  animation.
- Fixed the extra left gutter on iPhone/mobile and added safe-area padding.
- Agent details now show the IP's country, ISP and ASN (ipwho.is with an
  ip-api fallback, cached for 6 hours).
- Added Restart and Update actions for agents in the panel. Restart
  exits the agent so systemd starts it again; update runs in a transient
  systemd unit so the updater is not killed when the agent service restarts.
- Rules now support a degraded/warning trigger, with the warning reason
  included in Telegram, Web Push and webhook notifications.
- Rounded the favicon corners.

## 1.6.4

- Pass the VLESS `encryption` value through to the generated Xray outbound.
  Newer subscriptions use `encryption=mlkem768x25519plus...`; Pulse previously
  always sent `encryption: none`, so those handshakes could not succeed.
- HTTP monitors can now search the keyword in response headers, the body, or
  both (`keyword_scope`: `body`, `headers`, `both`). This is useful for
  subscription endpoints that expose the profile name in headers.
- Bumped the PWA cache and asset query versions so the new monitor form is
  loaded after an update.

## 1.6.3

- Fixed `pulse update` rejecting a freshly downloaded release. The binary run
  from the updater's temporary file printed that file name (for example
  `.pulse-update-123 1.6.2`) instead of `pulse 1.6.2`, so the version check
  failed. `--version` now always reports `pulse` (or `pulse-agent` when invoked
  through the agent applet), independent of the file name.
- Added a regression test for the updater's version output.

## 1.6.2

- Fixed a proxy monitoring bug where one dead endpoint in a subscription could
  consume the entire fast TCP probe phase. All real Xray tests then started
  with an expired context and were skipped, leaving every node on TCP. Each
  fast probe is now capped at 6 seconds.
- Proxy check timeouts are now sized from `max_real_nodes` (up to 3 minutes)
  instead of a fixed 45 seconds, and the scheduler/agent allow the same window.
  This prevents the last nodes of a large subscription from being skipped.
- Added XHTTP/SplitHTTP transport support to real Xray tests
  (`type=xhttp`/`splithttp`, with path, host and mode).

## 1.6.1

- The installer (panel and agent) now waits for the apt/dpkg lock instead of
  aborting when `unattended-upgrades`, `cloud-init` or another install is
  running. Locks are waited on for up to 10 minutes and failed package
  operations are retried; a clear error is printed only if apt is really broken.
- The panel installer verifies the Caddy version and installs Caddy 2.6+ from
  the official repository when the distribution package is too old. If the
  installed Caddy still rejects the `h2c` transport, the installer now writes a
  WebSocket-compatible site automatically, so automatic HTTPS keeps working and
  agents use the WebSocket/REST fallbacks.
- Added Ubuntu 20.04 and Debian 11 to the supported install targets; the older
  distro Caddy package no longer blocks the installation.

## 1.6.0

- Added a full English UI with an EN/FA toggle, automatic LTR layout,
  English dates/numbers, and a CSP-safe translation layer. The choice is stored
  in the browser.
- Added a dedicated Logs page and a persistent SQLite log store. Logs are
  split into panel, scheduler, monitor, Xray, Cloudflare, notifications, agent,
  security and API categories, with level/search filters and automatic refresh.
  `pulse logs` can read the same database with category/level/follow filters.
- Unified the panel and agent CLI: `start`, `stop`, `restart`, `status`, `logs`,
  `update`, `uninstall` (aliases `remove`/`delete`), `version`, and
  `pulse port` for changing the panel listen port.
- Added `--port` and `PULSE_PORT` to the panel binary, plus `--behind-proxy` in
  the installer for nodes that already run Xray/VPN panels and a reverse proxy.
- Isolated Xray completely: the installer keeps a Pulse-owned copy at
  `/usr/local/lib/pulse/xray` and never overwrites `/usr/local/bin/xray` or
  restarts an existing Xray service. Temporary test cores use a random loopback
  port and their own working directory, and only their own process is stopped.
- Made mobile modals lighter and safer: shorter sheet animation, no heavy
  shadow/blur, scroll containment, and no backdrop-click close on phones.
- Added store/CLI tests for application logs and port rewriting.

## 1.5.0

- Agents now keep a persistent bidirectional link: gRPC first, WebSocket as a
  reverse-proxy fallback, and REST as the final fallback. Hardware telemetry is
  pushed every second and the link state is reflected immediately in the UI.
- Added test from agent for every monitor type. A monitor can select an
  agent as its probe location, so proxy handshakes, TCP, ICMP, HTTP, DNS and
  SSL checks run from that server's network instead of the panel host.
- A missing or offline probe agent is reported as a degraded probe failure
  instead of opening a false incident for the target.
- Added `probe_agent_id` with an automatic database migration, agent-aware
  monitor cards/details, and a probe selector in the monitor form.
- Agents advertise check capability and Xray availability over the live link;
  the UI shows gRPC/WebSocket/REST transport and warns when an agent cannot run
  proxy handshakes.
- The agent installer now installs the official Xray release by default for
  remote proxy tests (`--no-xray` to skip it).
- The Caddy installer exposes the gRPC path over h2c while keeping normal
  UI/SSE traffic and the WebSocket fallback on HTTP/1.1.
- Agent deletion clears monitors that referenced that probe; agent token
  rotation drops the old live link immediately.
- Added gRPC, WebSocket and remote-check integration tests.
- Fixed the monitor form's type picker overflowing its modal at narrow tablet
  widths (the grid items now shrink and wrap correctly).

## 1.4.4

- Header is now full-bleed: page gutters moved from the main column to the
  header/view/footer, so no empty strips remain between the header, sidebar
  and viewport edges on any page.
- The dashboard gauge glow no longer has a rectangular edge. The drop shadow
  moved from the clipped SVG shape to the SVG element, and the ambient halo
  is a wide radial gradient that reaches transparent before its box ends.
- Replaced the generic "node" wording with context-appropriate terms:
  proxy configs in the UI, API messages and README.
- Slightly enlarged small icons across navigation, buttons, chips, stat cards
  and detail panels for better legibility.
- Fixed the 24-hour trend panel growing without bound: the canvas wrapper now
  has a definite height, breaking the ResizeObserver/canvas feedback loop.
- The dashboard server-health panel now refreshes when an agent comes online
  or a new agent is added while the dashboard is open, so it no longer
  disagrees with the "servers online" summary chip.
- Version bump so `pulse update` picks up the release.

## 1.4.3

- Fixed the root cause of transparent-looking modals: `#modal-root` was
  missing its `modal-root` class, so it had no stacking layer above the app.
  Page cards were painting over modal dialogs. The root now has the proper
  z-index and pointer-event handling.
- Removed the whole-dialog opacity fade and backdrop blur that made the
  problem much more visible in screenshots; dialogs now have an opaque
  surface and only a short position animation.
- Version bump so the VPS can pull the fix with `pulse update`.

## 1.4.2

- Full UI audit and bug-fix pass: oversized icons, light-theme hero/tooltips,
  tablet hero overlap, mobile delete actions and DNS columns, and light-theme
  danger/soft buttons.
- Fixed route/detail refresh races, stale detail modals, modal/confirm cleanup,
  focus handling, keyboard card activation, and SSE reconnect refreshes.
- Cloudflare disabled state can now be re-enabled without re-entering the token;
  zones/records failures and out-of-order zone changes show correct state.
- Preserved unsaved Telegram/Webhook/Settings drafts while saving sibling forms;
  test notifications refresh history.
- Badge counts now load outside the dashboard; degraded monitors are counted
  correctly; active incident badges update immediately.
- Live agent detail modal updates over SSE; agent cards/gauges continue to patch
  in place at 1-second intervals.
- Service worker caching is safer and cache names are aligned with the app version.

## 1.4.1

- Agent live reports now default to 1 second; server cards update in place
  over SSE with no full page re-render or visible flicker.
- Metric history is sampled every 10 seconds to keep the database light.
- UI bug fixes: stable agent-card patching, live page-summary counts, light-theme
  primary buttons, softer/larger halos, no halo clipping behind agent cards,
  theme-aware charts and better mobile/topbar spacing.
- Version bump so `pulse update` on 1.4.0 can install the fresh binary.

## 1.4.0

- Version bump and new release so `pulse update` on 1.3.x installs a fresh binary.
- Agent reports default to a 5-second interval; server cards update live over SSE.
- Persistent light/dark theme toggle (stored in the browser).
- Refined icon set, softer larger halos, layered shadows, removed halo clipping
  behind cards, improved light-theme contrast and gauges/charts.
- Kept all 1.3.0 REST agent, one-line installer, CLI and proxy-test fixes.

## 1.3.0

- Agent transport upgraded to a resilient REST/JSON client with a typed
  `/api/agent/hello` handshake, keep-alive, request timeouts, jittered
  exponential backoff and automatic reconnect after panel/network outages.
- Agent installation is now a single command generated directly in the panel.
  The token is stored in `/etc/pulse/agent.env`; it is no longer embedded in
  the systemd unit.
- Added `pulse update`, `pulse restart`, `pulse status`, `pulse logs` and the
  matching `pulse-agent` / `pulse-a` service commands.
- `pulse update` downloads the official Linux release, verifies `SHA256SUMS`,
  replaces the binary atomically and restarts the selected service.
- Proxy checks now use the real Xray tunnel as the source of truth even when
  the preliminary TCP/TLS probe fails (fixes false negatives on Reality, CDN
  and WebSocket nodes). Proxy check timeouts and the manual check wait were
  increased to match real-handshake cost.
- The Check now button now waits for the result and refreshes the monitor
  instead of only queueing a background check.
- UI polish: consistent line-icon set, agent connection-quality cards, REST
  status, one-line install panel, proxy node health/latency meters and improved
  busy/loading states.
- Release/install documentation updated for v1.3.0.

## 1.2.0

- Full Xray real-handshake engine and proxy-node testing.
- Xray settings, installer and Docker integration.
- One-script VPS installer with optional Caddy/Let's Encrypt and Cloudflare
  DNS failover support.

## 1.1.0

- Initial Pulse release: monitors, incidents, rules, notifications, agents,
  Cloudflare automation, PWA and the Persian RTL interface.
