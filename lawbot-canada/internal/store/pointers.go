package store

import "strings"

// pointers names the sections people look for when they use everyday words that
// the law itself does not use. Each line is "words, words = Act:section ...". A
// line counts when every word of one of its phrases is in the query. Sections
// that are not in the library are passed over.
const pointerLines = `
impaired driving, drunk driving, drinking driving, dui, dwi, drive drunk, drive high, driving high, blood alcohol = C-46:320.14 C-46:320.15 C-46:320.18
refuse breathalyzer, refused breathalyzer, refuse breath test, refuse breath sample = C-46:320.15
dangerous driving, street racing, reckless driving, stunt driving = C-46:320.13
hit run, leave scene accident, left scene accident, hit drive away, hit drove away, hit left = C-46:320.16
police chase, flee police, run from police = C-46:320.17
driving while suspended, drive suspended, driving suspended licence, driving suspended license, driving prohibited = C-46:320.18
car theft, auto theft, stole car, stolen car, steal car, vehicle theft = C-46:333.1 C-46:354
vin tampering, change vin, altered vin, revin = C-46:353.1
odometer rollback, roll back odometer, rolled back odometer, odometer fraud, odometer tampering = W-6:27 W-6:26
vehicle recall, car recall, safety recall, recall car = M-10.01:10 M-10.01:10.1 M-10.01:10.5 M-10.01:10.61
import car, import vehicle, importing car, importing vehicle = M-10.01:7 M-10.01:5
maximum interest rate, highest interest rate, criminal interest rate, loan shark, payday loan, usury = C-46:347
price fixing, fix prices, fixing prices, wage fixing, no poach = C-34:45 C-34:90.1
bid rigging = C-34:47
false advertising, misleading advertising, misleading ad, misleading ads, fake discount, hidden fees, drip pricing = C-34:74.01 C-34:52
pyramid scheme, ponzi scheme = C-34:55.1 C-34:55
resale price, price maintenance, minimum advertised price = C-34:76
monopoly, abuse dominance = C-34:79
spam, commercial email, marketing email, marketing text, email marketing = E-1.6:6
data breach, privacy breach, breach customer data = P-8.6:10.1
wrongful dismissal, unjust dismissal, fire employee, fired without cause, fire someone, boss fire, fire staff, fire worker = L-2:240 L-2:230 L-2:235
severance, severance pay, notice termination = L-2:230 L-2:235
overtime = L-2:174 L-2:169
minimum wage = L-2:178
paid vacation, vacation pay = L-2:184
discrimination work, workplace discrimination, job discrimination = H-6:7 H-6:3
start corporation, incorporate company, incorporate business, incorporate federally = C-44:5 C-44:6
director duties, duties directors, duty directors = C-44:122 C-44:102
director liability, liability directors, directors liable = C-44:118
minority shareholder, shareholder oppression, oppression remedy = C-44:241
declare bankruptcy, file bankruptcy, go bankrupt = B-3:49 B-3:158 B-3:168.1
consumer proposal = B-3:66.13
debts survive bankruptcy, student loan bankruptcy = B-3:178
charge gst, register gst, gst registration, hst registration = E-15:240 E-15:221
input tax credit = E-15:169
write off, business expense, business expenses, tax deduction = I-3.3:18 I-3.3:67
pardon, record suspension = C-47:4
insurance fraud, fraud = C-46:380
identity theft = C-46:402.2
stalking = C-46:264
threats, death threat = C-46:264.1
revenge porn, intimate images = C-46:162.1
self defence, self defense = C-46:34
defend property = C-46:35
break enter, breaking entering, burglary = C-46:348
vandalism = C-46:430
bail = C-46:515
blackmail = C-46:346
unauthorized credit card, stolen credit card = B-1.01:627.33
fair dealing = C-42:29
whistleblower, whistle blower = C-46:425.1
`

type pointer struct {
	stems []string
	to    [][2]string // document id and section
}

var pointers = func() (out []pointer) {
	for _, line := range strings.Split(pointerLines, "\n") {
		left, right, ok := strings.Cut(line, " = ")
		if !ok {
			continue
		}
		var to [][2]string
		for _, t := range strings.Fields(right) {
			act, sec, _ := strings.Cut(t, ":")
			to = append(to, [2]string{"act:" + act, sec})
		}
		for _, phrase := range strings.Split(left, ",") {
			p := pointer{to: to}
			for _, w := range foldWords(phrase) {
				p.stems = append(p.stems, Stem(w))
			}
			out = append(out, p)
		}
	}
	return out
}()

// pointed returns the sections that the everyday words of a query stand for.
// The phrase that explains the most words wins.
func (q *query) pointed() [][2]string {
	have := map[string]bool{}
	for i := range q.units { // not the tokens: a unit may hold a corrected spelling
		for _, s := range q.units[i].stems {
			have[s] = true
		}
	}
	var best pointer
next:
	for _, p := range pointers {
		if len(p.stems) <= len(best.stems) {
			continue
		}
		for _, s := range p.stems {
			if !have[s] {
				continue next
			}
		}
		best = p
	}
	return best.to
}
