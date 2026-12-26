package testfake

import (
	"strings"
	"testing"
)

func TestPeopleAreDistinctAndUseTestDomains(t *testing.T) {
	people := People()
	if len(people) < 16 {
		t.Fatalf("got %d people, the fixture promises at least 16", len(people))
	}
	seen := map[string]bool{}
	for _, p := range people {
		if p.Name == "" || p.Role == "" || p.Organisation == "" {
			t.Errorf("incomplete person %+v", p)
		}
		if !strings.HasSuffix(p.Email, "."+"example.test") {
			t.Errorf("%s is not on a reserved test domain", p.Email)
		}
		if seen[p.Email] {
			t.Errorf("email %s twice", p.Email)
		}
		seen[p.Email] = true
	}
	if Person(0) != people[0] {
		t.Error("Person(0) is not the first of People()")
	}
}

func TestNordicHasADanishLetter(t *testing.T) {
	if n := Nordic(); !strings.ContainsAny(n.Name, "æøåÆØÅ") {
		t.Fatalf("Nordic() = %q", n.Name)
	}
}

func TestAccessorsReturnCopies(t *testing.T) {
	People()[0].Name = "changed"
	Band(0).Members[0].Name = "changed"
	Album(0).Tracks[0].Title = "changed"
	Tour(0).Dates[0].Venue = "changed"
	if Person(0).Name == "changed" || Band(0).Members[0].Name == "changed" ||
		Album(0).Tracks[0].Title == "changed" || Tour(0).Dates[0].Venue == "changed" {
		t.Fatal("a change to returned data leaked into the fixture")
	}
}

func TestEveryKindIsThere(t *testing.T) {
	if Organisation(0).Slug == "" || Venue(0).Name == "" || Tag(0) == "" || Text(0) == "" {
		t.Fatal("empty organisation, venue, tag or text")
	}
	if Album(0).Artist != Band(0).Name {
		t.Fatalf("album 0 is by %q, band 0 is %q", Album(0).Artist, Band(0).Name)
	}
}

func TestOutOfRangePanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("Person past the end did not panic")
		}
	}()
	Person(len(People()))
}

func TestNotNeutral(t *testing.T) {
	for text, want := range map[string]int{
		"Skriv til redaktion@example.com eller web@news.example.com": 0,
		"Vallan spiller med Nanna Christensen":                       0,
		"30blackbirds Studio":                                        1,
		"30 Blackbirds and KlangHaus":                                2,
		"Asp Productions ApS":                                        1,
		"by Allan":                                                   1,
		"Velkommen til Explainers":                                   1,
		"mailto:hello@example.org":                                   1,
		"mailto:hello@notexample.com":                                1,
	} {
		if got := NotNeutral(text); len(got) != want {
			t.Errorf("NotNeutral(%q) = %q, want %d", text, got, want)
		}
	}
}
