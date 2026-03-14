package analyzer

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/tools/go/analysis"
)

const Doc = "checks log messages for lowercase start, English-only text, disallowed special characters, and sensitive data leaks"

var logMethods = map[string]struct{}{
	"Debug":        {},
	"Info":         {},
	"Warn":         {},
	"Error":        {},
	"Fatal":        {},
	"Panic":        {},
	"DPanic":       {},
	"Debugf":       {},
	"Infof":        {},
	"Warnf":        {},
	"Errorf":       {},
	"Fatalf":       {},
	"Panicf":       {},
	"DPanicf":      {},
	"Debugw":       {},
	"Infow":        {},
	"Warnw":        {},
	"Errorw":       {},
	"Fatalw":       {},
	"Panicw":       {},
	"DPanicw":      {},
	"Debugln":      {},
	"Infoln":       {},
	"Warnln":       {},
	"Errorln":      {},
	"Fatalln":      {},
	"Panicln":      {},
	"Log":          {},
	"LogAttrs":     {},
	"DebugContext": {},
	"InfoContext":  {},
	"WarnContext":  {},
	"ErrorContext": {},
}

// Игнорируем printf verbs вида %s, %d, %v, %+v, %q, %% и т.д.
var printfVerbRE = regexp.MustCompile(`%(?:\[[0-9]+\])?[+#0\- ]*(?:\d+|\*)?(?:\.(?:\d+|\*))?[bcdeEfFgGosqptTxXvUw%]`)

type compiledSettings struct {
	Settings
	sensitiveRegex []*regexp.Regexp
}

func New(settings Settings) *analysis.Analyzer {
	cfg := compiledSettings{Settings: settings}

	for _, pattern := range settings.SensitivePatterns {
		re, err := regexp.Compile(pattern)
		if err == nil {
			cfg.sensitiveRegex = append(cfg.sensitiveRegex, re)
		}
	}

	return &analysis.Analyzer{
		Name: "loglint",
		Doc:  Doc,
		Run: func(pass *analysis.Pass) (any, error) {
			return run(pass, cfg)
		},
	}
}

func run(pass *analysis.Pass, cfg compiledSettings) (any, error) {
	for _, file := range pass.Files {
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}

			msgIndex, ok := messageIndex(pass, call)
			if !ok || msgIndex >= len(call.Args) {
				return true
			}

			msgExpr := call.Args[msgIndex]
			msg, isConst := constString(pass, msgExpr)

			if cfg.CheckLowercase && isConst && startsWithUppercase(msg) {
				d := analysis.Diagnostic{
					Pos:      msgExpr.Pos(),
					End:      msgExpr.End(),
					Category: "lowercase",
					Message:  "log message must start with a lowercase letter",
				}
				if cfg.EnableAutofix {
					if fixed, changed := lowerFirst(msg); changed {
						d.SuggestedFixes = []analysis.SuggestedFix{
							replaceExprFix("make log message start with a lowercase letter", msgExpr, fixed),
						}
					}
				}
				pass.Report(d)
			}

			if cfg.CheckEnglish && isConst && containsNonEnglishLetters(msg) {
				d := analysis.Diagnostic{
					Pos:      msgExpr.Pos(),
					End:      msgExpr.End(),
					Category: "english",
					Message:  "log message must be in English only",
				}
				if cfg.EnableAutofix {
					if fixed, changed := stripNonEnglishLetters(msg); changed {
						d.SuggestedFixes = []analysis.SuggestedFix{
							replaceExprFix("remove non-English characters from log message", msgExpr, fixed),
						}
					}
				}
				pass.Report(d)
			}

			if cfg.CheckSpecial && isConst && containsDisallowedSpecials(msg, cfg.AllowedRunes) {
				d := analysis.Diagnostic{
					Pos:      msgExpr.Pos(),
					End:      msgExpr.End(),
					Category: "special",
					Message:  "log message must not contain special characters or emoji",
				}
				if cfg.EnableAutofix {
					if fixed, changed := stripDisallowedSpecials(msg, cfg.AllowedRunes); changed {
						d.SuggestedFixes = []analysis.SuggestedFix{
							replaceExprFix("remove special characters from log message", msgExpr, fixed),
						}
					}
				}
				pass.Report(d)
			}

			if cfg.CheckSensitive && callContainsSensitive(pass, call, cfg) {
				pass.Report(analysis.Diagnostic{
					Pos:      call.Pos(),
					End:      call.End(),
					Category: "sensitive",
					Message:  "log entry may contain sensitive data",
				})
			}

			return true
		})
	}

	return nil, nil
}

