package types

import (
	"go/ast"

	. "internal/types/errors"
)

func (check *Checker) lambdaFuncLit(T *target, x *operand, e *ast.FuncLit) {
	if !e.IsLambda {
		check.funcLit(x, e)
		return
	}

	// Standalone lambda: parameter types must be explicit.
	// Result types are inferred from return statements.
	if T == nil || T.sig == nil {
		check.funcLit(x, e)

		if x.isValid() {
			if sig, ok := x.typ().(*Signature); ok {
				sig.inferResults = true
			}
		}
		return
	}

	// Contextual lambda: use the expected callback signature.
	sig := check.lambdaSignature(e, T.sig)

	sig.scope.pos = e.Pos()
	sig.scope.end = endPos(e)

	if !check.conf.IgnoreFuncBodies && e.Body != nil {
		decl := check.decl
		iota := check.iota

		check.later(func() {
			check.funcBody(decl, "<function literal>", sig, e.Body, iota)
		}).describef(e, "func literal")
	}

	x.mode_ = value
	x.typ_ = sig
}

func (check *Checker) lambdaSignature(e *ast.FuncLit, expected *Signature) *Signature {
	ftyp := e.Type

	check.openScope(ftyp, "function")
	check.scope.isFunc = true
	defer check.closeScope()

	sig := new(Signature)
	sig.scope = check.scope

	var fields []*ast.Field
	if ftyp.Params != nil {
		fields = ftyp.Params.List
	}

	var expectedParams []*Var
	if expected.params != nil {
		expectedParams = expected.params.vars
	}

	expectedCount := len(expectedParams)

	paramCount := 0
	for _, field := range fields {
		if len(field.Names) == 0 {
			paramCount++
		} else {
			paramCount += len(field.Names)
		}
	}

	if paramCount != expectedCount {
		check.errorf(
			e,
			WrongArgCount,
			"lambda has %d parameters, want %d",
			paramCount,
			expectedCount,
		)
	}

	params := make([]*Var, 0, paramCount)
	scopePos := ftyp.End()
	paramIndex := 0

	for _, field := range fields {
		var explicitType Type

		if field.Type != nil {
			explicitType = check.varType(field.Type)
		}

		addParam := func(name *ast.Ident) {
			var paramType Type = Typ[Invalid]

			if paramIndex < expectedCount {
				paramType = expectedParams[paramIndex].typ
			}

			if explicitType != nil {
				if paramIndex >= expectedCount {
					paramType = explicitType
				} else if isValid(explicitType) && !Identical(explicitType, paramType) {
					check.errorf(
						field.Type,
						IncompatibleAssign,
						"lambda parameter type %s does not match expected type %s",
						explicitType,
						paramType,
					)
				}
			}

			var nameString string
			pos := field.Pos()

			if name != nil {
				nameString = name.Name
				pos = name.Pos()
			}

			param := newVar(
				ParamVar,
				pos,
				check.pkg,
				nameString,
				paramType,
			)

			if name != nil {
				check.declare(check.scope, name, param, scopePos)
			} else {
				check.recordImplicit(field, param)
			}

			params = append(params, param)
			paramIndex++
		}

		if len(field.Names) == 0 {
			addParam(nil)
		} else {
			for _, name := range field.Names {
				addParam(name)
			}
		}
	}

	sig.params = NewTuple(params...)

	var results []*Var

	if expected.results != nil {
		results = make([]*Var, len(expected.results.vars))

		for i, result := range expected.results.vars {
			results[i] = newVar(
				ResultVar,
				e.Pos(),
				check.pkg,
				"",
				result.typ,
			)
		}
	}

	sig.results = NewTuple(results...)
	sig.variadic = expected.variadic

	check.recordTypeAndValue(e.Type, typexpr, sig, nil)

	return sig
}
