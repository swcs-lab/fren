// Package domain berisi entity dan port; tidak mengimpor package internal lain.
package domain

import "time"

type Person struct {
	ID        string
	Name      string
	Photo     string
	Vectors   int
	Matches   int
	CreatedAt time.Time
}

type Match struct {
	PersonID string
	Name     string
	Distance float64
}

type VectorPair struct {
	A        string
	B        string
	Distance float64
}

type RecentIdentify struct {
	Name     string
	Status   string
	Source   string
	Distance float64
	Created  time.Time
}

type Activity struct {
	PersonID string
	Name     string
	Count    int
	Last     time.Time
}

type Stats struct {
	Persons    int
	Vectors    int
	Identifies int
	PerPerson  []struct {
		Name    string
		Vectors int
	}
	Match7d   int
	Unknown7d int
}
