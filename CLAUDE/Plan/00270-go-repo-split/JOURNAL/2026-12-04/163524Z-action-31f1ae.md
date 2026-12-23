## 16:35 · action · —

Task 1.2, hostcheckout. The inventory row planned a ccy config value, set by the play, for the host's LXC rootfs path. Reading the package, it holds no path of this repository: its LXC path comes from root's `/etc/lxc/lxc.conf` (`lxc.lxcpath`) through an injected file reader, and falls back to LXC's own built-in `/var/lib/lxc`. Both are knowledge of LXC, which ccy depends on, and the package imports only `gitx`. A config value would only move the same constant to a second place, so none is added. INVENTORY's row and the plan say so.
