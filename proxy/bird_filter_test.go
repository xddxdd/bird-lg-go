package main

import "testing"

func TestCheckBirdQueryCommandAllowed(t *testing.T) {
	tests := []struct {
		name     string
		query    string
		expected bool
	}{
		{"show protocols with params", "show protocols all", true},
		{"show protocols exact match", "show protocols", true},
		{"show protocols with single space", "show protocols ", true},
		{"show route with params", "show route for 1.2.3.4", true},
		{"show route exact match", "show route", true},
		{"show route with single space", "show route ", true},
		{"show status - forbidden", "show status", false},
		{"configure - forbidden", "configure", false},
		{"reload - forbidden", "reload", false},
		{"empty string", "", false},
		{"just show", "show", false},
		{"show protocol - missing s", "show protocol all", false},
		{"show protocolsaaa - no space", "show protocolsaaa", false},
		{"show router - route extension", "show router", false},
		{"show routes - route extension", "show routes", false},
		{"case sensitive", "Show Protocols all", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := checkBirdQuery(tt.query, birdFilterLimited, false) == nil
			if result != tt.expected {
				t.Errorf("got %v, want %v", result, tt.expected)
			}
		})
	}
}

func TestParseBirdFilterMode(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want birdFilterMode
	}{
		{"disabled", birdFilterDisabled},
		{"off", birdFilterDisabled},
		{"false", birdFilterDisabled},
		{"0", birdFilterDisabled},
		{"limited", birdFilterLimited},
		{"enabled", birdFilterEnabled},
		{"on", birdFilterEnabled},
		{"true", birdFilterEnabled},
		{"1", birdFilterEnabled},
		{"LIMITED", birdFilterLimited},
	} {
		got, err := parseBirdFilterMode(tc.in)
		if err != nil || got != tc.want {
			t.Errorf("parseBirdFilterMode(%q) = %v, %v; want %v", tc.in, got, err, tc.want)
		}
	}
	if _, err := parseBirdFilterMode("bogus"); err == nil {
		t.Errorf("expected invalid mode error")
	}
}

