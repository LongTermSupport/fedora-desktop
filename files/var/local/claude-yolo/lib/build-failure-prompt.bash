#!/bin/bash
# The first prompt of a session ccy started on its base image although the project has a
# .claude/ccy/Dockerfile: because it failed to build, or because the launch said
# --disable-custom-docker. Tested by scripts/test-ccy-build-failure-prompt.bash.

# ccy_base_image_team_note TEAMS REASON — when TEAMS (the launch's team list) is not empty,
# print the paragraph that tells the seat it runs without the project's tools, and that before
# it takes any work it tells its coordinator so, with REASON (Plan 00265 R25). Prints nothing
# without teams.
ccy_base_image_team_note() {
    local teams="$1" reason="$2"
    [ -n "$teams" ] || return 0
    printf '%s\n' \
        "" \
        "This session is a seat of team(s) $teams, and it runs on ccy's base image," \
        "without this project's tools, because $reason." \
        "Tell your coordinator before you take any work (teamchat say --to-coordinator," \
        "text on stdin): that and why, and" \
        "what you cannot do until it runs on the project's image."
}

# ccy_build_failure_prompt LOG TEAMS — print the diagnostic prompt: the host path of the full
# build log and its last 50 lines, then ccy_base_image_team_note. 1, printing nothing, when LOG
# cannot be read.
ccy_build_failure_prompt() {
    local log="$1" teams="$2" tail_text
    if [ ! -r "$log" ]; then
        echo "ccy: the build log $log cannot be read, so there is no diagnostic prompt" >&2
        return 1
    fi
    tail_text=$(tail -50 "$log") || return 1
    printf '%s\n' \
        "The custom Dockerfile at .claude/ccy/Dockerfile failed to build." \
        "" \
        "Full build log, on the host (this container cannot read it): $log" \
        "" \
        "Build error (last 50 lines):" \
        "" \
        "$tail_text" \
        "" \
        "Please read the Dockerfile and the error above, diagnose the root cause," \
        "and fix it so it builds successfully. Work interactively with the user." \
        "After fixing, tell them to re-run: ccy"
    ccy_base_image_team_note "$teams" "the project's image failed to build"
}
