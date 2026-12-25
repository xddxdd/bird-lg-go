package main

import (
	"fmt"
	"strconv"
	"strings"
)

const (
	birdMaxCommunityExpansionEntries = 65536 * 4
	birdMaxPairSetExpansion          = 65536
)

type birdCommunityPairFrame struct {
	start       int
	comma       int
	commaCount  int
	firstStar   bool
	firstOther  bool
	firstRange  bool
	secondStar  bool
	secondOther bool
	brackets    int
	braces      int
}

// checkBirdCommunityExpansion caps parse-time expansion of pair/community set
// items. Only two-component pair items using (*, N) or (A..B, N) expand;
// extended and large communities are stored as ranges and are not counted.
func checkBirdCommunityExpansion(query string) error {
	clean := birdSkipTextOrCommentRE.ReplaceAllString(query, " ")
	var stack []birdCommunityPairFrame
	total := 0

	for i := 0; i < len(clean); i++ {
		c := clean[i]
		if len(stack) == 0 {
			if c == '(' {
				stack = append(stack, birdCommunityPairFrame{start: i, comma: -1})
			}
			continue
		}
		f := &stack[len(stack)-1]

		switch c {
		case '(':
			if f.commaCount == 0 {
				f.firstOther = true
			} else {
				f.secondOther = true
			}
			stack = append(stack, birdCommunityPairFrame{start: i, comma: -1})
			continue
		case ')':
			frame := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if frame.commaCount != 1 || (frame.secondStar && !frame.secondOther) {
				continue
			}
			if !frame.firstStar && !frame.firstRange {
				continue
			}
			first := clean[frame.start+1 : frame.comma]
			total += pairSetExpansion(first, frame.firstStar && !frame.firstOther, frame.firstRange)
			if total > birdMaxCommunityExpansionEntries {
				return fmt.Errorf("community set expansion exceeds %d entries by bird_limit_filters", birdMaxCommunityExpansionEntries)
			}
			continue
		case '[':
			if f.commaCount == 0 {
				f.firstOther = true
			} else {
				f.secondOther = true
			}
			f.brackets++
			continue
		case ']':
			if f.brackets > 0 {
				f.brackets--
			}
			continue
		case '{':
			if f.commaCount == 0 {
				f.firstOther = true
			} else {
				f.secondOther = true
			}
			f.braces++
			continue
		case '}':
			if f.braces > 0 {
				f.braces--
			}
			continue
		}

		if f.brackets > 0 || f.braces > 0 {
			continue
		}
		if c == ',' {
			if f.commaCount == 0 {
				f.comma = i
			}
			f.commaCount++
			continue
		}
		if f.commaCount == 0 {
			if c == '*' {
				f.firstStar = true
			} else if c != ' ' && c != '\t' && c != '\n' && c != '\r' {
				f.firstOther = true
			}
			if c == '.' && i+1 < len(clean) && clean[i+1] == '.' {
				f.firstRange = true
			}
			continue
		}
		if c == '*' {
			f.secondStar = true
		} else if c != ' ' && c != '\t' && c != '\n' && c != '\r' {
			f.secondOther = true
		}
	}
	return nil
}

func pairSetExpansion(first string, star, hasRange bool) int {
	if star {
		return birdMaxPairSetExpansion
	}
	if !hasRange {
		return 0
	}
	first = strings.TrimSpace(first)
	if len(first) > 64 {
		return birdMaxPairSetExpansion
	}
	parts := strings.Split(first, "..")
	if len(parts) != 2 {
		return birdMaxPairSetExpansion
	}
	lo, errLo := strconv.ParseUint(strings.TrimSpace(parts[0]), 10, 16)
	hi, errHi := strconv.ParseUint(strings.TrimSpace(parts[1]), 10, 16)
	if errLo != nil || errHi != nil || hi < lo {
		return birdMaxPairSetExpansion
	}
	return int(hi - lo + 1)
}
