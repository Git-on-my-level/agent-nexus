package primitives

// Both answer paths use bounded time-indexed candidates before hydrating
// their scoped event rows. Keep legacy answers first when timestamps tie.
const briefAutomaticAnswersJSON = `(WITH candidates AS (
	SELECT * FROM (SELECT ask_id FROM brief_asks INDEXED BY idx_brief_asks_automatic_answer
		WHERE state='answered' AND answer_basis<>'' AND answer_for=? AND answered_at>=?
		ORDER BY answered_at DESC,ask_id LIMIT ?)
	UNION
	SELECT * FROM (SELECT ask_id FROM brief_asks INDEXED BY idx_brief_asks_automatic_answer
		WHERE state='answered' AND answer_basis<>'' AND answer_for='' AND answered_at>=?
		ORDER BY answered_at DESC,ask_id LIMIT ?)
), legacy AS (
	SELECT a.ask_id,a.title,a.answer_basis AS basis,a.answered_at,a.subject_ref,COALESCE(e.thread_id,'') AS thread_id,a.requester,
		COALESCE(json_extract(r.payload_json,'$.payload.response_text'),'') AS answer,0 AS source
	FROM candidates c CROSS JOIN brief_asks a ON a.ask_id=c.ask_id
	CROSS JOIN events e ON e.id=a.ask_id CROSS JOIN events r ON r.id=a.response_event_id
	WHERE COALESCE(e.trashed_at,'')='' AND COALESCE(r.trashed_at,'')=''
	ORDER BY a.answered_at DESC,a.ask_id LIMIT ?
), answers AS (
	SELECT * FROM legacy
	UNION ALL
	SELECT h.ask_id,COALESCE(json_extract(e.payload_json,'$.payload.title'),''),'ruling:'||h.ruling_id,h.at,
		COALESCE(json_extract(e.payload_json,'$.payload.subject_ref'),''),COALESCE(e.thread_id,''),
		COALESCE(json_extract(e.payload_json,'$.payload.ruling_requester'),''),
		COALESCE(json_extract(e.payload_json,'$.payload.ruling_answer'),''),1
	FROM (SELECT ask_id,ruling_id,at FROM ruling_match_log WHERE effect_applied='answer' AND at>=? ORDER BY at DESC,ask_id LIMIT ?) h
	JOIN events e ON e.id=h.ask_id AND e.trashed_at IS NULL JOIN standing_rulings r ON r.ruling_id=h.ruling_id
	WHERE COALESCE(json_extract(e.payload_json,'$.payload.ruling_recipient'),'') IN ('',?)
)
SELECT json_group_array(json_object('event_ref','event:'||ask_id,'title',title,'basis',basis,'answered_at',answered_at,
	'subject_ref',subject_ref,'thread_id',thread_id,'requester_actor_id',requester,'answer',answer))
	FROM (SELECT * FROM answers ORDER BY answered_at DESC,source,ask_id LIMIT ?))`
