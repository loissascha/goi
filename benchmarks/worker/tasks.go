package main

import (
	"bytes"
	"context"
	"encoding/json"
	"go/scanner"
	"go/token"
	"slices"
	"strings"

	"github.com/loissascha/goi/worker"
)

type query struct {
	Text   string
	Needle string
}

var search = worker.Register("search", func(q query) int {
	return strings.Count(q.Text, q.Needle)
})

var rawSearch = worker.Register("rawSearch", func(b []byte) int {
	return bytes.Count(b, []byte("term"))
})

var echo = worker.Register("echo", func(b []byte) []byte { return b })

var lex = worker.Register("lex", func(src []byte) int {
	var s scanner.Scanner
	s.Init(token.NewFileSet().AddFile("file.go", -1, len(src)), src, nil, scanner.ScanComments)
	n := 0
	for {
		_, tok, _ := s.Scan()
		if tok == token.EOF {
			return n
		}
		n++
	}
})

var sortNumbers = worker.Register("sort", sortWork)

func sortWork(n int) int {
	v := make([]int, n)
	x := uint32(17)
	for i := range v {
		x = x*1664525 + 1013904223
		v[i] = int(x >> 2)
	}
	slices.Sort(v)
	return v[n/2]
}

var aggregate = worker.Register("aggregate", func(b []byte) int {
	var rows []struct {
		Name string
		Size int
	}
	if err := json.Unmarshal(b, &rows); err != nil {
		panic(err)
	}
	total := 0
	for _, row := range rows {
		total += row.Size
	}
	return total
})

type sample struct {
	name string
	run  func() (int, error)
}

func workload() []sample {
	ctx := context.Background()
	var cases []sample
	for i, size := range []int{1, 64 << 10, 1 << 20} {
		b := bytes.Repeat([]byte{123}, size)
		cases = append(cases, sample{[]string{"echo1", "echo64K", "echo1M"}[i], func() (int, error) {
			out, err := echo.Run(ctx, b)
			if err != nil {
				return 0, err
			}
			return len(out) + int(out[len(out)-1]), nil
		}})
	}
	q := query{strings.Repeat("search term abc ", 65536), "term"}
	cases = append(cases, sample{"search1M", func() (int, error) { return search.Run(ctx, q) }})
	for i, n := range []int{1024, 16384} {
		src := bytes.Repeat([]byte("if err != nil { return err } // some code\n"), n)
		cases = append(cases, sample{[]string{"lex42K", "lex672K"}[i], func() (int, error) { return lex.Run(ctx, src) }})
	}
	rows := []byte("[" + strings.Repeat(`{"Name":"asset","Size":123},`, 9999) + `{"Name":"asset","Size":123}]`)
	cases = append(cases, sample{"json10k", func() (int, error) { return aggregate.Run(ctx, rows) }})
	for i, count := range []int{10000, 200000} {
		cases = append(cases, sample{[]string{"sort10k", "sort200k"}[i], func() (int, error) {
			return sortNumbers.Run(ctx, count)
		}})
	}
	raw := []byte(q.Text)
	large := bytes.Repeat([]byte("if err != nil { return err } // some code\n"), 49152)
	cases = append(cases,
		sample{"rawSearch1M", func() (int, error) { return rawSearch.Run(ctx, raw) }},
		sample{"lex2016K", func() (int, error) { return lex.Run(ctx, large) }},
	)
	return cases
}
