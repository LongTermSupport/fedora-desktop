## 19:18 · decision · —

Trusted-remotes review fixes (owner question 3, #471), on the commit after 83f57be0f.

1. ssh bypass. Chosen: the gate judges where ssh really connects, not a refusal of the options.
   ssh takes the first value of -p, -l and -o HostName/Port/User, and the ssh command's own
   options come before git's, so the gate reads them from the command (sshOverrides) and
   replaces git's host, port and user before matching. Refusing HostName and -p from a
   checkout would have broken play-github-cli-multi.yml's per-account clones, which write
   `ssh -F /dev/null -o HostName=github.com|ssh.github.com -p 22|443`. ssh.github.com:443 and
   port 22 are canonicalised (GitHub's 443 endpoint is the same service), in entries and in the
   gate alike. `ssh -G` was not used: it would judge resolved names, so the alias hosts listed
   would no longer match. Real-git test G7 (eleven cases, red before).
2. https. Command scope sets http.sslVerify=true, http.proxy="" (which also stops curl reading
   the \*\_proxy variables) and an empty http.curloptResolve, then names the host's own system
   and global values of those and of sslCAInfo/sslCAPath again. Command scope cannot outrank a
   URL-scoped key (git ranks a longer URL match first) or set a neutral CA, so checkedRemote
   refuses a checkout's URL-scoped sslVerify/proxy/curloptResolve/sslCAInfo/sslCAPath and its
   plain sslCAInfo/sslCAPath; that is a read before git's own, the same residual as filters.
   GIT_SSL_NO_VERIFY, GIT_SSL_CAINFO, GIT_SSL_CAPATH, GIT_CURL_VERBOSE and GIT_TRACE_CURL are
   unset (a checkout's .envrc can set them in the host shell). Decision: a host behind a proxy
   declares it as http.proxy in its own git config; environment proxies no longer reach these
   fetches. Real-git tests H1 (get-urlmatch) and H2 (a listening proxy, with a control proving
   plain git uses it); unit tests H3, H4.
3. Lockout. Chosen: a bad or unreadable list means "trust nothing but this repository's own
   remote", said in the gate's refusal and appended to every failed remote verb's error, rather
   than failing every verb. Verbs that reach no remote (status, commit, the prompt) no longer
   read the list at all. The play asserts each git_trusted_remotes entry's form (a regex no
   looser than parseTrusted) and each derived name's form before writing the file.
4. Default list. The play asks GitHub, as each github_accounts login, for the organisations it
   administers (role admin, active), and writes for the user and each such organisation the
   https, ssh github.com (scp and ssh://) and ssh github.com-<alias> prefixes. Membership
   without admin is not included: "own" was taken literally; such an organisation goes in
   git_trusted_remotes. A login gh cannot answer for fails the play, naming gh-account-setup.
5. The play was already queued in meta-deploy.list.

Defence Before Fix: these are omissions from an override list and a gate model; no detector can
express "a key that should be outranked is missing", so the class is held by the real-git tests.
