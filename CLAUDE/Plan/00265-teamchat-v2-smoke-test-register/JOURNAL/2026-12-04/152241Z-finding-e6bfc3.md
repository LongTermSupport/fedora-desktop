## 15:22 · finding · — — R20 tray preset seeded

R20 tray preset: a new team's Lightning settings are seeded with `[shell] closeToTray=true`, so
closing the window keeps the instance running in the system tray (the owner's request).
Source (lightning-matrix/lightning main at c8ae4d7a2): `src/app/SettingsManager.cpp:95`
`kCloseToTray = "shell/closeToTray"`, read at line 4620 with default false;
`src/settings/SettingsSchemaTable.inc:39` closeToTray, Bool, default false. On Linux with D-Bus
the tray icon itself is enabled only by closeToTray (`src/app/AppController.cpp:8846-8849`,
applyTrayState), so one key gives both. Not a look key (behaviour, not appearance): a team
seeded from a look keeps it on, copy-look never carries it. Seed only: existing instances keep
their own setting. Red seen (TestL18EveryNewTeamKeepsRunningInTheTray and the newSeed tests),
then green.
