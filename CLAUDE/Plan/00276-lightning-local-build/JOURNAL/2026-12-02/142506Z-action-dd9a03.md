## 14:25 · action · — — a run with Lightning open defers the install

The 2 Dec host run built and exported, then failed at "Lightning is not running" with the
built commit already installed. The install legs now decide first: the built commit installed
passes with nothing to do; Lightning open passes with "built <commit>; installs on the next run
with Lightning closed"; otherwise copy the data, then install. Chose the next run over a deferred
systemd unit: one place for the data copy before every install, idempotent, no waiter service.
Tests in test_install_deferred.py were red (4 of 5) before the change and green after. Report:
subagent-reports/261202-install-deferred.md.
