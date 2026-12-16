package storage

// Version 179 indexes the optional subject_key on filed asks: the external
// thing being decided (a pull request, an issue, a loop), independent of the
// card the ask is filed under. Filing coalesces onto an open ask with the
// same key and adapters retire open asks by key, each one seek on this
// partial expression index instead of a scan of the workspace's asks.
var askSubjectKeyMigration = migration{Version: 179, Statements: []string{
	`CREATE INDEX IF NOT EXISTS idx_events_ask_subject_key ON events(json_extract(payload_json,'$.payload.subject_key'),ts DESC,id)
	 WHERE type='human_attention_requested' AND json_extract(payload_json,'$.payload.subject_key') IS NOT NULL`,
}}