func messageIndex(pass *analysis.Pass, call *ast.CallExpr) (int, bool) {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return 0, false
	}

	if _, ok := logMethods[sel.Sel.Name]; !ok {
		return 0, false
	}

	// Вызов метода на типе: logger.Info(...), sugar.Infof(...)
	if selection, ok := pass.TypesInfo.Selections[sel]; ok {
		receiver := receiverName(selection.Recv())
		switch receiver {
		case "log/slog.Logger":
			return slogMessageIndex(sel.Sel.Name, len(call.Args))
		case "go.uber.org/zap.Logger", "go.uber.org/zap.SugaredLogger":
			if len(call.Args) == 0 {
				return 0, false
			}
			return 0, true
		default:
			return 0, false
		}
	}

	// Пакетный вызов: slog.Info(...)
	ident, ok := sel.X.(*ast.Ident)
	if !ok {
		return 0, false
	}
	used, ok := pass.TypesInfo.Uses[ident]
	if !ok {
		return 0, false
	}
	pkgName, ok := used.(*types.PkgName)
	if !ok {
		return 0, false
	}
	if pkgName.Imported().Path() != "log/slog" {
		return 0, false
	}

	return slogMessageIndex(sel.Sel.Name, len(call.Args))
}

func slogMessageIndex(method string, argsLen int) (int, bool) {
	switch method {
	case "Debug", "Info", "Warn", "Error":
		if argsLen < 1 {
			return 0, false
		}
		return 0, true
	case "DebugContext", "InfoContext", "WarnContext", "ErrorContext":
		if argsLen < 2 {
			return 0, false
		}
		return 1, true
	case "Log", "LogAttrs":
		if argsLen < 3 {
			return 0, false
		}
		return 2, true
	default:
		return 0, false
	}
}

func receiverName(t types.Type) string {
	for {
		ptr, ok := t.(*types.Pointer)
		if !ok {
			break
		}
		t = ptr.Elem()
	}

	named, ok := t.(*types.Named)
	if !ok || named.Obj() == nil || named.Obj().Pkg() == nil {
		return ""
	}

	return named.Obj().Pkg().Path() + "." + named.Obj().Name()
}

func constString(pass *analysis.Pass, expr ast.Expr) (string, bool) {
	if tv, ok := pass.TypesInfo.Types[expr]; ok && tv.Value != nil && tv.Value.Kind() == constant.String {
		return constant.StringVal(tv.Value), true
	}

	lit, ok := expr.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}

	value, err := strconv.Unquote(lit.Value)
	if err != nil {
		return "", false
	}

	return value, true
}

func replaceExprFix(message string, expr ast.Expr, replacement string) analysis.SuggestedFix {
	return analysis.SuggestedFix{
		Message: message,
		TextEdits: []analysis.TextEdit{
			{
				Pos:     expr.Pos(),
				End:     expr.End(),
				NewText: []byte(strconv.Quote(replacement)),
			},
		},
	}
}

func startsWithUppercase(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	r, _ := utf8.DecodeRuneInString(s)
	return unicode.IsLetter(r) && unicode.IsUpper(r)
}

func lowerFirst(s string) (string, bool) {
	trimmed := strings.TrimLeftFunc(s, unicode.IsSpace)
	if trimmed == "" {
		return s, false
	}

	r, size := utf8.DecodeRuneInString(trimmed)
	if !unicode.IsLetter(r) || !unicode.IsUpper(r) {
		return s, false
	}

	idx := strings.Index(s, trimmed)
	return s[:idx] + string(unicode.ToLower(r)) + trimmed[size:], true
}

func containsNonEnglishLetters(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) && r > unicode.MaxASCII {
			return true
		}
	}
	return false
}

