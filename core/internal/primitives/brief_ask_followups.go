package primitives

import "strings"

// yourAskFollowups marks the reader's open asks that a human replied to
// after filing, so an agent sees the reply on its next check-in rather than
// only when the ask is answered. One batched read for the section; open
// entries without replies are unchanged.
func (b *briefBuild) yourAskFollowups(asks []map[string]any) error {
	ids := make([]string, 0, len(asks))
	for _, item := range asks {
		if ref := anyStringValue(item["event_ref"]); ref != "" {
			ids = append(ids, ref)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	followups, err := b.s.LoadAskFollowups(b.ctx, ids)
	if err != nil {
		return err
	}
	for _, item := range asks {
		f, ok := followups[strings.TrimPrefix(anyStringValue(item["event_ref"]), "event:")]
		if !ok || len(f.Replies) == 0 {
			continue
		}
		item["latest_human_reply"] = f.Latest()
		item["human_replies_count"] = f.Count
		if f.ThreadID != "" {
			item["inbox_thread_ref"] = "thread:" + f.ThreadID
		}
	}
	return nil
}
