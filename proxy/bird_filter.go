package main

import (
	"fmt"
	"regexp"
	"strings"
)

type birdFilterMode int

const (
	birdFilterDisabled birdFilterMode = iota
	birdFilterLimited
	birdFilterEnabled
)

func parseBirdFilterMode(s string) (birdFilterMode, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "disabled", "off", "false", "0":
		return birdFilterDisabled, nil
	case "limited":
		return birdFilterLimited, nil
	case "enabled", "on", "true", "1":
		return birdFilterEnabled, nil
	default:
		return birdFilterDisabled, fmt.Errorf("invalid bird_limit_filters %q: expected disabled, limited, enabled, on, off, true, false, 0, or 1", s)
	}
}

func mustParseBirdFilterMode(s string) birdFilterMode {
	mode, err := parseBirdFilterMode(s)
	if err != nil {
		panic(err)
	}
	return mode
}

const (
	birdWordChars     = `A-Za-z0-9_`
	birdTypeKeywords  = `int|bool|ip|rd|mac|prefix|pair|quad|ec|lc|string|bytestring|bgpmask|bgppath|clist|eclist|lclist|route|enum`
	birdAddressPrefix = `(?:hex:(?:[0-9A-Fa-f]{2}(?::[0-9A-Fa-f]{2})*)?|(?:[0-9A-Fa-f]{2}){10,}|[0-9A-Fa-f]*:[0-9A-Fa-f:.]*|[0-9]+(?:\.[0-9]+){3}|0x[0-9A-Fa-f]+|[0-9]+)`
)

var (
	birdCommandRE       = regexp.MustCompile(`^show (protocols|route)(?: |$)`)
	birdFilterOrWhereRE = regexp.MustCompile(`(?:^|[^` + birdWordChars + `])(?:` + birdAddressPrefix + `)?(?:filter|where)(?:[^` + birdWordChars + `]|$)`)
	birdQuotedPatternRE = regexp.MustCompile(`"[^"]*[*?\\][^"]*"`)
	birdInlineFilterRE  = regexp.MustCompile(`(?s)(?:^|[^` + birdWordChars + `])(?:` + birdAddressPrefix + `)?filter\b'?(?:\s|/\*.*?\*/)*(?:\{|'(?:` + birdTypeKeywords + `)'|(?:` + birdTypeKeywords + `)(?:[^` + birdWordChars + `]|$))`)
	birdQuotedSymbolRE  = regexp.MustCompile(`'[A-Za-z0-9_.:-]+'`)
	// Strip double-quoted text and comments before checking ~. BIRD invokes
	// patmatch only for string ~ string; requiring a bracket literal on the
	// right-hand side avoids that path while keeping general where expressions.
	birdSkipTextOrCommentRE = regexp.MustCompile(`(?s)"[^"]*"|#[^\n]*|/\*.*?\*/`)
	birdLimitedTildeRE      = regexp.MustCompile(`~[ \t]*(?:$|[^[ \t])`)
)

func maskBirdQuotedSymbols(query string) string {
	return birdQuotedSymbolRE.ReplaceAllStringFunc(query, func(m string) string {
		inner := m[1 : len(m)-1]
		if inner == "filter" || inner == "where" || isBirdTypeKeyword(inner) {
			return m
		}
		return strings.Repeat(" ", len(m))
	})
}

func isBirdTypeKeyword(s string) bool {
	for _, kw := range strings.Split(birdTypeKeywords, "|") {
		if s == kw {
			return true
		}
	}
	return false
}

func checkBirdQueryAllowed(query string) error {
	return checkBirdQuery(query, setting.birdLimitFilters, setting.birdLimitPatterns)
}

func checkBirdQuery(query string, filterMode birdFilterMode, limitPatterns bool) error {
	m := birdCommandRE.FindStringSubmatch(query)
	if m == nil {
		return fmt.Errorf("only 'show protocols' and 'show route' commands are allowed")
	}
	switch m[1] {
	case "protocols":
		if limitPatterns && birdQuotedPatternRE.MatchString(query) {
			return fmt.Errorf("quoted patterns are not allowed by bird_limit_patterns")
		}
	case "route":
		if filterMode == birdFilterEnabled {
			return nil
		}
		masked := maskBirdQuotedSymbols(query)
		if filterMode == birdFilterDisabled && birdFilterOrWhereRE.MatchString(masked) {
			return fmt.Errorf("filter/where is not allowed by bird_limit_filters")
		}
		if filterMode == birdFilterLimited {
			if birdInlineFilterRE.MatchString(masked) {
				return fmt.Errorf("inline filter is not allowed by bird_limit_filters")
			}
			withoutText := birdSkipTextOrCommentRE.ReplaceAllString(query, " ")
			if birdLimitedTildeRE.MatchString(withoutText) {
				return fmt.Errorf("only bracket literals are allowed on the right side of ~ by bird_limit_filters")
			}
			if err := checkBirdCommunityExpansion(query); err != nil {
				return err
			}
		}
	}
	return nil
}
