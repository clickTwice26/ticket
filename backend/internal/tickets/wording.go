package tickets

import (
	"fmt"
	"strings"
	"time"
)

// run is a stretch of terms text; hi runs are printed in yellow.
type run struct {
	text string
	hi   bool
}

func plain(s string) run { return run{text: s} }
func hi(s string) run    { return run{text: s, hi: true} }

// terms returns the conditions printed on every ticket. Gate times come from
// the event's admission window, the same window the gate scanner enforces,
// so the paper and the scanner cannot disagree.
func terms(open, close string) [][]run {
	return [][]run{
		{plain("Each ticket is valid for "), hi("one person only"), plain(". Valid ticket and photo ID are mandatory for entry.")},
		{plain("Strictly a "), hi("standing concert"), plain("; no seating is available inside the venue.")},
		{plain("Gates open at "), hi(open), plain(" and close strictly at "), hi(close),
			plain(". No entry will be allowed after " + close + " under any circumstances.")},
		{plain("All electronics and accessories (power banks, earphones, earbuds, chargers, cables, laptops, tablets, " +
			"speakers, and laser pointers) are strictly prohibited. "), hi("Only personal mobile phones are allowed.")},
		{plain("DSLR and digital cameras, video cameras, drones, tripods, gimbals, selfie sticks and external audio gear " +
			"are strictly prohibited.")},
		{plain("Strictly no unauthorized press, external media coverage or Mobile Journalism (MoJo) allowed inside the venue.")},
		{hi("No bags"), plain(", backpacks, tote bags, helmets, or umbrellas are allowed. No locker or storage facility " +
			"is available; organizers are not responsible for lost or seized items.")},
		{plain("No outside food, water, beverages, cigarettes, e-cigarettes, vapes, lighters, alcohol or illegal " +
			"substances are permitted.")},
		{plain("Hazardous items including knives, scissors, sharp, metallic or flammable objects, perfumes and aerosol " +
			"sprays are strictly banned inside the venue.")},
		{plain("Organizers hold full authority to conduct security checks and seize any banned or prohibited item " +
			"brought to the venue; seized items will not be returned.")},
		{plain("All attendees must follow these strict security protocols for everyone’s safety. Management and venue " +
			"security reserve the right to refuse entry or remove anyone violating them.")},
		{plain("Tickets are "), hi("non-refundable"), plain(" unless the show is cancelled.")},
		{plain("Organizers reserve the right to amend these terms and conditions without prior notice.")},
		{hi("One-time entry only."), plain(" Once scanned and admitted into the venue, re-entry is strictly prohibited.")},
	}
}

// venueBangla holds the Bangla venue line by "CITY|VENUE"; a venue that is
// not listed simply has no Bangla line.
var venueBangla = map[string]string{
	"KHULNA|ZILLA STADIUM": "খুলনা জেলা স্টেডিয়াম",
}

// headliner is printed larger and in yellow in the lineup.
const headliner = "MEGHDOL"

var (
	bnDigits   = strings.NewReplacer("0", "০", "1", "১", "2", "২", "3", "৩", "4", "৪", "5", "৫", "6", "৬", "7", "৭", "8", "৮", "9", "৯")
	bnMonths   = [...]string{"জানুয়ারি", "ফেব্রুয়ারি", "মার্চ", "এপ্রিল", "মে", "জুন", "জুলাই", "আগস্ট", "সেপ্টেম্বর", "অক্টোবর", "নভেম্বর", "ডিসেম্বর"}
	bnWeekdays = [...]string{"রবিবার", "সোমবার", "মঙ্গলবার", "বুধবার", "বৃহস্পতিবার", "শুক্রবার", "শনিবার"}
)

// banglaDate is e.g. "১১ ডিসেম্বর, শুক্রবার".
func banglaDate(t time.Time) string {
	return bnDigits.Replace(fmt.Sprint(t.Day())) + " " + bnMonths[t.Month()-1] + ", " + bnWeekdays[t.Weekday()]
}

// ordinal returns the English suffix for a day of the month.
func ordinal(day int) string {
	switch {
	case day >= 11 && day <= 13:
		return "TH"
	case day%10 == 1:
		return "ST"
	case day%10 == 2:
		return "ND"
	case day%10 == 3:
		return "RD"
	}
	return "TH"
}

func clock(t time.Time) string { return t.Format("3:04 PM") }

// gates is e.g. "2:00 – 6:00 PM", or "11:30 AM – 6:00 PM" across noon.
func gates(open, close time.Time) string {
	if open.Format("PM") == close.Format("PM") {
		return open.Format("3:04") + " – " + clock(close)
	}
	return clock(open) + " – " + clock(close)
}

// amount formats minor units, dropping ".00": 62000 → "620", 62050 → "620.50".
func amount(minor int64) string {
	if minor%100 == 0 {
		return fmt.Sprint(minor / 100)
	}
	return fmt.Sprintf("%d.%02d", minor/100, minor%100)
}
