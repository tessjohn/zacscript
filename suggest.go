package main

import (
	"cmp"
	"iter"
	"maps"
	"slices"
	"strings"
)

// Suggestions are optional. Bound both quadratic comparisons without limiting
// the identifiers accepted by the scanner.
const maxSpellingBytes = 256

type spellingMatch struct {
	name          string
	score         float64
	fallbackEdits int
	tied          bool
}

func closestName(name string, candidates map[string]struct{}) string {
	matches := spellingMatches(name, maps.Keys(candidates))
	if len(matches) == 0 || matches[0].tied || matches[0].fallbackEdits > 2 {
		return ""
	}
	return matches[0].name
}

func normalizeSpelling(name string) string {
	return strings.ReplaceAll(strings.ToLower(name), "@", "")
}

// Match did_you_mean 1.6.3: filter normalized spellings but rank the originals.
func spellingMatches(name string, candidates iter.Seq[string]) []spellingMatch {
	if len(name) > maxSpellingBytes {
		return nil
	}
	input := normalizeSpelling(name)
	threshold := 0.834
	if len(input) <= 3 {
		threshold = 0.77
	}
	maxEdits := (len(input) + 3) / 4
	var matches []spellingMatch
	var fallback spellingMatch
	var row []int
	for candidate := range candidates {
		if len(candidate) > maxSpellingBytes || candidate == name {
			continue
		}
		word := normalizeSpelling(candidate)
		score := jaroWinkler(word, input)
		if score < threshold {
			continue
		}
		if candidate != word {
			score = jaroWinkler(candidate, input)
		}
		if row == nil {
			row = make([]int, len(input)+1)
		}
		edits := levenshtein(word, input, row)
		if edits <= maxEdits {
			matches = append(matches, spellingMatch{name: candidate, score: score})
		} else if edits < min(len(input), len(word)) && score >= fallback.score {
			// Ruby keeps only the first ranked fallback. Remember ties before
			// truncating so map iteration cannot decide the displayed hint.
			fallback = spellingMatch{
				name: candidate, score: score, fallbackEdits: edits,
				tied: fallback.name != "" && score == fallback.score,
			}
		}
	}
	if len(matches) == 0 && fallback.name != "" {
		return []spellingMatch{fallback}
	}
	if len(matches) > 1 {
		slices.SortStableFunc(matches, func(a, b spellingMatch) int { return cmp.Compare(a.score, b.score) })
		slices.Reverse(matches)
		matches[0].tied = matches[0].score == matches[1].score
	}
	return matches
}

// Ordinary Levenshtein distance, retaining only one row. A swap costs two edits.
func levenshtein(left, right string, row []int) int {
	for j := range row {
		row[j] = j
	}
	for i := 0; i < len(left); i++ {
		diagonal := row[0]
		row[0] = i + 1
		for j := 1; j <= len(right); j++ {
			if left[i] != right[j-1] {
				diagonal++
			}
			diagonal, row[j] = row[j], min(diagonal, row[j]+1, row[j-1]+1)
		}
	}
	return row[len(right)]
}

// ZacScript identifiers are ASCII, so positions and lengths count bytes.
func jaroWinkler(left, right string) float64 {
	if left == right {
		return 1
	}
	if len(left) > len(right) {
		left, right = right, left
	}
	window := max(0, len(right)/2-1)
	leftMatched := make([]bool, len(left))
	rightMatched := make([]bool, len(right))
	matches := 0
	for i := 0; i < len(left); i++ {
		start := max(0, i-window)
		end := min(len(right), i+window+1)
		for j := start; j < end; j++ {
			if !rightMatched[j] && left[i] == right[j] {
				leftMatched[i] = true
				rightMatched[j] = true
				matches++
				break
			}
		}
	}
	if matches == 0 {
		return 0
	}

	outOfOrder := 0
	rightIndex := 0
	for i, matched := range leftMatched {
		if !matched {
			continue
		}
		for !rightMatched[rightIndex] {
			rightIndex++
		}
		if left[i] != right[rightIndex] {
			outOfOrder++
		}
		rightIndex++
	}
	m := float64(matches)
	jaro := (m/float64(len(left)) + m/float64(len(right)) + (m-float64(outOfOrder/2))/m) / 3
	if jaro <= 0.7 {
		return jaro
	}
	prefix := 0
	for prefix < min(4, len(left), len(right)) && left[prefix] == right[prefix] {
		prefix++
	}
	return jaro + float64(prefix)*0.1*(1-jaro)
}
