# Existing options for GNOME Shell 50 notifications: a scored shortlist

Companion to [RESEARCH.md](RESEARCH.md). It answers "let me know what's out there" for the
three problems the owner named. Inventory only: nothing here is installed or built. Gathered
19 Dec 2026; the shell source was read at tag 50.0, each extension's metadata and source were
read, and anything not confirmed by running it is marked UNVERIFIED.

The three problems:

1. **Missing popups.** At most 3 banners are queued or shown (`MAX_NOTIFICATIONS_IN_QUEUE = 3`,
   `js/ui/messageTray.js` line 24). A non-critical notification arriving while the queue is full
   gets no banner, only the panel indicator, but it stays in the list.
2. **Too full.** The notification list grows with every card; since GNOME 48 it groups by app
   (`NotificationMessageGroup`, three visible per stack), which changes how it looks, not how many.
3. **Oldest disappear.** One source per app, and `Source.addNotification` destroys the oldest
   once the source holds 10 (`MAX_NOTIFICATIONS_PER_SOURCE = 10`, lines 25 and 573-580). Every
   room of one chat app shares that cap.

Both limits are constants, not settings: no GSettings key, no dconf switch.

## 1. Scored shortlist

Fully / partly / not, per problem. Dates are the repository's last push.

| Rank | Option                                              | 1 Popups | 2 Full | 3 Oldest | Shell 50 | Licence | Last push  | Risk                                                                                             |
| ---- | --------------------------------------------------- | -------- | ------ | -------- | -------- | ------- | ---------- | ------------------------------------------------------------------------------------------------ |
| 1    | Fewer cards at the source (digest, one id per room) | partly   | fully  | fully    | any      | n/a     | n/a        | needs the sender's team                                                                          |
| 2    | Notificate (e.g.o 10731)                            | fully    | not    | not      | 50, 51   | GPL-3.0 | 2026-10-21 | new, one author, replaces `tray._addSource`; UNVERIFIED it beats the full-queue rule in use      |
| 3    | Notification Configurator (e.g.o 8249)              | partly   | partly | partly   | 46-51    | GPL-3.0 | 2026-12-08 | open crash report on Wayland (#50); patches `MessageTray._updateState`; drops or silences excess |
| 4    | Notification Journal (github)                       | not      | partly | partly   | 50 only  | CC0-1.0 | 2026-12-13 | plain-text history; install route unclear (UNVERIFIED)                                           |
| 5    | Junk Notification Cleaner (e.g.o 8230)              | not      | partly | partly   | 46-51    | MIT     | 2026-11-09 | deletes what it clears; helps only while the app window is focused                               |
| 6    | Quick Settings Notifications (e.g.o 11645)          | not      | partly | not      | 50, 51   | GPL-2.0 | 2026-11-17 | brand new (1.0.x); moves the list UI, clashes with extensions that replace `dateMenu._indicator` |

How each scores:

- **Source side.** The sender already replaces by room, so one room costs one of the 10. What
  floods is many rooms. A per-account digest card (one card "N rooms have new messages" once more
  than a few arrive in a window) uses one slot, cannot overflow the 10, and leaves the banner
  queue free. Banner skips (problem 1) shrink with the number of cards but do not vanish. It is
  the only route that fixes problems 2 and 3 at their cause. Needs the sender's team; the shell
  honours `replaces_id`, `transient` and `resident` (`notificationDaemon.js`), so a digest needs no
  shell change.
- **Notificate** keeps its own banner queue (default 5, configurable; 1 restores stock). That is
  the only candidate aimed at problem 1. It touches neither the cap nor the list. Its extension
  page shows open automated-review warnings (a shipped `gschemas.compiled`, `disable()` not
  destroying everything). I read its code, not its behaviour: whether it truly bypasses the
  shell's skip-banner-when-full rule is UNVERIFIED.
- **Notification Configurator** rate-limits per app name: a minimum interval between accepted
  notifications, so all rooms of one app share one bucket. An excess one is closed (dropped, never
  in the list) or acknowledged (no banner; how it then renders is UNVERIFIED). So it trades
  problem 3 for deliberate loss; it does not raise the cap. Its "grouping off" option gives each
  matching notification its own source, which would sidestep the per-source 10 but lengthen the
  list; UNVERIFIED in effect. Open issues: #50 (use-after-free in banner teardown, SEGV on
  Wayland, five session crashes reported on GNOME 48.7), #49, #47 (crash when another extension
  replaces `dateMenu._indicator`).
- **Notification Journal** keeps a searchable history (default one week, 10,000 entries or 128 MiB)
  so a destroyed oldest is not lost, and can silence matching banners and sounds while logging.
  It does not change what the shell shows.
- **Quick Settings Notifications** touches neither limit.

No extension raises or removes the cap of 10 or the queue of 3; none was found.

## 2. Looked at, rejected

