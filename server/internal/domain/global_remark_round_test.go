package domain

import "testing"

func TestGlobalRemarkInRound(t *testing.T) {
	cases := []struct {
		remark   int
		resolved bool
		target   int
		want     bool
	}{
		{1, false, 1, true},
		{3, false, 3, true},
		{3, true, 3, true},
		{1, false, 3, true},
		{0, false, 4, true}, // unknown round counts as 1
		{1, true, 3, false},
		{4, false, 3, false},
	}
	for _, c := range cases {
		if got := GlobalRemarkInRound(c.remark, c.resolved, c.target); got != c.want {
			t.Errorf("GlobalRemarkInRound(%d, %v, %d) = %v, want %v", c.remark, c.resolved, c.target, got, c.want)
		}
	}
}
