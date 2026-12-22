package traverse

import (
	"strings"
	"unicode"

	"github.com/winezer0/parser/basetypes"
)

type javaMethodDispatchParameter struct {
	position int
	typeName string
	variadic bool
	valid    bool
}

type javaMethodDispatchSignature struct {
	parameterTypes []string
	valid          bool
}

// javaMethodDispatchSignatures derives signatures from actual Java method parameter bindings.
func javaMethodDispatchSignatures(nodesByID map[string]*basetypes.Node, edges []*basetypes.Edge) map[string]javaMethodDispatchSignature {
	positionsByMethod := make(map[string]map[int]javaMethodDispatchParameter)
	invalidMethods := make(map[string]bool)
	for _, edge := range edges {
		if edge == nil || edge.Kind != basetypes.EdgeParamOf {
			continue
		}
		method := nodesByID[edge.To]
		if method == nil || method.Kind != basetypes.KindMethod || method.Language != basetypes.LanguageJava {
			continue
		}
		parameterNode := nodesByID[edge.From]
		if parameterNode != nil && parameterNode.Kind == basetypes.KindGenericParam {
			continue
		}
		// Resolve only parameters actually bound to Java methods. The parameter's
		// own language may be unknown and must not determine applicability.
		parameter, ok := javaDispatchParameter(parameterNode)
		if !ok || !parameter.valid {
			invalidMethods[method.ID] = true
			continue
		}
		if positionsByMethod[method.ID] == nil {
			positionsByMethod[method.ID] = make(map[int]javaMethodDispatchParameter)
		}
		if _, exists := positionsByMethod[method.ID][parameter.position]; exists {
			invalidMethods[method.ID] = true
			continue
		}
		positionsByMethod[method.ID][parameter.position] = parameter
	}

	signatures := make(map[string]javaMethodDispatchSignature)
	for _, method := range nodesByID {
		if method == nil || method.Kind != basetypes.KindMethod || method.Language != basetypes.LanguageJava {
			continue
		}
		positioned := positionsByMethod[method.ID]
		if invalidMethods[method.ID] || len(positioned) == 0 && !javaMethodHasExactZeroArity(method) {
			signatures[method.ID] = javaMethodDispatchSignature{}
			continue
		}
		parameterCount := len(positioned)
		if !javaMethodDispatchArityMatches(method, parameterCount) {
			signatures[method.ID] = javaMethodDispatchSignature{}
			continue
		}
		parameterTypes := make([]string, parameterCount)
		valid := true
		for position := 1; position <= parameterCount; position++ {
			parameter, exists := positioned[position]
			if !exists || parameter.typeName == "" || parameter.variadic && position != parameterCount {
				valid = false
				break
			}
			parameterTypes[position-1] = parameter.typeName
		}
		if valid {
			signatures[method.ID] = javaMethodDispatchSignature{parameterTypes: parameterTypes, valid: true}
		} else {
			signatures[method.ID] = javaMethodDispatchSignature{}
		}
	}
	return signatures
}

// javaDispatchParameter reads the same typed facts for an admitted Java parameter binding.
func javaDispatchParameter(node *basetypes.Node) (javaMethodDispatchParameter, bool) {
	if node == nil || node.Kind != basetypes.KindParam {
		return javaMethodDispatchParameter{}, false
	}
	position, positionOK := javaDispatchMetadataPosition(node.Meta[basetypes.MetaPosition])
	rawType, typeOK := node.Meta[basetypes.MetaType].(string)
	variadic, _ := node.Meta[basetypes.MetaVariadic].(bool)
	typeName := normalizeJavaDispatchParameterType(rawType, variadic)
	return javaMethodDispatchParameter{
		position: position, typeName: typeName, variadic: variadic,
		valid: positionOK && typeOK && typeName != "",
	}, true
}

func compatibleJavaMethodDispatchSignature(left, right *basetypes.Node, signatures map[string]javaMethodDispatchSignature) bool {
	leftJava := left != nil && left.Language == basetypes.LanguageJava
	rightJava := right != nil && right.Language == basetypes.LanguageJava
	if !leftJava && !rightJava {
		return true
	}
	if !leftJava || !rightJava {
		return false
	}
	leftSignature, leftOK := signatures[left.ID]
	rightSignature, rightOK := signatures[right.ID]
	if !leftOK || !rightOK || !leftSignature.valid || !rightSignature.valid || len(leftSignature.parameterTypes) != len(rightSignature.parameterTypes) {
		return false
	}
	for index := range leftSignature.parameterTypes {
		if leftSignature.parameterTypes[index] != rightSignature.parameterTypes[index] {
			return false
		}
	}
	return true
}

func normalizeJavaDispatchParameterType(raw string, variadic bool) string {
	var normalized strings.Builder
	genericDepth := 0
	for _, character := range raw {
		switch character {
		case '<':
			genericDepth++
			continue
		case '>':
			if genericDepth == 0 {
				return ""
			}
			genericDepth--
			continue
		}
		if genericDepth == 0 && !unicode.IsSpace(character) {
			normalized.WriteRune(character)
		}
	}
	if genericDepth != 0 {
		return ""
	}
	typeName := strings.ReplaceAll(normalized.String(), "...", "[]")
	if variadic && !strings.HasSuffix(typeName, "[]") {
		typeName += "[]"
	}
	return typeName
}

func javaDispatchMetadataPosition(value any) (int, bool) {
	switch position := value.(type) {
	case int:
		return position, position > 0
	case int32:
		return int(position), position > 0
	case int64:
		return int(position), position > 0
	case uint:
		return int(position), position > 0
	case uint32:
		return int(position), position > 0
	case uint64:
		return int(position), position > 0 && uint64(int(position)) == position
	case float64:
		integer := int(position)
		return integer, position > 0 && float64(integer) == position
	default:
		return 0, false
	}
}

func javaMethodHasExactZeroArity(method *basetypes.Node) bool {
	return method != nil && method.ArgCount != nil && method.ArgCount.Max != nil && method.ArgCount.Min == 0 && *method.ArgCount.Max == 0
}

func javaMethodDispatchArityMatches(method *basetypes.Node, parameterCount int) bool {
	if method == nil || method.ArgCount == nil || method.ArgCount.Max == nil {
		return true
	}
	if method.ArgCount.Min == *method.ArgCount.Max {
		return method.ArgCount.Min == parameterCount
	}
	return true
}
