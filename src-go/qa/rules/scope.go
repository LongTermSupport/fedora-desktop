package rules

import "strconv"

// ruleScope is which repository a project rule goes to when src-go is split (Plan 00270 Task
// 1.4, INVENTORY.md's qa table): a generic rule names no package of one group and every
// repository takes it (its copy first, then upstream into go-qa-ci, Q3); a teamchat, ccy or
// stays rule names or judges only that group's packages and goes with them.
type ruleScope int

const (
	scopeGeneric ruleScope = iota
	scopeTeamchat
	scopeCcy
	scopeStays
)

// String is the scope's name as INVENTORY.md writes it.
func (s ruleScope) String() string {
	switch s {
	case scopeGeneric:
		return "generic"
	case scopeTeamchat:
		return "teamchat"
	case scopeCcy:
		return "ccy"
	case scopeStays:
		return "stays"
	}
	return "scope " + strconv.Itoa(int(s))
}

// ruleScopes is each rule's scope, by analyzer name. The reason for each row is in the plan
// folder's rule-scopes.tsv (Plan 00270). A generic rule whose allowance rows name packages of
// several groups takes, in each repository, only the rows of that repository's packages.
var ruleScopes = map[string]ruleScope{
	"project_seam_exec":                 scopeGeneric,
	"project_seam_commands":             scopeGeneric,
	"project_testclock":                 scopeGeneric,
	"project_homeabbrev":                scopeGeneric,
	"project_tmux_targets":              scopeCcy,
	"project_tmux_command_word":         scopeCcy,
	"project_waitdelay":                 scopeGeneric,
	"project_hidden_bindings":           scopeGeneric,
	"project_package_tests":             scopeGeneric,
	"project_refusal_kind":              scopeCcy,
	"project_realtime_bound":            scopeGeneric,
	"project_esc_joined":                scopeGeneric,
	"project_duration_overflow":         scopeGeneric,
	"project_command_failure_dropped":   scopeGeneric,
	"project_self_erasing_clipboard":    scopeGeneric,
	"project_liveness_word":             scopeGeneric,
	"project_lifecycle_turn":            scopeTeamchat,
	"project_keeper_log_barrier":        scopeTeamchat,
	"project_request_setter_logged":     scopeTeamchat,
	"project_fakeclock_count":           scopeTeamchat,
	"project_goroutine_end":             scopeGeneric,
	"project_rawconn_probe":             scopeGeneric,
	"project_leakcheck_once":            scopeGeneric,
	"project_agent_branch":              scopeTeamchat,
	"project_transport_home":            scopeTeamchat,
	"project_hostname_read":             scopeTeamchat,
	"project_problem_error_text":        scopeTeamchat,
	"project_test_chown":                scopeGeneric,
	"project_listing_order":             scopeGeneric,
	"project_test_spin":                 scopeGeneric,
	"project_test_conn_read":            scopeTeamchat,
	"project_poll_pure":                 scopeGeneric,
	"project_fake_restart":              scopeGeneric,
	"project_walk_open":                 scopeGeneric,
	"project_zombie_exit":               scopeGeneric,
	"project_container_pids_limit":      scopeCcy,
	"project_compact_window_fixed":      scopeCcy,
	"project_row_kind":                  scopeCcy,
	"project_child_exit":                scopeGeneric,
	"project_session_kind":              scopeCcy,
	"project_seat_member_type":          scopeCcy,
	"project_room_default":              scopeTeamchat,
	"project_shared_due":                scopeGeneric,
	"project_coordinator_absence":       scopeTeamchat,
	"project_identity_fold":             scopeTeamchat,
	"project_semgrep_test_runner":       scopeGeneric,
	"project_self_child_stderr":         scopeGeneric,
	"project_unit_no_install":           scopeGeneric,
	"project_secret_scrollback":         scopeGeneric,
	"project_inbox_socket_dir":          scopeTeamchat,
	"project_submit_unchecked":          scopeCcy,
	"project_class_without_detail":      scopeTeamchat,
	"project_start_decision":            scopeCcy,
	"project_stdin_seam":                scopeGeneric,
	"project_screen_state_compared":     scopeCcy,
	"project_tmux_gone_text":            scopeCcy,
	"project_conversation_record":       scopeCcy,
	"project_floor_by_time":             scopeTeamchat,
	"project_questions_item_by_room":    scopeTeamchat,
	"project_ledger_built_by_hand":      scopeTeamchat,
	"project_defer_assign_lost":         scopeGeneric,
	"project_seat_hold_unrecorded":      scopeTeamchat,
	"project_record_file_by_name":       scopeCcy,
	"project_walk_entry_type":           scopeGeneric,
	"project_writer_seam_in_place":      scopeGeneric,
	"project_foreign_strict_parse":      scopeTeamchat,
	"project_selector_parse":            scopeCcy,
	"project_refusal_reason_text":       scopeTeamchat,
	"project_question_unresolved":       scopeTeamchat,
	"project_temp_not_exclusive":        scopeGeneric,
	"project_root_create_follows_link":  scopeGeneric,
	"project_seat_number_text":          scopeCcy,
	"project_store_refusal_lost":        scopeTeamchat,
	"project_pending_loss_unsettled":    scopeTeamchat,
	"project_teamchat_root_read":        scopeCcy,
	"project_memory_ahead_of_store":     scopeTeamchat,
	"project_checkout_config_pin":       scopeCcy,
	"project_record_launcher_exec":      scopeCcy,
	"project_pin_record_unconfirmed":    scopeCcy,
	"project_git_unhardened":            scopeGeneric,
	"project_checkout_path_seam":        scopeCcy,
	"project_root_read_blocks":          scopeGeneric,
	"project_trust_class_unproven":      scopeTeamchat,
	"project_multipart_send_unchecked":  scopeTeamchat,
	"project_transcript_launcher":       scopeCcy,
	"project_empty_page_end":            scopeGeneric,
	"project_messages_loop":             scopeTeamchat,
	"project_record_removed_off_end":    scopeCcy,
	"project_repo_boundary":             scopeStays,
	"project_stat_error_dropped":        scopeGeneric,
	"project_interrupted_wait":          scopeGeneric,
	"project_launcher_output_captured":  scopeGeneric,
	"project_desktop_launch_caller_env": scopeGeneric,
	"project_group_kill_seam":           scopeGeneric,
	"project_qa_git_tree":               scopeGeneric,
	"project_statfs_block_size":         scopeGeneric,
	"project_semgrep_check_id":          scopeGeneric,
	"project_semgrep_exit_judged":       scopeGeneric,
	"project_runner_verdict_in_status":  scopeGeneric,
	"project_runner_verdict_dropped":    scopeGeneric,
	"project_run_error_unsaid":          scopeGeneric,
	"project_record_failure_unread":     scopeGeneric,
}
