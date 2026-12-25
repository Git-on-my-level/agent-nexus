package app

import "strings"

func machineEnvelopeCommandID(envelope map[string]any) string {
	command := anyStringValue(envelope["command"])
	if command == "" {
		command = errorHelpTopic(envelope)
	}
	command = strings.TrimPrefix(command, "debug ")
	return resolveMachineCommandIdentity(command).CommandID
}
