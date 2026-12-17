package main

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
)

// Fixture data from https://github.com/ruby/did_you_mean/tree/v1.6.3/test
// Copyright (c) 2014-2016 Yuki Nishijima
// Original score fixtures copyright (c) 2014 Jian Weihang.
//
// MIT License
//
// Permission is hereby granted, free of charge, to any person obtaining
// a copy of this software and associated documentation files (the
// "Software"), to deal in the Software without restriction, including
// without limitation the rights to use, copy, modify, merge, publish,
// distribute, sublicense, and/or sell copies of the Software, and to
// permit persons to whom the Software is furnished to do so, subject to
// the following conditions:
//
// The above copyright notice and this permission notice shall be
// included in all copies or substantial portions of the Software.
//
// THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND,
// EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF
// MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT.
// IN NO EVENT SHALL THE AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY
// CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER IN AN ACTION OF CONTRACT,
// TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN CONNECTION WITH THE
// SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.

// test/edit_distance/test_jaro_winkler.rb (ASCII cases).
func TestRubyJaroWinkler(t *testing.T) {
	for _, test := range []struct {
		left, right string
		want        float64
	}{
		{"henka", "henkan", 0.9667},
		{"al", "al", 1},
		{"martha", "marhta", 0.9611},
		{"jones", "johnson", 0.8324},
		{"abcvwxyz", "zabcvwxy", 0.9167},
		{"abcvwxyz", "cabvwxyz", 0.9583},
		{"dwayne", "duane", 0.84},
		{"dixon", "dicksonx", 0.8133},
		{"fvie", "ten", 0},
		{"does_exist", "doesnt_exist", 0.9067},
		{"x", "x", 1},
	} {
		if got := math.Round(jaroWinkler(test.left, test.right)*1e4) / 1e4; got != test.want {
			t.Errorf("jaroWinkler(%q, %q) = %v, want %v", test.left, test.right, got, test.want)
		}
	}
}

// did_you_mean 1.6.3, test/test_spell_checker.rb. Preserve dictionary order.
func TestRubySpellChecker(t *testing.T) {
	classes := "GroupMembership GroupMembershipPolicy GroupMembershipDecorator GroupMembershipSerializer GroupHelper Group GroupMailer NullGroupMembership"
	names := "first_name_change first_name_changed? first_name_will_change!"
	for _, test := range []struct{ input, dictionary, want string }{
		{"doo", "foo fork", "foo"},
		{"meail", "email fail eval", "email"},
		{"fial", "email fail eval", "fail"},
		{"afil", "email fail eval", "fail"},
		{"eavl", "email fail eval", "eval"},
		{"veal", "email fail eval", "eval"},
		{"suv!", "sub gsub sub!", "sub!"},
		{"suv", "sub gsub sub!", "sub"},
		{"FOo", "Foo FOo", "Foo"},
		{"gsuv!", "sub gsub gsub!", "gsub! gsub"},
		{"ssub!", "sub sub! gsub gsub!", "sub! sub gsub!"},
		{"group", "groups group_url groups_url group_path", "groups"},
		{"GroupMemberhip", classes, "GroupMembership"},
		{"GroupMemberhipDecorator", classes, "GroupMembershipDecorator"},
		{"first_name_change!", names, names},
		{"product_path", "proc", ""},
		{"fooo", "fork", ""},
		{"dependents", "descendants", "descendants"},
		{"drag", "drag_to", "drag_to"},
		{"set_result", "set_result_count", "set_result_count"},
		{"name123456", "name12 name123 name1234 name12345 name123456", "name12345 name1234 name123"},
		// Ruby symbols become their spelling at the Go boundary.
		{"input", "input", ""}, // string/string
		{"input", "input", ""}, // string/symbol
		{"input", "input", ""}, // symbol/string
	} {
		t.Run(test.input, func(t *testing.T) {
			matches := spellingMatches(test.input, slices.Values(strings.Fields(test.dictionary)))
			var got []string
			for _, match := range matches {
				got = append(got, match.name)
			}
			if !slices.Equal(got, strings.Fields(test.want)) {
				t.Errorf("corrections = %q, want %q", got, test.want)
			}
		})
	}
}

func TestClosestName(t *testing.T) {
	for _, test := range []struct{ input, dictionary, want string }{
		{"score", "score1 score2", ""},
		{"score", "score1 score12 score1", "score1"},
		{"abc", "abcde abcdf", ""}, // tied two-edit fallback
		{"abc", "abcde", "abcde"},
		{"totalPrice", "totalProfit", ""},
		{"name123456", "name123", "name123"}, // three edits, not fallback
		{"@NAME", "Name", "Name"},
		{"name", "@Name", "@Name"},
		{"foo", "FOO food", "food"}, // rank the original spelling
		{"fi", "if", ""},
		{"fr", "for", ""},
	} {
		words := strings.Fields(test.dictionary)
		for range 2 {
			candidates := make(map[string]struct{})
			for _, word := range words {
				candidates[word] = struct{}{}
			}
			if got := closestName(test.input, candidates); got != test.want {
				t.Errorf("closestName(%q, %q) = %q, want %q", test.input, words, got, test.want)
			}
			slices.Reverse(words)
		}
	}
}

func TestSkipHugeNames(t *testing.T) {
	huge := strings.Repeat("x", 1<<20)
	if got := closestName(huge, map[string]struct{}{huge + "y": {}}); got != "" {
		t.Errorf("unexpected %d-byte suggestion", len(got))
	}
	if got := closestName("doo", map[string]struct{}{huge: {}, "foo": {}}); got != "foo" {
		t.Errorf("expected foo, got %q", got)
	}
}

func BenchmarkClosestName(b *testing.B) {
	for _, n := range []int{16, 4096} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			candidates := map[string]struct{}{"customerName": {}}
			for i := 1; i < n; i++ {
				candidates[fmt.Sprintf("customer%d", i)] = struct{}{}
			}
			b.ReportAllocs()
			for b.Loop() {
				closestName("custmerName", candidates)
			}
		})
	}
}
