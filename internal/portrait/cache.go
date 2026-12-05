package portrait

type stringPair struct{ a, b string }

var (
	boxedKeys  = map[string]any{}
	joinedKeys = map[stringPair]string{}
	maxBoxed   = 4096
	maxJoined  = 2048
)

func BoxKey(s string) any {
	if k, ok := boxedKeys[s]; ok {
		return k
	}
	if len(boxedKeys) >= maxBoxed {
		clear(boxedKeys)
	}
	boxedKeys[s] = s
	return s
}

func JoinKey(a, b string) string {
	k := stringPair{a, b}
	if s, ok := joinedKeys[k]; ok {
		return s
	}
	if len(joinedKeys) >= maxJoined {
		clear(joinedKeys)
	}
	s := a + b
	joinedKeys[k] = s
	return s
}
