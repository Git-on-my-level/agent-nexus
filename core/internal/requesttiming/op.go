package requesttiming

import "context"

type opKey struct{}

// WithOp attaches a label from a route registration or maintenance loop name.
func WithOp(ctx context.Context, name string) context.Context {
	return context.WithValue(ctx, opKey{}, name)
}
func Op(ctx context.Context) string {
	if op, ok := ctx.Value(opKey{}).(string); ok && op != "" {
		return op
	}
	return "unattributed"
}

func RecordRows(ctx context.Context, phase string, n int) {
	if p, _ := ctx.Value(key{}).(*Phases); p != nil {
		if p.Rows == nil {
			p.Rows = make(map[string]int)
		}
		p.Rows[phase] += n
	}
}
