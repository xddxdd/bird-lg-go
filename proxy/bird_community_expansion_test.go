package main

import (
	"fmt"
	"strings"
	"testing"
)

func TestCheckBirdCommunityExpansionBudget(t *testing.T) {
	pairItems := func(n int) string {
		parts := make([]string, n)
		for i := range parts {
			parts[i] = fmt.Sprintf("(*,%d)", i)
		}
		return strings.Join(parts, ",")
	}
	rangeItems := func(n int) string {
		parts := make([]string, n)
		for i := range parts {
			parts[i] = "(0..65534,0)"
		}
		return strings.Join(parts, ",")
	}
	nestedRangeItems := func(n int) string {
		parts := make([]string, n)
		for i := range parts {
			parts[i] = "((0+0)..(65535),0)"
		}
		return strings.Join(parts, ",")
	}
	starSecondItems := func(n int) string {
		parts := make([]string, n)
		for i := range parts {
			parts[i] = fmt.Sprintf("(%d,*)", i)
		}
		return strings.Join(parts, ",")
	}
	largeItems := func(n int) string {
		parts := make([]string, n)
		for i := range parts {
			parts[i] = "(*,*,*)"
		}
		return strings.Join(parts, ",")
	}
	extItems := func(n int) string {
		parts := make([]string, n)
		for i := range parts {
			parts[i] = "(rt,10,*)"
		}
		return strings.Join(parts, ",")
	}
	multiplyFirstItems := func(n int) string {
		parts := make([]string, n)
		for i := range parts {
			parts[i] = "(1*2,3)"
		}
		return strings.Join(parts, ",")
	}

	tests := []struct {
		name      string
		query     string
		limitedOK bool
	}{
		{"three full pair wildcards", "show route where (1,1) ~ [" + pairItems(3) + "]", true},
		{"four full pair wildcards at limit", "show route where (1,1) ~ [" + pairItems(4) + "]", true},
		{"five full pair wildcards", "show route where (1,1) ~ [" + pairItems(5) + "]", false},
		{"four 65535-wide ranges below limit", "show route where (1,1) ~ [" + rangeItems(4) + "]", true},
		{"five full-width ranges", "show route where (1,1) ~ [" + rangeItems(5) + "]", false},
		{"five nested full-width ranges", "show route where (1,1) ~ [" + nestedRangeItems(5) + "]", false},
		{"parenthesized second component counted", "show route where (1,1) ~ [(*,0),(*,1),(*,2),(*,3),(*,(4))]", false},
		{"nested arithmetic second component counted", "show route where (1,1) ~ [(*,0),(*,1),(*,2),(*,3),(*,((2+2)))]", false},
		{"function-valued second component counted", "show route where (1,1) ~ [(*,0),(*,1),(*,2),(*,3),(*,myfunc(4))]", false},
		{"nested function comma counted", "show route where (1,1) ~ [(*,0),(*,1),(*,2),(*,3),(*,myfunc(2,2))]", false},
		{"multiplication first component not counted", "show route where (1,1) ~ [" + multiplyFirstItems(9) + "]", true},
		{"multiplication second component counted", "show route where (1,1) ~ [(*,0),(*,1),(*,2),(*,3),(*,2*3)]", false},
		{"function argument set at limit", "show route where myfunc([" + pairItems(4) + "])", true},
		{"function argument set over limit", "show route where myfunc([" + pairItems(5) + "])", false},
		{"nested function set over limit", "show route where myfunc(1,otherfunc([" + pairItems(5) + "]),2)", false},
		{"method set at limit", "show route where bgp_community.filter([" + pairItems(4) + "]).len > 0", true},
		{"method set over limit", "show route where bgp_community.filter([" + pairItems(5) + "]).len > 0", false},
		{"shared budget across filters", "show route where filter(-empty-,[" + pairItems(3) + "]).len > 0 && filter(-empty-,[" + pairItems(2) + "]).len > 0", false},
		{"nested filter over limit", "show route where myfunc(filter(-empty-,[" + pairItems(5) + "]))", false},
		{"filter empty with four full wildcards", "show route where filter(-empty-, [" + pairItems(4) + "])", true},
		{"filter empty with five full wildcards", "show route where filter(-empty-, [" + pairItems(5) + "])", false},
		{"cheap star second not counted", "show route where (1,1) ~ [" + starSecondItems(9) + "]", true},
		{"large community not counted", "show route where bgp_large_community ~ [" + largeItems(9) + "]", true},
		{"extended community not counted", "show route where bgp_ext_community ~ [" + extItems(9) + "]", true},
		{"exact pair at limit", "show route where (1,1) ~ [(*,0),(*,1),(*,2),(*,3),(64512,100)]", true},
		{"second wildcard at limit", "show route where (1,1) ~ [(*,0),(*,1),(*,2),(*,3),(*,*)]", true},
		{"second range counted", "show route where (1,1) ~ [(*,0),(*,1),(*,2),(*,3),(*,1..10)]", false},
		{"mixed budget exactly at limit", "show route where (1,1) ~ [(*,0),(*,1),(*,2),(0..65535,3)]", true},
		{"mixed budget one below limit", "show route where (1,1) ~ [(*,0),(*,1),(*,2),(0..65534,3)]", true},
		{"mixed budget one over limit", "show route where (1,1) ~ [(*,0),(*,1),(*,2),(0..65534,3),(1..2,4)]", false},
		{"mixed budget exactly at limit with small range", "show route where (1,1) ~ [(*,0),(*,1),(*,2),(0..65533,3),(1..2,4)]", true},
		{"large community three-component not counted", "show route where bgp_large_community ~ [(*,1,2),(*,1,2),(*,1,2),(*,1,2),(*,1,2),(*,1,2),(*,1,2),(*,1,2),(*,1,2)]", true},
		{"comment not counted", "show route where (1,1) ~ [(*,0)] # " + pairItems(9), true},
		{"string not counted", `show route where (1,1) ~ [(*,0)] and ifname = "` + pairItems(9) + `"`, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := checkBirdQuery(tt.query, birdFilterDisabled, false); err == nil {
				t.Errorf("disabled should reject query")
			}
			err := checkBirdQuery(tt.query, birdFilterLimited, false)
			got := err == nil
			if got != tt.limitedOK {
				t.Errorf("limited allowed=%v, want %v; query=%s", got, tt.limitedOK, tt.query)
			}
			if !tt.limitedOK && (err == nil || !strings.Contains(err.Error(), "community set expansion")) {
				t.Errorf("limited rejection should be expansion error, got %v", err)
			}
			if err := checkBirdQuery(tt.query, birdFilterEnabled, false); err != nil {
				t.Errorf("enabled should allow: %v", err)
			}
		})
	}
}

func TestPairSetExpansion(t *testing.T) {
	tests := []struct {
		first string
		star  bool
		rng   bool
		want  int
	}{
		{"0..0", false, true, 1},
		{"1..2", false, true, 2},
		{"0..65535", false, true, 65536},
		{"65535..65535", false, true, 1},
		{"10..1", false, true, 65536},
		{"0..65536", false, true, 65536},
		{"A..B", false, true, 65536},
		{"1..2..3", false, true, 65536},
		{"*", true, false, 65536},
		{"1", false, false, 0},
	}
	for _, tt := range tests {
		if got := pairSetExpansion(tt.first, tt.star, tt.rng); got != tt.want {
			t.Errorf("pairSetExpansion(%q, %v, %v) = %d, want %d", tt.first, tt.star, tt.rng, got, tt.want)
		}
	}
}