func stripNonEnglishLetters(s string) (string, bool) {
	var b strings.Builder
	changed := false

	for _, r := range s {
		if unicode.IsLetter(r) && r > unicode.MaxASCII {
			changed = true
			continue
		}
		b.WriteRune(r)
	}

	fixed := normalizeSpaces(b.String())
	return fixed, changed && fixed != s
}

func containsDisallowedSpecials(s, allowed string) bool {
	// Игнорируем printf verbs, чтобы %s / %d / %v не считались спецсимволами.
	s = stripPrintfVerbs(s)

	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsSpace(r) {
			continue
		}
		if strings.ContainsRune(allowed, r) {
			continue
		}
		return true
	}

	return false
}

func stripDisallowedSpecials(s, allowed string) (string, bool) {
	if s == "" {
		return s, false
	}

	verbs := printfVerbRE.FindAllStringIndex(s, -1)
	if len(verbs) == 0 {
		fixed := normalizeSpaces(stripDisallowedSpecialsPlain(s, allowed))
		return fixed, fixed != s
	}

	var b strings.Builder
	last := 0

	for _, match := range verbs {
		start, end := match[0], match[1]

		if start > last {
			b.WriteString(stripDisallowedSpecialsPlain(s[last:start], allowed))
		}

		// printf verb сохраняем как есть
		b.WriteString(s[start:end])
		last = end
	}

	if last < len(s) {
		b.WriteString(stripDisallowedSpecialsPlain(s[last:], allowed))
	}

	fixed := normalizeSpaces(b.String())
	return fixed, fixed != s
}

func stripDisallowedSpecialsPlain(s, allowed string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsSpace(r) || strings.ContainsRune(allowed, r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func normalizeSpaces(s string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(s)), " ")
}

func callContainsSensitive(pass *analysis.Pass, call *ast.CallExpr, cfg compiledSettings) bool {
	for _, arg := range call.Args {
		if exprContainsSensitive(pass, arg, cfg) {
			return true
		}
	}
	return false
}

func exprContainsSensitive(pass *analysis.Pass, expr ast.Expr, cfg compiledSettings) bool {
	if value, ok := constString(pass, expr); ok && textMatchesSensitive(value, cfg) {
		return true
	}

	found := false
	ast.Inspect(expr, func(n ast.Node) bool {
		if found || n == nil {
			return false
		}

		switch x := n.(type) {
		case *ast.BasicLit:
			if x.Kind == token.STRING {
				if v, err := strconv.Unquote(x.Value); err == nil && textMatchesSensitive(v, cfg) {
					found = true
					return false
				}
			}
		case *ast.Ident:
			if textMatchesSensitive(x.Name, cfg) {
				found = true
				return false
			}
		case *ast.SelectorExpr:
			if textMatchesSensitive(x.Sel.Name, cfg) {
				found = true
				return false
			}
		}

		return true
	})

	return found
}

var camelBoundary = regexp.MustCompile(`([a-z0-9])([A-Z])`)
var nonAlphaNum = regexp.MustCompile(`[^a-zA-Z0-9]+`)

func textMatchesSensitive(s string, cfg compiledSettings) bool {
	normalized := " " + normalizePhrase(s) + " "

	for _, keyword := range cfg.SensitiveKeywords {
		normKeyword := strings.TrimSpace(normalizePhrase(keyword))
		if normKeyword == "" {
			continue
		}

		if strings.Contains(normalized, " "+normKeyword+" ") {
			return true
		}
	}

	for _, re := range cfg.sensitiveRegex {
		if re.MatchString(s) {
			return true
		}
	}

	return false
}

func normalizePhrase(s string) string {
	if s == "" {
		return ""
	}

	s = camelBoundary.ReplaceAllString(s, `${1} ${2}`)
	s = strings.ToLower(s)
	s = nonAlphaNum.ReplaceAllString(s, " ")

	return strings.Join(strings.Fields(s), " ")
}

func stripPrintfVerbs(s string) string {
	if s == "" {
		return s
	}
	return printfVerbRE.ReplaceAllString(s, "")
}
