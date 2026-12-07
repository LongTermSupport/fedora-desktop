package tripwire

import (
	"strconv"
	"testing"
)

// TestSizesAndTheFileText holds the sizes a team's key takes (a whole number of M or G) and
// the file apply writes from them, which the watch reads back.
func TestSizesAndTheFileText(t *testing.T) {
	for in, want := range map[string]int64{"3G": 3 << 30, "512M": 512 << 20, "10G": 10 << 30} {
		if got, err := ParseSize(in); err != nil || got != want {
			t.Errorf("ParseSize(%q) = %d %v, want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"", "3", "G", "0G", "03G", "3g", "3K", "3T", "-3G", "3 G", "99999999999999G"} {
		if _, err := ParseSize(in); err == nil {
			t.Errorf("ParseSize(%q) passed", in)
		}
	}
	tw, err := New("3G", "4G")
	if err != nil || tw != (Tripwire{Trip: 3 << 30, Max: 4 << 30}) {
		t.Fatalf("%v %v", tw, err)
	}
	if tw.Text() != "trip=3221225472\nmax=4294967296\n" {
		t.Fatalf("%q", tw.Text())
	}
	if tw.High() != 3<<30+1<<29 {
		t.Fatalf("High %d", tw.High())
	}
	back, err := Parse(tw.Text())
	if err != nil || back != tw {
		t.Fatalf("%v %v", back, err)
	}
	for _, pair := range [][2]string{{"3G", "3584M"}, {"4G", "3G"}, {"3G", "x"}, {"x", "4G"}} {
		if _, err := New(pair[0], pair[1]); err == nil {
			t.Errorf("New(%q, %q) passed", pair[0], pair[1])
		}
	}
}

// TestTheMarginIsTheLeastGap holds MinMargin as the least gap New and Parse take, to the byte.
func TestTheMarginIsTheLeastGap(t *testing.T) {
	if _, err := New("3G", "4G"); err != nil {
		t.Fatalf("a gap of exactly MinMargin refused: %v", err)
	}
	if _, err := Parse("trip=1\nmax=" + strconv.FormatInt(MinMargin, 10) + "\n"); err == nil {
		t.Fatal("a gap a byte under MinMargin passed")
	}
	if _, err := Parse("trip=0\nmax=" + strconv.FormatInt(MinMargin, 10) + "\n"); err == nil {
		t.Fatal("a trip line of 0 passed")
	}
}

// TestAMalformedFileIsRefused holds the file's grammar: exactly a trip= and a max= line in bytes.
func TestAMalformedFileIsRefused(t *testing.T) {
	for _, text := range []string{
		"",
		"trip=3221225472\n",
		"max=4294967296\n",
		"trip=3221225472\nmax=4294967296\ntrip=1\n",
		"trip=3221225472\nmax=x\n",
		"trip=3221225472\nmax=4294967296\nother=1\n",
		"trip 3221225472\nmax=4294967296\n",
	} {
		if _, err := Parse(text); err == nil {
			t.Errorf("Parse(%q) passed", text)
		}
	}
}
