package dao

import (
	"strconv"
	"strings"
)

// Operator is a query comparison operator, mirroring Rust's
// dao::document::Operator.
type Operator int

const (
	OpEq Operator = iota
	OpGt
	OpGte
	OpLt
	OpLte
	OpInside
	OpContains
	OpStartswith
	OpEndswith
	OpRegex
)

// parseExpression parses an expression string such as "$gt:2", "$!eq:red",
// or "apple" into (operator, negated, subject).
func parseExpression(expression string) (Operator, bool, string) {
	var negate bool
	var opStart int
	switch {
	case strings.HasPrefix(expression, "$!"):
		negate, opStart = true, 2
	case strings.HasPrefix(expression, "$"):
		negate, opStart = false, 1
	default:
		return OpEq, false, expression
	}

	rest := expression[opStart:]
	colon := strings.IndexByte(rest, ':')
	if colon < 0 {
		return OpEq, negate, rest
	}
	opStr := rest[:colon]
	subject := rest[colon+1:]

	switch strings.ToUpper(opStr) {
	case "EQ":
		return OpEq, negate, subject
	case "GT":
		return OpGt, negate, subject
	case "GTE":
		return OpGte, negate, subject
	case "LT":
		return OpLt, negate, subject
	case "LTE":
		return OpLte, negate, subject
	case "INSIDE":
		return OpInside, negate, subject
	case "CONTAINS":
		return OpContains, negate, subject
	case "STARTSWITH":
		return OpStartswith, negate, subject
	case "ENDSWITH":
		return OpEndswith, negate, subject
	case "REGEX":
		return OpRegex, negate, subject
	default:
		return OpEq, negate, subject
	}
}

type coercedKind int

const (
	coercedInt coercedKind = iota
	coercedFloat
	coercedStr
)

type coercedValue struct {
	kind coercedKind
	i    int64
	f    float64
	s    string
}

func coerce(s string) coercedValue {
	if i, err := strconv.ParseInt(s, 10, 64); err == nil {
		return coercedValue{kind: coercedInt, i: i}
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return coercedValue{kind: coercedFloat, f: f}
	}
	return coercedValue{kind: coercedStr, s: s}
}

func (c coercedValue) asFloat() float64 {
	if c.kind == coercedInt {
		return float64(c.i)
	}
	return c.f
}

// compareCoerced compares a and b, coercing numeric strings to int/float as
// Rust's `coerce`/`compare_coerced` do. Returns -1, 0, or 1, or -2 if the
// values are not comparable (e.g. a string compared to a number).
func compareCoerced(a, b string) int {
	ca, cb := coerce(a), coerce(b)
	if ca.kind == coercedStr || cb.kind == coercedStr {
		if ca.kind != coercedStr || cb.kind != coercedStr {
			return -2
		}
		switch {
		case ca.s < cb.s:
			return -1
		case ca.s > cb.s:
			return 1
		default:
			return 0
		}
	}
	af, bf := ca.asFloat(), cb.asFloat()
	switch {
	case af < bf:
		return -1
	case af > bf:
		return 1
	default:
		return 0
	}
}