func TestCheckBirdQueryFilterPolicy(t *testing.T) {
	tests := []struct {
		name     string
		query    string
		disabled bool
		limited  bool
	}{
		{"plain show route", "show route", true, true},
		{"route for", "show route for 1.2.3.4", true, true},
		{"route table all not intercepted", "show route table all", true, true},
		{"route export not intercepted", "show route export bgp", true, true},
		{"show protocols quoted pattern not intercepted", `show protocols "where filter {"`, true, true},
		{"named filter disabled", "show route filter myfilter", false, true},
		{"named filter with filter in name allowed limited", "show route filter my_filter", false, true},
		{"named filter with space", "show route filter 'my-filter'", false, true},
		{"named filter type-prefixed ip-transit", `show route filter 'ip-transit'`, false, true},
		{"named filter type-prefixed prefix.export", `show route filter 'prefix.export'`, false, true},
		{"named filter type-prefixed route:customer", `show route filter 'route:customer'`, false, true},
		{"where disabled", "show route where net ~ [ 10.0.0.0/8 ]", false, true},
		{"where prefix range allowed in limited", "show route where net ~ [ 10.0.0.0/8{16,24} ]", false, true},
		{"inline filter", "show route filter { accept; }", false, false},
		{"inline filter no spaces", "show route filter{accept;}", false, false},
		{"inline filter with comment", "show route filter/*c*/{accept;}", false, false},
		{"inline filter apostrophe keyword", "show route 'filter'{accept;}", false, false},
		{"inline filter with vars", "show route filter int x; { accept; }", false, false},
		{"where function named filter", "show route where FILTER(1, 2) = 3", false, true},
		// Comments are intentionally not stripped before checking. Matching keywords
		// inside comments and rejecting them is expected false-positive behavior.
		{"comment filter false positive", `show route for 1.2.3.4 # filter {`, false, false},
		{"comment where false positive", `show route for 1.2.3.4 # where`, false, true},
		{"protocol name containing where allowed", `show route protocol somewhere`, true, true},
		{"protocol name containing filter allowed", `show route protocol myfilter`, true, true},
		{"protocol name hyphen where allowed", `show route protocol 'where-ever'`, true, true},
		{"protocol name hyphen filter allowed", `show route protocol 'my-filter'`, true, true},
		{"protocol name address-shaped 123filter allowed", `show route protocol '123filter'`, true, true},
		{"protocol name address-shaped abc:where allowed", `show route protocol 'abc:where'`, true, true},
		{"export name address-shaped 0x12filter allowed", `show route export '0x12filter'`, true, true},
		{"protocol name address-shaped ipv4where allowed", `show route protocol '192.0.2.1where'`, true, true},
		{"export name containing where allowed", `show route export 'somewhere'`, true, true},
		{"export name containing filter allowed", `show route export myfilter`, true, true},
		{"named filter with where in name allowed limited", `show route filter 'where-ever'`, false, true},
		{"multiple filter vars inline", `show route filter int x; int y; prefix set z; { accept; }`, false, false},
		{"multiple filter vars with comments", `show route filter/*a*/int x;/*b*/int y;/*c*/{ accept; }`, false, false},
		{"multiple repeated block comments", `show route filter /*a*//*b*/int x; /*c*//*d*/int y; { accept; }`, false, false},
		{"apostrophe declaration types", `show route filter 'int' x; 'prefix' 'set' z; { accept; }`, false, false},
		{"where lowercase filter function allowed limited", `show route where filter(1, 2) = 3`, false, true},
		{"filtered route allowed disabled", `show route filtered protocol 'peer1' all`, true, true},
		{"IPv4 adjacent where rejected disabled", `show route for 1.2.3.4where 1 = 1`, false, true},
		{"IPv6 term immediately after where rejected disabled", `show route where::1 = ::1`, false, true},
		{"decimal adjacent where rejected disabled", `show route for 123where 1 = 1`, false, true},
		{"hex adjacent where rejected disabled", `show route for 0xdeadwhere 1 = 1`, false, true},
		{"decimal adjacent filter rejected disabled", `show route for 123filter my_filter`, false, true},
		{"hex adjacent filter rejected disabled", `show route for 0xdeadfilter my_filter`, false, true},
		{"quoted where keyword rejected disabled", `show route 'where' net ~ [ 127.0.0.0/8 ]`, false, true},
		{"combined quoted filter and quoted declaration limited", `show route 'filter' 'int' x; { accept; }`, false, false},
		{"combined quoted filter and unquoted declaration limited", `show route 'filter' int x; { accept; }`, false, false},
		{"combined unquoted filter and quoted declaration limited", `show route filter 'int' x; { accept; }`, false, false},
		{"BYTETEXT hex where rejected disabled", `show route evpn ead 1:2 3 hex:aabbccddeeff0011223awhere 1 = 1`, false, true},
		{"BYTETEXT hex inline filter rejected limited", `show route evpn ead 1:2 3 hex:aabbccddeeff0011223afilter{accept;}`, false, false},
		{"BYTETEXT hex colon where rejected disabled", `show route evpn ead 1:2 3 hex:01:02:03:04:05:06:07:08:09:0awhere 1 = 1`, false, true},
		{"BYTETEXT colonless where rejected disabled", `show route 00112233445566778899aabbccddeeffwhere 1 = 1`, false, true},
		{"BYTETEXT colonless inline filter rejected limited", `show route 00112233445566778899aabbccddeefffilter{accept;}`, false, false},
		{"where string pattern rejected limited", `show route where "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" ~ "*a*a*a*a*a*a*a*a*a*a*a*a*a*a*a*a*b"`, false, false},
		{"where format pattern rejected limited", `show route where format([= * * =]) ~ "*a*a*a*a*a*a*a*a*a*a*a*a*a*a*a*a*b"`, false, false},
		{"where string attribute pattern rejected limited", `show route where ifname ~ "eth*"`, false, false},
		{"where string symbol pattern rejected limited", `show route where ifname ~ some_string_constant`, false, false},
		{"where function pattern rejected limited", `show route where myfunc() ~ "pattern"`, false, false},
		{"where mixed pattern rejected limited", `show route where net ~ [ 10.0.0.0/8 ] and ifname ~ "eth*"`, false, false},
		{"where path mask allowed limited", `show route where bgp_path ~ [= * 64512 * =]`, false, true},
		{"where community set allowed limited", `show route where bgp_community ~ [(64512,100)]`, false, true},
		{"where plain comparison allowed limited", `show route where bgp_path.len > 3`, false, true},
		{"where string equality allowed limited", `show route where ifname = "eth0"`, false, true},
		{"where arithmetic comparison allowed limited", `show route where 1 < 2`, false, true},
		{"where prefix set plus comparison allowed limited", `show route where net ~ [ 10.0.0.0/8 ] and 1 < 2`, false, true},
		{"where function rhs rejected limited", `show route where ifname ~ format(bgp_path)`, false, false},
		{"where not-match function rhs rejected limited", `show route where ifname !~ format(bgp_path)`, false, false},
		{"where nested function rhs rejected limited", `show route where ifname ~ myfunc(otherfunc(1,2))`, false, false},
		{"where function wrapping string pattern rejected limited", `show route where myfunc(ifname ~ "eth*")`, false, false},
		{"where function wrapping format pattern rejected limited", `show route where myfunc(ifname ~ format(bgp_path))`, false, false},
		{"where function wrapping bracket match allowed limited", `show route where myfunc(net ~ [10.0.0.0/8])`, false, true},
		{"where function lhs bracket rhs allowed limited", `show route where myfunc(1,2) ~ [1,2,3]`, false, true},
		{"where not-match prefix set allowed limited", `show route where net !~ [10.0.0.0/8{16,24}]`, false, true},
		{"where path mask not-match allowed limited", `show route where bgp_path !~ [= * 64512 * =]`, false, true},
		{"where parenthesized bracket rhs rejected limited", `show route where net ~ ([10.0.0.0/8])`, false, false},
		{"where comment before bracket rhs allowed limited", `show route where net ~ /* comment */ [10.0.0.0/8]`, false, true},
		{"where comment before string rhs rejected limited", `show route where ifname ~ /* comment */ "eth*"`, false, false},
		{"where format equality allowed limited", `show route where format(bgp_path) = "abc"`, false, true},
		{"where trailing comment tilde allowed limited", `show route where net ~ [10.0.0.0/8] # ~ myfunc()`, false, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := checkBirdQuery(tt.query, birdFilterDisabled, false) == nil; got != tt.disabled {
				t.Errorf("disabled mode = %v, want %v", got, tt.disabled)
			}
			if got := checkBirdQuery(tt.query, birdFilterLimited, false) == nil; got != tt.limited {
				t.Errorf("limited mode = %v, want %v", got, tt.limited)
			}
			if got := checkBirdQuery(tt.query, birdFilterEnabled, false) == nil; !got {
				t.Errorf("enabled mode should allow")
			}
		})
	}
}

