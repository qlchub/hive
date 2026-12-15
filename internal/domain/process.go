package domain

type ProcessMode uint8

const (
	Simple ProcessMode = iota
	Looping
)
