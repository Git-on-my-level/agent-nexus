package app

import (
	"strings"
	"time"

	"agent-nexus-cli/internal/config"
	"agent-nexus-cli/internal/output"
)

// Core keeps Decide to decisions: it returns the open ask for a repeat, the
// human's answer for a question a standing ruling covers, and stores the rest
// as an fyi when the human said this is not a decision. This file reports
// those outcomes from the filing response.

// askCostMaxRunes is core's bound on stakes.cost, checked here so a long
// value fails before any write.
const askCostMaxRunes = 80

// applyAskIntent adds the optional intent fields to an ask payload.
func applyAskIntent(payload map[string]any, again, irreversible bool, cost string) {
	if again {
		payload["again"] = true
	}
	stakes := map[string]any{}
	if irreversible {
		stakes["irreversible"] = true
	}
	if cost = strings.TrimSpace(cost); cost != "" {
		stakes["cost"] = cost
	}
	if len(stakes) > 0 {
		payload["stakes"] = stakes
	}
}

// askRedirectResult turns a core redirect into the command result. ok is false
// when the ask was filed normally.
func askRedirectResult(body map[string]any, subjectRef, kind string) (*commandResult, bool) {
	ruling := asMap(body["ruling"])
	if ruling == nil && body["answered_by_ruling"] == true {
		ruling = map[string]any{"ref": body["basis"], "answer": body["answer"]}
	}
	switch {
	case body["deduplicated"] == true:
		event := asMap(body["event"])
		prior := &priorAsk{event: event, ref: "event:" + anyString(event["id"])}
		if response := asMap(body["response"]); len(response) > 0 {
			prior.response = response
		}
		return priorAskResult(prior, subjectRef, kind), true
	case body["answered_by_ruling"] == true:
		answer, ref := anyString(ruling["answer"]), anyString(ruling["ref"])
		message := "a standing ruling already answers this: " + truncateRunes(answer, 200)
		if body["basis"] != "" && body["basis"] != nil {
			message = "core recorded the answer under " + ref + ": " + truncateRunes(answer, 200)
		}
		return &commandResult{
			Data:     map[string]any{"created": false, "status": "answered", "answer": answer, "ruling": ruling, "subject_ref": subjectRef, "kind": kind},
			Warnings: []output.Warning{askWarning("ask_covered_by_ruling", message+". Cite "+ref+" or explain what changed with --again --why-different.", nil)},
		}, true
	case anyString(body["redirected"]) != "":
		data := map[string]any{"created": false, "status": "told", "ruling": ruling, "subject_ref": subjectRef, "kind": kind, "redirected": body["redirected"]}
		if event := asMap(body["event"]); len(event) > 0 {
			data["event"] = event
		}
		return &commandResult{
			Data:     data,
			Warnings: []output.Warning{tellRedirectWarning(body, ruling, subjectRef)},
		}, true
	}
	return nil, false
}

const askNeedsTwoChoicesMessage = `Posted as a tell, not an ask: asks need at least two choices. Re-run with --alt "<other option>" to ask for a decision.`

func tellRedirectWarning(body, ruling map[string]any, subjectRef string) output.Warning {
	event := asMap(body["event"])
	if anyString(ruling["kind"]) == "not_a_decision" || anyString(asMap(event["payload"])["redirected_by_ruling"]) != "" {
		return askWarning("ask_not_a_decision", "a standing ruling says this is not a decision; posted as a tell", []string{"anx", "tell", subjectRef, "<headline>"})
	}
	return askWarning("ask_needs_two_choices", askNeedsTwoChoicesMessage, []string{"anx", "ask", "--alt", "<other option>"})
}

// settleRedirectedAskWait fixes the session's wait list after a redirect. The
// ask was recorded before publishing so a lost response could not cost the
// answer; an ask core never stored must not be waited on, and a repeat waits
// on the open ask instead.
func (a *App) settleRedirectedAskWait(cfg config.Resolved, localRef, title string, body map[string]any) {
	store, err := a.answerWaitStore(cfg)
	if err != nil {
		return
	}
	store.dropPending(localRef)
	if body["deduplicated"] == true {
		if id := anyString(asMap(body["event"])["id"]); id != "" {
			_ = store.recordAsk("event:"+id, title, time.Now())
		}
	}
}
