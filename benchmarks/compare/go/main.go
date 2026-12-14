package main

import (
	"fmt"
	"os"
	"strings"
)

type Point struct{ x, y int }

func (p *Point) sum() int { return p.x + p.y }

func fib(n int) int {
	if n < 2 {
		return n
	}
	return fib(n-1) + fib(n-2)
}

var sink *Point

func main() {
	switch os.Args[1] {
	case "fib":
		fmt.Println(fib(30))
	case "loop":
		t := 0
		for i := 0; i < 20000000; i++ {
			t += i
		}
		fmt.Println(t)
	case "map":
		m := map[int]int{}
		for i := 0; i < 1000000; i++ {
			m[i] = i * 2
		}
		s := 0
		for i := 0; i < 1000000; i++ {
			s += m[i]
		}
		fmt.Println(s)
	case "objects":
		t := 0
		for i := 0; i < 2000000; i++ {
			p := &Point{i, 1}
			sink = p
			t += p.sum()
		}
		fmt.Println(t)
	case "strings":
		s := ""
		for i := 0; i < 20000; i++ {
			s = s + "x"
		}
		xs := []string{}
		for i := 0; i < 20000; i++ {
			xs = append(xs, s)
		}
		if xs[19999] != strings.Repeat("x", 20000) {
			panic("incorrect concatenation")
		}
		fmt.Println(len(xs))
	}
}
