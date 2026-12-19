# Improved GNOME Shell notifications: research

Research phase only (no build). Question: Lightning's notifications bundle in the GNOME
notification system and it copes badly with large numbers of them; is there anything better,
and can the source be fixed instead? Target: Fedora 44, GNOME Shell 50. Gathered 18 Dec 2026.
The Lightning side is described in the Lightning digest design (private); this file holds only
what the sender's team told us about its behaviour.

## 1. What GNOME Shell 50 does today (primary source)

`js/ui/messageTray.js` at tag 50.0 (gitlab.gnome.org/GNOME/gnome-shell, raw file read):

- `MAX_NOTIFICATIONS_PER_SOURCE = 10` (line 25). `Source.addNotification` (line 573-580)
  destroys the OLDEST notification with reason EXPIRED while the source already holds 10. So an
  app that sends more than 10 without the person clearing them loses the oldest silently.
- `MAX_NOTIFICATIONS_IN_QUEUE = 3` (line 24). When the banner queue plus the banner on screen
  reaches 3, a new notification gets NO banner and only the panel indicator changes, unless it is
  CRITICAL (line 938-950). A burst therefore shows as at most three banners and a dot.
- Grouping: the shell developers' post "Notifications in 46 and beyond" (23 Apr 2024) lists
  grouping by app as a stack as planned after 46 and said the old limit was the latest 3 per app;
  news coverage says per-app stacking merged for GNOME 48 (Feb 2025) and GNOME 49 grouped
  screenshot/screencast notifications. The 50 release notes (release.gnome.org/50) do not
  mention notifications. Not verified on a running Fedora 44 shell: confirm in a session.
- The notification service is the shell's own: org.freedesktop.Notifications is owned by gnome-shell
  and a second daemon (dunst, mako, swaync) cannot take the name. Those daemons are for other
  compositors. So "replace the daemon" is not an option on GNOME; the options are extensions or
  changing what the apps send.

## 2. What Lightning sends (the sender's team's answer)

- One card per ROOM (group key), not per message: a newer message in a room replaces that card
  (the Notifications `replaces_id` is the group's id); a backlog after a resumed sync collapses to
  one card per room; a NEW room's card is paced by a host-card interval.
- Hints: desktop-entry, urgency, image-data, sound hints; no category, no x-canonical or x-gnome
  stack/tag hint. Per-room mode (all messages, mentions only, muted, follow default), snooze and
  sound coalescing (1500 ms) exist. No count-based rate limit or batching.
- Only the direct org.freedesktop.Notifications name is used; no org.freedesktop.portal.Notification
  (a Flatpak build relies on the manifest's talk-name).
- Reading: the sender already replaces by room, so a burst from MANY rooms is the case that hits
  GNOME's 10-per-source cap and 3-banner queue. Fixing at the source means fewer cards for many rooms
  (a digest card, or a longer pacing interval), not replace-id.

### 2.1 More sender facts (the sender's team, second answer)

- Beyond the per-room message card the sender raises: a mention variant (its own sound, and it
  bypasses the mute rules per the push rules); an incoming-call card with Accept, Decline and
  Silence, and a missed-call notice; invite, verification-request and call-started notices; a
  per-room summary of missed mentions; a held summary after quiet hours or a snooze; and a
  generic stale-action notice. A window alert or taskbar flash is separate.
- Besides the 2 s multi-account spacing of a new room's card from a background account, a
  resumed-sync backlog collapses to one card per room (1 s hold). There is still no count-based
  batching across rooms.
- A per-account digest of many rooms does not exist in the released sender. A design and an
  unbuilt branch exist in the sender's private repository; neither is landed, and nothing of
  them is recorded here beyond that fact.
- Nothing is exported for an outside consumer: no feed, webhook, socket or bus service carries
  notification events (the one exported bus service is for audio playback, plus a single-instance
  guard). A card's clicks and replies return to the sender through the standard Notifications
  signals. So the only outside hook is to watch `org.freedesktop.Notifications` on the session bus.
- Privacy: a preview mode (sender and text, sender only, private) decides how much text leaves the
  app, and a locked app shows a generic text. Anything that logs or re-emits notifications (a
  history extension, a bus watcher) sees whatever that mode lets out.

## 3. Candidates

| Candidate                                                          | What it does                                                                                   | Shell 50                                        | Install route                                                                       | Risk                                                                                   |
| ------------------------------------------------------------------ | ---------------------------------------------------------------------------------------------- | ----------------------------------------------- | ----------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------- |
| Notification Configurator (extension 8249, ExposedCat)             | rate limiting, timeout, position, fullscreen, colours, filtering; no grouping                  | latest v28 lists 46-51 (page, undated)          | extensions.gnome.org zip via Ansible (`gnome-extensions install`, enable via dconf) | rate-limit semantics undocumented on the page: read its source first; 36.7k downloads  |
| Quick Settings Notifications (11645, mateusseiboth)                | moves notifications from the calendar to Quick Settings, grouped by app, round toggles         | v1.0.1 lists 50, 51                             | same                                                                                | new, 948 downloads; replaces the list UI, so changes how the owner reads notifications |
| Notification Banner Re-Reloaded (fork)                             | banner placement/behaviour                                                                     | review mentions a 50 port                       | same                                                                                | unverified; check page                                                                 |
| Notification History / Modern Notification Logger / ntfy for GNOME | history or log of notifications                                                                | not confirmed for 50                            | same                                                                                | not a fix for volume                                                                   |
| GNOME settings already present                                     | Do Not Disturb, per-app notification toggle and lock-screen switch in Settings > Notifications | built in                                        | dconf via Ansible                                                                   | no count limit or batching                                                             |
| Replace the daemon (dunst, mako, swaync)                           | n/a                                                                                            | not possible on GNOME (name owned by the shell) | n/a                                                                                 | do not pursue                                                                          |

## 4. Ranked shortlist and recommendation (provisional; owner decides)

1. Source side first: have Lightning send a per-account digest card when more than N room cards
   arrive inside a window (one card "5 rooms have new messages"), and keep per-room replace. Cheapest,
   no shell change, works for any desktop. Needs the Lightning team.
2. Shell side, if still needed: Notification Configurator, read its rate-limit code first, test on the
   owner's Fedora 44 for one week; install through Ansible with a pinned release and sha256.
3. Quick Settings Notifications only if the owner wants the list moved; it changes the reading flow.

## 5. Open items before any build

- Confirm on the real shell: how many cards stack, whether GNOME 50 shows the stacks for one app, and
  which `gnome-shell` version Fedora 44 ships (`rpm -q gnome-shell`).
- Read each shortlisted extension's repository for maintenance (last commit, open issues about Shell
  50\) and its licence; dates were not shown on the extension pages.
- Ask the owner which failure they see: banners missing, list full, or the oldest messages gone
  (the 10-per-source cap would show as the last).

## Sources

- gnome-shell 50.0 `js/ui/messageTray.js`, lines 24-25, 573-580, 938-950.
- https://blogs.gnome.org/shell-dev/tag/notifications/ (23 Apr 2024).
- https://release.gnome.org/50/ ; GNOME 48 and 49 coverage (omgubuntu, thisweek.gnome.org TWIG 187).
- https://extensions.gnome.org/extension/8249/notification-configurator ; https://extensions.gnome.org/extension/11645/quick-settings-notifications/
- https://gitlab.gnome.org/GNOME/gnome-shell/-/issues/1095 (a different notification daemon).