func TestCheckBirdQueryPatternLimit(t *testing.T) {
	tests := []struct {
		name    string
		query   string
		blocked bool
	}{
		{"no args", "show protocols", false},
		{"all", "show protocols all", false},
		{"plain symbol", "show protocols all bgp", false},
		{"apostrophe plain symbol", "show protocols all 'bgp'", false},
		{"quoted plain name", `show protocols all "bgp"`, false},
		// Comment text is checked as raw input, so wildcard-looking text in a comment
		// is intentionally rejected as an expected false positive.
		{"quoted plain name with comment containing wildcard false positive", `show protocols "bgp" # "*"`, true},
		{"quoted star pattern", `show protocols "bgp*"`, true},
		{"quoted question pattern", `show protocols all "bgp?"`, true},
		{"quoted escape pattern", `show protocols "bgp\\*"`, true},
		{"quoted backslash-only pattern", `show protocols "bgp\\"`, true},
		{"pattern after comment", `show protocols all /*c*/ "bgp*"`, true},
		{"show route quoted text unaffected", `show route for 1.2.3.4 # "*"`, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := checkBirdQuery(tt.query, birdFilterLimited, true) == nil; got == tt.blocked {
				t.Errorf("limit=true allowed = %v, want %v", got, !tt.blocked)
			}
			if got := checkBirdQuery(tt.query, birdFilterLimited, false) == nil; !got {
				t.Errorf("limit=false should allow %q", tt.query)
			}
		})
	}
}

func TestCheckBirdQueryAddressBoundary(t *testing.T) {
	query := "show route for ::deadwhere 1 = 1"
	if err := checkBirdQuery(query, birdFilterDisabled, true); err == nil {
		t.Errorf("IPv6 literal adjacent to where should be detected as where option")
	}
}
