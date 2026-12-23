## 19:39 · action · —

Tasks 1.2 and 1.5: the laptop's host seat ran laptop-commands.md sections 2-7 and 10.

- Checked from the journals of 25 Nov: the oomd kill (18:08:56Z, 84.7G, pressure 85.55%), the
  Firefox kill 15 min 34 s earlier, and the killed instance's memory curve (38 idle-trim
  readings, 607 to 661 MB after a trim, last at 17:09:12Z).
- Three instances running now, 3 to 9 hours old: 0.68 to 0.78 GB each, under 5 MiB of growth in
  3,600 s, CPU under 2% of a core over their lives. The QML JS heap of a healthy instance is
  30 MB in 81 mappings.
- Results: RESEARCH.md 1.1 and Q20-answer.md. H8 is stronger; H2 and H3 are down further.
- Not collected: section 1 (build and update history), section 8 (data sizes) and section 10's
  scope accounting, diagnostic-log setting and event-store sizes. The seat's session refuses
  any shell command naming the Flatpak app id, and it ran unattended; the seat did not work
  round it. Section 9 was skipped as instructed.
- Three faults fixed in laptop-commands.md: a bare `-b` reads only the current boot (the laptop
  rebooted on 1 Dec); `journalctl -F` refuses `-b`; `ps -L` with `--sort` prints one row.
