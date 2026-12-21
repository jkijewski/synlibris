package recognition

import (
	"reflect"
	"testing"
)

func big(t string) Line   { return Line{Text: t, Box: Box{H: 60}} }
func small(t string) Line { return Line{Text: t, Box: Box{H: 20}} }

// spec: ADD-080 — an author printed as large as the title goes to the author
func TestCoverTextSplitsAuthorFromLargeLettering(t *testing.T) {
	cases := []struct {
		lines []Line
		want  []string
	}{
		{ // Chojnowska-Liskiewicz, real OCR lines of a 1979 cover
			[]Line{big("Krystyna"), big("Chojnowska - Liskiewicz"), big("Pierwsza"), big("dookoła"), big("šwiata")},
			[]string{"Pierwsza dookoła šwiata", "Krystyna Chojnowska-Liskiewicz"},
		},
		{ // name below the title
			[]Line{big("Pierwsza dookoła świata"), big("Krystyna Chojnowska-Liskiewicz"), small("Wydawnictwo Morskie")},
			[]string{"Pierwsza dookoła świata", "Krystyna Chojnowska-Liskiewicz", "Wydawnictwo Morskie"},
		},
		{ // one large line is always the title; the author comes from smaller text
			[]Line{small("Bolesław Prus"), big("Lalka")},
			[]string{"Lalka", "Bolesław Prus"},
		},
	}
	for _, c := range cases {
		if got := coverText(c.lines); !reflect.DeepEqual(got, c.want) {
			t.Errorf("coverText = %q, want %q", got, c.want)
		}
	}
}

// real test covers
func TestCoverTextJoinedAuthorsAndCleanTitle(t *testing.T) {
	cases := []struct {
		lines []Line
		want  []string
	}{
		{[]Line{big("Chay i Maureen Blyth"), big("Nowicjusz na pokładzie")}, []string{"Nowicjusz na pokładzie", "Chay i Maureen Blyth"}},
		{[]Line{big("Kazimierz"), big("Robak"), big(`.Pogoria"`), big("na koniec"), big("świata"), big("198")},
			[]string{"Pogoria na koniec świata", "Kazimierz Robak"}},
		{[]Line{big("Andrzej"), big("Urbańczyk"), big("Cisze i sztormy")}, []string{"Cisze i sztormy", "Andrzej Urbańczyk"}},
	}
	for _, c := range cases {
		if got := coverText(c.lines); !reflect.DeepEqual(got, c.want) {
			t.Errorf("coverText = %q, want %q", got, c.want)
		}
	}
}

// a real CD cover (real OCR lines): the large lettering is the
// artist only; the title is in smaller print; a price sticker is dropped
func TestCoverTextNameOnlyLargeLettering(t *testing.T) {
	lines := []Line{big("John Lee"), big("Hooker"), {Text: "BLUES FOR BIG TOTAN", Box: Box{H: 25}}, small("44178")}
	want := []string{"BLUES FOR BIG TOTAN", "John Lee Hooker"}
	if got := coverText(lines); !reflect.DeepEqual(got, want) {
		t.Errorf("coverText = %q, want %q", got, want)
	}
}
