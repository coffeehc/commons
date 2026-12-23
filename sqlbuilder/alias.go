package sqlbuilder

import "strings"

type aliasDefinition struct {
	openJoin   bool
	joinPrefix string
}

func (alias aliasDefinition) handle(colName string) string {
	colName = strings.TrimSpace(colName)
	if alias.openJoin {
		if !strings.Contains(colName, ".") {
			colName = "t." + colName
		} else if alias.joinPrefix != "" && strings.HasPrefix(colName, alias.joinPrefix) {
			colName = "t1." + strings.TrimPrefix(colName, alias.joinPrefix)
		}
	}
	return quoteIdentifier(colName)
}

// 关联侧没有显式限定名时，仍应引用关联表而非主表。
func (alias aliasDefinition) joinColumn(colName string) string {
	if !strings.Contains(colName, ".") {
		return quoteIdentifier("t1." + colName)
	}
	return alias.handle(colName)
}

func (alias aliasDefinition) handleProjection(projection string) string {
	projection = strings.TrimSpace(projection)
	if parts := strings.Fields(projection); len(parts) == 3 && strings.EqualFold(parts[1], "as") && isIdentifierReference(parts[0]) && (isIdentifierPart(parts[2]) || isQuotedIdentifierPart(parts[2])) {
		return alias.handle(parts[0]) + " AS " + quoteIdentifier(parts[2])
	}
	if !isIdentifierReference(projection) {
		return projection
	}
	return alias.handle(projection)
}

func quoteIdentifier(identifier string) string {
	parts := strings.Split(identifier, ".")
	for index, part := range parts {
		part = strings.TrimSpace(part)
		if part == "*" {
			continue
		}
		if isQuotedIdentifierPart(part) {
			parts[index] = part
			continue
		}
		parts[index] = "`" + strings.ReplaceAll(part, "`", "``") + "`"
	}
	return strings.Join(parts, ".")
}

func isIdentifierReference(identifier string) bool {
	parts := strings.Split(identifier, ".")
	for _, part := range parts {
		if part != "*" && !isIdentifierPart(part) && !isQuotedIdentifierPart(part) {
			return false
		}
	}
	return true
}

func isQuotedIdentifierPart(part string) bool {
	if len(part) < 2 {
		return false
	}
	return part[0] == '`' && part[len(part)-1] == '`' || part[0] == '"' && part[len(part)-1] == '"'
}

func isIdentifierPart(part string) bool {
	if part == "" {
		return false
	}
	for index := 0; index < len(part); index++ {
		character := part[index]
		if character == '_' || character == '$' || character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z' || index > 0 && character >= '0' && character <= '9' {
			continue
		}
		return false
	}
	return true
}

// splitProjections 只在投影列表顶层切分，保留函数参数和字符串内的逗号。
func splitProjections(s string) []string {
	var parts []string
	start, depth := 0, 0
	var quoted byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quoted != 0 {
			if c == quoted {
				if i+1 < len(s) && s[i+1] == c {
					i++
				} else {
					quoted = 0
				}
			}
			continue
		}
		switch c {
		case '\'', '"', '`':
			quoted = c
		case '(', '[':
			depth++
		case ')', ']':
			depth--
		case ',':
			if depth == 0 {
				parts = append(parts, s[start:i])
				start = i + 1
			}
		}
	}
	return append(parts, s[start:])
}
