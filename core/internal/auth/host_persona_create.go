package auth

import "context"

// PersonaUnknownError is a host assertion for an explicit name that is not a
// persona on the host when registration was refused.
type PersonaUnknownError struct {
	Name string
}

func (e *PersonaUnknownError) Error() string {
	if e == nil || e.Name == "" {
		return "persona_unknown"
	}
	return "persona_unknown: " + e.Name
}

type refusePersonaCreateKey struct{}

// WithRefusePersonaCreate makes IssueHostAgentToken reject a missing name
// instead of inserting a persona. Existing and archived names still follow
// the ordinary assertion path.
func WithRefusePersonaCreate(ctx context.Context) context.Context {
	return context.WithValue(ctx, refusePersonaCreateKey{}, true)
}

func refuseNewHostPersona(ctx context.Context) bool {
	refused, _ := ctx.Value(refusePersonaCreateKey{}).(bool)
	return refused
}
