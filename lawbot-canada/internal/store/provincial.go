package store

import "strings"

// Much of what people ask about is not federal law at all. Then the search says
// so, instead of leaving the reader with federal sections that only share a word.

// Notice tells the reader which government makes the rules they asked about.
type Notice struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}

// Each entry lists its phrases the way pointers do: all words must be there.
// Words joined by "_" must also stand side by side, in that order,
// and "=" asks for exactly that word: "wills" but not "will".
// "!" marks a word that settles it even in a longer question.
var provincial = []struct {
	phrases string
	notice  Notice
}{
	{`!landlord, !tenant, !eviction, !evict, !evicted, rent increase, raise rent, rent control, security deposit, damage deposit, rental deposit, sublet, roommate, lease apartment, apartment, first last month rent`,
		Notice{"Renting a home is provincial law", "Each province and territory sets its own rules on rent increases, deposits, repairs and evictions. Federal law says very little about them."}},
	{`!a_will, !my_will, !no_will, !the_will, !his_will, !her_will, !their_will, !=wills, last_will, living_will, !executor, !probate, inheritance, inherit, estate, power attorney`,
		Notice{"Wills and estates are provincial law", "Each province and territory sets its own rules on making a will, who inherits without one, and powers of attorney."}},
	{`divorce house, divorce property, split property, divide property, common law separation, common law property, common law rights, separation agreement, marriage licence, get married, adoption, adopt child, change name, name change`,
		Notice{"Much of family law is provincial", "The federal Divorce Act covers married couples who divorce, including parenting and support. Dividing property, couples who never married, adoption and name changes fall under provincial or territorial law."}},
	{`drinking age, legal age drink, age drink, liquor licence, sell alcohol, serve alcohol, age buy alcohol, open alcohol`,
		Notice{"Alcohol rules are mostly provincial", "Each province and territory sets the drinking age and decides who may sell or serve alcohol."}},
	{`speeding, speeding ticket, parking ticket, demerit point, !demerit, driver licence, driver test, licence plate, vehicle registration, seat belt, red light ticket, winter tires, snow tires, tinted windows, window tint, electric scooter, learner licence, traffic ticket`,
		Notice{"Rules of the road are provincial", "Each province and territory handles licences, plates, tickets and demerit points. Federal law covers driving crimes, such as impaired or dangerous driving, and how vehicles are built."}},
	{`minimum wage, overtime, severance, severance pay, vacation pay, fired, laid off, wrongful dismissal, sick day, sick leave, statutory holiday, stat holiday, work break, lunch break, maternity leave, parental leave, employment standards, notice termination, unpaid wages, two weeks notice`,
		Notice{"Most jobs follow provincial rules", "The Canada Labour Code covers only federally regulated employers, such as banks, airlines, railways, telephone companies and trucking across borders. Everyone else follows the employment law of the province or territory they work in."}},
	{`workers compensation, injured work, work injury, !wsib, !worksafebc`,
		Notice{"Workers' compensation is provincial", "Each province and territory runs its own plan for people hurt at work."}},
	{`health card, family doctor, hospital wait, medical malpractice, ambulance bill, nursing home, medical records`,
		Notice{"Health care is run by the provinces", "The federal Canada Health Act sets the conditions for federal money. Hospitals, doctors, health cards and records fall under provincial or territorial law."}},
	{`school board, homeschool, home school, suspended school, expelled school, tuition fee, daycare licence`,
		Notice{"Education is provincial", "Each province and territory runs its own schools, colleges and child care rules."}},
	{`small claims, small claims court, sue someone, sue neighbour, sue contractor, limitation period, statute limitations`,
		Notice{"Most lawsuits go through provincial courts", "Each province and territory sets its own small claims limit and the deadline for starting a lawsuit."}},
	{`neighbour, neighbour fence, neighbour noise, noise complaint, noise bylaw, property line, building permit, zoning, !condo, !strata, property tax, land transfer tax, !realtor, real estate agent, buy house, home inspection`,
		Notice{"Homes and land are provincial and local matters", "Provinces, territories and towns set the rules on property, condos, building permits, noise and property tax."}},
	{`debt collector, collection agency, debt collection`,
		Notice{"Debt collectors mostly answer to the provinces", "Each province and territory licenses collection agencies and limits when and how they may contact you. Federal rules cover banks that collect their own debts."}},
	{`dealer licence, licence sell car, sell car licence, curbsider, sue car dealer, sue dealer`,
		Notice{"Car dealers are licensed by the provinces", "Each province or territory decides who needs a dealer licence and handles complaints about sales. See the Automotive guide and your province's page."}},
	{`refund, return policy, return item, store credit, gift card, door to door, home renovation, contractor deposit, bad contractor, gym membership, cooling off period, extended warranty, !lemon, lemon law`,
		Notice{"Buying and refunds are mostly provincial", "Consumer protection laws in each province and territory cover contracts, refunds, gift cards and door-to-door sales. Federal law covers false advertising and product safety."}},
}

type provincialPhrase struct {
	words []string
	big   int
	sure  bool
	entry int
}

var provincialPhrases = func() (out []provincialPhrase) {
	for i, e := range provincial {
		for _, phrase := range strings.Split(e.phrases, ",") {
			phrase, sure := strings.CutPrefix(strings.TrimSpace(phrase), "!")
			p := provincialPhrase{sure: sure, entry: i}
			if strings.ContainsAny(phrase, "_=") {
				out = append(out, provincialPhrase{words: []string{phrase}, big: 1, sure: sure, entry: i})
				continue
			}
			for _, w := range foldWords(phrase) {
				p.words = append(p.words, family(w))
				if !isSmall(w) {
					p.big++
				}
			}
			out = append(out, p)
		}
	}
	return out
}()

// notice returns what to say about a query on a provincial matter, or nil. A
// query that names a law is answered by that law.
func (q *query) notice() *Notice {
	if q.docs != nil {
		return nil
	}
	have, big := map[string]bool{}, map[string]bool{}
	for i := range q.units {
		for _, w := range q.units[i].words {
			f := family(w)
			have[f] = true
			if !isSmall(w) && !isDigits(w) {
				big[f] = true
			}
		}
	}
	for i, t := range q.toks {
		have["="+t.Word] = true
		if i > 0 {
			have[q.toks[i-1].Word+"_"+t.Word] = true
		}
	}
	best, found := 0, -1
next:
	for _, p := range provincialPhrases {
		// One word is enough only when it is most of the question.
		if p.big <= best || !p.sure && (len(p.words) == 1 && len(big) > 2 || p.big*3 < len(big)) {
			continue
		}
		for _, w := range p.words {
			if !have[w] {
				continue next
			}
		}
		best, found = p.big, p.entry
	}
	if found < 0 {
		return nil
	}
	n := provincial[found].notice
	return &n
}