| Option                                                               | Why not                                                                                                                                                    |
| -------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Another daemon (dunst, mako, swaync)                                 | cannot take the name: gnome-shell owns `org.freedesktop.Notifications` (upstream issues 1095 and 99 ask for a replaceable service; none found implemented) |
| GNOME settings, dconf                                                | `show-banners=false` per app removes banners (loses problem 1 entirely), keeps the list; no count or limit key                                             |
| Just Perfection (e.g.o 3843, Fedora RPM exists, version unconfirmed) | banner position and icon visibility only                                                                                                                   |
| Notification Banner and Re-Reloaded (e.g.o 10257, 10222)             | placement and animation only; Re-Reloaded's page shows invalid `shell-version` warnings                                                                    |
| Notification Timeout (e.g.o 3795)                                    | one timeout for all banners; shortens how long each of the 3 slots is held, at best a little for problem 1                                                 |
| Notification Counter (e.g.o 1386)                                    | shows a count; clashes with Notification Configurator (#47)                                                                                                |
| Enhanced Notifications, Hushlog, Notification sidebar                | history viewers (in memory, log, or JSON); Shell 50 only, 45-51, and 51; none changes the shell's limits                                                   |

## 3. Recommendation

1. **Fix at the source first.** A per-account digest card plus one id per room fixes problems 2 and
   3 and shrinks problem 1, on any desktop, with nothing installed here. It is the sender's team's
   change; the Lightning digest design (private) already covers it.
2. **If banners still go missing (problem 1) after that:** try Notificate for a week, because it is
   the only one aimed at the 3-banner queue. Accept the risk (new, single author) and check on the
   running shell that a fourth card in a burst really gets a banner.
3. **If the owner mainly wants nothing lost (problem 3) and cannot wait for the digest:** Notification
   Journal as a read-only safety net, not Configurator, whose rate limit drops what it limits and
   has an open compositor-crash report.
4. Do not use Quick Settings Notifications or a daemon replacement for these problems.

Effect of the sender's second answer (RESEARCH.md 2.1): the ranking does not change, and two
points sharpen. First, the digest is not landed, only designed with an unbuilt branch, so
route 1 is a build the sender's team has to schedule, not a switch to flip. Second, the sender
raises call cards, mention cards that bypass its mute rules, and a held summary, all through the
same bus name. An extension that rate-limits cards by a per-app minimum interval (Configurator) cannot tell a
call or mention from a routine message card, so it could drop the notices that matter most. That is
an inference from the sender's kinds, not something run; check it before any such extension is
trusted, and it strengthens the read-only safety net (route 3) over a dropping limit. There is
also no outside hook, so a separate bus watcher would be the only route that needs no shell extension, and it would
see whatever the privacy preview mode lets out.

Whatever is picked, an install goes through Ansible with a pinned release and sha256 (Task 3.1);
nothing is installed by this plan yet.

## 4. Not determined

- Whether Notificate really removes the skip-banner-when-full rule, and how Notification
  Configurator's acknowledged excess renders (neither was run).
- Whether Configurator's "grouping off" sidesteps the 10 cap in practice.
- The state of the upstream issues about a per-app limit and a replaceable daemon (the pages did
  not load); an install path for Notification Journal; which of these have a Fedora 44 RPM.
- What the sender's notification API supports beyond what RESEARCH.md section 2 records.

## Sources

- gnome-shell 50.0: https://gitlab.gnome.org/GNOME/gnome-shell/-/raw/50.0/js/ui/messageTray.js
  (lines 24-25, 573-580, 921-952), `notificationDaemon.js` (source per app; `replaces_id` at 161-164;
  `transient` and `resident` at 254-257), and `NEWS` (48.0: "Group notifications by app").
- Schemas: https://raw.githubusercontent.com/GNOME/gsettings-desktop-schemas/master/schemas/org.gnome.desktop.notifications.gschema.xml.in
- https://extensions.gnome.org/extension/10731/notificate/ , https://github.com/gabe-grinspan/notificate , https://extensions.gnome.org/review/74161
- https://extensions.gnome.org/extension/8249/ , https://github.com/ExposedCat/gnome-notification-configurator (issues 47, 49, 50)
- https://github.com/jidaikobo-shibata/gnome-notification-journal
- https://extensions.gnome.org/extension/11645/ , https://github.com/mateusseiboth/quick-settings-notifications
- https://extensions.gnome.org/extension/8230/ , https://github.com/murar8/junk-notification-cleaner
- https://github.com/jrahmatzadeh/just-perfection , https://extensions.gnome.org/extension/10222/ , https://github.com/chrishuan9/notification-banner-re-reloaded , https://extensions.gnome.org/review/75335
- https://github.com/vchlum/notification-timeout , https://github.com/vkrizan/NotificationCounter , https://github.com/VitalyOstanin/notification-banner
- https://github.com/vquand/gnome-extension-enhanced-notifications , https://github.com/gagoalaverdyan/Hushlog , https://github.com/bradvrudney/notification-sidebar
- https://discourse.gnome.org/t/notifications-dont-work-dunst/16989 , https://gitlab.gnome.org/GNOME/gnome-shell/-/issues/1095 , https://gitlab.gnome.org/GNOME/gnome-shell/issues/99 , https://gitlab.gnome.org/GNOME/gnome-shell/-/issues/6359
